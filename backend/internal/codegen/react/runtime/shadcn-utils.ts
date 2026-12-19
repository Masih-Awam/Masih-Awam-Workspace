import { cva } from "class-variance-authority";
import { clsx, type ClassValue } from "clsx";
import type { ReactNode } from "react";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

const DEFAULT_CVA_CLASSES: Readonly<Record<string, string>> = {
  button: "inline-flex h-9 items-center justify-center gap-2 rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90",
  badge: "inline-flex items-center rounded-md border border-transparent bg-primary px-2.5 py-0.5 text-xs font-semibold text-primary-foreground",
  alert: "relative w-full rounded-lg border border-border bg-card px-4 py-3 text-sm text-card-foreground",
  typography: "scroll-m-20 text-2xl font-semibold tracking-tight text-foreground",
  toggle: "inline-flex h-9 items-center justify-center rounded-md border border-input bg-transparent px-3 text-sm font-medium text-foreground hover:bg-accent hover:text-accent-foreground",
  item: "flex items-center justify-between gap-3 rounded-md border border-border bg-card p-3 text-sm text-card-foreground",
  card: "flex flex-col gap-4 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm",
};

export function customShadcnClasses(slug: string, className: string): string {
  const def = DEFAULT_CVA_CLASSES[slug];
  return def && className.trim() === def ? "" : className;
}

