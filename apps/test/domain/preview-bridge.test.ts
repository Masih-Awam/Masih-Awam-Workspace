import { describe, expect, it, vi } from "vitest";
import {
  isIsolatedPreviewEvent,
  parsePreviewMessage,
  postToPreviewShell,
  PREVIEW_IFRAME_SANDBOX,
} from "@/domain/preview-bridge";

describe("preview-bridge", () => {
  it("enforces opaque-origin sandbox without allow-same-origin or escape tokens", () => {
    const tokens = PREVIEW_IFRAME_SANDBOX.split(/\s+/);
    expect(tokens).toContain("allow-scripts");
    expect(tokens).not.toContain("allow-forms");
    expect(tokens).not.toContain("allow-same-origin");
    expect(tokens).not.toContain("allow-top-navigation");
    expect(tokens).not.toContain("allow-popups");
  });

  it("accepts only opaque-origin messages from the expected iframe window", () => {
    const expected = {} as Window;
    const other = {} as Window;

    expect(isIsolatedPreviewEvent({ origin: "null", source: expected }, expected)).toBe(true);
    expect(isIsolatedPreviewEvent({ origin: "https://workspace.local", source: expected }, expected)).toBe(false);
    expect(isIsolatedPreviewEvent({ origin: "null", source: other }, expected)).toBe(false);
    expect(isIsolatedPreviewEvent({ origin: "null", source: expected }, null)).toBe(false);
  });

  it("posts commands to opaque-origin target with wildcard targetOrigin", () => {
    const postMessage = vi.fn();
    const target = { postMessage } as unknown as Window;

    postToPreviewShell(target, { type: "preview-ping" });
    expect(postMessage).toHaveBeenCalledWith({ type: "preview-ping" }, "*");

    postToPreviewShell(null, { type: "preview-ping" });
  });

  it("parses allowlisted preview messages and rejects malformed or unknown payloads", () => {
    expect(parsePreviewMessage({ type: "preview-shell-ready" })).toEqual({ type: "preview-shell-ready" });
    expect(parsePreviewMessage({ type: "preview-navigate", href: "/orders" })).toEqual({
      type: "preview-navigate",
      href: "/orders",
    });
    expect(parsePreviewMessage({ type: "preview-navigate", href: 123 })).toBeNull();
    expect(
      parsePreviewMessage({
        type: "preview-timeline-ready",
        duration: 10,
        fps: 60,
        aspect: "16:9",
        supportsMultiAspect: true,
        time: 1.5,
        paused: false,
      }),
    ).toEqual({
      type: "preview-timeline-ready",
      duration: 10,
      fps: 60,
      aspect: "16:9",
      supportsMultiAspect: true,
      time: 1.5,
      paused: false,
    });
    expect(
      parsePreviewMessage({
        type: "preview-annotate-pick",
        target: {
          tag: "button",
          classes: ["btn"],
          selector: "#save",
          text: "Save",
          rect: { x: 1, y: 2, width: 80, height: 32 },
          point: { xPct: 10, yPct: 20 },
        },
      }),
    ).not.toBeNull();
    expect(parsePreviewMessage({ type: "preview-annotate-pick", target: { tag: "button" } })).toBeNull();
    expect(parsePreviewMessage({ type: "preview-snapshot-body-result", html: "<div>ok</div>" })).toEqual({
      type: "preview-snapshot-body-result",
      html: "<div>ok</div>",
    });
    expect(parsePreviewMessage({ type: "preview-snapshot-body-result", html: null })).toEqual({
      type: "preview-snapshot-body-result",
      html: null,
    });
    expect(parsePreviewMessage({ type: "unknown-message" })).toBeNull();
    expect(parsePreviewMessage(null)).toBeNull();
  });
});
