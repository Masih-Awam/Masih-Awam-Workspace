import type { AnnotationTarget } from "./ui-annotations";

/**
 * Restrictive iframe sandbox attribute for generated HTML previews.
 * Omitting `allow-same-origin` and `allow-forms` forces the preview into a unique opaque origin (`"null"`),
 * blocking access to the Workspace DOM, cookies, storage, form submissions, and authenticated APIs.
 * Ref: https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/iframe#sandbox
 */
export const PREVIEW_IFRAME_SANDBOX = "allow-scripts";

export type PreviewShellCommand =
  | { type: "preview-ping" }
  | { type: "render"; html: string }
  | { type: "annotate-mode"; enabled: boolean }
  | { type: "preview-timeline-seek"; time: number }
  | { type: "preview-timeline-play" }
  | { type: "preview-timeline-pause" }
  | { type: "preview-timeline-aspect"; aspect: string }
  | { type: "preview-record-canvas"; fps: number; durationS: number }
  | { type: "preview-snapshot-body" };

export type PreviewShellMessage =
  | { type: "preview-shell-ready" }
  | { type: "preview-navigate"; href: string }
  | { type: "preview-annotate-pick"; target: AnnotationTarget }
  | {
      type: "preview-timeline-ready";
      duration: number;
      fps: number;
      aspect: string | null;
      supportsMultiAspect: boolean;
      time: number;
      paused: boolean;
    }
  | { type: "preview-timeline-tick"; time: number; paused: boolean }
  | { type: "preview-record-complete"; mimeType: string; buffer: ArrayBuffer }
  | { type: "preview-record-error"; error: string }
  | { type: "preview-snapshot-body-result"; html: string | null };

/**
 * Validates that a postMessage event came from the expected isolated opaque-origin iframe.
 * Opaque-origin frames always serialize `event.origin` as `"null"`, so `event.source` equality
 * is the primary binding check.
 */
export function isIsolatedPreviewEvent(
  event: Pick<MessageEvent, "origin" | "source">,
  expectedSource: MessageEventSource | null | undefined,
): boolean {
  return event.origin === "null" && Boolean(expectedSource) && event.source === expectedSource;
}

/**
 * Sends a typed command to an isolated opaque-origin preview shell.
 * Target origin `"*"` is required by the HTML spec when posting to a `"null"` opaque origin.
 */
export function postToPreviewShell(target: Window | null | undefined, message: PreviewShellCommand): void {
  target?.postMessage(message, "*");
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

function isValidAnnotationTarget(value: unknown): value is AnnotationTarget {
  if (!isRecord(value)) return false;
  return (
    typeof value.tag === "string" &&
    Array.isArray(value.classes) &&
    typeof value.selector === "string" &&
    typeof value.text === "string" &&
    isRecord(value.rect) &&
    isRecord(value.point)
  );
}

/**
 * Parses and validates an incoming message from the isolated preview shell against an allowlist.
 * Returns null for unknown types or malformed payloads.
 */
export function parsePreviewMessage(raw: unknown): PreviewShellMessage | null {
  if (!isRecord(raw) || typeof raw.type !== "string") return null;

  switch (raw.type) {
    case "preview-shell-ready":
      return { type: "preview-shell-ready" };

    case "preview-navigate":
      return typeof raw.href === "string" ? { type: "preview-navigate", href: raw.href } : null;

    case "preview-annotate-pick":
      return isValidAnnotationTarget(raw.target)
        ? { type: "preview-annotate-pick", target: raw.target }
        : null;

    case "preview-timeline-ready":
      return {
        type: "preview-timeline-ready",
        duration: Number(raw.duration) || 5,
        fps: Number(raw.fps) || 30,
        aspect: typeof raw.aspect === "string" ? raw.aspect : null,
        supportsMultiAspect: Boolean(raw.supportsMultiAspect),
        time: Number(raw.time) || 0,
        paused: Boolean(raw.paused),
      };

    case "preview-timeline-tick":
      return {
        type: "preview-timeline-tick",
        time: Number(raw.time) || 0,
        paused: Boolean(raw.paused),
      };

    case "preview-record-complete":
      return raw.buffer instanceof ArrayBuffer
        ? {
            type: "preview-record-complete",
            mimeType: typeof raw.mimeType === "string" ? raw.mimeType : "video/webm",
            buffer: raw.buffer,
          }
        : null;

    case "preview-record-error":
      return {
        type: "preview-record-error",
        error: typeof raw.error === "string" ? raw.error : "Capture failed.",
      };

    case "preview-snapshot-body-result":
      return raw.html === null || typeof raw.html === "string"
        ? { type: "preview-snapshot-body-result", html: raw.html }
        : null;

    default:
      return null;
  }
}
