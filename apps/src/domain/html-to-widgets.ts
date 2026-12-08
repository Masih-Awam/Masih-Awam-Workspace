import { quoteWidgetTextProps } from "./expression";
import { createId } from "./ids";
import type { Widget, WidgetType } from "./model";
import { WIDGET_DEFS } from "./widgets";

/**
 * Turns a UI/UX prototype screen into the widgets of a Frontend screen, as is: the same structure, the same words and
 * the same Tailwind classes. Nothing here designs anything. It is a translation, so a Frontend built from a prototype
 * looks like the prototype instead of what an assistant remembers of it.
 */

interface HNode {
  tag: string;
  attrs: Record<string, string>;
  /** The attribute names as written (an SVG's `viewBox` is not `viewbox`), by lower-case name. */
  names?: Record<string, string>;
  children: (HNode | string)[];
}

const VOID = new Set(["area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "source", "track", "wbr"]);
const RAW = new Set(["script", "style"]);
const SKIP = new Set(["script", "style", "link", "meta", "title", "head", "noscript", "template", "base"]);
const INLINE = new Set(["span", "b", "strong", "em", "i", "small", "code", "mark", "u", "sub", "sup", "time", "abbr", "label", "kbd", "s"]);
const ENTITIES: Record<string, string> = { amp: "&", lt: "<", gt: ">", quot: '"', apos: "'", nbsp: " ", middot: "·", hellip: "…", mdash: "—", ndash: "–", times: "×", rarr: "→", larr: "←" };

function decode(text: string): string {
  return text.replace(/&(#x[0-9a-f]+|#\d+|[a-z]+);/gi, (whole, name: string) => {
    if (name[0] === "#") {
      const code = name[1] === "x" || name[1] === "X" ? parseInt(name.slice(2), 16) : parseInt(name.slice(1), 10);
      return Number.isFinite(code) ? String.fromCodePoint(code) : whole;
    }
    return ENTITIES[name.toLowerCase()] ?? whole;
  });
}

interface Parsed {
  root: HNode;
  /** The text of every `<script>` and `<style>`, which hold the Tailwind setup and the CSS variables. */
  scripts: string[];
  styles: string[];
}

/** A small, forgiving HTML reader: enough for the pages the assistant writes, with no DOM needed. */
export function parseHtml(html: string): Parsed {
  const root: HNode = { tag: "#root", attrs: {}, children: [] };
  const stack: HNode[] = [root];
  const scripts: string[] = [];
  const styles: string[] = [];
  const lower = html.toLowerCase();
  const top = () => stack[stack.length - 1]!;
  let i = 0;
  while (i < html.length) {
    const lt = html.indexOf("<", i);
    if (lt === -1) {
      top().children.push(html.slice(i));
      break;
    }
    if (lt > i) top().children.push(html.slice(i, lt));
    if (html.startsWith("<!--", lt)) {
      const end = html.indexOf("-->", lt + 4);
      i = end === -1 ? html.length : end + 3;
      continue;
    }
    if (html[lt + 1] === "!" || html[lt + 1] === "?") {
      const end = html.indexOf(">", lt);
      i = end === -1 ? html.length : end + 1;
      continue;
    }
    const close = /^<\/([a-zA-Z][\w-]*)\s*>/.exec(html.slice(lt, lt + 80));
    if (close) {
      const name = close[1]!.toLowerCase();
      for (let k = stack.length - 1; k > 0; k -= 1) {
        if (stack[k]!.tag === name) {
          stack.length = k;
          break;
        }
      }
      i = lt + close[0].length;
      continue;
    }
    const open = /^<([a-zA-Z][\w-]*)/.exec(html.slice(lt, lt + 80));
    if (!open) {
      top().children.push("<");
      i = lt + 1;
      continue;
    }
    const tag = open[1]!.toLowerCase();
    let j = lt + open[0].length;
    const attrs: Record<string, string> = {};
    const names: Record<string, string> = {};
    let selfClosing = false;
    while (j < html.length) {
      while (j < html.length && /\s/.test(html[j]!)) j += 1;
      if (html[j] === ">") {
        j += 1;
        break;
      }
      if (html[j] === "/" && html[j + 1] === ">") {
        selfClosing = true;
        j += 2;
        break;
      }
      const name = /^[^\s=>/]+/.exec(html.slice(j, j + 200));
      if (!name) {
        j += 1;
        continue;
      }
      j += name[0].length;
      while (j < html.length && /\s/.test(html[j]!)) j += 1;
      let value = "";
      if (html[j] === "=") {
        j += 1;
        while (j < html.length && /\s/.test(html[j]!)) j += 1;
        const quote = html[j];
        if (quote === '"' || quote === "'") {
          const end = html.indexOf(quote, j + 1);
          value = html.slice(j + 1, end === -1 ? html.length : end);
          j = end === -1 ? html.length : end + 1;
        } else {
          const bare = /^[^\s>]+/.exec(html.slice(j, j + 500));
          value = bare?.[0] ?? "";
          j += value.length;
        }
      }
      attrs[name[0].toLowerCase()] = decode(value);
      names[name[0].toLowerCase()] = name[0];
    }
    const node: HNode = { tag, attrs, names, children: [] };
    if (RAW.has(tag)) {
      const end = lower.indexOf(`</${tag}`, j);
      const body = html.slice(j, end === -1 ? html.length : end);
      (tag === "script" ? scripts : styles).push(body);
      const after = end === -1 ? -1 : html.indexOf(">", end);
      i = after === -1 ? html.length : after + 1;
      continue;
    }
    top().children.push(node);
    if (!VOID.has(tag) && !selfClosing) stack.push(node);
    i = j;
  }
  return { root, scripts, styles };
}

/** Everything a prototype names once and uses by name: Tailwind colors and fonts, and the `:root` variables. */
export interface PrototypeTheme {
  colors: Record<string, string>;
  fonts: Record<string, string>;
  vars: Record<string, string>;
  darkVars: Record<string, string>;
  /** The prototype's own `.name { ... }` rules, written as Tailwind classes (`[prop:value]`), by class name. */
  rules: Record<string, string[]>;
  /** Its element rules (`body { ... }`, `h1 { ... }`), written the same way, by tag. */
  tags: Record<string, string[]>;
  /** Every other rule: several classes at once, attributes, or an element inside another (`.nav-item.is-active`, `.tbl td`). */
  complex: ComplexRule[];
}

interface Simple {
  tag?: string;
  classes: string[];
  attrs: { name: string; value?: string }[];
}

interface ComplexRule {
  /** From the outermost ancestor to the element itself. */
  chain: Simple[];
  /** How each one is joined to the next: a space for "anywhere inside", `>` for "directly inside". */
  joins: (" " | ">")[];
  decls: string[];
}

const SIMPLE = /^([a-z][a-z0-9]*)?((?:\.[\w-]+)*)((?:\[[\w:-]+(?:=(?:"[^"]*"|'[^']*'|[^\]]*))?\])*)$/;

function simpleOf(text: string): Simple | null {
  const m = SIMPLE.exec(text);
  if (!m || (!m[1] && !m[2] && !m[3])) return null;
  const attrs = [...(m[3] ?? "").matchAll(/\[([\w:-]+)(?:=("[^"]*"|'[^']*'|[^\]]*))?\]/g)].map((a) => ({
    name: a[1]!.toLowerCase(),
    ...(a[2] !== undefined ? { value: a[2].replace(/^["']|["']$/g, "") } : {}),
  }));
  return { ...(m[1] ? { tag: m[1] } : {}), classes: (m[2] ?? "").split(".").filter(Boolean), attrs };
}

function matchesSimple(simple: Simple, node: HNode): boolean {
  if (simple.tag && simple.tag !== node.tag) return false;
  const have = new Set((node.attrs.class ?? "").split(/\s+/).filter(Boolean));
  if (!simple.classes.every((c) => have.has(c))) return false;
  return simple.attrs.every((a) => a.name in node.attrs && (a.value === undefined || node.attrs[a.name] === a.value));
}

function matchesRule(rule: ComplexRule, node: HNode, trail: readonly HNode[]): boolean {
  const last = rule.chain.length - 1;
  if (!matchesSimple(rule.chain[last]!, node)) return false;
  const walk = (index: number, from: number): boolean => {
    if (index < 0) return true;
    const join = rule.joins[index]!;
    for (let k = from; k >= 0; k -= 1) {
      if (matchesSimple(rule.chain[index]!, trail[k]!) && walk(index - 1, k - 1)) return true;
      if (join === ">") return false;
    }
    return false;
  };
  return walk(last - 1, trail.length - 1);
}

/** Reads a JavaScript object literal made of objects, arrays, strings and numbers. Anything else becomes null. */
function readLiteral(src: string, start: number): { value: unknown; end: number } {
  let i = start;
  const skip = () => {
    while (i < src.length && /[\s,]/.test(src[i]!)) i += 1;
  };
  const value = (): unknown => {
    skip();
    const c = src[i];
    if (c === "{") {
      i += 1;
      const out: Record<string, unknown> = {};
      for (;;) {
        skip();
        if (i >= src.length) return out;
        if (src[i] === "}") {
          i += 1;
          return out;
        }
        let key: string;
        if (src[i] === '"' || src[i] === "'" || src[i] === "`") {
          const q = src[i]!;
          const end = src.indexOf(q, i + 1);
          key = src.slice(i + 1, end);
          i = end + 1;
        } else {
          const m = /^[\w$-]+/.exec(src.slice(i, i + 80));
          if (!m) {
            i += 1;
            continue;
          }
          key = m[0];
          i += key.length;
        }
        skip();
        if (src[i] !== ":") continue;
        i += 1;
        out[key] = value();
      }
    }
    if (c === "[") {
      i += 1;
      const out: unknown[] = [];
      for (;;) {
        skip();
        if (i >= src.length) return out;
        if (src[i] === "]") {
          i += 1;
          return out;
        }
        out.push(value());
      }
    }
    if (c === '"' || c === "'" || c === "`") {
      const end = src.indexOf(c, i + 1);
      const s = src.slice(i + 1, end === -1 ? src.length : end);
      i = end === -1 ? src.length : end + 1;
      return s;
    }
    const m = /^[^\s,{}[\]:]+/.exec(src.slice(i, i + 200));
    i += m ? m[0].length : 1;
    return m && /^-?\d/.test(m[0]) ? m[0] : null;
  };
  const v = value();
  return { value: v, end: i };
}

function flattenColors(node: unknown, prefix: string, out: Record<string, string>): void {
  if (typeof node === "string") {
    if (prefix) out[prefix] = node;
    return;
  }
  if (!node || typeof node !== "object" || Array.isArray(node)) return;
  for (const [key, child] of Object.entries(node)) {
    flattenColors(child, key === "DEFAULT" ? prefix : prefix ? `${prefix}-${key}` : key, out);
  }
}

export function themeOf(scripts: readonly string[], styles: readonly string[]): PrototypeTheme {
  const theme: PrototypeTheme = { colors: {}, fonts: {}, vars: {}, darkVars: {}, rules: {}, tags: {}, complex: [] };
  for (const script of scripts) {
    const at = script.search(/tailwind\.config\s*=/);
    if (at === -1) continue;
    const brace = script.indexOf("{", at);
    if (brace === -1) continue;
    const config = readLiteral(script, brace).value as { theme?: Record<string, unknown> } | null;
    const themeNode = config?.theme ?? {};
    const extend = (themeNode.extend ?? {}) as Record<string, unknown>;
    flattenColors(themeNode.colors, "", theme.colors);
    flattenColors(extend.colors, "", theme.colors);
    for (const source of [themeNode.fontFamily, extend.fontFamily]) {
      if (!source || typeof source !== "object") continue;
      for (const [key, families] of Object.entries(source as Record<string, unknown>)) {
        const first = Array.isArray(families) ? families[0] : families;
        if (typeof first === "string") theme.fonts[key] = first.replace(/^['"]|['"]$/g, "");
      }
    }
  }
  for (const css of styles) {
    for (const block of css.matchAll(/:root(?:\s*,\s*:root\[data-theme=["']light["']\])?\s*\{([^}]*)\}/g)) {
      for (const decl of (block[1] ?? "").matchAll(/(--[\w-]+)\s*:\s*([^;]+);?/g)) theme.vars[decl[1]!] = decl[2]!.trim();
    }
    for (const block of css.matchAll(/(?:\[data-theme=["']dark["']\]|:root\.dark|\.dark)\s*\{([^}]*)\}/g)) {
      for (const decl of (block[1] ?? "").matchAll(/(--[\w-]+)\s*:\s*([^;]+);?/g)) theme.darkVars[decl[1]!] = decl[2]!.trim();
    }
  }
  for (const css of styles) readRules(css, theme);
  return theme;
}

const STATES: Record<string, string> = { ":hover": "hover:", ":focus": "focus:", ":active": "active:", ":focus-visible": "focus-visible:", ":disabled": "disabled:", "::placeholder": "placeholder:" };

function resolveVarRefs(raw: string, vars: Record<string, string>, fallbackVars?: Record<string, string>): string {
  return raw.replace(/var\((--[\w-]+)\)/g, (whole, name: string) => vars[name] ?? fallbackVars?.[name] ?? whole);
}

/** One declaration as Tailwind arbitrary properties (including `dark:` when CSS vars differ under dark theme). */
function declClasses(prop: string, rawValue: string, theme: PrototypeTheme): string[] {
  const cleaned = rawValue.replace(/\s*!important\s*$/i, "").trim();
  const value = resolveVarRefs(cleaned, theme.vars).trim();
  if (!prop || !value || prop.startsWith("--") || /[;{}[\]]/.test(value)) return [];
  const out = [`[${prop}:${value.replace(/\s*,\s*/g, ",").replace(/\s+/g, "_")}]`];
  const darkVal = resolveVarRefs(cleaned, theme.darkVars, theme.vars).trim();
  if (darkVal !== value && !/[;{}[\]]/.test(darkVal)) {
    out.push(`dark:[${prop}:${darkVal.replace(/\s*,\s*/g, ",").replace(/\s+/g, "_")}]`);
  }
  return out;
}

/** The plain `.name`, `.name:hover` and `tag` rules of a stylesheet. Media queries, animations and combinators are left alone. */
function readRules(css: string, theme: PrototypeTheme): void {
  const text = css.replace(/\/\*[\s\S]*?\*\//g, "");
  let i = 0;
  while (i < text.length) {
    const open = text.indexOf("{", i);
    if (open === -1) return;
    const selector = text.slice(i, open).trim();
    let depth = 1;
    let j = open + 1;
    while (j < text.length && depth > 0) {
      if (text[j] === "{") depth += 1;
      else if (text[j] === "}") depth -= 1;
      j += 1;
    }
    const body = text.slice(open + 1, j - 1);
    i = j;
    if (selector.startsWith("@") || selector.startsWith(":root") || selector.includes("[data-theme") || selector.startsWith(".dark") || selector.includes("*")) continue;
    const classes = body
      .split(";")
      .flatMap((d) => {
        const cut = d.indexOf(":");
        return cut === -1 ? [] : declClasses(d.slice(0, cut).trim().toLowerCase(), d.slice(cut + 1), theme);
      });
    if (classes.length === 0) continue;
    for (const part of selector.split(",")) {
      const sel = part.trim();
      const klass = /^\.([\w-]+)((?:::?[\w-]+)?)$/.exec(sel);
      if (klass && (klass[2] === "" || STATES[klass[2]!])) {
        const prefix = klass[2] ? STATES[klass[2]!]! : "";
        (theme.rules[klass[1]!] ??= []).push(...classes.map((c) => `${prefix}${c}`));
        continue;
      }
      if (/^[a-z][a-z0-9]*$/.test(sel)) {
        (theme.tags[sel] ??= []).push(...classes);
        continue;
      }
      // Anything else: split into its parts and the way they are joined.
      const state = /(::?[\w-]+)$/.exec(sel);
      const pseudo = state && STATES[state[1]!] ? state[1]! : "";
      if (state && !pseudo) continue;
      const bare = pseudo ? sel.slice(0, -pseudo.length) : sel;
      const pieces = bare.split(/\s*(>)\s*|\s+/).filter((x): x is string => x !== undefined && x !== "");
      const chain: Simple[] = [];
      const joins: (" " | ">")[] = [];
      let broken = false;
      let pending: " " | ">" = " ";
      for (const piece of pieces) {
        if (piece === ">") {
          pending = ">";
          continue;
        }
        const one = simpleOf(piece);
        if (!one) {
          broken = true;
          break;
        }
        if (chain.length > 0) joins.push(pending);
        chain.push(one);
        pending = " ";
      }
      if (broken || chain.length === 0) continue;
      const prefix = pseudo ? STATES[pseudo]! : "";
      theme.complex.push({ chain, joins, decls: classes.map((c) => `${prefix}${c}`) });
    }
  }
}

const COLOR_PREFIX = /^(bg|text|border(?:-[trblxy])?|ring|fill|stroke|from|via|to|divide|outline|accent|caret|decoration|placeholder)-(.+?)(?:\/(\d+))?$/;

/** A class list with the prototype's own names (`bg-canvas`, `font-display`) written as the values they stand for. */
export function resolveClasses(classes: string, theme: PrototypeTheme): string {
  return [...new Set(classes.split(/\s+/).filter(Boolean))]
    .flatMap((token) => (theme.rules[token] ? [token, ...theme.rules[token]!] : [token]))
    .flatMap((token) => {
      const cut = token.lastIndexOf(":");
      const variants = cut === -1 ? "" : token.slice(0, cut + 1);
      let utility = cut === -1 ? token : token.slice(cut + 1);
      const important = utility.startsWith("!") ? "!" : "";
      utility = important ? utility.slice(1) : utility;
      const rawUtility = utility;
      utility = resolveVarRefs(rawUtility, theme.vars);
      const color = COLOR_PREFIX.exec(utility);
      if (color && !color[2]!.startsWith("[") && theme.colors[color[2]!]) {
        const value = theme.colors[color[2]!]!.replace(/\s+/g, "_");
        return [`${variants}${important}${color[1]}-[${value}]${color[3] ? `/${color[3]}` : ""}`];
      }
      const font = /^font-([\w-]+)$/.exec(utility);
      if (font && theme.fonts[font[1]!]) return [`${variants}${important}font-['${theme.fonts[font[1]!]!.replace(/\s+/g, "_")}']`];
      const lightToken = `${variants}${important}${utility}`;
      if (!variants.includes("dark:")) {
        const darkUtility = resolveVarRefs(rawUtility, theme.darkVars, theme.vars);
        if (darkUtility !== utility) {
          return [lightToken, `dark:${variants}${important}${darkUtility}`];
        }
      }
      return [lightToken];
    })
    .join(" ");
}

/** The CSS properties a plain Tailwind utility sets, so a property written for the same thing by the page's own CSS can give way to it. */
const UTILITY_PROPS: [RegExp, string[]][] = [
  [/^p[trblxy]?-/, ["padding"]],
  [/^-?m[trblxy]?-/, ["margin"]],
  [/^(min-|max-)?w-|^size-/, ["width", "min-width", "max-width"]],
  [/^(min-|max-)?h-|^size-/, ["height", "min-height", "max-height"]],
  [/^bg-/, ["background", "background-color"]],
  [/^rounded/, ["border-radius"]],
  [/^border/, ["border", "border-width", "border-color", "border-style"]],
  [/^gap-/, ["gap"]],
  [/^text-\[(#|rgb|hsl|var)/, ["color"]],
  [/^text-(xs|sm|base|lg|xl|[2-9]xl|\[)/, ["font-size"]],
  [/^text-/, ["color"]],
  [/^font-(thin|extralight|light|normal|medium|semibold|bold|extrabold|black)$/, ["font-weight"]],
  [/^font-/, ["font-family"]],
  [/^(flex|grid|block|inline|inline-block|inline-flex|hidden|contents|table|table-row|table-cell)$/, ["display"]],
  [/^leading-/, ["line-height"]],
  [/^tracking-/, ["letter-spacing"]],
  [/^opacity-/, ["opacity"]],
  [/^items-/, ["align-items"]],
  [/^justify-/, ["justify-content"]],
];

/** Tailwind puts arbitrary properties after ordinary utilities, so a property from the page's CSS would beat the utility written on the element: it gives way instead. */
export function dropOverridden(classes: string): string {
  const tokens = classes.split(/\s+/).filter(Boolean);
  const set = new Set<string>();
  for (const token of tokens) {
    if (token.includes(":") && !token.startsWith("[")) continue;
    if (token.startsWith("[")) continue;
    const utility = token.startsWith("!") ? token.slice(1) : token;
    for (const [pattern, props] of UTILITY_PROPS) {
      if (pattern.test(utility)) {
        props.forEach((prop) => set.add(prop));
        break;
      }
    }
  }
  // Tailwind does not keep source order among arbitrary properties, so when the page's CSS sets one property twice, only the later rule stays.
  const last = new Map<string, number>();
  tokens.forEach((token, index) => {
    const arbitrary = /^((?:[\w-]+:)*)\[([a-z-]+):/.exec(token);
    if (arbitrary) last.set(`${arbitrary[1]}${arbitrary[2]}`, index);
  });
  return tokens
    .filter((token, index) => {
      const arbitrary = /^((?:[\w-]+:)*)\[([a-z-]+):/.exec(token);
      if (!arbitrary) return true;
      if (last.get(`${arbitrary[1]}${arbitrary[2]}`) !== index) return false;
      return arbitrary[1] !== "" || !set.has(arbitrary[2]!);
    })
    .join(" ");
}

const DISPLAY = /(^|\s)(block|inline|inline-block|flex|inline-flex|grid|hidden|contents|table|table-row|table-cell|table-row-group|table-header-group)(\s|$)/;
const TABLE_DISPLAY: Record<string, string> = {
  table: "table",
  thead: "table-header-group",
  tbody: "table-row-group",
  tfoot: "table-footer-group",
  tr: "table-row",
  td: "table-cell",
  th: "table-cell",
};

export interface ConvertOptions {
  /** The routes of the project's screens: a link only becomes a link widget when it goes to one of them. */
  routes: ReadonlySet<string>;
  /** Optional hook to register prototype image sources as project Asset elements, returning the asset id. */
  registerAsset?: (candidate: { src: string; alt?: string }) => string | null;
}

const textOf = (node: HNode | string): string => (typeof node === "string" ? node : node.children.map(textOf).join(""));

const hasElement = (node: HNode): boolean => node.children.some((c) => typeof c !== "string");

/** Whether an element is only words: text, with at most inline wording (bold, a span) inside it. */
function isWords(node: HNode): boolean {
  // An empty span is a dot, a bar or a badge drawn by its classes, so it is not wording.
  return node.children.every((c) => typeof c === "string" || (INLINE.has(c.tag) && !c.attrs["data-lucide"] && textOf(c).trim() !== "" && !c.attrs.class && !c.attrs.style && isWords(c)));
}

/** An element's `style="..."` written as Tailwind arbitrary properties, so it travels with the widget as classes. */
export function styleClasses(style: string | undefined, theme: PrototypeTheme): string {
  if (!style) return "";
  return style
    .split(";")
    .flatMap((d) => {
      const cut = d.indexOf(":");
      return cut === -1 ? [] : declClasses(d.slice(0, cut).trim().toLowerCase(), d.slice(cut + 1), theme);
    })
    .filter((c) => !c.startsWith("[display:none"))
    .join(" ");
}

function squash(text: string): string {
  return decode(text).replace(/\s+/g, " ").trim();
}

/** An image's source is an expression, so a plain address has to be written as a string. */
const literal = (value: string): string => JSON.stringify(value);

const widget = (type: WidgetType, name: string, props: Record<string, string>, classes: string, children: Widget[] = []): Widget => ({
  id: createId(),
  type,
  name,
  props: quoteWidgetTextProps({ ...WIDGET_DEFS[type].defaults, ...props }, type),
  children,
  classes,
});

function convertNode(node: HNode, theme: PrototypeTheme, options: ConvertOptions, budget: { left: number }, trail: readonly HNode[] = []): Widget[] {
  if (SKIP.has(node.tag) || budget.left <= 0) return [];
  budget.left -= 1;
  const own = (node.attrs.class ?? "").trim();
  const hiddenByStyle = /display\s*:\s*none/i.test(node.attrs.style ?? "") || "hidden" in node.attrs;
  let classes = own;
  if (hiddenByStyle && !/(^|\s)hidden(\s|$)/.test(classes)) classes = `hidden ${classes}`.trim();
  const display = TABLE_DISPLAY[node.tag];
  if (display && !DISPLAY.test(classes)) classes = `${display} ${classes}`.trim();
  if ((node.tag === "b" || node.tag === "strong") && !/font-/.test(classes)) classes = `font-bold ${classes}`.trim();
  if ((node.tag === "em" || node.tag === "i") && !/italic/.test(classes)) classes = `italic ${classes}`.trim();
  const matched = theme.complex.filter((rule) => matchesRule(rule, node, trail)).flatMap((rule) => rule.decls);
  classes = resolveClasses(`${theme.tags[node.tag]?.join(" ") ?? ""} ${classes} ${matched.join(" ")}`, theme);
  classes = dropOverridden(classes);
  // Words and spans flow in a line unless the page's own CSS says what they are.
  if (INLINE.has(node.tag) && node.tag !== "label" && !DISPLAY.test(classes) && !/\[display:/.test(classes)) classes = `inline ${classes}`.trim();
  const inline = styleClasses(node.attrs.style, theme);
  if (inline) classes = `${classes} ${inline}`.trim();

  if (node.tag === "i" && node.attrs["data-lucide"]) {
    const iconName = node.attrs["data-lucide"].trim();
    return [widget("icon", iconName, { name: iconName }, classes)];
  }
  if (node.tag === "svg") {
    const lucideClass = (node.attrs.class ?? "")
      .split(/\s+/)
      .map((c) => /^lucide-([a-z0-9-]+)$/.exec(c)?.[1])
      .find((name): name is string => Boolean(name));
    if (lucideClass) {
      return [widget("icon", lucideClass, { name: lucideClass }, classes)];
    }
    const written = (n: HNode) => Object.entries(n.attrs).map(([k, v]) => `${n.names?.[k] ?? k}="${v.replace(/"/g, "&quot;")}"`).join(" ");
    const attrs = written(node);
    const inner = (n: HNode | string): string =>
      typeof n === "string" ? n : `<${n.tag} ${written(n)}>${n.children.map(inner).join("")}</${n.tag}>`;
    const classColor = /(?:^|\s)(?:text-\[(#[0-9a-fA-F]{3,8})\]|\[color:(#[0-9a-fA-F]{3,8})\])/.exec(classes);
    const themeInk = theme.vars["--ink"] || theme.vars["--fg"] || theme.vars["--text"] || theme.vars["--foreground"];
    const color = node.attrs["data-color"] || classColor?.[1] || classColor?.[2] || themeInk || "#18181B";
    const xml = `<svg xmlns="http://www.w3.org/2000/svg" ${attrs.replace(/(^|\s)(?:class|data-color|xmlns)="[^"]*"/g, "$1")}>${node.children.map(inner).join("")}</svg>`.replace(/currentColor/g, color);
    return [widget("image", "icon", { src: literal(`data:image/svg+xml;utf8,${encodeURIComponent(xml)}`), alt: "" }, classes)];
  }
  if (node.tag === "img") {
    const rawSrc = (node.attrs.src ?? "").trim();
    const assetId = rawSrc && options.registerAsset ? options.registerAsset({ src: rawSrc, alt: node.attrs.alt }) : null;
    if (assetId) {
      return [widget("image", "image", { asset: assetId, alt: node.attrs.alt ?? "" }, classes)];
    }
    return [widget("image", "image", { src: literal(rawSrc), alt: node.attrs.alt ?? "" }, classes)];
  }
  if (node.tag === "textarea") {
    const props: Record<string, string> = {
      inputType: "textarea",
      placeholder: node.attrs.placeholder ?? "",
    };
    if (node.attrs.rows) props.rows = node.attrs.rows;
    if (node.attrs["aria-label"]) props.ariaLabel = node.attrs["aria-label"];
    return [widget("input", "input", props, classes)];
  }
  if (node.tag === "select") {
    const opts = node.children
      .filter((c): c is HNode => typeof c !== "string" && c.tag === "option")
      .map((opt) => ({
        value: opt.attrs.value ?? squash(textOf(opt)),
        label: squash(textOf(opt)) || (opt.attrs.value ?? ""),
      }))
      .filter((o) => o.label !== "" || o.value !== "");
    const props: Record<string, string> = {
      inputType: "select",
      placeholder: opts[0]?.label ?? "",
    };
    if (opts.length > 0) props.options = JSON.stringify(opts);
    if (node.attrs["aria-label"]) props.ariaLabel = node.attrs["aria-label"];
    return [widget("input", "input", props, classes)];
  }
  if (node.tag === "input") {
    const inputType = (node.attrs.type ?? "text").trim() || "text";
    const props: Record<string, string> = {
      placeholder: node.attrs.placeholder ?? "",
    };
    if (inputType !== "text") props.inputType = inputType;
    if (node.attrs["aria-label"]) props.ariaLabel = node.attrs["aria-label"];
    return [widget("input", "input", props, classes)];
  }
  if (node.tag === "br") return [widget("container", "break", {}, "block")];
  if (node.tag === "hr") return [widget("container", "rule", {}, classes || "border-t w-full")];

  // Words written beside elements stay on the line with them, and keep the space between.
  const mixed = node.children.some((c) => typeof c !== "string" && INLINE.has(c.tag)) && node.children.some((c) => typeof c === "string" && c.trim() !== "");
  const kids = (): Widget[] => {
    const out: Widget[] = [];
    const below = [...trail, node];
    for (const child of node.children) {
      if (typeof child === "string") {
        const text = mixed ? decode(child).replace(/\s+/g, " ") : squash(child);
        if (text.trim()) out.push(widget("text", "text", { text }, mixed ? "inline whitespace-pre-wrap" : ""));
      } else {
        out.push(...convertNode(child, theme, options, budget, below));
      }
    }
    return out;
  };

  if (node.tag === "button") {
    const toggleHint = [
      node.attrs["data-theme-toggle"] !== undefined ? "theme-toggle" : "",
      node.attrs.id ?? "",
      node.attrs["aria-label"] ?? "",
      node.attrs.title ?? "",
      node.attrs.class ?? "",
      node.attrs.onclick ?? "",
    ].join(" ");
    const isThemeToggle = /(?:theme[\s_-]?toggle|toggle[\s_-]?theme|dark[\s_-]?mode|theme[\s_-]?switch|theme[-_]?btn|data-theme)/i.test(toggleHint);
    return [
      widget(
        "button",
        "button",
        {
          label: hasElement(node) ? "" : squash(textOf(node)),
          ...(node.attrs["aria-label"] ? { ariaLabel: node.attrs["aria-label"] } : {}),
          ...(isThemeToggle ? { themeToggle: "true" } : {}),
        },
        classes,
        hasElement(node) ? kids() : [],
      ),
    ];
  }
  if (node.tag === "a") {
    const rawHref = (node.attrs.href ?? "").trim();
    if (rawHref.startsWith("#")) {
      return [widget("link", "link", { label: hasElement(node) ? "" : squash(textOf(node)), href: rawHref }, classes, hasElement(node) ? kids() : [])];
    }
    const href = rawHref.split("#")[0]!.split("?")[0]!;
    const route = href.startsWith("/") ? href : href ? `/${href.replace(/^\.\.?\//, "").replace(/\.html$/, "")}` : "";
    if (route && options.routes.has(route.toLowerCase())) {
      // A button does not stretch the way a block-level `<a>` does, so one that holds elements fills its row when the page's link did.
      const blockLevel = /(^|\s)(flex|block|grid)(\s|$)|\[display:(flex|block|grid)\]/.test(classes) && !/(^|\s)(w-|\[width)/.test(classes);
      return [widget("link", "link", { label: hasElement(node) ? "" : squash(textOf(node)), to: route }, hasElement(node) && blockLevel ? `${classes} w-full`.trim() : classes, hasElement(node) ? kids() : [])];
    }
  }
  if (node.tag === "dialog" || node.attrs.role === "dialog") {
    const dialogClasses = classes.replace(/(^|\s)hidden(\s|$)/g, " ").replace(/\s+/g, " ").trim();
    return [widget("dialog", "dialog", { open: "False", title: node.attrs["data-title"] ?? "" }, dialogClasses, kids())];
  }
  if (isWords(node) && squash(textOf(node))) {
    return [widget("text", node.tag, { text: squash(textOf(node)) }, classes)];
  }
  return [widget(node.tag === "form" ? "form" : "container", node.tag, node.attrs.id?.trim() ? { domId: node.attrs.id.trim() } : {}, classes, kids())];
}

/** The widgets of one prototype screen, written as it is: the page's own body classes become the outermost container. */
export function widgetsFromHtml(html: string, options: ConvertOptions, drawnBody?: string | null): Widget[] {
  const { root, scripts, styles } = parseHtml(html);
  const theme = themeOf(scripts, styles);
  const find = (n: HNode, tag: string): HNode | null => {
    for (const c of n.children) {
      if (typeof c === "string") continue;
      if (c.tag === tag) return c;
      const deeper = find(c, tag);
      if (deeper) return deeper;
    }
    return null;
  };
  const body = find(root, "body");
  // The screen as it looked once its own scripts had run, when that is known: its lists and cards are drawn by them.
  const drawn = drawnBody ? parseHtml(drawnBody).root.children : null;
  const holder: HNode = body ?? { tag: "div", attrs: {}, children: root.children };
  if (drawn) holder.children = drawn;
  const budget = { left: 20000 };
  const classes = resolveClasses(`${theme.tags.html?.join(" ") ?? ""} ${theme.tags.body?.join(" ") ?? ""} ${holder.attrs.class ?? ""}`, theme);
  const children: Widget[] = [];
  for (const child of holder.children) {
    if (typeof child === "string") {
      const text = squash(child);
      if (text) children.push(widget("text", "text", { text }, ""));
    } else {
      children.push(...convertNode(child, theme, options, budget, [holder]));
    }
  }
  return [widget("container", "page", {}, classes, children)];
}
