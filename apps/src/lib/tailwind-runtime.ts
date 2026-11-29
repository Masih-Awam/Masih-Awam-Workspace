import { compile } from "tailwindcss";
import theme from "tailwindcss/theme.css?raw";
import utilities from "tailwindcss/utilities.css?raw";
import { STUDIO_COLORS } from "@/domain/design-system";
import { tailwindTheme } from "./tailwind-theme";

/**
 * Tailwind's own engine, run in the browser, so the classes typed into a widget draw right away.
 * Every class it knows starts with `ma:`, and so do its theme variables, so none of it can touch the studio's own
 * styles. It builds only the theme and the utilities: no reset.
 */
const STYLESHEETS: Record<string, string> = {
  "tailwindcss/theme.css": theme,
  "tailwindcss/utilities.css": utilities,
};

const ENTRY = `@layer theme, base, components, utilities;
@import "tailwindcss/theme.css" layer(theme) prefix(ma);
@import "tailwindcss/utilities.css" layer(utilities);
@custom-variant dark (&:is(.dark *));
@custom-variant tablet (&:where([data-canvas="tablet"] *, [data-canvas="mobile"] *));
@custom-variant mobile (&:where([data-canvas="mobile"] *));
@theme inline {
  --radius-sm: calc(var(--ds-radius, 0.5rem) - 4px);
  --radius-md: calc(var(--ds-radius, 0.5rem) - 2px);
  --radius-lg: var(--ds-radius, 0.5rem);
  --radius-xl: calc(var(--ds-radius, 0.5rem) + 4px);
  --radius-2xl: calc(var(--ds-radius, 0.5rem) + 8px);
  --font-sans: var(--ds-font-sans, ${tailwindTheme.fontFamily.sans});
  --font-serif: var(--ds-font-serif, ${tailwindTheme.fontFamily.serif});
  --font-mono: var(--ds-font-mono, ${tailwindTheme.fontFamily.mono});
${STUDIO_COLORS.map((name) => `  --color-${name}: var(--${name});`).join("\n")}
}`;

let compiler: ReturnType<typeof compile> | null = null;

const load = () =>
  (compiler ??= compile(ENTRY, {
    base: "/",
    loadStylesheet: async (id, base) => {
      const content = STYLESHEETS[id];
      if (content === undefined) throw new Error(`No stylesheet named ${id}`);
      return { path: id, base, content };
    },
  }));

/** The classes as the engine knows them: each one named for the widgets, so `p-4` is `ma:p-4` and `hover:underline` is `ma:hover:underline`. */
export const withPrefix = (classes: string): string =>
  classes
    .split(/\s+/)
    .filter(Boolean)
    .map((name) => `ma:${name}`)
    .join(" ");

/** The CSS for these classes, given as the user wrote them. Names Tailwind does not know come out as nothing. */
export async function buildTailwind(classes: readonly string[]): Promise<string> {
  return (await load()).build(classes.map((name) => `ma:${name}`));
}
