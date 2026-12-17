import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Check, Copy, Crosshair, Trash2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import {
  clampFloatingPosition,
  formatAnnotationsMarkdown,
  type UiAnnotation,
} from "@/domain/ui-annotations";
import { cn } from "@/lib/utils";
import { copyTextSafe, useAnnotationStore } from "@/store/annotation-store";

/**
 * Full-UI annotation pins, active-mode hint banner, and inline comment popovers.
 * All toolbar controls live inside the unified Floating Assistant.
 */
export function PreviewAnnotator() {
  const previewContext = useAnnotationStore((s) => s.previewContext);
  const annotateMode = useAnnotationStore((s) => s.annotateMode);
  const setAnnotateMode = useAnnotationStore((s) => s.setAnnotateMode);
  const annotations = useAnnotationStore((s) => s.annotations);
  const pendingTarget = useAnnotationStore((s) => s.pendingTarget);
  const setPendingTarget = useAnnotationStore((s) => s.setPendingTarget);
  const addAnnotation = useAnnotationStore((s) => s.addAnnotation);
  const updateAnnotation = useAnnotationStore((s) => s.updateAnnotation);
  const deleteAnnotation = useAnnotationStore((s) => s.deleteAnnotation);

  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [draftComment, setDraftComment] = useState("");
  const [editComment, setEditComment] = useState("");
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const draftInputRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    if (!annotateMode) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        if (pendingTarget) setPendingTarget(null);
        else setAnnotateMode(false);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [annotateMode, pendingTarget, setAnnotateMode, setPendingTarget]);

  useEffect(() => {
    if (!pendingTarget) return;
    const raf = requestAnimationFrame(() => {
      setDraftComment("");
      setSelectedId(null);
      draftInputRef.current?.focus();
    });
    return () => cancelAnimationFrame(raf);
  }, [pendingTarget]);

  const screenAnnotations = useMemo(
    () => (previewContext ? annotations.filter((a) => a.screenId === previewContext.screenId) : []),
    [annotations, previewContext],
  );

  const selectedAnnotation = useMemo(
    () => annotations.find((a) => a.id === selectedId) ?? null,
    [annotations, selectedId],
  );

  const handleSave = useCallback(() => {
    const created = addAnnotation(draftComment);
    if (!created) return;
    setDraftComment("");
  }, [addAnnotation, draftComment]);

  const handleCopyOne = async (ann: UiAnnotation) => {
    if (!previewContext) return;
    const md = formatAnnotationsMarkdown({
      projectName: previewContext.projectName,
      projectKind: previewContext.projectKind,
      annotations: [ann],
    });
    if (await copyTextSafe(md)) {
      setCopiedId(ann.id);
      window.setTimeout(() => setCopiedId(null), 1500);
    }
  };

  const pendingPopoverPos = useMemo(() => {
    if (!pendingTarget || typeof window === "undefined") return { x: 16, y: 16 };
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    return clampFloatingPosition(
      { x: (pendingTarget.point.xPct / 100) * vw + 12, y: (pendingTarget.point.yPct / 100) * vh + 12 },
      { width: 320, height: 240 },
      { width: vw, height: vh },
      12,
    );
  }, [pendingTarget]);

  const selectedPopoverPos = useMemo(() => {
    if (!selectedAnnotation || typeof window === "undefined") return { x: 16, y: 16 };
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    return clampFloatingPosition(
      {
        x: (selectedAnnotation.target.point.xPct / 100) * vw + 14,
        y: (selectedAnnotation.target.point.yPct / 100) * vh + 14,
      },
      { width: 310, height: 220 },
      { width: vw, height: vh },
      12,
    );
  }, [selectedAnnotation]);

  if (!previewContext) return null;

  return (
    <>
      {/* Numbered Pins on Active Screen */}
      <div className="pointer-events-none fixed inset-0 z-30" data-mawam-annotator="true">
        {screenAnnotations.map((ann) => {
          const isSelected = selectedId === ann.id;
          return (
            <button
              key={ann.id}
              type="button"
              data-mawam-annotator="true"
              style={{ left: `${ann.target.point.xPct}%`, top: `${ann.target.point.yPct}%` }}
              onClick={(e) => {
                e.stopPropagation();
                setEditComment(ann.comment);
                setSelectedId(isSelected ? null : ann.id);
              }}
              title={`#${ann.index}: ${ann.comment}`}
              className={cn(
                "pointer-events-auto absolute flex size-6 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full border-2 border-background text-[11px] font-bold shadow-md transition-transform hover:scale-110",
                isSelected ? "bg-warning text-background ring-2 ring-warning/50" : "bg-primary text-primary-foreground",
              )}
            >
              {ann.index}
            </button>
          );
        })}
      </div>

      {/* Slim Top Hint Bar ONLY while Annotate Mode is active */}
      {annotateMode && !pendingTarget && (
        <div
          data-mawam-annotator="true"
          className="fixed top-3 left-1/2 z-40 flex -translate-x-1/2 items-center gap-2 rounded-full border border-ring/40 bg-primary py-1 pr-1.5 pl-3.5 text-xs font-medium text-primary-foreground shadow-lg"
        >
          <Crosshair className="size-3.5 shrink-0" />
          <span>Click any element to annotate · Esc</span>
          <button
            type="button"
            onClick={() => setAnnotateMode(false)}
            className="rounded-full bg-primary-foreground/20 px-2 py-0.5 text-[11px] font-semibold hover:bg-primary-foreground/30"
          >
            Done
          </button>
        </div>
      )}

      {/* New Annotation Popover */}
      {pendingTarget && (
        <div
          data-mawam-annotator="true"
          style={{ left: `${pendingPopoverPos.x}px`, top: `${pendingPopoverPos.y}px` }}
          className="fixed z-40 w-80 rounded-lg border bg-background p-3 shadow-xl"
        >
          <div className="mb-2 flex items-start justify-between gap-2">
            <div className="min-w-0">
              <div className="flex items-center gap-1.5">
                <p className="text-xs font-semibold text-foreground">Add UI Annotation</p>
                <span className="rounded bg-ring/15 px-1.5 py-0.5 font-mono text-[10px] font-medium text-ring">
                  Forensic · {pendingTarget.rect.width}×{pendingTarget.rect.height}
                </span>
              </div>
              <p className="truncate font-mono text-[11px] text-muted-foreground" title={pendingTarget.selector}>
                &lt;{pendingTarget.tag}&gt; {pendingTarget.selector}
              </p>
            </div>
            <button
              type="button"
              aria-label="Cancel annotation"
              onClick={() => setPendingTarget(null)}
              className="rounded p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <X className="size-3.5" />
            </button>
          </div>
          {pendingTarget.text && (
            <p className="mb-2 truncate rounded bg-muted/60 px-2 py-1 text-[11px] text-muted-foreground">
              &ldquo;{pendingTarget.text}&rdquo;
            </p>
          )}
          <Textarea
            ref={draftInputRef}
            rows={3}
            value={draftComment}
            onChange={(e) => setDraftComment(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault();
                handleSave();
              }
            }}
            placeholder="Write feedback (e.g. button overflows on mobile, adjust spacing...)"
            className="mb-2.5 min-h-[72px] resize-none text-xs"
          />
          <div className="flex items-center justify-end gap-1.5">
            <Button type="button" variant="ghost" size="sm" className="h-7 px-2 text-xs" onClick={() => setPendingTarget(null)}>
              Cancel
            </Button>
            <Button
              type="button"
              size="sm"
              className="h-7 px-3 text-xs"
              disabled={!draftComment.trim()}
              onClick={handleSave}
            >
              Save
            </Button>
          </div>
        </div>
      )}

      {/* Selected Pin Detail Popover */}
      {selectedAnnotation && !pendingTarget && (
        <div
          data-mawam-annotator="true"
          style={{ left: `${selectedPopoverPos.x}px`, top: `${selectedPopoverPos.y}px` }}
          className="fixed z-40 w-80 rounded-lg border bg-background p-3 shadow-xl"
        >
          <div className="mb-2 flex items-start justify-between gap-2">
            <div className="min-w-0">
              <p className="text-xs font-semibold">
                Annotation #{selectedAnnotation.index} · {selectedAnnotation.screenName}
              </p>
              <p className="truncate font-mono text-[11px] text-muted-foreground" title={selectedAnnotation.target.selector}>
                {selectedAnnotation.target.selector}
              </p>
            </div>
            <button
              type="button"
              aria-label="Close annotation detail"
              onClick={() => setSelectedId(null)}
              className="rounded p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <X className="size-3.5" />
            </button>
          </div>
          <Textarea
            rows={2}
            value={editComment}
            onChange={(e) => setEditComment(e.target.value)}
            className="mb-2.5 min-h-[60px] resize-none text-xs"
          />
          <div className="flex items-center justify-between gap-1.5">
            <div className="flex items-center gap-1">
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label="Delete annotation"
                onClick={() => {
                  deleteAnnotation(selectedAnnotation.id);
                  setSelectedId(null);
                }}
                className="h-7 w-7 text-destructive hover:text-destructive"
              >
                <Trash2 className="size-3.5" />
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label="Copy annotation"
                onClick={() => void handleCopyOne(selectedAnnotation)}
                className="h-7 w-7"
              >
                {copiedId === selectedAnnotation.id ? <Check className="size-3.5 text-emerald-600" /> : <Copy className="size-3.5" />}
              </Button>
            </div>
            <Button
              type="button"
              size="sm"
              className="h-7 px-2.5 text-xs"
              disabled={!editComment.trim()}
              onClick={() => {
                updateAnnotation(selectedAnnotation.id, editComment);
                setSelectedId(null);
              }}
            >
              Update
            </Button>
          </div>
        </div>
      )}
    </>
  );
}
