import { useEffect, useRef } from "react";
import { autocompletion, closeBrackets, closeBracketsKeymap, type CompletionContext, type CompletionResult } from "@codemirror/autocomplete";
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands";
import { bracketMatching, foldGutter, foldKeymap } from "@codemirror/language";
import { workspaceSyntaxHighlighting } from "@/lib/codemirror-highlight";
import { highlightSelectionMatches, searchKeymap } from "@codemirror/search";
import { Compartment, EditorState, RangeSetBuilder, StateEffect, StateField, type Extension } from "@codemirror/state";
import {
  crosshairCursor,
  Decoration,
  type DecorationSet,
  drawSelection,
  dropCursor,
  EditorView,
  highlightActiveLine,
  highlightActiveLineGutter,
  hoverTooltip,
  keymap,
  lineNumbers,
  rectangularSelection,
} from "@codemirror/view";
import type { IdeLanguageId, IdeLSPCompletionItem, IdeLSPDiagnostic } from "@/features/ide/domain/ide";

interface IdeCodeEditorProps {
  filePath: string;
  value: string;
  language: IdeLanguageId;
  readOnly: boolean;
  diagnostics?: IdeLSPDiagnostic[];
  onChange?: (next: string) => void;
  onSave?: () => void;
  onCursorChange?: (line: number, col: number) => void;
  onHover?: (line: number, col: number) => Promise<string | null>;
  onComplete?: (line: number, col: number) => Promise<IdeLSPCompletionItem[]>;
  onDefinition?: (line: number, col: number) => Promise<void>;
  revealLine?: number;
}

interface ResolvedDiag {
  from: number;
  to: number;
  severity: IdeLSPDiagnostic["severity"];
  message: string;
}

const setDiagnosticsEffect = StateEffect.define<ResolvedDiag[]>();

const diagnosticsField = StateField.define<DecorationSet>({
  create() {
    return Decoration.none;
  },
  update(decos, tr) {
    decos = decos.map(tr.changes);
    for (const e of tr.effects) {
      if (e.is(setDiagnosticsEffect)) {
        const builder = new RangeSetBuilder<Decoration>();
        const sorted = [...e.value].sort((a, b) => a.from - b.from || a.to - b.to);
        for (const d of sorted) {
          if (d.to > d.from) {
            builder.add(
              d.from,
              d.to,
              Decoration.mark({
                class: d.severity === "error" ? "cm-ide-diag-error" : "cm-ide-diag-warning",
              }),
            );
          }
        }
        decos = builder.finish();
      }
    }
    return decos;
  },
  provide: (f) => EditorView.decorations.from(f),
});

function resolveDiagnostics(doc: EditorState["doc"], items: IdeLSPDiagnostic[]): ResolvedDiag[] {
  const out: ResolvedDiag[] = [];
  for (const d of items) {
    const startLineNum = Math.min(Math.max(1, d.line + 1), doc.lines);
    const endLineNum = Math.min(Math.max(startLineNum, d.endLine + 1), doc.lines);
    const startLine = doc.line(startLineNum);
    const endLine = doc.line(endLineNum);
    const from = Math.min(startLine.from + Math.max(0, d.col), startLine.to);
    let to = Math.min(endLine.from + Math.max(0, d.endCol), endLine.to);
    if (to <= from) {
      to = Math.min(from + 1, doc.length);
    }
    if (to > from) {
      out.push({ from, to, severity: d.severity, message: d.message });
    }
  }
  return out;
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
    fontFamily: "var(--font-mono)",
  },
  ".cm-gutters": {
    backgroundColor: "var(--card)",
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
  ".cm-content": {
    caretColor: "var(--primary)",
  },
  "&.cm-focused .cm-cursor, .cm-cursor": {
    borderLeftColor: "var(--primary)",
    borderLeftWidth: "2px",
  },
  "&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground": {
    backgroundColor: "color-mix(in oklab, var(--primary) 28%, transparent)",
  },
  ".cm-matchingBracket": {
    backgroundColor: "color-mix(in oklab, var(--accent) 85%, transparent)",
    outline: "1px solid var(--border)",
    color: "var(--foreground)",
  },
  ".cm-selectionMatch": {
    backgroundColor: "color-mix(in oklab, var(--primary) 16%, transparent)",
  },
  ".cm-foldPlaceholder": {
    backgroundColor: "var(--accent)",
    color: "var(--muted-foreground)",
    border: "1px solid var(--border)",
    borderRadius: "4px",
    padding: "0 4px",
  },
  "&.cm-focused": {
    outline: "none",
  },
  ".cm-ide-diag-error": {
    textDecoration: "underline wavy var(--destructive)",
  },
  ".cm-ide-diag-warning": {
    textDecoration: "underline wavy #d97706",
  },
  ".cm-tooltip.cm-ide-tooltip": {
    backgroundColor: "var(--popover)",
    color: "var(--popover-foreground)",
    border: "1px solid var(--border)",
    borderRadius: "6px",
    padding: "6px 8px",
    fontSize: "12px",
    maxWidth: "420px",
    whiteSpace: "pre-wrap",
  },
});

