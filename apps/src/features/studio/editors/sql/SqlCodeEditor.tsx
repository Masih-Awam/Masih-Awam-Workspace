import { useEffect, useMemo, useRef, useState } from "react";
import {
  autocompletion,
  completionKeymap,
  type Completion,
  type CompletionContext,
  type CompletionResult,
} from "@codemirror/autocomplete";
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import {
  MariaSQL,
  MSSQL,
  MySQL,
  PLSQL,
  PostgreSQL,
  SQLite,
  StandardSQL,
  sql,
  type SQLDialect,
} from "@codemirror/lang-sql";
import { bracketMatching, defaultHighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { searchKeymap } from "@codemirror/search";
import { Compartment, EditorState } from "@codemirror/state";
import {
  EditorView,
  highlightActiveLine,
  highlightActiveLineGutter,
  keymap,
  lineNumbers,
  placeholder,
} from "@codemirror/view";
import type { Project } from "@/domain/project";
import {
  buildSqlCatalog,
  computeSqlSuggestions,
  resolveSqlDropInsert,
  SQL_DROP_MIME,
  type SqlDropPayload,
} from "@/domain/sql-autocomplete";
import { buildSqlSchemaMap } from "@/domain/sql-query";

interface SqlCodeEditorProps {
  value: string;
  project: Project;
  defaultSchema?: string;
  onChange: (nextValue: string) => void;
  onRun: (sqlToRun: string) => void;
  onSelectionChange?: (hasSelection: boolean, selectedSql: string) => void;
}

const editorTheme = EditorView.theme({
  "&": {
    height: "100%",
    fontSize: "13px",
    backgroundColor: "var(--background)",
    color: "var(--foreground)",
  },
  ".cm-scroller": {
    overflow: "auto",
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace",
  },
  ".cm-gutters": {
    backgroundColor: "var(--muted)",
    color: "var(--muted-foreground)",
    borderRight: "1px solid var(--border)",
    userSelect: "none",
  },
  ".cm-activeLineGutter": {
    backgroundColor: "var(--accent)",
    color: "var(--foreground)",
  },
  ".cm-activeLine": {
    backgroundColor: "color-mix(in oklab, var(--accent) 45%, transparent)",
  },
  ".cm-cursor": {
    borderLeftColor: "var(--foreground)",
  },
  "&.cm-focused": {
    outline: "none",
  },
  ".cm-tooltip.cm-tooltip-autocomplete": {
    backgroundColor: "var(--popover)",
    color: "var(--popover-foreground)",
    border: "1px solid var(--border)",
    borderRadius: "6px",
  },
});

function parseDropPayload(raw: string): SqlDropPayload | null {
  try {
    const parsed = JSON.parse(raw) as Partial<SqlDropPayload>;
    if (parsed.kind === "schema" && typeof parsed.schema === "string") {
      return { kind: "schema", schema: parsed.schema };
    }
    if (parsed.kind === "table" && typeof parsed.table === "string") {
      return { kind: "table", schema: typeof parsed.schema === "string" ? parsed.schema : "", table: parsed.table };
    }
    if (parsed.kind === "column" && typeof parsed.table === "string" && typeof parsed.column === "string") {
      return {
        kind: "column",
        schema: typeof parsed.schema === "string" ? parsed.schema : "",
        table: parsed.table,
        column: parsed.column,
      };
    }
    return null;
  } catch {
    return null;
  }
}

export function SqlCodeEditor({
  value,
  project,
  defaultSchema,
  onChange,
  onRun,
  onSelectionChange,
}: SqlCodeEditorProps) {
  const hostRef = useRef<HTMLDivElement>(null);
  const viewRef = useRef<EditorView | null>(null);
  const sqlCompartmentRef = useRef(new Compartment());
  const [draggingOver, setDraggingOver] = useState(false);

  const onChangeRef = useRef(onChange);
  const onRunRef = useRef(onRun);
  const onSelectionChangeRef = useRef(onSelectionChange);
  const catalog = useMemo(() => buildSqlCatalog(project), [project]);
  const catalogRef = useRef(catalog);

  useEffect(() => {
    onChangeRef.current = onChange;
    onRunRef.current = onRun;
    onSelectionChangeRef.current = onSelectionChange;
    catalogRef.current = catalog;
  }, [onChange, onRun, onSelectionChange, catalog]);

  const engine = project.database?.engine ?? "postgres";
  const schemaMap = useMemo(() => buildSqlSchemaMap(project), [project]);

  const sqlExtensions = useMemo(() => {
    const dialectMap: Record<string, SQLDialect> = {
      sqlite: SQLite,
      postgres: PostgreSQL,
      mysql: MySQL,
      mariadb: MariaSQL,
      sqlserver: MSSQL,
      oracle: PLSQL,
    };
    const dialect = dialectMap[engine] ?? StandardSQL;
    const smartCompletionSource = (context: CompletionContext): CompletionResult | null => {
      const result = computeSqlSuggestions(
        context.state.doc.toString(),
        context.pos,
        catalog,
        engine === "postgres" ? defaultSchema : undefined,
      );
      if (!result || result.items.length === 0) return null;
      const options: Completion[] = result.items.map((item) => ({
        label: item.label,
        apply: item.apply,
        type: item.type === "table" ? "class" : item.type === "column" ? "property" : item.type === "schema" ? "namespace" : "keyword",
        detail: item.detail,
        info: item.info,
        boost: item.boost,
      }));
      return {
        from: result.from,
        options,
        validFor: /^[A-Za-z0-9_"`[\]]*$/,
      };
    };

    return [
      sql({
        dialect,
        schema: schemaMap,
        defaultSchema: engine === "postgres" ? defaultSchema : undefined,
        upperCaseKeywords: true,
      }),
      dialect.language.data.of({ autocomplete: smartCompletionSource }),
    ];
  }, [engine, schemaMap, catalog, defaultSchema]);

  useEffect(() => {
    const container = hostRef.current;
    if (!container) return;

    const runBinding = keymap.of([
      {
        key: "Mod-Enter",
        run: (view) => {
          const sel = view.state.selection.main;
          const selected = sel.empty ? "" : view.state.sliceDoc(sel.from, sel.to);
          const target = selected.trim() ? selected : view.state.doc.toString();
          onRunRef.current(target);
          return true;
        },
      },
    ]);

    const dropHandlers = EditorView.domEventHandlers({
      dragover(event, view) {
        if (!event.dataTransfer?.types.includes(SQL_DROP_MIME)) return false;
        event.preventDefault();
        event.dataTransfer.dropEffect = "copy";
        setDraggingOver(true);
        const pos = view.posAtCoords({ x: event.clientX, y: event.clientY });
        if (pos !== null) {
          view.dispatch({ selection: { anchor: pos } });
        }
        return true;
      },
      dragleave(event) {
        if (!container.contains(event.relatedTarget as Node | null)) {
          setDraggingOver(false);
        }
        return false;
      },
      drop(event, view) {
        const raw = event.dataTransfer?.getData(SQL_DROP_MIME);
        if (!raw) {
          setDraggingOver(false);
          return false;
        }
        event.preventDefault();
        setDraggingOver(false);
        const payload = parseDropPayload(raw);
        if (!payload) return true;

        const pos = view.posAtCoords({ x: event.clientX, y: event.clientY });
        const targetPos = pos !== null ? pos : view.state.selection.main.head;
        const result = resolveSqlDropInsert(
          view.state.doc.toString(),
          targetPos,
          payload,
          catalogRef.current,
          event.shiftKey,
        );
        view.dispatch({
          changes: { from: result.from, to: result.to, insert: result.insert },
          selection: { anchor: result.cursorOffset },
          userEvent: "input.drop",
        });
        view.focus();
        return true;
      },
    });

    const updateListener = EditorView.updateListener.of((update) => {
      if (update.docChanged) {
        onChangeRef.current(update.state.doc.toString());
      }
      if (update.selectionSet || update.docChanged) {
        const sel = update.state.selection.main;
        if (sel.empty) {
          onSelectionChangeRef.current?.(false, "");
        } else {
          const text = update.state.sliceDoc(sel.from, sel.to);
          onSelectionChangeRef.current?.(text.trim().length > 0, text);
        }
      }
    });

    const state = EditorState.create({
      doc: value,
      extensions: [
        lineNumbers(),
        highlightActiveLineGutter(),
        highlightActiveLine(),
        history(),
        bracketMatching(),
        autocompletion({ activateOnTyping: true, maxRenderedOptions: 25 }),
        syntaxHighlighting(defaultHighlightStyle, { fallback: true }),
        sqlCompartmentRef.current.of(sqlExtensions),
        placeholder("Write SQL or drag tables from Toolbox... (Ctrl+Space autocomplete · Ctrl+Enter run)"),
        runBinding,
        keymap.of([...defaultKeymap, ...historyKeymap, ...completionKeymap, ...searchKeymap]),
        dropHandlers,
        updateListener,
        editorTheme,
      ],
    });

    const view = new EditorView({ state, parent: container });
    viewRef.current = view;

    return () => {
      view.destroy();
      viewRef.current = null;
    };
    // Mount once per editor instance; doc sync and SQL dialect/schema updates are handled in separate effects below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    view.dispatch({
      effects: sqlCompartmentRef.current.reconfigure(sqlExtensions),
    });
  }, [sqlExtensions]);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    const current = view.state.doc.toString();
    if (current !== value) {
      view.dispatch({
        changes: { from: 0, to: current.length, insert: value },
      });
    }
  }, [value]);

  return (
    <div className={`relative h-full min-h-0 w-full overflow-hidden ${draggingOver ? "ring-2 ring-primary/40 ring-inset" : ""}`}>
      <div ref={hostRef} className="h-full min-h-0 w-full" />
      {draggingOver && (
        <div className="pointer-events-none absolute right-3 bottom-2 rounded border bg-popover px-2 py-1 text-[11px] text-muted-foreground shadow-xs">
          Drop to insert SQL · Shift for identifier only
        </div>
      )}
    </div>
  );
}
