import { useEffect, useRef } from "react";
import { MergeView, unifiedMergeView } from "@codemirror/merge";
import { defaultHighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { EditorState } from "@codemirror/state";
import { EditorView, lineNumbers } from "@codemirror/view";

interface IdeDiffViewProps {
  original: string;
  modified: string;
  layout?: "split" | "unified";
}

const diffTheme = EditorView.theme({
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
  },
});

export function IdeDiffView({ original, modified, layout = "split" }: IdeDiffViewProps) {
  const hostRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const container = hostRef.current;
    if (!container) return;

    const baseExts = [
      lineNumbers(),
      syntaxHighlighting(defaultHighlightStyle, { fallback: true }),
      EditorState.readOnly.of(true),
      EditorView.editable.of(false),
      diffTheme,
    ];

    if (layout === "unified") {
      const view = new EditorView({
        parent: container,
        state: EditorState.create({
          doc: modified,
          extensions: [
            ...baseExts,
            unifiedMergeView({
              original,
              mergeControls: false,
              highlightChanges: true,
              gutter: true,
            }),
          ],
        }),
      });
      return () => view.destroy();
    }

    const merge = new MergeView({
      parent: container,
      a: {
        doc: original,
        extensions: baseExts,
      },
      b: {
        doc: modified,
        extensions: baseExts,
      },
      highlightChanges: true,
      gutter: true,
    });
    return () => merge.destroy();
  }, [original, modified, layout]);

  return <div ref={hostRef} className="h-full min-h-0 w-full overflow-auto" data-testid="ide-diff-view" />;
}