async function loadLanguageExtension(language: IdeLanguageId, filePath: string): Promise<Extension> {
  switch (language) {
    case "typescript": {
      const { javascript } = await import("@codemirror/lang-javascript");
      return javascript({ typescript: true, jsx: filePath.endsWith(".tsx") });
    }
    case "javascript": {
      const { javascript } = await import("@codemirror/lang-javascript");
      return javascript({ jsx: filePath.endsWith(".jsx") });
    }
    case "go": {
      const { go } = await import("@codemirror/lang-go");
      return go();
    }
    case "rust": {
      const { rust } = await import("@codemirror/lang-rust");
      return rust();
    }
    case "sql": {
      const { sql } = await import("@codemirror/lang-sql");
      return sql();
    }
    case "json": {
      const { json } = await import("@codemirror/lang-json");
      return json();
    }
    case "html": {
      const { html } = await import("@codemirror/lang-html");
      return html();
    }
    case "css": {
      const { css } = await import("@codemirror/lang-css");
      return css();
    }
    case "yaml": {
      const { yaml } = await import("@codemirror/lang-yaml");
      return yaml();
    }
    case "markdown": {
      const { markdown } = await import("@codemirror/lang-markdown");
      return markdown();
    }
    default:
      return [];
  }
}

export function IdeCodeEditor({
  filePath,
  value,
  language,
  readOnly,
  diagnostics = [],
  onChange,
  onSave,
  onCursorChange,
  onHover,
  onComplete,
  onDefinition,
  revealLine,
}: IdeCodeEditorProps) {
  const hostRef = useRef<HTMLDivElement>(null);
  const viewRef = useRef<EditorView | null>(null);
  const langComp = useRef(new Compartment());
  const readOnlyComp = useRef(new Compartment());
  const onChangeRef = useRef(onChange);
  const onSaveRef = useRef(onSave);
  const onCursorRef = useRef(onCursorChange);
  const onHoverRef = useRef(onHover);
  const onCompleteRef = useRef(onComplete);
  const onDefinitionRef = useRef(onDefinition);
  const diagnosticsRef = useRef<IdeLSPDiagnostic[]>(diagnostics);

  useEffect(() => {
    onChangeRef.current = onChange;
    onSaveRef.current = onSave;
    onCursorRef.current = onCursorChange;
    onHoverRef.current = onHover;
    onCompleteRef.current = onComplete;
    onDefinitionRef.current = onDefinition;
  }, [onChange, onSave, onCursorChange, onHover, onComplete, onDefinition]);

  useEffect(() => {
    diagnosticsRef.current = diagnostics;
    const view = viewRef.current;
    if (!view) return;
    view.dispatch({
      effects: setDiagnosticsEffect.of(resolveDiagnostics(view.state.doc, diagnostics)),
    });
  }, [diagnostics]);

  useEffect(() => {
    const container = hostRef.current;
    if (!container) return;

    const saveKeymap = keymap.of([
      {
        key: "Mod-s",
        run: () => {
          onSaveRef.current?.();
          return true;
        },
      },
      {
        key: "F12",
        run: (view) => {
          if (!onDefinitionRef.current) return false;
          const head = view.state.selection.main.head;
          const line = view.state.doc.lineAt(head);
          void onDefinitionRef.current(line.number - 1, head - line.from);
          return true;
        },
      },
    ]);

    const updateListener = EditorView.updateListener.of((update) => {
      if (update.docChanged) {
        onChangeRef.current?.(update.state.doc.toString());
      }
      if (update.selectionSet || update.docChanged) {
        const head = update.state.selection.main.head;
        const line = update.state.doc.lineAt(head);
        onCursorRef.current?.(line.number, head - line.from + 1);
      }
    });

    const lspHover = hoverTooltip(async (view, pos) => {
      const resolved = resolveDiagnostics(view.state.doc, diagnosticsRef.current);
      const diag = resolved.find((d) => pos >= d.from && pos <= d.to);
      let hoverText: string | null = null;
      if (onHoverRef.current) {
        const line = view.state.doc.lineAt(pos);
        hoverText = await onHoverRef.current(line.number - 1, pos - line.from);
      }
      if (!diag && !hoverText) return null;
      return {
        pos: diag?.from ?? pos,
        end: diag?.to ?? pos,
        above: true,
        create() {
          const dom = document.createElement("div");
          dom.className = "cm-ide-tooltip";
          dom.textContent = [diag ? `${diag.severity.toUpperCase()}: ${diag.message}` : "", hoverText ?? ""]
            .filter(Boolean)
            .join("\n\n");
          return { dom };
        },
      };
    });

    const lspCompletion = autocompletion({
      override: [
        async (ctx: CompletionContext): Promise<CompletionResult | null> => {
          if (!onCompleteRef.current) return null;
          const word = ctx.matchBefore(/[\w.]+/);
          if (!word && !ctx.explicit) return null;
          const line = ctx.state.doc.lineAt(ctx.pos);
          const items = await onCompleteRef.current(line.number - 1, ctx.pos - line.from);
          if (items.length === 0) return null;
          const dotIdx = word ? word.text.lastIndexOf(".") : -1;
          const from = word ? (dotIdx >= 0 ? word.from + dotIdx + 1 : word.from) : ctx.pos;
          return {
            from,
            options: items.map((it) => ({
              label: it.label,
              type: it.kind || "text",
              detail: it.detail,
            })),
          };
        },
      ],
    });

    const state = EditorState.create({
      doc: value,
      extensions: [
        lineNumbers(),
        foldGutter(),
        highlightActiveLineGutter(),
        highlightActiveLine(),
        drawSelection({ cursorBlinkRate: 1100 }),
        dropCursor(),
        rectangularSelection(),
        crosshairCursor(),
        highlightSelectionMatches(),
        history(),
        bracketMatching(),
        closeBrackets(),
        workspaceSyntaxHighlighting,
        diagnosticsField,
        lspHover,
        lspCompletion,
        langComp.current.of([]),
        readOnlyComp.current.of([
          EditorState.readOnly.of(readOnly),
          EditorView.editable.of(!readOnly),
        ]),
        saveKeymap,
        keymap.of([indentWithTab, ...closeBracketsKeymap, ...defaultKeymap, ...historyKeymap, ...foldKeymap, ...searchKeymap]),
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
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [filePath]);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    view.dispatch({
      effects: readOnlyComp.current.reconfigure([
        EditorState.readOnly.of(readOnly),
        EditorView.editable.of(!readOnly),
      ]),
    });
  }, [readOnly]);

  useEffect(() => {
    let cancelled = false;
    void loadLanguageExtension(language, filePath).then((ext) => {
      if (cancelled || !viewRef.current) return;
      viewRef.current.dispatch({
        effects: langComp.current.reconfigure(ext),
      });
    });
    return () => {
      cancelled = true;
    };
  }, [language, filePath]);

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

  useEffect(() => {
    const view = viewRef.current;
    if (!view || !revealLine || revealLine < 1) return;
    const lineCount = view.state.doc.lines;
    const clamped = Math.min(revealLine, lineCount);
    const line = view.state.doc.line(clamped);
    view.dispatch({
      selection: { anchor: line.from },
      effects: EditorView.scrollIntoView(line.from, { y: "center" }),
    });
  }, [revealLine]);

  return <div ref={hostRef} className="h-full min-h-0 w-full overflow-hidden" data-testid="ide-code-editor" />;
}
