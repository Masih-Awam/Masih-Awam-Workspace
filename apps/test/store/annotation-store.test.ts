// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AnnotationTarget } from "@/domain/ui-annotations";
import { copyTextSafe, useAnnotationStore, type PreviewContext } from "@/store/annotation-store";

const ctxA: PreviewContext = {
  projectId: "proj-a",
  projectName: "App A",
  projectKind: "frontend",
  screenId: "s1",
  screenName: "Home",
  screenRoute: "/",
};

const target: AnnotationTarget = {
  tag: "button",
  classes: [],
  selector: "#btn",
  text: "Click",
  rect: { x: 10, y: 20, width: 100, height: 40 },
  point: { xPct: 50, yPct: 50 },
};

describe("useAnnotationStore & copyTextSafe", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
    useAnnotationStore.setState({
      previewContext: null,
      annotateMode: false,
      annotations: [],
      pendingTarget: null,
    });
    vi.restoreAllMocks();
  });

  it("manages previewContext, sessionStorage persistence, and annotation CRUD", () => {
    // Missing context or empty comment returns null
    expect(useAnnotationStore.getState().addAnnotation("hi")).toBeNull();

    // Invalid JSON / non-array in sessionStorage safely returns []
    window.sessionStorage.setItem("mawam:annotations:proj-a", "{bad");
    useAnnotationStore.getState().setPreviewContext(ctxA);
    expect(useAnnotationStore.getState().annotations).toEqual([]);

    window.sessionStorage.setItem("mawam:annotations:proj-a", '{"not":"array"}');
    useAnnotationStore.getState().setPreviewContext({ ...ctxA, projectId: "proj-b" });
    useAnnotationStore.getState().setPreviewContext(ctxA);
    expect(useAnnotationStore.getState().annotations).toEqual([]);

    // Same projectId updates context without wiping annotations
    useAnnotationStore.getState().setPendingTarget(target);
    const created = useAnnotationStore.getState().addAnnotation(" Fix padding ");
    expect(created?.comment).toBe("Fix padding");
    expect(created?.index).toBe(1);

    useAnnotationStore.getState().setPreviewContext({ ...ctxA, screenName: "Dashboard" });
    expect(useAnnotationStore.getState().previewContext?.screenName).toBe("Dashboard");
    expect(useAnnotationStore.getState().annotations).toHaveLength(1);

    // Reloading same projectId from sessionStorage restores stored annotations
    useAnnotationStore.setState({ previewContext: null, annotations: [] });
    useAnnotationStore.getState().setPreviewContext(ctxA);
    expect(useAnnotationStore.getState().annotations).toHaveLength(1);

    // Add second annotation using fallback id when crypto.randomUUID is unavailable
    const origCrypto = globalThis.crypto;
    vi.stubGlobal("crypto", undefined);
    useAnnotationStore.getState().setPendingTarget(target);
    const second = useAnnotationStore.getState().addAnnotation("Second");
    expect(second?.id).toMatch(/^ann-/);
    vi.stubGlobal("crypto", origCrypto);

    // Update annotation (empty ignored, valid applied)
    useAnnotationStore.getState().updateAnnotation(created!.id, "   ");
    useAnnotationStore.getState().updateAnnotation(created!.id, "Updated");
    useAnnotationStore.getState().updateAnnotation("nonexistent", "Nope");
    expect(useAnnotationStore.getState().annotations[0].comment).toBe("Updated");

    // Delete re-indexes remaining items
    useAnnotationStore.getState().deleteAnnotation(created!.id);
    expect(useAnnotationStore.getState().annotations).toHaveLength(1);
    expect(useAnnotationStore.getState().annotations[0].index).toBe(1);

    // Toggle annotateMode preserves pendingTarget when true, clears when false
    useAnnotationStore.getState().setPendingTarget(target);
    useAnnotationStore.getState().setAnnotateMode(true);
    expect(useAnnotationStore.getState().pendingTarget).toEqual(target);
    useAnnotationStore.getState().setAnnotateMode(false);
    expect(useAnnotationStore.getState().pendingTarget).toBeNull();

    // Clear annotations & clear previewContext
    useAnnotationStore.getState().clearAnnotations();
    expect(useAnnotationStore.getState().annotations).toEqual([]);
    useAnnotationStore.getState().setPreviewContext(null);
    expect(useAnnotationStore.getState().previewContext).toBeNull();

    // Operations without previewContext & storage errors are safe
    const setItemSpy = vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("quota");
    });
    useAnnotationStore.getState().updateAnnotation("x", "y");
    useAnnotationStore.getState().deleteAnnotation("x");
    useAnnotationStore.getState().clearAnnotations();
    useAnnotationStore.getState().setPreviewContext(ctxA);
    useAnnotationStore.getState().setPendingTarget(target);
    expect(useAnnotationStore.getState().addAnnotation("Quota safe")).not.toBeNull();
    setItemSpy.mockRestore();

    // devicePixelRatio fallback when 0
    Object.defineProperty(window, "devicePixelRatio", { configurable: true, value: 0 });
    useAnnotationStore.getState().setPendingTarget(target);
    expect(useAnnotationStore.getState().addAnnotation("DPR fallback")?.dpr).toBe(1);
  });

  it("copyTextSafe uses navigator.clipboard and falls back to execCommand", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText } });
    expect(await copyTextSafe("hello")).toBe(true);
    expect(writeText).toHaveBeenCalledWith("hello");

    // Fallback to execCommand when clipboard rejects
    writeText.mockRejectedValueOnce(new Error("denied"));
    document.execCommand = vi.fn().mockReturnValue(true);
    expect(await copyTextSafe("fallback")).toBe(true);

    // Returns false when execCommand throws
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: undefined });
    document.execCommand = vi.fn(() => {
      throw new Error("unsupported");
    });
    expect(await copyTextSafe("fail")).toBe(false);
  });
});
