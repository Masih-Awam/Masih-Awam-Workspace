export interface AnnotationA11y {
  role?: string;
  accessibleName?: string;
  ariaAttributes?: Record<string, string>;
  focusable?: boolean;
  disabled?: boolean;
}

export interface AnnotationNearby {
  parent?: string;
  prevSibling?: string;
  nextSibling?: string;
}

export interface AnnotationTarget {
  tag: string;
  id?: string;
  testId?: string;
  widgetId?: string;
  classes: string[];
  selector: string;
  fullDomPath?: string;
  outerHtmlSnippet?: string;
  text: string;
  rect: { x: number; y: number; width: number; height: number };
  point: { xPct: number; yPct: number };
  computedStyles?: Record<string, string>;
  a11y?: AnnotationA11y;
  nearby?: AnnotationNearby;
  overflowing?: boolean;
}

export interface UiAnnotation {
  id: string;
  index: number;
  screenId: string;
  screenName: string;
  screenRoute: string;
  projectKind: "uiux" | "frontend";
  viewport: { width: number; height: number };
  scroll?: { x: number; y: number };
  dpr?: number;
  target: AnnotationTarget;
  comment: string;
  createdAt: number;
}

function escapeCssIdent(value: string): string {
  return value.replace(/[^a-zA-Z0-9_-]/g, (ch) => `\\${ch}`);
}

/**
 * Builds a concise, resilient CSS selector for an element (preferring #id, data-testid,
 * data-widget-id, or up to 4 levels of tag.class).
 */
export function buildSmartSelector(el: Element): string {
  const id = el.getAttribute("id")?.trim();
  if (id) return `#${escapeCssIdent(id)}`;

  const testId = el.getAttribute("data-testid")?.trim();
  if (testId) return `[data-testid="${testId.replace(/"/g, '\\"')}"]`;

  const widgetId = el.getAttribute("data-widget-id")?.trim();
  if (widgetId) return `[data-widget-id="${widgetId.replace(/"/g, '\\"')}"]`;

  const parts: string[] = [];
  let cur: Element | null = el;
  while (cur && cur.nodeType === 1 && parts.length < 4) {
    const tag = cur.tagName.toLowerCase();
    if (tag === "html" || tag === "body") break;

    const curId = cur.getAttribute("id")?.trim();
    if (curId) {
      parts.unshift(`#${escapeCssIdent(curId)}`);
      break;
    }

    const curTestId = cur.getAttribute("data-testid")?.trim();
    if (curTestId) {
      parts.unshift(`[data-testid="${curTestId.replace(/"/g, '\\"')}"]`);
      break;
    }

    const classes = Array.from(cur.classList)
      .filter((c) => c && !c.startsWith("__mawam"))
      .slice(0, 2)
      .map(escapeCssIdent);

    parts.unshift(classes.length > 0 ? `${tag}.${classes.join(".")}` : tag);
    cur = cur.parentElement;
  }

  return parts.join(" > ") || el.tagName.toLowerCase();
}

/** Builds a full structural DOM path from `body` down to `el`, disambiguating siblings with :nth-of-type(n). */
export function buildFullDomPath(el: Element): string {
  const parts: string[] = [];
  let cur: Element | null = el;
  while (cur && cur.nodeType === 1) {
    const tag = cur.tagName.toLowerCase();
    if (tag === "html") break;
    if (tag === "body") {
      parts.unshift("body");
      break;
    }
    const id = cur.getAttribute("id")?.trim();
    let seg = tag;
    if (id) {
      seg += `#${escapeCssIdent(id)}`;
    } else {
      const classes = Array.from(cur.classList)
        .filter((c) => c && !c.startsWith("__mawam"))
        .slice(0, 2)
        .map(escapeCssIdent);
      if (classes.length > 0) seg += `.${classes.join(".")}`;
      const parent: Element | null = cur.parentElement;
      if (parent) {
        let sameTagCount = 0;
        let index = 0;
        for (const child of Array.from(parent.children)) {
          if (child.tagName === cur.tagName) {
            sameTagCount++;
            if (child === cur) index = sameTagCount;
          }
        }
        if (sameTagCount > 1 && index > 0) seg += `:nth-of-type(${index})`;
      }
    }
    parts.unshift(seg);
    cur = cur.parentElement;
  }
  return parts.join(" > ") || el.tagName.toLowerCase();
}

