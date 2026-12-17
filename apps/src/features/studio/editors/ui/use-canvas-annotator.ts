import { useEffect, useMemo, useState, type RefObject } from "react";
import { extractElementTarget } from "@/domain/ui-annotations";
import type { UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useAnnotationStore } from "@/store/annotation-store";

export interface HoverRect {
  x: number;
  y: number;
  width: number;
  height: number;
}

/**
 * Wires pointer hover & click annotation picking onto a UI canvas container (including zoomed iframes)
 * and keeps the global annotation preview context synced with the active Screen or Block.
 */
export function useCanvasAnnotator({
  canvasRef,
  project,
  activePreviewOwner,
  mode,
}: {
  canvasRef: RefObject<HTMLDivElement | null>;
  project: Project;
  activePreviewOwner: UiElement;
  mode: "edit" | "preview";
}) {
  const annotateMode = useAnnotationStore((s) => s.annotateMode);
  const setPendingTarget = useAnnotationStore((s) => s.setPendingTarget);
  const setPreviewContext = useAnnotationStore((s) => s.setPreviewContext);
  const annotations = useAnnotationStore((s) => s.annotations);
  const [hoverRect, setHoverRect] = useState<HoverRect | null>(null);

  const annotationCount = useMemo(
    () => annotations.filter((a) => a.screenId === activePreviewOwner.id).length,
    [annotations, activePreviewOwner.id],
  );

  useEffect(() => {
    setPreviewContext({
      projectId: project.id,
      projectName: project.name,
      projectKind: "frontend",
      screenId: activePreviewOwner.id,
      screenName: activePreviewOwner.name,
      screenRoute: activePreviewOwner.kind === "screen" ? activePreviewOwner.route : `block:${activePreviewOwner.name}`,
    });
    return () => setPreviewContext(null);
  }, [activePreviewOwner, project.id, project.name, setPreviewContext]);

  useEffect(() => {
    if (!annotateMode) return;
    const root = canvasRef.current;
    if (!root) return;

    const isElement = (target: EventTarget | null): target is Element =>
      Boolean(target && typeof target === "object" && "nodeType" in target && (target as Node).nodeType === 1);

    const iframe = root.querySelector("iframe");
    const doc = iframe?.contentDocument;

    if (iframe && doc) {
      const prevCursor = doc.body?.style.cursor ?? "";
      if (doc.body) doc.body.style.cursor = "crosshair";

      const isFrameTarget = (target: EventTarget | null): target is Element => {
        if (!isElement(target)) return false;
        if (target === doc.documentElement || target === doc.body) return false;
        return !target.closest("[data-mawam-annotator], [data-mawam-assistant]");
      };

      const getScale = () => (iframe.offsetWidth > 0 ? iframe.getBoundingClientRect().width / iframe.offsetWidth : 1);

      const onMouseMove = (e: MouseEvent) => {
        if (!isFrameTarget(e.target)) {
          setHoverRect(null);
          return;
        }
        const ir = iframe.getBoundingClientRect();
        const r = e.target.getBoundingClientRect();
        const scale = getScale();
        setHoverRect({
          x: ir.left + r.left * scale,
          y: ir.top + r.top * scale,
          width: r.width * scale,
          height: r.height * scale,
        });
      };

      const onMouseLeave = () => setHoverRect(null);

      const onMouseDown = (e: MouseEvent) => {
        if (!isFrameTarget(e.target)) return;
        e.preventDefault();
        e.stopPropagation();
      };

      const onClick = (e: MouseEvent) => {
        if (!isFrameTarget(e.target)) return;
        e.preventDefault();
        e.stopPropagation();
        e.stopImmediatePropagation();
        setHoverRect(null);
        const ir = iframe.getBoundingClientRect();
        const scale = getScale();
        setPendingTarget(
          extractElementTarget(
            e.target,
            ir.left + e.clientX * scale,
            ir.top + e.clientY * scale,
            window.innerWidth,
            window.innerHeight,
          ),
        );
      };

      const onSubmit = (e: SubmitEvent) => {
        if (!isFrameTarget(e.target)) return;
        e.preventDefault();
        e.stopPropagation();
      };

      doc.addEventListener("mousemove", onMouseMove, true);
      doc.addEventListener("mouseleave", onMouseLeave, true);
      doc.addEventListener("mousedown", onMouseDown, true);
      doc.addEventListener("click", onClick, true);
      doc.addEventListener("submit", onSubmit, true);
      return () => {
        if (doc.body) doc.body.style.cursor = prevCursor;
        doc.removeEventListener("mousemove", onMouseMove, true);
        doc.removeEventListener("mouseleave", onMouseLeave, true);
        doc.removeEventListener("mousedown", onMouseDown, true);
        doc.removeEventListener("click", onClick, true);
        doc.removeEventListener("submit", onSubmit, true);
        setHoverRect(null);
      };
    }

    const isAnnotateTarget = (target: EventTarget | null): target is Element => {
      if (!isElement(target)) return false;
      if (!root.contains(target)) return false;
      return !target.closest("[data-mawam-annotator], [data-mawam-assistant]");
    };

    const onMouseMove = (e: MouseEvent) => {
      if (!isAnnotateTarget(e.target) || e.target === root) {
        setHoverRect(null);
        return;
      }
      const r = e.target.getBoundingClientRect();
      setHoverRect({ x: r.left, y: r.top, width: r.width, height: r.height });
    };

    const onMouseDown = (e: MouseEvent) => {
      if (!isAnnotateTarget(e.target)) return;
      e.preventDefault();
      e.stopPropagation();
    };

    const onClick = (e: MouseEvent) => {
      if (!isAnnotateTarget(e.target)) return;
      e.preventDefault();
      e.stopPropagation();
      e.stopImmediatePropagation();
      setHoverRect(null);
      setPendingTarget(extractElementTarget(e.target, e.clientX, e.clientY, window.innerWidth, window.innerHeight));
    };

    const onSubmit = (e: SubmitEvent) => {
      if (!isAnnotateTarget(e.target)) return;
      e.preventDefault();
      e.stopPropagation();
    };

    root.addEventListener("mousemove", onMouseMove, true);
    root.addEventListener("mousedown", onMouseDown, true);
    root.addEventListener("click", onClick, true);
    root.addEventListener("submit", onSubmit, true);
    return () => {
      root.removeEventListener("mousemove", onMouseMove, true);
      root.removeEventListener("mousedown", onMouseDown, true);
      root.removeEventListener("click", onClick, true);
      root.removeEventListener("submit", onSubmit, true);
      setHoverRect(null);
    };
  }, [annotateMode, activePreviewOwner.id, mode, canvasRef, setPendingTarget]);

  return { annotateMode, hoverRect, annotationCount };
}
