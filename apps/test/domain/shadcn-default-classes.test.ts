import { describe, expect, it } from "vitest";
import { shadcnSpecBySlug } from "@/domain/shadcn-catalog";

/**
 * The default classes of the Toolbox components that the assistant's Design System styles restyle. The assistant's
 * knowledge (outside this repository) lists exactly which of these classes each style removes and what it adds, so a
 * change here must be passed on there; this test makes the change loud instead of silent.
 */
const RESTYLED_DEFAULTS: Record<string, string> = {
  button: "inline-flex h-9 items-center justify-center gap-2 rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90",
  card: "flex flex-col gap-4 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm",
  input: "flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs placeholder:text-muted-foreground",
  table: "w-full overflow-hidden rounded-md border border-border bg-card text-sm text-card-foreground",
  badge: "inline-flex items-center rounded-md border border-transparent bg-primary px-2.5 py-0.5 text-xs font-semibold text-primary-foreground",
  sidebar: "flex h-full w-64 flex-col gap-2 rounded-lg border border-border bg-card p-3 text-card-foreground",
  "navigation-menu": "flex items-center gap-1 rounded-md border border-border bg-background px-2 py-1 text-sm font-medium text-foreground",
};

describe("default classes of the Toolbox components that Design System styles restyle", () => {
  it.each(Object.entries(RESTYLED_DEFAULTS))("%s keeps the classes the assistant's styles remove", (slug, classes) => {
    expect(shadcnSpecBySlug(slug)?.classes).toBe(classes);
  });
});
