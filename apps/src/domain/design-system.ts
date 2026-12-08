import type { DesignTokensElement, ModelElement, UiComponentElement } from "./model";
import type { Project, ProjectKind } from "./project";

/** The colors a widget can name, as `bg-primary` or `text-muted-foreground`. A Design System gives each one a value. */
export const STUDIO_COLORS = [
  "background", "foreground", "card", "card-foreground", "popover", "popover-foreground", "primary", "primary-foreground",
  "secondary", "secondary-foreground", "muted", "muted-foreground", "accent", "accent-foreground", "destructive", "destructive-foreground", "border",
  "input", "ring", "success", "warning",
] as const;

/** What a new Design System starts with: the shadcn/ui Neutral light palette. */
export const DEFAULT_COLORS: Readonly<Record<string, string>> = {
  background: "#ffffff",
  foreground: "#09090b",
  card: "#ffffff",
  "card-foreground": "#09090b",
  popover: "#ffffff",
  "popover-foreground": "#09090b",
  primary: "#18181b",
  "primary-foreground": "#fafafa",
  secondary: "#f4f4f5",
  "secondary-foreground": "#18181b",
  muted: "#f4f4f5",
  "muted-foreground": "#71717a",
  accent: "#f4f4f5",
  "accent-foreground": "#18181b",
  destructive: "#ef4444",
  "destructive-foreground": "#fafafa",
  border: "#e4e4e7",
  input: "#e4e4e7",
  ring: "#18181b",
  success: "#15803d",
  warning: "#b45309",
};

export function buildDesignTokens(id: string, name: string): DesignTokensElement {
  return {
    id,
    name,
    kind: "designTokens",
    colors: { ...DEFAULT_COLORS },
    fonts: { sans: "Inter, ui-sans-serif, system-ui, sans-serif", serif: "ui-serif, Georgia, serif", mono: "JetBrains Mono, ui-monospace, Menlo, monospace" },
    radius: "0.5rem",
    contentWidth: "720px",
    wideWidth: "1200px",
  };
}

/** Only a Design System can be used, and only by a project that has screens. */
export function canImportDesignSystem(source: ProjectKind, target: ProjectKind): boolean {
  return source === "design" && (target === "frontend" || target === "fullstack");
}

/** The Design System a project uses, when it still exists and may be used. */
export function designSystemOf(project: Project, projects: readonly Project[]): Project | undefined {
  const system = project.designSystemId ? projects.find((entry) => entry.id === project.designSystemId) : undefined;
  return system && system.id !== project.id && canImportDesignSystem(system.kind, project.kind) ? system : undefined;
}

export const tokensOf = (system: Project | undefined): DesignTokensElement | undefined =>
  system?.elements.find((element): element is DesignTokensElement => element.kind === "designTokens");

const componentsIn = (elements: readonly ModelElement[]): UiComponentElement[] => elements.filter((element): element is UiComponentElement => element.kind === "uiComponent");

/**
 * The project as its screens see it: its elements, and the UI Components of its Design System as if they were its
 * own. For reading only, so a use of a component of the system finds it. Nothing made from this is saved.
 */
export function withDesignSystem(project: Project, projects: readonly Project[]): Project {
  const system = designSystemOf(project, projects);
  return system ? { ...project, elements: [...project.elements, ...componentsIn(system.elements)] } : project;
}

/**
 * The CSS variables a page of the project is drawn with, so that its colors, fonts, corners and widths are the Design
 * System's. They are set on the page itself, so nothing of the studio around it changes.
 */
export function pageVariables(tokens: DesignTokensElement | undefined): Record<string, string> {
  if (!tokens) return {};
  return {
    ...Object.fromEntries(Object.entries(tokens.colors).map(([name, value]) => [`--${name}`, value])),
    "--ds-radius": tokens.radius,
    "--ds-font-sans": tokens.fonts.sans,
    "--ds-font-serif": tokens.fonts.serif,
    "--ds-font-mono": tokens.fonts.mono,
    "--ma-content-width": tokens.contentWidth,
    "--ma-wide-width": tokens.wideWidth,
  };
}