const SNIPPET_ATTRS = ["id", "type", "name", "href", "role", "data-testid", "data-widget-id", "class"] as const;

/** Builds a sanitized opening-tag + inner-text snippet (max 240 chars). */
export function buildOuterHtmlSnippet(el: Element): string {
  const tag = el.tagName.toLowerCase();
  const attrs: string[] = [];
  for (const name of SNIPPET_ATTRS) {
    const val = el.getAttribute(name)?.trim();
    if (!val) continue;
    const clipped = val.length > 80 ? `${val.slice(0, 77)}...` : val;
    attrs.push(`${name}="${clipped.replace(/"/g, "'")}"`);
  }
  const open = attrs.length > 0 ? `<${tag} ${attrs.join(" ")}>` : `<${tag}>`;
  const text = (el.textContent ?? "").replace(/\s+/g, " ").trim();
  const clippedText = text.length > 70 ? `${text.slice(0, 67)}...` : text;
  const full = clippedText ? `${open}${clippedText}</${tag}>` : open;
  return full.length > 240 ? `${full.slice(0, 237)}...` : full;
}

const FORENSIC_STYLE_PROPS = [
  "display",
  "position",
  "flex-direction",
  "justify-content",
  "align-items",
  "gap",
  "width",
  "height",
  "padding",
  "margin",
  "border-radius",
  "overflow",
  "z-index",
  "font-family",
  "font-size",
  "font-weight",
  "line-height",
  "color",
  "background-color",
  "opacity",
] as const;

const ALWAYS_KEEP_STYLE_PROPS = new Set<string>([
  "display",
  "position",
  "width",
  "height",
  "font-family",
  "font-size",
  "color",
  "background-color",
]);

/** Extracts a forensic snapshot of computed CSS properties from the browser layout engine. */
export function extractComputedStyles(el: Element): Record<string, string> {
  const win = el.ownerDocument?.defaultView ?? (typeof window !== "undefined" ? window : null);
  if (!win || typeof win.getComputedStyle !== "function") return {};
  const cs = win.getComputedStyle(el);
  const out: Record<string, string> = {};
  for (const prop of FORENSIC_STYLE_PROPS) {
    const val = cs.getPropertyValue(prop).trim();
    if (!val) continue;
    if (
      !ALWAYS_KEEP_STYLE_PROPS.has(prop) &&
      (val === "none" || val === "normal" || val === "auto" || val === "0px" || val === "1")
    ) {
      continue;
    }
    out[prop] = val;
  }
  return out;
}

/** Extracts ARIA and accessibility state for forensic UI inspection. */
export function extractA11y(el: Element): AnnotationA11y | undefined {
  const role = el.getAttribute("role")?.trim() || undefined;
  const accessibleName =
    el.getAttribute("aria-label")?.trim() ||
    el.getAttribute("alt")?.trim() ||
    el.getAttribute("title")?.trim() ||
    undefined;

  const ariaAttributes: Record<string, string> = {};
  for (const attr of Array.from(el.attributes)) {
    if (attr.name.startsWith("aria-") && attr.name !== "aria-label" && attr.value.trim()) {
      ariaAttributes[attr.name] = attr.value.trim();
    }
  }

  const tag = el.tagName.toLowerCase();
  const tabIndex = el.getAttribute("tabindex");
  const focusable =
    tag === "a" ||
    tag === "button" ||
    tag === "input" ||
    tag === "select" ||
    tag === "textarea" ||
    (tabIndex !== null && tabIndex !== "-1");
  const disabled = el.hasAttribute("disabled") || el.getAttribute("aria-disabled") === "true";

  if (!role && !accessibleName && Object.keys(ariaAttributes).length === 0 && !focusable && !disabled) {
    return undefined;
  }

  return {
    ...(role ? { role } : {}),
    ...(accessibleName ? { accessibleName } : {}),
    ...(Object.keys(ariaAttributes).length > 0 ? { ariaAttributes } : {}),
    focusable,
    ...(disabled ? { disabled: true } : {}),
  };
}

