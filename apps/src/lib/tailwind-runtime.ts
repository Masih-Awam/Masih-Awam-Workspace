import { compile } from "tailwindcss";
import preflight from "tailwindcss/preflight.css?raw";
import theme from "tailwindcss/theme.css?raw";
import utilities from "tailwindcss/utilities.css?raw";
import { STUDIO_COLORS } from "@/domain/design-system";
import { tailwindTheme } from "./tailwind-theme";

/**
 * Tailwind's own engine, run in the browser, so the classes typed into a widget draw right away.
 * `buildTailwind` prefixes classes with `ma:` for Studio's own DOM (`UiComponentEditor`), while
 * `buildIframeTailwind` compiles unprefixed Tailwind + preflight for the isolated `<iframe>` canvas,
 * matching the published app 1:1.
 */
const STYLESHEETS: Record<string, string> = {
  "tailwindcss/preflight.css": preflight,
  "tailwindcss/theme.css": theme,
  "tailwindcss/utilities.css": utilities,
};

const THEME_BLOCK = `@theme inline {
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

const ENTRY = `@layer theme, base, components, utilities;
@import "tailwindcss/theme.css" layer(theme) prefix(ma);
@import "tailwindcss/utilities.css" layer(utilities);
@custom-variant dark (&:is(.dark *));
@custom-variant tablet (&:where([data-canvas="tablet"] *, [data-canvas="mobile"] *));
@custom-variant mobile (&:where([data-canvas="mobile"] *));
${THEME_BLOCK}`;

const IFRAME_ENTRY = `@layer theme, base, components, utilities;
@import "tailwindcss/theme.css" layer(theme);
@import "tailwindcss/preflight.css" layer(base);
@import "tailwindcss/utilities.css" layer(utilities);
@layer base {
  *, ::after, ::before {
    border-color: var(--border);
    outline-color: color-mix(in oklab, var(--ring) 50%, transparent);
  }
  body {
    background-color: var(--background);
    color: var(--foreground);
  }
}
${THEME_BLOCK}`;

let compiler: ReturnType<typeof compile> | null = null;
let iframeCompiler: ReturnType<typeof compile> | null = null;

const createCompiler = (entry: string) =>
  compile(entry, {
    base: "/",
    loadStylesheet: async (id, base) => {
      const content = STYLESHEETS[id];
      if (content === undefined) throw new Error(`No stylesheet named ${id}`);
      return { path: id, base, content };
    },
  });

const load = () => (compiler ??= createCompiler(ENTRY));
const loadIframe = () => (iframeCompiler ??= createCompiler(IFRAME_ENTRY));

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

/** Full unprefixed Tailwind CSS + preflight for the isolated preview iframe, matching `View app` 1:1. */
export async function buildIframeTailwind(classes: readonly string[]): Promise<string> {
  const css = (await loadIframe()).build([...classes]);
  return css.replace("@layer base;", `@layer base {\n${preflight}\n}`);
}
