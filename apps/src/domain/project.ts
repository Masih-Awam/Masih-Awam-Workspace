import { engineOf, type DbConnection, type DbEngineId } from "./database";
import type { ProjectFolder } from "./folders";
import type { ModelElement } from "./model";
import { stackDisplay } from "./stacks";

export type ProjectKind = "frontend" | "backend" | "fullstack" | "database";

export const PROJECT_KINDS: readonly {
  id: ProjectKind;
  label: string;
  description: string;
}[] = [
  {
    id: "frontend",
    label: "Frontend",
    description: "Screens, client logic, and calls to APIs.",
  },
  {
    id: "backend",
    label: "Backend",
    description: "Database, server logic, and exposed APIs.",
  },
  {
    id: "fullstack",
    label: "Full-stack",
    description: "Screens and server logic together in one project.",
  },
  {
    id: "database",
    label: "Database",
    description: "Shared tables that Backend and Full-stack projects can import.",
  },
];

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
}

/** An Exposed Service of a Backend or Full-stack project that another project calls by reference. */
export interface ServiceImport {
  projectId: string;
  serviceId: string;
}

export interface Project {
  id: string;
  name: string;
  description: string;
  kind: ProjectKind;
  stackId: string;
  /** Backend framework within the stack, when the stack has several. */
  frameworkId?: string;
  colorId: string;
  /** Optional uploaded logo as an image data URL. */
  logo?: string;
  /** Database of a Backend or Full-stack project. The password is never stored. */
  database?: DbConnection;
  /** Tables of Database projects this project uses. Only Backend and Full-stack projects have them. */
  imports?: TableImport[];
  /** Exposed Services of other projects this project calls, for its Client Actions. Frontend and Full-stack projects have them. */
  serviceImports?: ServiceImport[];
  /** Folders the user made in the Interface, Logic and Repository sections. */
  folders?: ProjectFolder[];
  updatedAt: number;
  elements: ModelElement[];
}

export function projectColor(colorId: string): string {
  return PROJECT_COLORS.find((color) => color.id === colorId)?.hex ?? PROJECT_COLORS[0].hex;
}

export function kindLabel(kind: ProjectKind): string {
  return PROJECT_KINDS.find((entry) => entry.id === kind)?.label ?? kind;
}

/** The technology shown in badges: the stack, or the database engine for a Database project. */
export function techLabel(project: Pick<Project, "kind" | "stackId" | "frameworkId">): string {
  return project.kind === "database"
    ? engineOf(project.stackId as DbEngineId).label
    : stackDisplay(project.stackId, project.frameworkId);
}