function conciseNodeLabel(el: Element | null): string | undefined {
  if (!el) return undefined;
  const tag = el.tagName.toLowerCase();
  const id = el.getAttribute("id")?.trim();
  if (id) return `${tag}#${id}`;
  const cls = Array.from(el.classList)
    .filter((c) => c && !c.startsWith("__mawam"))
    .slice(0, 2);
  return cls.length > 0 ? `${tag}.${cls.join(".")}` : tag;
}

/** Extracts nearby parent & sibling labels for structural orientation. */
export function extractNearbyContext(el: Element): AnnotationNearby | undefined {
  const parent = conciseNodeLabel(el.parentElement);
  const prevSibling = conciseNodeLabel(el.previousElementSibling);
  const nextSibling = conciseNodeLabel(el.nextElementSibling);
  if (!parent && !prevSibling && !nextSibling) return undefined;
  return {
    ...(parent ? { parent } : {}),
    ...(prevSibling ? { prevSibling } : {}),
    ...(nextSibling ? { nextSibling } : {}),
  };
}

function clampPct(value: number): number {
  if (!Number.isFinite(value)) return 0;
  return Math.max(0, Math.min(100, Math.round(value * 100) / 100));
}

/** Extracts full forensic locator, DOM path, styles, a11y, nearby context, and geometry from a DOM element. */
export function extractElementTarget(
  el: Element,
  clientX: number,
  clientY: number,
  viewportWidth: number,
  viewportHeight: number,
): AnnotationTarget {
  const rect = el.getBoundingClientRect();
  const rawText =
    el.getAttribute("aria-label") ||
    el.getAttribute("placeholder") ||
    el.textContent ||
    "";
  const text = rawText.replace(/\s+/g, " ").trim().slice(0, 120);
  const classes = Array.from(el.classList)
    .filter((c) => c && !c.startsWith("__mawam"))
    .slice(0, 12);

  const safeW = viewportWidth > 0 ? viewportWidth : 1;
  const safeH = viewportHeight > 0 ? viewportHeight : 1;
  const computedStyles = extractComputedStyles(el);
  const a11y = extractA11y(el);
  const nearby = extractNearbyContext(el);
  const overflowing =
    rect.right > safeW + 1 ||
    rect.left < -1 ||
    el.scrollWidth > el.clientWidth + 1;

  return {
    tag: el.tagName.toLowerCase(),
    ...(el.getAttribute("id")?.trim() ? { id: el.getAttribute("id")!.trim() } : {}),
    ...(el.getAttribute("data-testid")?.trim() ? { testId: el.getAttribute("data-testid")!.trim() } : {}),
    ...(el.getAttribute("data-widget-id")?.trim() ? { widgetId: el.getAttribute("data-widget-id")!.trim() } : {}),
    classes,
    selector: buildSmartSelector(el),
    fullDomPath: buildFullDomPath(el),
    outerHtmlSnippet: buildOuterHtmlSnippet(el),
    text,
    rect: {
      x: Math.round(rect.left),
      y: Math.round(rect.top),
      width: Math.round(rect.width),
      height: Math.round(rect.height),
    },
    point: {
      xPct: clampPct((clientX / safeW) * 100),
      yPct: clampPct((clientY / safeH) * 100),
    },
    ...(Object.keys(computedStyles).length > 0 ? { computedStyles } : {}),
    ...(a11y ? { a11y } : {}),
    ...(nearby ? { nearby } : {}),
    ...(overflowing ? { overflowing: true } : {}),
  };
}

