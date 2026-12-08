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
};

export function customShadcnClasses(slug: string, className: string): string {
  const def = DEFAULT_CVA_CLASSES[slug];
  return def && className.trim() === def ? "" : className;
}

export const buttonVariants = cva(
  "inline-flex shrink-0 items-center justify-center gap-2 rounded-md text-sm font-medium whitespace-nowrap transition-all outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50",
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
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  },
);

export const badgeVariants = cva(
  "inline-flex w-fit shrink-0 items-center justify-center gap-1 rounded-md border px-2.5 py-0.5 text-xs font-semibold whitespace-nowrap transition-colors",
  {
    variants: {
      variant: {
        default: "border-transparent bg-primary text-primary-foreground",
        secondary: "border-transparent bg-secondary text-secondary-foreground",
        destructive: "border-transparent bg-destructive text-destructive-foreground",
        outline: "border-border text-foreground",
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
        destructive: "border-destructive/50 bg-card text-destructive",
      },
    },
    defaultVariants: {
      variant: "default",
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
