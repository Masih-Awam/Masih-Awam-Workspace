import { useEffect, useMemo, useRef } from "react";
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import { PostgreSQL, SQLite, sql } from "@codemirror/lang-sql";
import { bracketMatching, defaultHighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { searchKeymap } from "@codemirror/search";
import { Compartment, EditorState } from "@codemirror/state";
import { EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers, placeholder } from "@codemirror/view";
import { autocompletion, completionKeymap } from "@codemirror/autocomplete";
import { buildSqlSchemaMap } from "@/domain/sql-query";
import type { Project } from "@/domain/project";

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

  const onChangeRef = useRef(onChange);
  const onRunRef = useRef(onRun);
  const onSelectionChangeRef = useRef(onSelectionChange);

  useEffect(() => {
    onChangeRef.current = onChange;
    onRunRef.current = onRun;
    onSelectionChangeRef.current = onSelectionChange;
  }, [onChange, onRun, onSelectionChange]);

  const engine = project.database?.engine ?? "postgres";
  const schemaMap = useMemo(() => buildSqlSchemaMap(project), [project]);

  const sqlExtension = useMemo(
    () =>
      sql({
        dialect: engine === "sqlite" ? SQLite : PostgreSQL,
        schema: schemaMap,
        defaultSchema: engine === "postgres" ? defaultSchema : undefined,
        upperCaseKeywords: true,
      }),
    [engine, schemaMap, defaultSchema],
  );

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
        autocompletion(),
        syntaxHighlighting(defaultHighlightStyle, { fallback: true }),
        sqlCompartmentRef.current.of(sqlExtension),
        placeholder("Write SQL here... Press Ctrl+Enter (Cmd+Enter) to run."),
        runBinding,
        keymap.of([...defaultKeymap, ...historyKeymap, ...completionKeymap, ...searchKeymap]),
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
      effects: sqlCompartmentRef.current.reconfigure(sqlExtension),
    });
  }, [sqlExtension]);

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

  return <div ref={hostRef} className="h-full min-h-0 w-full overflow-hidden" />;
}
