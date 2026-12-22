import { describe, expect, it } from "vitest";
import { isSupportedImageFile } from "@/features/studio/shell/photo-upload";

describe("isSupportedImageFile", () => {
  it("accepts common photo MIME types and extensions", () => {
    expect(isSupportedImageFile({ type: "image/png", name: "hero.png" })).toBe(true);
    expect(isSupportedImageFile({ type: "image/jpeg", name: "avatar.jpg" })).toBe(true);
    expect(isSupportedImageFile({ type: "image/webp", name: "cover.webp" })).toBe(true);
    expect(isSupportedImageFile({ type: "image/gif", name: "anim.gif" })).toBe(true);
    expect(isSupportedImageFile({ type: "image/svg+xml", name: "logo.svg" })).toBe(true);
    expect(isSupportedImageFile({ type: "image/avif", name: "photo.avif" })).toBe(true);
    expect(isSupportedImageFile({ type: "", name: "fallback.JPG" })).toBe(true);
  });

  it("rejects non-image files", () => {
    expect(isSupportedImageFile({ type: "application/pdf", name: "doc.pdf" })).toBe(false);
    expect(isSupportedImageFile({ type: "text/plain", name: "notes.txt" })).toBe(false);
    expect(isSupportedImageFile({ type: "video/mp4", name: "clip.mp4" })).toBe(false);
  });
});
