import { describe, expect, it } from "vitest";
import { assetUrlsIn, snapshotOf, type DocLike } from "../../src/domain/motion-preview";

const doc = (parts: { head?: { id: string; outerHTML: string }[]; body?: string; className?: string; attrs?: Record<string, string> }): DocLike => ({
  head: { querySelectorAll: () => parts.head ?? [] },
  body: { innerHTML: parts.body ?? "", className: parts.className ?? "" },
  documentElement: { getAttribute: (name) => parts.attrs?.[name] ?? null },
});

describe("assetUrlsIn", () => {
  it("finds each uploaded asset the markup, styles and script use, once, in order of first use", () => {
    const body = '<img src="/api/v1/projects/p-1/assets/aaa-hero.png"><video src="/api/v1/projects/p-1/assets/bbb-loop.mp4"></video>';
    const css = ".x{background:url(/api/v1/projects/p-1/assets/aaa-hero.png)}";
    const script = "loader.load('/api/v1/projects/p-1/assets/ccc-bag.glb');";
    expect(assetUrlsIn(body, css, script)).toEqual([
      "/api/v1/projects/p-1/assets/aaa-hero.png",
      "/api/v1/projects/p-1/assets/bbb-loop.mp4",
      "/api/v1/projects/p-1/assets/ccc-bag.glb",
    ]);
  });

  it("ignores everything that is not a project asset", () => {
    expect(assetUrlsIn('<img src="https://example.com/a.png"> /api/v1/projects/p-1/documents/x /assets/y.png')).toEqual([]);
    expect(assetUrlsIn("")).toEqual([]);
  });

  it("stops an address at the quote, the bracket or a space", () => {
    expect(assetUrlsIn("url('/api/v1/projects/p/assets/a.png') and \"/api/v1/projects/p/assets/b.webp\" /api/v1/projects/p/assets/c.glb next")).toEqual([
      "/api/v1/projects/p/assets/a.png",
      "/api/v1/projects/p/assets/b.webp",
      "/api/v1/projects/p/assets/c.glb",
    ]);
  });
});

describe("snapshotOf", () => {
  it("copies the page's styles, markup, body class and the attributes styles depend on", () => {
    const snapshot = snapshotOf(
      doc({
        head: [{ id: "tw", outerHTML: "<style id=\"tw\">.p-4{padding:1rem}</style>" }, { id: "", outerHTML: '<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter">' }],
        body: '<div class="p-4">Hello</div>',
        className: "bg-background",
        attrs: { "data-theme": "light", "data-style": "editorial-warm", "data-other": "x" },
      }),
      "libs.gsap.from('.p-4', { opacity: 0 });",
    );
    expect(snapshot.head).toContain(".p-4{padding:1rem}");
    expect(snapshot.head).toContain("fonts.googleapis.com");
    expect(snapshot.body).toBe('<div class="p-4">Hello</div>');
    expect(snapshot.bodyClass).toBe("bg-background");
    expect(snapshot.htmlAttributes).toEqual({ "data-theme": "light", "data-style": "editorial-warm" });
    expect(snapshot.script).toContain("libs.gsap");
  });

  it("leaves out the editor's own rules and the marks it puts on widgets", () => {
    const snapshot = snapshotOf(
      doc({
        head: [{ id: "ma-canvas-base", outerHTML: "<style id=\"ma-canvas-base\">[data-ma-selected]{outline:2px solid}</style>" }],
        body: '<div data-widget="w1" data-ma-edit="1" data-ma-selected="1" class="p-4" data-ma-hovered="1">x</div><p data-ma-hidden="1" data-ma-drop="1">y</p>',
      }),
      "",
    );
    expect(snapshot.head).toBe("");
    expect(snapshot.body).toBe('<div data-widget="w1" class="p-4">x</div><p>y</p>');
  });
});
