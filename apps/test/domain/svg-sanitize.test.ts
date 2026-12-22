// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { sanitizeInlineSvg } from "@/domain/svg-sanitize";

describe("sanitizeInlineSvg", () => {
  it("preserves safe vector geometry, currentColor, and stroke animation attributes", () => {
    const raw = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 12h16" stroke-dasharray="16" stroke-dashoffset="0"/></svg>`;
    const clean = sanitizeInlineSvg(raw);
    expect(clean).toContain('viewBox="0 0 24 24"');
    expect(clean).toContain('stroke="currentColor"');
    expect(clean).toContain('stroke-dasharray="16"');
    expect(clean).toContain('d="M4 12h16"');
  });

  it("strips script, foreignObject, animate/set, event handlers, and unsafe URIs", () => {
    const dirty = `
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" onload="alert(1)">
        <script>alert("xss")</script>
        <foreignObject><div>bad</div></foreignObject>
        <animate attributeName="href" to="javascript:alert(1)"/>
        <set attributeName="onmouseover" to="alert(1)"/>
        <a href="javascript:alert(2)"><path d="M0 0h10" onclick="steal()" /></a>
        <a href="&#106;avascript:alert(3)"><rect width="4" height="4"/></a>
        <use href="https://evil.example/sprite.svg#icon"/>
        <use href="#local-icon"/>
        <rect width="10" height="10" style="fill:url(javascript:alert(4))"/>
      </svg>
    `;
    const clean = sanitizeInlineSvg(dirty);
    const lower = clean.toLowerCase();
    expect(clean).toContain('viewBox="0 0 24 24"');
    expect(clean).toContain('d="M0 0h10"');
    expect(clean).toContain('href="#local-icon"');
    expect(lower).not.toContain("<script");
    expect(lower).not.toContain("foreignobject");
    expect(lower).not.toContain("<animate");
    expect(lower).not.toContain("<set");
    expect(lower).not.toContain("onload");
    expect(lower).not.toContain("onclick");
    expect(lower).not.toContain("javascript:");
    expect(lower).not.toContain("evil.example");
    expect(lower).not.toContain("style=");
  });

  it("blocks svg/onload slash trick and data:image/svg+xml URIs", () => {
    const dirty = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><image href="data:image/svg+xml;base64,PHN2Zz4=" width="10" height="10"/></svg>`;
    const clean = sanitizeInlineSvg(dirty);
    expect(clean.toLowerCase()).not.toContain("data:image/svg+xml");

    const slashTrick = `<svg/onload="alert(1)" viewBox="0 0 10 10"><path d="M0 0h5"/></svg>`;
    const cleanSlash = sanitizeInlineSvg(slashTrick);
    expect(cleanSlash).toBe("");
  });

  it("returns empty string for non-svg or malformed payloads", () => {
    expect(sanitizeInlineSvg("")).toBe("");
    expect(sanitizeInlineSvg("<div>not an svg</div>")).toBe("");
    expect(sanitizeInlineSvg("<script>alert(1)</script>")).toBe("");
  });
});
