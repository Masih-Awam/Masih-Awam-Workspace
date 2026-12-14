/**
 * What the motion preview needs from the screen the Studio drew: its markup and styles, as text, and the asset files they
 * point to. The preview runs in a sandboxed frame (see `MotionFrame`), so it gets this snapshot, not the live page.
 */

export interface MotionSnapshot {
  /** The stylesheets and style elements of the drawn page. */
  head: string;
  /** The drawn screen. */
  body: string;
  bodyClass: string;
  /** Attributes of the `<html>` element that styles depend on (the theme, the style name). */
  htmlAttributes: Record<string, string>;
  script: string;
}

const ASSET_URL = /\/api\/v1\/projects\/[A-Za-z0-9_-]+\/assets\/[^\s"'()<>\\]+/g;
const HTML_ATTRIBUTES = ["data-theme", "data-style", "lang"] as const;

/** The addresses of the project's uploaded assets that the given texts use, once each, in order of first use. */
export function assetUrlsIn(...texts: readonly string[]): string[] {
  const found = new Set<string>();
  for (const text of texts) for (const match of text.matchAll(ASSET_URL)) found.add(match[0]);
  return [...found];
}

/** The few parts of a document the snapshot reads, so a real `Document` and a plain object in a test both fit. */
export interface DocLike {
  head: { querySelectorAll(selector: string): Iterable<{ id: string; outerHTML: string }> };
  body: { innerHTML: string; className: string };
  documentElement: { getAttribute(name: string): string | null };
}

/** The marks the editor puts on widgets to select, hover and drop onto them: they belong to editing, not to the page. */
const EDITING_MARKS = /\sdata-ma-(?:edit|selected|hovered|drop|hidden)="[^"]*"/g;

/** The page the Studio drew in its canvas frame, as text, without the editing marks. */
export function snapshotOf(doc: DocLike, script: string): MotionSnapshot {
  const head = [...doc.head.querySelectorAll("style, link[rel='stylesheet']")]
    // The editor's own rules (outlines, cursors) belong to editing too.
    .filter((node) => node.id !== "ma-canvas-base")
    .map((node) => node.outerHTML)
    .join("\n");
  const htmlAttributes: Record<string, string> = {};
  for (const name of HTML_ATTRIBUTES) {
    const value = doc.documentElement.getAttribute(name);
    if (value !== null) htmlAttributes[name] = value;
  }
  return { head, body: doc.body.innerHTML.replace(EDITING_MARKS, ""), bodyClass: doc.body.className, htmlAttributes, script };
}
