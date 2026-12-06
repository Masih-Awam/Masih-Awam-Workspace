import { create } from "zustand";
import type { AnnotationTarget, UiAnnotation } from "@/domain/ui-annotations";

export interface PreviewContext {
  projectId: string;
  projectName: string;
  projectKind: "uiux" | "frontend";
  screenId: string;
  screenName: string;
  screenRoute: string;
}

function storageKey(projectId: string): string {
  return `mawam:annotations:${projectId}`;
}

function loadStoredAnnotations(projectId: string): UiAnnotation[] {
  try {
    const raw = window.sessionStorage.getItem(storageKey(projectId));
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? (parsed as UiAnnotation[]) : [];
  } catch {
    return [];
  }
}

function saveStoredAnnotations(projectId: string, list: readonly UiAnnotation[]): void {
  try {
    if (list.length === 0) window.sessionStorage.removeItem(storageKey(projectId));
    else window.sessionStorage.setItem(storageKey(projectId), JSON.stringify(list));
  } catch {
    // Ignore storage quota/privacy errors in preview.
  }
}

function createAnnotationId(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  return `ann-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
}

/** Copies text to clipboard, falling back to execCommand on non-HTTPS origins. */
export async function copyTextSafe(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Fall back to execCommand on non-HTTPS origins.
  }
  try {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.left = "-9999px";
    ta.style.top = "-9999px";
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(ta);
    return ok;
  } catch {
    return false;
  }
}

interface AnnotationState {
  previewContext: PreviewContext | null;
  annotateMode: boolean;
  annotations: UiAnnotation[];
  pendingTarget: AnnotationTarget | null;
  setPreviewContext: (ctx: PreviewContext | null) => void;
  setAnnotateMode: (enabled: boolean) => void;
  setPendingTarget: (target: AnnotationTarget | null) => void;
  addAnnotation: (comment: string) => UiAnnotation | null;
  updateAnnotation: (id: string, comment: string) => void;
  deleteAnnotation: (id: string) => void;
  clearAnnotations: () => void;
}

export const useAnnotationStore = create<AnnotationState>()((set, get) => ({
  previewContext: null,
  annotateMode: false,
  annotations: [],
  pendingTarget: null,

  setPreviewContext: (ctx) => {
    const prev = get().previewContext;
    if (!ctx) {
      set({ previewContext: null, annotateMode: false, pendingTarget: null });
      return;
    }
    if (prev?.projectId !== ctx.projectId) {
      set({
        previewContext: ctx,
        annotations: loadStoredAnnotations(ctx.projectId),
        pendingTarget: null,
      });
      return;
    }
    set({ previewContext: ctx });
  },

  setAnnotateMode: (enabled) =>
    set((s) => ({
      annotateMode: enabled,
      pendingTarget: enabled ? s.pendingTarget : null,
    })),

  setPendingTarget: (pendingTarget) => set({ pendingTarget }),

  addAnnotation: (comment) => {
    const { previewContext, pendingTarget, annotations } = get();
    const trimmed = comment.trim();
    if (!previewContext || !pendingTarget || !trimmed) return null;
    const nextIndex = annotations.reduce((max, item) => Math.max(max, item.index), 0) + 1;
    const created: UiAnnotation = {
      id: createAnnotationId(),
      index: nextIndex,
      screenId: previewContext.screenId,
      screenName: previewContext.screenName,
      screenRoute: previewContext.screenRoute,
      projectKind: previewContext.projectKind,
      viewport: { width: window.innerWidth, height: window.innerHeight },
      scroll: { x: Math.round(window.scrollX), y: Math.round(window.scrollY) },
      dpr: Math.round((window.devicePixelRatio || 1) * 100) / 100,
      target: pendingTarget,
      comment: trimmed,
      createdAt: Date.now(),
    };
    const next = [...annotations, created];
    saveStoredAnnotations(previewContext.projectId, next);
    set({ annotations: next, pendingTarget: null });
    return created;
  },

  updateAnnotation: (id, comment) => {
    const trimmed = comment.trim();
    const { previewContext, annotations } = get();
    if (!trimmed) return;
    const next = annotations.map((a) => (a.id === id ? { ...a, comment: trimmed } : a));
    if (previewContext) saveStoredAnnotations(previewContext.projectId, next);
    set({ annotations: next });
  },

  deleteAnnotation: (id) => {
    const { previewContext, annotations } = get();
    const next = annotations
      .filter((a) => a.id !== id)
      .map((a, idx) => ({ ...a, index: idx + 1 }));
    if (previewContext) saveStoredAnnotations(previewContext.projectId, next);
    set({ annotations: next });
  },

  clearAnnotations: () => {
    const { previewContext } = get();
    if (previewContext) saveStoredAnnotations(previewContext.projectId, []);
    set({ annotations: [] });
  },
}));