export const buttonVariants = cva(
  "inline-flex shrink-0 cursor-pointer items-center justify-center gap-2 rounded-md text-sm font-medium whitespace-nowrap transition-all outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50",
  {
    variants: {
      variant: {
        default: "bg-primary text-primary-foreground shadow-xs hover:bg-primary/90",
        primary: "bg-primary text-primary-foreground shadow-xs hover:bg-primary/90",
        destructive: "bg-destructive text-destructive-foreground shadow-xs hover:bg-destructive/90",
        outline: "border border-input bg-background text-foreground shadow-xs hover:bg-accent hover:text-accent-foreground",
        secondary: "bg-secondary text-secondary-foreground shadow-xs hover:bg-secondary/80",
        ghost: "text-foreground hover:bg-accent hover:text-accent-foreground",
        link: "text-primary underline-offset-4 hover:underline",
      },
      size: {
        default: "h-9 px-4 py-2",
        sm: "h-8 rounded-md gap-1.5 px-3 text-xs",
        lg: "h-10 rounded-md px-6",
        icon: "size-9",
        "icon-sm": "size-8",
        "icon-lg": "size-10",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  },
);

export const badgeVariants = cva(
  "inline-flex w-fit self-start shrink-0 items-center justify-center gap-1 rounded-md border px-2.5 py-0.5 text-xs font-semibold whitespace-nowrap transition-colors",
  {
    variants: {
      variant: {
        default: "border-transparent bg-primary text-primary-foreground",
        secondary: "border-transparent bg-secondary text-secondary-foreground",
        destructive: "border-transparent bg-destructive text-destructive-foreground",
        outline: "border-border text-foreground",
        success: "border-success/30 bg-success/15 text-success",
        warning: "border-warning/30 bg-warning/15 text-warning",
        info: "border-sky-500/30 bg-sky-500/15 text-sky-600 dark:text-sky-400",
      },
    },
    defaultVariants: {
      variant: "default",
    },
  },
);

export const alertVariants = cva(
  "relative grid w-full grid-cols-[auto_1fr] items-start gap-x-3 gap-y-0.5 rounded-lg border px-4 py-3 text-sm",
  {
    variants: {
      variant: {
        default: "border-border bg-card text-card-foreground",
        destructive: "border-destructive/50 bg-destructive/10 text-destructive",
        success: "border-success/50 bg-success/10 text-success",
        warning: "border-warning/50 bg-warning/10 text-warning",
        info: "border-sky-500/50 bg-sky-500/10 text-sky-600 dark:text-sky-400",
      },
    },
    defaultVariants: {
      variant: "default",
    },
  },
);

export const toggleVariants = cva(
  "inline-flex items-center justify-center gap-2 rounded-md text-sm font-medium transition-colors outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 hover:bg-accent hover:text-accent-foreground disabled:pointer-events-none disabled:opacity-50 data-[state=on]:bg-accent data-[state=on]:text-accent-foreground",
  {
    variants: {
      variant: {
        default: "bg-transparent",
        outline: "border border-input bg-transparent shadow-xs hover:bg-accent hover:text-accent-foreground",
      },
      size: {
        default: "h-9 min-w-9 px-3",
        sm: "h-8 min-w-8 px-2 text-xs",
        lg: "h-10 min-w-10 px-4",
      },
    },
    defaultVariants: {
      variant: "outline",
      size: "default",
    },
  },
);

export const toastVariants = cva(
  "flex items-center justify-between gap-4 rounded-lg border px-4 py-3 text-sm shadow-md",
  {
    variants: {
      variant: {
        default: "border-border bg-background text-foreground",
        success: "border-success/40 bg-card text-success",
        info: "border-sky-500/40 bg-card text-sky-600 dark:text-sky-400",
        warning: "border-warning/40 bg-card text-warning",
        error: "border-destructive/40 bg-card text-destructive",
        loading: "border-border bg-background text-foreground",
      },
    },
    defaultVariants: {
      variant: "default",
    },
  },
);

export const itemVariants = cva(
  "flex items-center justify-between gap-3 rounded-md border text-sm text-card-foreground transition-colors",
  {
    variants: {
      variant: {
        default: "border-transparent bg-card",
        outline: "border-border bg-transparent",
        muted: "border-transparent bg-muted/50",
      },
      size: {
        default: "px-3 py-2.5",
        sm: "px-2.5 py-1.5 text-xs",
        xs: "px-2 py-1 text-xs",
      },
    },
    defaultVariants: {
      variant: "outline",
      size: "default",
    },
  },
);

export const cardVariants = cva(
  "flex flex-col rounded-xl border text-card-foreground shadow-sm",
  {
    variants: {
      variant: {
        default: "border-border bg-card",
        outline: "border-border bg-transparent shadow-none",
        muted: "border-transparent bg-muted/40 shadow-none",
      },
      size: {
        default: "gap-4 p-6",
        sm: "gap-3 p-4",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  },
);

export const typographyVariants = cva("text-foreground", {
  variants: {
    level: {
      h1: "scroll-m-20 text-4xl font-extrabold tracking-tight",
      h2: "scroll-m-20 border-b border-border pb-2 text-3xl font-semibold tracking-tight",
      h3: "scroll-m-20 text-2xl font-semibold tracking-tight",
      h4: "scroll-m-20 text-xl font-semibold tracking-tight",
      p: "leading-7",
      lead: "text-xl text-muted-foreground",
      muted: "text-sm text-muted-foreground",
      blockquote: "mt-4 border-l-2 border-border pl-6 italic text-muted-foreground",
    },
  },
  defaultVariants: {
    level: "h2",
  },
});

export interface ShadcnRuntimeParams {
  slug: string;
  props: Record<string, string>;
  className: string;
  children: ReactNode;
  hasChildren: boolean;
  onAction?: () => void;
  onChangeAction?: () => void;
  onChangeValue?: (value: string) => void;
  currentValue?: string;
  listData?: unknown[];
  disabled?: boolean;
}

export interface OptionItem {
  value: string;
  label: string;
}

export interface AccordionItemData {
  value: string;
  title: string;
  content: string;
}

export interface TabItemData {
  value: string;
  label: string;
  content: string;
  disabled?: boolean;
}

export interface ChartPoint {
  label: string;
  value: number;
}

const DEFAULT_OPTIONS: OptionItem[] = [
  { value: "option-1", label: "Option 1" },
  { value: "option-2", label: "Option 2" },
  { value: "option-3", label: "Option 3" },
];

export function parseOptions(raw: string | undefined, fallback: OptionItem[] = DEFAULT_OPTIONS): OptionItem[] {
  if (!raw?.trim()) return fallback;
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return fallback;
    const valid = parsed.filter(
      (item): item is OptionItem =>
        typeof item === "object" && item !== null && "value" in item && "label" in item && typeof item.value === "string" && typeof item.label === "string",
    );
    return valid.length > 0 ? valid : fallback;
  } catch {
    return fallback;
  }
}

export function parseAccordionItems(raw: string | undefined): AccordionItemData[] {
  const fallback: AccordionItemData[] = [
    { value: "item-1", title: "Is it accessible?", content: "Yes. It adheres to the WAI-ARIA design pattern." },
    { value: "item-2", title: "Is it styled?", content: "Yes. It comes with default styles that match your theme." },
  ];
  if (!raw?.trim()) return fallback;
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return fallback;
    const valid = parsed.filter(
      (item): item is AccordionItemData =>
        typeof item === "object" &&
        item !== null &&
        "value" in item &&
        "title" in item &&
        "content" in item &&
        typeof item.value === "string" &&
        typeof item.title === "string" &&
        typeof item.content === "string",
    );
    return valid.length > 0 ? valid : fallback;
  } catch {
    return fallback;
  }
}

export function parseTabsItems(raw: string | undefined): TabItemData[] {
  const fallback: TabItemData[] = [
    { value: "account", label: "Account", content: "Make changes to your account here. Click save when you're done." },
    { value: "password", label: "Password", content: "Change your password here. After saving, you'll be logged out." },
  ];
  if (!raw?.trim()) return fallback;
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return fallback;
    const valid = parsed.filter(
      (item): item is TabItemData =>
        typeof item === "object" &&
        item !== null &&
        "value" in item &&
        "label" in item &&
        "content" in item &&
        typeof item.value === "string" &&
        typeof item.label === "string" &&
        typeof item.content === "string",
    );
    return valid.length > 0 ? valid : fallback;
  } catch {
    return fallback;
  }
}

export function parseStringList(raw: string | undefined, fallback: string[]): string[] {
  if (!raw?.trim()) return fallback;
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return fallback;
    const valid = parsed.filter((item): item is string => typeof item === "string");
    return valid.length > 0 ? valid : fallback;
  } catch {
    return fallback;
  }
}

