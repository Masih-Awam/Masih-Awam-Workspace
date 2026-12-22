const ALLOWED_SVG_TAGS = new Set([
  "svg",
  "g",
  "path",
  "circle",
  "ellipse",
  "rect",
  "line",
  "polyline",
  "polygon",
  "defs",
  "lineargradient",
  "radialgradient",
  "stop",
  "clippath",
  "mask",
  "pattern",
  "symbol",
  "title",
  "desc",
  "text",
  "tspan",
  "textpath",
  "marker",
  "filter",
  "fegaussianblur",
  "feoffset",
  "feblend",
  "fecolormatrix",
  "fedropshadow",
  "feflood",
  "fecomposite",
  "femerge",
  "femergenode",
  "a",
  "use",
  "image",
  "switch",
]);

const INTERNAL_FRAGMENT_RE = /^#[A-Za-z_][\w:-]*$/;
const UNSAFE_STYLE_RE = /url\s*\(|@import|expression\s*\(|javascript:/i;

function stripControlAndSpace(raw: string): string {
  let out = "";
  for (let i = 0; i < raw.length; i += 1) {
    if (raw.charCodeAt(i) > 0x20) {
      out += raw[i];
    }
  }
  return out.toLowerCase();
}

function isAllowedSvgUri(tagName: string, rawValue: string): boolean {
  const trimmed = rawValue.trim();
  if (INTERNAL_FRAGMENT_RE.test(trimmed)) return true;
  if (tagName === "use") return false;
  const compact = stripControlAndSpace(trimmed);
  return compact.startsWith("https://") || compact.startsWith("http://");
}

/**
 * Parses and sanitizes inline SVG markup using `DOMParser` with a strict
 * element/attribute allowlist, stripping scripts, `<foreignObject>`,
 * animation attribute-mutation tags, event handlers, and unsafe URIs.
 */
export function sanitizeInlineSvg(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed || typeof DOMParser === "undefined" || typeof XMLSerializer === "undefined") {
    return "";
  }

  const start = trimmed.search(/<svg\b/i);
  const endMatch = /<\/svg\s*>/i.exec(trimmed);
  if (start === -1 || !endMatch) return "";

  const slice = trimmed.slice(start, endMatch.index + endMatch[0].length);
  const doc = new DOMParser().parseFromString(slice, "image/svg+xml");
  if (doc.querySelector("parsererror")) return "";

  const root = doc.documentElement;
  if (!root || root.localName.toLowerCase() !== "svg") return "";

  const elements = [root, ...Array.from(root.querySelectorAll("*"))];
  for (const el of elements) {
    if (!el.isConnected) continue;
    const tagName = el.localName.toLowerCase();
    if (!ALLOWED_SVG_TAGS.has(tagName)) {
      el.remove();
      continue;
    }
    for (const attr of Array.from(el.attributes)) {
      const name = attr.name.toLowerCase();
      if (name.startsWith("on") || name === "srcdoc" || name === "formaction") {
        el.removeAttribute(attr.name);
        continue;
      }
      if (name === "href" || name === "xlink:href" || name === "src") {
        if (!isAllowedSvgUri(tagName, attr.value)) {
          el.removeAttribute(attr.name);
        }
        continue;
      }
      if (name === "style" && UNSAFE_STYLE_RE.test(attr.value)) {
        el.removeAttribute(attr.name);
      }
    }
  }

  return new XMLSerializer().serializeToString(root);
}
