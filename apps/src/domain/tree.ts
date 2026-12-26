import type { ElementVariant } from "./factories";
import { VARIABLE_TITLES, type ElementKind, type StructureLayer } from "./model";
import { COMPONENT_BASES, WIDGET_DEFS } from "./widgets";
import type { ProjectKind } from "./project";

export type StudioTab = "handlers" | "interface" | "logic" | "repository" | "data";

export const TAB_LABELS: Record<StudioTab, string> = {
  handlers: "Handlers",
  interface: "Interface",
  logic: "Logic",
  repository: "Repository",
  data: "Data",
};

export interface FolderDef {
  id: string;
  label: string;
  kind: ElementKind;
  projectKinds: readonly ProjectKind[];
  /** For structures: which layer's structures this section lists, and creates. */
  layer?: StructureLayer;
  /** Elements here can be grouped into folders, up to MAX_FOLDER_DEPTH deep. */
  nested?: boolean;
  /** Shown inside a collapsible group of folders in the tree, like the three kinds of variables. */
  group?: string;
  /** One tree entry opens an editor that lists every element of the kind (variables), instead of one entry each. */
  list?: boolean;
  /** Extra "Add ..." choices in the folder menu, besides the plain element. */
  variants?: readonly { id: ElementVariant; label: string }[];
  /** The folder has no plain "Add" of its own: what is added is always one of the variants. */
  variantsOnly?: boolean;
  fixed?: boolean;
  /** Shown only when the project has its own configured database (not when sharing a separate Database project). */
  requiresDatabase?: boolean;
}

const ALL: readonly ProjectKind[] = ["frontend", "backend", "fullstack"];
/** Tables and their diagram belong to the server side. A frontend project has no access to them. */
const WITH_TABLES: readonly ProjectKind[] = ["backend", "fullstack", "database"];
const WITH_UI: readonly ProjectKind[] = ["frontend", "fullstack"];
const WITH_SERVER: readonly ProjectKind[] = ["backend", "fullstack"];