export function parseTableRows(raw: string | undefined): string[][] {
  const fallback = [
    ["INV001", "Paid", "Credit Card", "$250.00"],
    ["INV002", "Pending", "PayPal", "$150.00"],
    ["INV003", "Unpaid", "Bank Transfer", "$350.00"],
  ];
  if (!raw?.trim()) return fallback;
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return fallback;
    const valid = parsed.filter((row): row is string[] => Array.isArray(row) && row.every((cell) => typeof cell === "string"));
    return valid.length > 0 ? valid : fallback;
  } catch {
    return fallback;
  }
}

export function parseChartData(raw: string | undefined): ChartPoint[] {
  const fallback: ChartPoint[] = [
    { label: "Jan", value: 42 },
    { label: "Feb", value: 68 },
    { label: "Mar", value: 54 },
    { label: "Apr", value: 86 },
    { label: "May", value: 73 },
    { label: "Jun", value: 94 },
  ];
  if (!raw?.trim()) return fallback;
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return fallback;
    const valid = parsed.filter(
      (pt): pt is ChartPoint =>
        typeof pt === "object" && pt !== null && "label" in pt && "value" in pt && typeof pt.label === "string" && typeof pt.value === "number",
    );
    return valid.length > 0 ? valid : fallback;
  } catch {
    return fallback;
  }
}

export function stripAxisClasses(cls: string): string {
  return cls
    .split(/\s+/)
    .filter((t) => t && !/^(grid|flex|flex-row|flex-col|flex-wrap|divide-x|divide-y|items-\S+|justify-\S+)$/.test(t))
    .join(" ");
}

const ALLOWED_SVG_TAGS = new Set([
  "svg", "g", "path", "circle", "ellipse", "rect", "line", "polyline", "polygon",
  "defs", "lineargradient", "radialgradient", "stop", "clippath", "mask", "pattern",
  "symbol", "title", "desc", "text", "tspan", "textpath", "marker", "filter",
  "fegaussianblur", "feoffset", "feblend", "fecolormatrix", "fedropshadow",
  "feflood", "fecomposite", "femerge", "femergenode", "a", "use", "image", "switch",
]);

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
  if (root?.localName.toLowerCase() !== "svg") return "";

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
        const val = attr.value.trim();
        const isInternal = /^#[A-Za-z_][\w:-]*$/.test(val);
        let compact = "";
        for (let i = 0; i < val.length; i += 1) {
          if (val.charCodeAt(i) > 0x20) compact += val[i];
        }
        compact = compact.toLowerCase();
        const allowed = isInternal || (tagName !== "use" && (compact.startsWith("https://") || compact.startsWith("http://")));
        if (!allowed) el.removeAttribute(attr.name);
        continue;
      }
      if (name === "style" && /url\s*\(|@import|expression\s*\(|javascript:/i.test(attr.value)) {
        el.removeAttribute(attr.name);
      }
    }
  }
  return new XMLSerializer().serializeToString(root);
}

export function navigateHref(doc: Document, rawHref?: string): void {
  const href = (rawHref ?? "").trim();
  if (!href) return;
  if (href.startsWith("#")) {
    const id = href.slice(1);
    if (id) doc.getElementById(id)?.scrollIntoView({ behavior: "smooth" });
    return;
  }
  if (/^https?:\/\//i.test(href) && typeof window !== "undefined") {
    window.open(href, "_blank", "noopener,noreferrer");
  }
}