/** Formats one or more UI annotations into Agentation-grade Forensic Markdown for AI agents. */
export function formatAnnotationsMarkdown(params: {
  projectName: string;
  projectKind: string;
  annotations: readonly UiAnnotation[];
}): string {
  const { projectName, projectKind, annotations } = params;
  const kindLabel = projectKind === "uiux" ? "UI/UX" : "Frontend";
  const lines: string[] = [`## UI Forensic Annotations — ${projectName} (${kindLabel})`];

  annotations.forEach((ann, idx) => {
    const num = ann.index || idx + 1;
    lines.push("");
    lines.push(`### #${num} · ${ann.screenName} (\`${ann.screenRoute || "/"}\`) — \`<${ann.target.tag}>\``);
    lines.push(`- **Feedback:** ${ann.comment.trim()}`);

    if (ann.target.fullDomPath) {
      lines.push(`- **Full DOM Path:** \`${ann.target.fullDomPath}\``);
    }

    const extras: string[] = [];
    if (ann.target.testId) extras.push(`data-testid="${ann.target.testId}"`);
    if (ann.target.widgetId) extras.push(`data-widget-id="${ann.target.widgetId}"`);
    const extraSuffix = extras.length > 0 ? ` (${extras.join(", ")})` : "";
    lines.push(`- **Selector:** \`${ann.target.selector}\`${extraSuffix}`);

    if (ann.target.classes.length > 0) {
      lines.push(`- **Classes:** \`${ann.target.classes.join(" ")}\``);
    }
    if (ann.target.outerHtmlSnippet) {
      lines.push(`- **HTML Snippet:** \`${ann.target.outerHtmlSnippet}\``);
    }
    if (ann.target.text) {
      lines.push(`- **Text:** "${ann.target.text}"`);
    }

    const scrollText = ann.scroll ? ` · scroll \`${ann.scroll.x},${ann.scroll.y}\`` : "";
    const dprText = ann.dpr ? ` · dpr \`${ann.dpr}\`` : "";
    const overflowFlag = ann.target.overflowing ? " · OVERFLOW" : "";
    lines.push(
      `- **Bounding Box:** \`x: ${ann.target.rect.x}, y: ${ann.target.rect.y}, w: ${ann.target.rect.width}, h: ${ann.target.rect.height}\` (click \`${ann.target.point.xPct}%, ${ann.target.point.yPct}%\` · viewport \`${ann.viewport.width}x${ann.viewport.height}\`${scrollText}${dprText}${overflowFlag})`,
    );

    if (ann.target.computedStyles && Object.keys(ann.target.computedStyles).length > 0) {
      const stylePairs = Object.entries(ann.target.computedStyles)
        .map(([k, v]) => `${k}: ${v}`)
        .join("; ");
      lines.push(`- **Computed Styles:** \`${stylePairs}\``);
    }

    if (ann.target.a11y) {
      const a11yParts: string[] = [];
      if (ann.target.a11y.role) a11yParts.push(`role=${ann.target.a11y.role}`);
      if (ann.target.a11y.accessibleName) a11yParts.push(`name="${ann.target.a11y.accessibleName}"`);
      if (ann.target.a11y.focusable !== undefined) a11yParts.push(`focusable=${ann.target.a11y.focusable}`);
      if (ann.target.a11y.disabled) a11yParts.push("disabled=true");
      if (ann.target.a11y.ariaAttributes) {
        for (const [k, v] of Object.entries(ann.target.a11y.ariaAttributes)) {
          a11yParts.push(`${k}="${v}"`);
        }
      }
      if (a11yParts.length > 0) {
        lines.push(`- **Accessibility:** ${a11yParts.join(" · ")}`);
      }
    }

    if (ann.target.nearby) {
      const nbParts: string[] = [];
      if (ann.target.nearby.parent) nbParts.push(`parent=\`${ann.target.nearby.parent}\``);
      if (ann.target.nearby.prevSibling) nbParts.push(`prev=\`${ann.target.nearby.prevSibling}\``);
      if (ann.target.nearby.nextSibling) nbParts.push(`next=\`${ann.target.nearby.nextSibling}\``);
      if (nbParts.length > 0) {
        lines.push(`- **Nearby Context:** ${nbParts.join(" · ")}`);
      }
    }
  });

  return lines.join("\n");
}

/** Clamps a floating element's top-left coordinates within the visible viewport. */
export function clampFloatingPosition(
  pos: { x: number; y: number },
  box: { width: number; height: number },
  viewport: { width: number; height: number },
  padding = 8,
): { x: number; y: number } {
  const maxX = Math.max(padding, viewport.width - box.width - padding);
  const maxY = Math.max(padding, viewport.height - box.height - padding);
  return {
    x: Math.max(padding, Math.min(pos.x, maxX)),
    y: Math.max(padding, Math.min(pos.y, maxY)),
  };
}
