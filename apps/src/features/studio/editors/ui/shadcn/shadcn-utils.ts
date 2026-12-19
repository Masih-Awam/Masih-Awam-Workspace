import { cva } from "class-variance-authority";
import type { ReactNode } from "react";
import { SHADCN_UI_COMPONENTS, shadcnSpecBySlug } from "@/domain/shadcn-catalog";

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

export interface ShadcnRenderParams {
  slug: string;
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  mode: "edit" | "preview";
  portalContainer: HTMLElement | null;
  children: ReactNode;
  hasChildren: boolean;
  onAction?: () => void;
  onChangeAction?: () => void;
  onChangeValue?: (value: string) => void;
  currentValue?: string;
  listData?: unknown[];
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
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return fallback;
    const valid = parsed.filter(
      (item): item is OptionItem =>
        typeof item === "object" && item !== null && typeof item.value === "string" && typeof item.label === "string",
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
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return fallback;
    const valid = parsed.filter(
      (item): item is AccordionItemData =>
        typeof item === "object" &&
        item !== null &&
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
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return fallback;
    const valid = parsed.filter(
      (item): item is TabItemData =>
        typeof item === "object" &&
        item !== null &&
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
    const parsed = JSON.parse(raw);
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
    const parsed = JSON.parse(raw);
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
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return fallback;
    const valid = parsed.filter(
      (pt): pt is ChartPoint => typeof pt === "object" && pt !== null && typeof pt.label === "string" && typeof pt.value === "number",
    );
    return valid.length > 0 ? valid : fallback;
  } catch {
    return fallback;
  }
}

const INTERNAL_CLASS_STRINGS = [
  ...SHADCN_UI_COMPONENTS.map((c) => c.classes),
  buttonVariants({ variant: "default", size: "default" }),
  buttonVariants({ variant: "secondary", size: "sm" }),
  buttonVariants({ variant: "outline", size: "lg" }),
  buttonVariants({ variant: "ghost", size: "icon" }),
  buttonVariants({ variant: "ghost", size: "icon-sm" }),
  buttonVariants({ variant: "ghost", size: "icon-lg" }),
  buttonVariants({ variant: "destructive" }),
  buttonVariants({ variant: "link" }),
  badgeVariants({ variant: "default" }),
  badgeVariants({ variant: "secondary" }),
  badgeVariants({ variant: "destructive" }),
  badgeVariants({ variant: "outline" }),
  badgeVariants({ variant: "success" }),
  badgeVariants({ variant: "warning" }),
  badgeVariants({ variant: "info" }),
  alertVariants({ variant: "default" }),
  alertVariants({ variant: "destructive" }),
  alertVariants({ variant: "success" }),
  alertVariants({ variant: "warning" }),
  alertVariants({ variant: "info" }),
  toggleVariants({ variant: "default", size: "sm" }),
  toggleVariants({ variant: "outline", size: "lg" }),
  toastVariants({ variant: "default" }),
  toastVariants({ variant: "success" }),
  toastVariants({ variant: "info" }),
  toastVariants({ variant: "warning" }),
  toastVariants({ variant: "error" }),
  toastVariants({ variant: "loading" }),
  itemVariants({ variant: "default", size: "default" }),
  itemVariants({ variant: "outline", size: "sm" }),
  itemVariants({ variant: "muted", size: "xs" }),
  cardVariants({ variant: "default", size: "default" }),
  cardVariants({ variant: "outline", size: "sm" }),
  cardVariants({ variant: "muted", size: "sm" }),
  "bg-success bg-warning border-destructive focus-visible:ring-destructive/30 opacity-50 aria-invalid:border-destructive",
  "size-2 size-2.5 size-3.5 size-8 size-10 size-12 max-w-2xl max-w-4xl bg-emerald-500 bg-zinc-400 bg-amber-500 ring-2 ring-background",
  "border-b-2 border-primary rounded-none bg-transparent text-muted-foreground data-[state=active]:border-primary data-[state=active]:shadow-none",
  "w-14 w-64 bg-primary/15 bg-muted/30 bg-muted/40 bg-muted/50 ring-1 ring-destructive rounded-xl shadow-none",
  "[&>input]:h-8 [&>input]:text-xs fill-primary/80 fill-primary/60 fill-primary/40 fill-primary/25",
  "bg-success/5 bg-warning/5 bg-destructive/5 bg-primary/5 bg-destructive/15 border-primary/40 ml-auto bg-muted-foreground/30 bg-muted-foreground opacity-60 cursor-not-allowed contents max-w-[80%] gap-1.5 p-2",
  typographyVariants({ level: "h1" }),
  typographyVariants({ level: "h2" }),
  typographyVariants({ level: "h3" }),
  typographyVariants({ level: "h4" }),
  typographyVariants({ level: "p" }),
  typographyVariants({ level: "lead" }),
  typographyVariants({ level: "muted" }),
  typographyVariants({ level: "blockquote" }),
  // Shared internal utility classes used across shadcn-forms.tsx and shadcn-display.tsx
  "min-h-52 min-h-24 min-h-10 place-content-center bg-white text-zinc-900 antialiased border-dashed",
  "peer size-4 size-5 size-6 size-7 size-8 size-9 size-10 size-12 size-2.5 size-3 size-3.5",
  "h-5 h-6 h-7 h-8 h-9 h-10 w-9 w-10 w-12 w-64 w-72 w-fit w-full max-w-lg max-w-sm",
  "rounded-sm rounded-md rounded-lg rounded-xl rounded-full rounded-none border border-b border-t border-r border-l border-2",
  "border-input border-primary border-border border-transparent border-destructive/50",
  "bg-background bg-foreground bg-card bg-popover bg-primary bg-primary/20 bg-primary/90 bg-secondary bg-muted bg-muted/40 bg-muted/50 bg-accent bg-destructive bg-black/50 bg-transparent",
  "text-foreground text-background text-card-foreground text-popover-foreground text-primary text-primary-foreground text-secondary-foreground text-muted-foreground text-accent-foreground text-destructive text-destructive-foreground",
  "data-[state=checked]:bg-primary data-[state=checked]:text-primary-foreground data-[state=checked]:border-primary",
  "data-[state=unchecked]:bg-input data-[state=active]:bg-background data-[state=active]:text-foreground data-[state=active]:shadow-sm",
  "data-[state=on]:bg-accent data-[state=on]:text-accent-foreground data-[orientation=vertical]:h-full data-[orientation=vertical]:w-px data-[orientation=horizontal]:h-px data-[orientation=horizontal]:w-full",
  "translate-x-4 translate-x-0 transition-transform transition-all transition-colors animate-pulse animate-spin",
  "grid grid-cols-7 flex flex-1 flex-col flex-wrap items-center items-start items-end justify-center justify-between justify-end gap-0.5 gap-1 gap-1.5 gap-2 gap-3 gap-4",
  "p-0.5 p-1 p-2 p-3 p-4 p-5 p-6 px-1.5 px-2 px-2.5 px-3 px-4 py-0.5 py-1 py-1.5 py-2 py-3 pt-1 pt-2 pb-2 pl-8 pr-2",
  "text-[10px] text-[11px] text-xs text-sm text-base text-lg font-medium font-semibold font-bold font-mono text-left text-center text-right",
  "shadow-xs shadow-sm shadow-md shadow-lg overflow-hidden overflow-x-auto overflow-y-auto shrink-0 select-none whitespace-nowrap",
  "hover:bg-accent hover:text-accent-foreground hover:bg-muted/50 hover:text-foreground hover:underline cursor-pointer pointer-events-none",
  "relative absolute inset-0 inset-x-0 inset-y-0 top-0 right-0 bottom-0 left-0 top-2 left-2.5 z-50 block inline-flex aspect-square ring-offset-background",
  "w-3/4 max-w-sm rounded-t-xl cursor-col-resize cursor-pointer border-t border-l border-r border-b stroke-primary fill-primary/20 fill-none",
  "grid-cols-1 md:grid-cols-2 md:grid-cols-3 lg:grid-cols-4 md:grid-cols-[240px_1fr] min-h-24 min-h-96 min-w-0 max-h-[85vh] -translate-x-1/2 -translate-y-1/2 top-1/2 left-1/2",
  "h-1.5 w-12 mx-auto mb-3 rounded-full bg-muted opacity-70 hover:opacity-100",
  "flex-col flex-row flex-wrap divide-x divide-y h-36 h-40 h-56 h-auto w-5 w-1.5 w-40 w-48 w-fit cursor-row-resize border-y border-r-0 items-stretch items-start justify-start gap-4 [&>*]:border-r-0 [&>input]:flex-1",
  "size-full rounded-[inherit] w-2.5 h-2.5 p-px border-l-transparent border-t-transparent touch-none hover:bg-muted-foreground/50 [&>div]:!block",
  // Hero Section internal classes (Studio canvas iframe)
  "px-4 px-5 px-6 px-3.5 py-10 py-12 py-16 py-20 pb-10 pt-20 sm:py-24 md:py-20 md:py-24 lg:py-24 sm:px-6 pt-2 pt-6 pt-8 sm:pt-8 sm:pt-2 sm:pt-1 mt-2 gap-4 gap-5 gap-6 gap-8 gap-10 sm:gap-4 sm:gap-5 sm:gap-6 sm:gap-8 md:gap-10 max-w-xl max-w-2xl max-w-3xl max-w-4xl max-w-5xl max-w-6xl sm:w-auto sm:flex-row sm:items-center sm:justify-center sm:text-center md:grid-cols-12 md:col-span-6 order-1 order-2 md:order-1 md:order-2 sm:grid-cols-3 grid-cols-3 aspect-[4/3] aspect-[16/10] sm:aspect-[16/9] object-cover rounded-2xl shadow-xl min-h-[420px] min-h-[460px] sm:min-h-[500px] sm:min-h-[520px] lg:min-h-[560px] z-10 bg-gradient-to-b from-zinc-950/45 from-zinc-950/75 via-zinc-950/65 to-zinc-950/85 to-zinc-950/90 text-white text-zinc-200 text-zinc-950 bg-white/10 hover:bg-white/20 hover:bg-zinc-200 border-white/20 border-white/30 backdrop-blur-xs border-t-2 border-foreground tracking-widest uppercase text-[11px] sm:text-xs text-[15px] text-lg sm:text-2xl text-2xl text-[28px] leading-[1.15] text-3xl text-4xl sm:text-4xl md:text-5xl lg:text-6xl sm:text-lg leading-tight leading-relaxed bg-primary/10 bg-muted/60 bg-rose-400/80 bg-amber-400/80 bg-emerald-400/80 h-2.5 h-11 sm:h-10 w-32 p-1.5 p-3 sm:p-2 sm:p-6",
  // PasswordGroup & Shell internal classes (Studio canvas iframe)
  "pr-9 pl-3 right-2.5 mt-1 p-2.5 border-border/70 bg-muted/30 grid-cols-4 sm:grid-cols-2 text-emerald-600 text-amber-600 bg-amber-500 bg-emerald-500 text-muted-foreground/60 min-h-4 min-w-44 min-w-52 p-1.5 leading-tight truncate hover:bg-destructive/10 -translate-y-1/2 top-1/2 group group-data-[state=open]:rotate-180 top-full left-full mt-1.5 ml-1.5",
];

/** Strips conflicting axis/direction classes before applying an explicit orientation layout. */
export function stripAxisClasses(cls: string): string {
  return cls
    .split(/\s+/)
    .filter((t) => t && !/^(grid|flex|flex-row|flex-col|flex-wrap|divide-x|divide-y|items-\S+|justify-\S+)$/.test(t))
    .join(" ");
}

/** Returns empty string when `className` matches the component's untouched default classes so `cva` variants take effect. */
export function customShadcnClasses(slug: string, className: string): string {
  const def = shadcnSpecBySlug(slug)?.classes;
  return def && className.trim() === def.trim() ? "" : className;
}

/** Complete deduplicated list of Tailwind utility classes needed by shadcn renderers inside the Studio iframe. */
export const SHADCN_INTERNAL_CLASSES: readonly string[] = [
  ...new Set(INTERNAL_CLASS_STRINGS.flatMap((entry) => entry.split(/\s+/)).filter(Boolean)),
];