const FOLDERS: Record<StudioTab, readonly FolderDef[]> = {
  // What starts work in the project: a schedule, or a call from outside. Each leads into a Server Action.
  handlers: [
    { id: "timers", label: "Timers", kind: "timer", projectKinds: ["backend"] },
    { id: "exposed-services", label: "Exposed Services", kind: "exposedService", projectKinds: ["backend"] },
  ],
  interface: [
    { id: "screens", label: "Screens", kind: "screen", projectKinds: [...WITH_UI], nested: true },
    { id: "blocks", label: "Blocks", kind: "block", projectKinds: WITH_UI, nested: true },
    { id: "assets", label: "Assets", kind: "asset", projectKinds: WITH_UI, nested: true },
    // What a Design System decides for the projects that use it: one entry, which opens its editor.
    { id: "design-tokens", label: "Tokens", kind: "designTokens", projectKinds: ["design", ...WITH_UI], group: "Design System", fixed: true },
    // A component is one widget with its look decided once, so it is made from the widget it is a version of.
    {
      id: "ui-components",
      label: "UI Components",
      kind: "uiComponent",
      projectKinds: ["design", ...WITH_UI],
      group: "Design System",
      nested: true,
      variantsOnly: true,
      variants: COMPONENT_BASES.map((type) => ({ id: type, label: `${WIDGET_DEFS[type].label} component` })),
    },
  ],
  logic: [
    { id: "client-actions", label: "Client Actions", kind: "clientAction", projectKinds: WITH_UI, nested: true },
    { id: "exposed-services", label: "Exposed Services", kind: "exposedService", projectKinds: ["fullstack"], nested: true },
    { id: "server-actions", label: "Server Actions", kind: "serverAction", projectKinds: WITH_SERVER, nested: true },
    { id: "workflows", label: "Workflows", kind: "workflow", projectKinds: WITH_SERVER, nested: true },
    { id: "timers", label: "Timers", kind: "timer", projectKinds: ["fullstack"] },
    { id: "repository-actions", label: "Repository Actions", kind: "repositoryAction", projectKinds: ["fullstack"], nested: true },
    { id: "external-services", label: "External Services", kind: "externalService", projectKinds: ["fullstack"], nested: true },
    // Who may do what is decided on the server, so roles are defined there. A frontend only reads the caller's roles from it.
    { id: "roles", label: "Roles", kind: "role", projectKinds: WITH_SERVER, nested: true },
    { id: "logic-structures", label: "Logic Structures", kind: "structure", layer: "logic", projectKinds: ALL, nested: true },
    { id: "repository-structures", label: "Repository Structures", kind: "structure", layer: "repository", projectKinds: ["fullstack"], nested: true },
  ],
  repository: [
    { id: "repository-actions", label: "Repository Actions", kind: "repositoryAction", projectKinds: ["backend"], nested: true },
    // The clients that Repository Actions call outside the project, defined beside the actions that use them.
    { id: "external-services", label: "External Services", kind: "externalService", projectKinds: ["backend"], nested: true },
    { id: "repository-structures", label: "Repository Structures", kind: "structure", layer: "repository", projectKinds: ["backend"], nested: true },
  ],
  data: [
    {
      id: "entities",
      label: "Tables",
      kind: "entity",
      projectKinds: WITH_TABLES,
      variants: [{ id: "static", label: "Static Table" }],
      requiresDatabase: true,
    },
    { id: "diagrams", label: "Table Diagram", kind: "entityDiagram", projectKinds: WITH_TABLES, fixed: true, requiresDatabase: true },
    { id: "queries", label: "Queries", kind: "sqlQuery", projectKinds: WITH_TABLES, nested: true },
    { id: "data-structures", label: "Data Structures", kind: "structure", layer: "data", projectKinds: ALL, nested: true },
    { id: "environment", label: VARIABLE_TITLES.siteProperty, kind: "siteProperty", projectKinds: ["frontend", "backend", "fullstack"], group: "Variables", list: true },
    { id: "server-variables", label: VARIABLE_TITLES.serverVariable, kind: "serverVariable", projectKinds: WITH_SERVER, group: "Variables", list: true },
    { id: "client-variables", label: VARIABLE_TITLES.clientVariable, kind: "clientVariable", projectKinds: WITH_UI, group: "Variables", list: true },
    { id: "session-variables", label: VARIABLE_TITLES.sessionVariable, kind: "sessionVariable", projectKinds: WITH_UI, group: "Variables", list: true },
  ],
};

const TABS_BY_PROJECT_KIND: Record<ProjectKind, readonly StudioTab[]> = {
  general: ["interface"],
  frontend: ["interface", "logic", "data"],
  backend: ["handlers", "logic", "repository", "data"],
  fullstack: ["interface", "logic", "data"],
  database: ["data"],
  design: ["interface"],
};

export function tabsFor(kind: ProjectKind): readonly StudioTab[] {
  return TABS_BY_PROJECT_KIND[kind];
}

export function foldersFor(tab: StudioTab, kind: ProjectKind, hasDatabase = true): FolderDef[] {
  return FOLDERS[tab].filter(
    (folder) => folder.projectKinds.includes(kind) && (!folder.requiresDatabase || hasDatabase),
  );
}

export function tabOfKind(elementKind: ElementKind, kind: ProjectKind): StudioTab | null {
  return (
    tabsFor(kind).find((tab) => foldersFor(tab, kind).some((folder) => folder.kind === elementKind)) ??
    null
  );
}

/** The tree section an element kind lives in, which is also the scope of the folders that hold it. */
export function folderScope(kind: ElementKind, layer?: StructureLayer): string | null {
  for (const folders of Object.values(FOLDERS)) {
    const found = folders.find((folder) => folder.kind === kind && (!folder.layer || folder.layer === layer));
    if (found) return found.id;
  }
  return null;
}
