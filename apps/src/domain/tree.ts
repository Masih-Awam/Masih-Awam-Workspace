import type { ElementVariant } from "./factories";
import type { ElementKind } from "./model";
import type { ProjectKind } from "./project";

export type StudioTab = "processes" | "interface" | "logic" | "data";

export const TAB_LABELS: Record<StudioTab, string> = {
  processes: "Processes",
  interface: "Interface",
  logic: "Logic",
  data: "Data",
};

export interface FolderDef {
  id: string;
  label: string;
  kind: ElementKind;
  projectKinds: readonly ProjectKind[];
  /** Extra "Add ..." choices in the folder menu, besides the plain element. */
  variants?: readonly { id: ElementVariant; label: string }[];
  fixed?: boolean;
}

const ALL: readonly ProjectKind[] = ["frontend", "backend", "fullstack"];
const WITH_DATA: readonly ProjectKind[] = ["frontend", "backend", "fullstack", "database"];
const WITH_DIAGRAM: readonly ProjectKind[] = ["backend", "fullstack", "database"];
const WITH_UI: readonly ProjectKind[] = ["frontend", "fullstack"];
const WITH_SERVER: readonly ProjectKind[] = ["backend", "fullstack"];

const FOLDERS: Record<StudioTab, readonly FolderDef[]> = {
  processes: [{ id: "timers", label: "Timers", kind: "timer", projectKinds: WITH_SERVER }],
  interface: [
    { id: "screens", label: "Screens", kind: "screen", projectKinds: WITH_UI },
    { id: "blocks", label: "Blocks", kind: "block", projectKinds: WITH_UI },
  ],
  logic: [
    { id: "client-actions", label: "Client Actions", kind: "clientAction", projectKinds: WITH_UI },
    { id: "server-actions", label: "Server Actions", kind: "serverAction", projectKinds: WITH_SERVER },
    { id: "rest-consumed", label: "REST (Consume)", kind: "restConsumed", projectKinds: ALL },
    { id: "rest-exposed", label: "REST (Expose)", kind: "restExposed", projectKinds: WITH_SERVER },
    { id: "roles", label: "Roles", kind: "role", projectKinds: ALL },
    { id: "exceptions", label: "Exceptions", kind: "exception", projectKinds: ALL },
  ],
  data: [
    {
      id: "entities",
      label: "Tables",
      kind: "entity",
      projectKinds: WITH_DATA,
      variants: [{ id: "static", label: "Static Table" }],
    },
    { id: "diagrams", label: "Table Diagram", kind: "entityDiagram", projectKinds: WITH_DIAGRAM, fixed: true },
    { id: "environment", label: "Environment", kind: "siteProperty", projectKinds: WITH_SERVER },
    { id: "client-variables", label: "Client Variables", kind: "clientVariable", projectKinds: WITH_UI },
  ],
};

const TABS_BY_PROJECT_KIND: Record<ProjectKind, readonly StudioTab[]> = {
  frontend: ["interface", "logic", "data"],
  backend: ["processes", "logic", "data"],
  fullstack: ["processes", "interface", "logic", "data"],
  database: ["data"],
};

export function tabsFor(kind: ProjectKind): readonly StudioTab[] {
  return TABS_BY_PROJECT_KIND[kind];
}

export function foldersFor(tab: StudioTab, kind: ProjectKind): FolderDef[] {
  return FOLDERS[tab].filter((folder) => folder.projectKinds.includes(kind));
}

export function tabOfKind(elementKind: ElementKind, kind: ProjectKind): StudioTab | null {
  return (
    tabsFor(kind).find((tab) => foldersFor(tab, kind).some((folder) => folder.kind === elementKind)) ??
    null
  );
}
