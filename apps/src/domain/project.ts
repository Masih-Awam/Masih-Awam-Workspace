import { engineOf, type DbConnection, type DbEngineId } from "./database";
import type { ProjectFolder } from "./folders";
import type { ModelElement, ProjectDesign } from "./model";
import { stackDisplay } from "./stacks";

export type AuthoringMode = "lowcode" | "highcode";

export type ProjectKind = "general" | "frontend" | "backend" | "fullstack" | "database" | "design";

export const PROJECT_KINDS: readonly {
  id: ProjectKind;
  label: string;
  description: string;
  available: boolean;
}[] = [
  {
    id: "frontend",
    label: "Frontend",
    description: "Screens, client logic, and calls to APIs.",
    available: true,
  },
  {
    id: "backend",
    label: "Backend",
    description: "Database, server logic, and exposed APIs.",
    available: true,
  },
  {
    id: "fullstack",
    label: "Full-stack",
    description: "Screens and server logic together in one project.",
    available: true,
  },
  {
    id: "database",
    label: "Database",
    description: "Shared tables that Backend and Full-stack projects can import.",
    available: true,
  },
];

export function isProjectKindAvailable(kind: ProjectKind): boolean {
  return PROJECT_KINDS.some((entry) => entry.id === kind && entry.available);
}

export const PROJECT_COLORS: readonly { id: string; label: string; hex: string }[] = [
  { id: "amber", label: "Amber", hex: "#d97706" },
  { id: "blue", label: "Blue", hex: "#2563eb" },
  { id: "green", label: "Green", hex: "#16a34a" },
  { id: "rose", label: "Rose", hex: "#e11d48" },
  { id: "teal", label: "Teal", hex: "#0d9488" },
  { id: "slate", label: "Slate", hex: "#64748b" },
];

/** A table of a Database project that another project uses by reference. */
export interface TableImport {
  projectId: string;
  entityId: string;
  folderId?: string;
}

/** An Exposed Service of a Backend or Full-stack project that another project calls by reference. */
export interface ServiceImport {
  projectId: string;
  serviceId: string;
}

export interface RedisConfig {
  enabled: boolean;
  host?: string;
  port?: number;
}

export interface Project {
  id: string;
  name: string;
  description: string;
  kind: ProjectKind;
  stackId: string;
  /** Authoring mode: "lowcode" (model-first, default when omitted) or "highcode" (source-first). */
  authoringMode?: AuthoringMode;
  /** Backend framework within the stack, when the stack has several. */
  frameworkId?: string;
  colorId: string;
  /** Optional uploaded logo as an image data URL. */
  logo?: string;
  /** Optional design tokens and defaults, added without changing older project data. */
  design?: ProjectDesign;
  /** Database of a Backend or Full-stack project. The password is never stored. */
  database?: DbConnection;
  /** Optional Redis add-on for durable queues, caching, and Workflows. */
  redis?: RedisConfig;
  /** Modeled PostgreSQL schemas for Database and Backend projects. */
  schemas?: string[];
  /** Tables of Database projects this project uses. Only Backend and Full-stack projects have them. */
  imports?: TableImport[];
  /** Exposed Services of other projects this project calls, for its Client Actions. Frontend and Full-stack projects have them. */
  serviceImports?: ServiceImport[];
  /** Google Fonts stylesheets the project's screens use. */
  fontStylesheets?: string[];
  /** Raw CSS rules (`:root`, `[data-theme="dark"]`, `@media`, `@keyframes`, custom classes). */
  prototypeCss?: string;
  /** Optional GSAP / Three.js page choreography script executed in 1-Click Publish React builds. */
  motionScript?: string;
  /** The Design System this project uses: the id of a Design System project. Frontend and Full-stack projects have one. */
  designSystemId?: string;
  /** Folders the user made in the Interface, Logic and Repository sections. */
  folders?: ProjectFolder[];
  /** Server revision number for optimistic concurrency control (If-Match). */
  version?: number;
  updatedAt: number;
  elements: ModelElement[];
}

export function authoringModeOf(project: Pick<Project, "authoringMode"> | null | undefined): AuthoringMode {
  return project?.authoringMode === "highcode" ? "highcode" : "lowcode";
}

export function projectColor(colorId: string): string {
  return PROJECT_COLORS.find((color) => color.id === colorId)?.hex ?? PROJECT_COLORS[0].hex;
}

export function kindLabel(kind: ProjectKind): string {
  if (kind === "general") return "General";
  return PROJECT_KINDS.find((entry) => entry.id === kind)?.label ?? kind;
}

const HIGHCODE_STACK_LABELS: Record<string, string> = {
  blank: "Blank / Custom",
  go: "Go",
  rust: "Rust",
  nodejs: "Node.js",
  react: "React",
  nextjs: "Next.js",
  sqlite: "SQLite",
  postgres: "PostgreSQL",
  mysql: "MySQL",
  mariadb: "MariaDB",
};

/** The technology shown in badges: the stack, the database engine for a Database project, or Tailwind for a Design System. */
export function techLabel(project: Pick<Project, "kind" | "stackId" | "frameworkId" | "authoringMode">): string {
  if (project.authoringMode === "highcode") {
    return HIGHCODE_STACK_LABELS[project.stackId] ?? project.stackId;
  }
  if (project.kind === "design") return "Tailwind";
  return project.kind === "database"
    ? engineOf(project.stackId as DbEngineId).label
    : stackDisplay(project.stackId, project.frameworkId);
}
