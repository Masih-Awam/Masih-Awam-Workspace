import { create } from "zustand";
import { forgetConnection } from "@/adapters/data-api";
import { persist } from "zustand/middleware";
import { temporal } from "zundo";
import {
  createElement,
  createProject,
  type ElementVariant,
  type NewProjectInput,
  withDefaultUiComponents,
} from "@/domain/factories";
import type { ElementKind, ModelElement } from "@/domain/model";
import { redactConnection, type DbConnection } from "@/domain/database";
import type { Project, ServiceImport, TableImport } from "@/domain/project";
import { addFolder, moveElement, removeFolder, renameFolder, type ProjectFolder } from "@/domain/folders";
import { folderScope } from "@/domain/tree";
import { canImport, importersOfProject, importersOfTable, usesOfTable } from "@/domain/sharing";
import { canImportService, usesOfService } from "@/domain/service-imports";
import { pointSharedDataAtSharedPostgres, upgradeProjects } from "@/domain/migrate";
import { revertPending, snapshotProject, withoutPending, type PendingEdits } from "@/domain/pending";
import { seedDesignSystem, seedProjects } from "@/domain/seed";
import { leadingThrottle } from "@/lib/throttle";

interface ProjectsState {
  projects: Project[];
  /** Projects with edits that are not saved yet, as they were when last saved. Cancel restores them. */
  pending: PendingEdits;
  /** Keeps the edits of a project. */
  saveProject: (projectId: string) => void;
  /** Puts a project back the way it was when last saved. */
  cancelProject: (projectId: string) => void;
  createProject: (input: NewProjectInput) => Project;
  renameProject: (projectId: string, name: string) => void;
  setDatabase: (projectId: string, database: DbConnection) => void;
  /** The Design System a Frontend or Full-stack project uses, or none. */
  setDesignSystem: (projectId: string, systemId: string | undefined) => void;
  /** Does nothing while another project imports tables of this one. */
  deleteProject: (projectId: string) => void;
  addImport: (projectId: string, table: TableImport) => void;
  /** Returns where the table is still used and keeps the import in that case. */
  removeImport: (projectId: string, table: TableImport) => string[];
  addServiceImport: (projectId: string, service: ServiceImport) => void;
  /** Returns where the service is still called and keeps the import in that case. */
  removeServiceImport: (projectId: string, service: ServiceImport) => string[];
  /** `folderId` puts the new element straight into a folder of its section. */
  addElement: (projectId: string, kind: ElementKind, variant?: ElementVariant, folderId?: string) => ModelElement | null;
  /** Returns null when the folder would sit more than two levels deep. */
  addFolder: (projectId: string, scope: string, parentId?: string) => ProjectFolder | null;
  renameFolder: (projectId: string, folderId: string, name: string) => void;
  /** What was inside moves up one level. Elements are never deleted with a folder. */
  deleteFolder: (projectId: string, folderId: string) => void;
  /** `folderId` undefined moves it to the top level of its section. */
  moveElement: (projectId: string, elementId: string, folderId?: string) => void;
  renameElement: (projectId: string, elementId: string, name: string) => void;
  /** Does nothing while another project imports the table. */
  deleteElement: (projectId: string, elementId: string) => void;
  /** The caller must pass a change that matches the element's kind. */
  updateElement: <T extends ModelElement>(
    projectId: string,
    elementId: string,
    change: (element: T) => T,
  ) => void;
}

/** Applies an edit to one project and remembers its saved state, so the edit can be cancelled. */
function edit(
  state: ProjectsState,
  projectId: string,
  change: (project: Project) => Project,
): Pick<ProjectsState, "projects" | "pending"> {
  return {
    pending: snapshotProject(state.pending, state.projects, projectId),
    projects: state.projects.map((project) =>
      project.id === projectId ? { ...change(project), updatedAt: Date.now() } : project,
    ),
  };
}

export const useProjectsStore = create<ProjectsState>()(
  temporal(
    persist(
    (set, get) => ({
      projects: seedProjects(),
      pending: {},
      saveProject: (projectId) => set((state) => ({ pending: withoutPending(state.pending, [projectId]) })),
      cancelProject: (projectId) =>
        set((state) => ({
          projects: revertPending(state.projects, state.pending, [projectId]),
          pending: withoutPending(state.pending, [projectId]),
        })),
      createProject: (input) => {
        const project = createProject(input);
        set((state) => ({ projects: [project, ...state.projects] }));
        return project;
      },
      renameProject: (projectId, name) =>
        set((state) => edit(state, projectId, (p) => ({ ...p, name }))),
      setDatabase: (projectId, database) =>
        set((state) => edit(state, projectId, (p) => ({ ...p, database: redactConnection(database) }))),
      setDesignSystem: (projectId, systemId) =>
        set((state) => edit(state, projectId, (p) => ({ ...p, designSystemId: systemId }))),
      deleteProject: (projectId) => {
        set((state) =>
          importersOfProject(state.projects, projectId).length > 0
            ? state
            : {
                projects: state.projects.filter((p) => p.id !== projectId),
                pending: withoutPending(state.pending, [projectId]),
              },
        );
        // A deleted project's saved database connection (and its password) goes with it.
        if (!get().projects.some((p) => p.id === projectId)) void forgetConnection(projectId);
      },
      addImport: (projectId, table) =>
        set((state) => {
          const source = state.projects.find((p) => p.id === table.projectId);
          const target = state.projects.find((p) => p.id === projectId);
          if (!source || !target || !canImport(source.kind, target.kind)) return state;
          if (target.imports?.some((i) => i.projectId === table.projectId && i.entityId === table.entityId)) return state;
          return edit(state, projectId, (p) => ({ ...p, imports: [...(p.imports ?? []), table] }));
        }),
      removeImport: (projectId, table) => {
        const project = get().projects.find((p) => p.id === projectId);
        if (!project) return [];
        const uses = usesOfTable(project, table.entityId);
        if (uses.length > 0) return uses;
        set((state) =>
          edit(state, projectId, (p) => ({
            ...p,
            imports: (p.imports ?? []).filter((i) => !(i.projectId === table.projectId && i.entityId === table.entityId)),
          })),
        );
        return [];
      },
      addServiceImport: (projectId, service) =>
        set((state) => {
          const source = state.projects.find((p) => p.id === service.projectId);
          const target = state.projects.find((p) => p.id === projectId);
          if (!source || !target || source.id === target.id || !canImportService(source.kind, target.kind)) return state;
          if (target.serviceImports?.some((i) => i.projectId === service.projectId && i.serviceId === service.serviceId)) return state;
          return edit(state, projectId, (p) => ({ ...p, serviceImports: [...(p.serviceImports ?? []), service] }));
        }),
      removeServiceImport: (projectId, service) => {
        const project = get().projects.find((p) => p.id === projectId);
        if (!project) return [];
        const uses = usesOfService(project, service.serviceId);
        if (uses.length > 0) return uses;
        set((state) =>
          edit(state, projectId, (p) => ({
            ...p,
            serviceImports: (p.serviceImports ?? []).filter((i) => !(i.projectId === service.projectId && i.serviceId === service.serviceId)),
          })),
        );
        return [];
      },
      addFolder: (projectId, scope, parentId) => {
        const project = get().projects.find((p) => p.id === projectId);
        const added = project && addFolder(project.folders ?? [], scope, parentId);
        if (!added) return null;
        set((state) => edit(state, projectId, (p) => ({ ...p, folders: added.folders })));
        return added.folder;
      },
      renameFolder: (projectId, folderId, name) =>
        set((state) => edit(state, projectId, (p) => ({ ...p, folders: renameFolder(p.folders ?? [], folderId, name) }))),
      deleteFolder: (projectId, folderId) =>
        set((state) =>
          edit(state, projectId, (p) => {
            const next = removeFolder(p.folders ?? [], p.elements, folderId);
            return { ...p, folders: next.folders, elements: next.elements };
          }),
        ),
      moveElement: (projectId, elementId, folderId) =>
        set((state) =>
          edit(state, projectId, (p) => {
            const element = p.elements.find((e) => e.id === elementId);
            const scope = element ? folderScope(element.kind, element.kind === "structure" ? element.layer : undefined) : null;
            return scope ? { ...p, elements: moveElement(p.folders ?? [], p.elements, elementId, folderId, scope) } : p;
          }),
        ),
      addElement: (projectId, kind, variant, folderId) => {
        const project = get().projects.find((p) => p.id === projectId);
        if (!project) return null;
        const created = createElement(kind, project.elements, variant);
        const scope = folderScope(kind, created.kind === "structure" ? created.layer : undefined);
        const inFolder = folderId && scope && (project.folders ?? []).some((f) => f.id === folderId && f.scope === scope);
        const element = inFolder ? { ...created, folderId } : created;
        set((state) => edit(state, projectId, (p) => ({ ...p, elements: [...p.elements, element] })));
        return element;
      },
      renameElement: (projectId, elementId, name) =>
        set((state) =>
          edit(state, projectId, (p) => ({
            ...p,
            elements: p.elements.map((e) => (e.id === elementId ? { ...e, name } : e)),
          })),
        ),
      updateElement: (projectId, elementId, change) =>
        set((state) =>
          edit(state, projectId, (p) => ({
            ...p,
            elements: p.elements.map((e) => (e.id === elementId ? change(e as never) : e)),
          })),
        ),
      deleteElement: (projectId, elementId) =>
        set((state) =>
          importersOfTable(state.projects, projectId, elementId).length > 0
            ? state
            // A screen or block takes its own actions with it, since nothing else can reach them.
            : edit(state, projectId, (p) => ({ ...p, elements: p.elements.filter((e) => e.id !== elementId && !(e.kind === "clientAction" && e.ownerId === elementId)) })),
        ),
    }),
    {
      name: "mawam.projects",
      // 24: an External Service is a flow, so saved ones get Start, a protocol node and End.
      // 25: an External Service says how it signs in, so saved ones start with no authentication.
      // 26: the Invoice example gained the RestfulApi service and a flow to try it in the Debugger.
      // 27: a service has its own inputs, outputs and serialize/deserialize steps, and a call hands it structures.
      // 28: the Invoice example has an API operation that runs the RestfulApi demo from the top.
      // 29: the Invoice example has a service for each protocol and an action that tries them from the browser.
      // 30: add exception handlers to the Invoice API example.
      // 31: fill messages for default Invoice API exception handlers.
      // 32: remove custom messages from repository 5xx exceptions.
      // 33: Repository flows use one automatic 5xx handler.
      // 34: draw the automatic exception path as Exception Handler followed by Raise Exception.
      // 35: align the saved Invoice API repository examples.
      // 36: move named exception settings into each Raise Exception node that uses them.
      // 37: use the Finance role in the Invoice API approval example.
      // 38: the Finance role is a Check Role node in the approval example, not a function in its condition.
      // 39: an Exposed Service says what a caller must present, so saved ones start with no authentication.
      // 40: an Exposed Service keeps no TLS settings, since the reverse proxy ends TLS.
      // 41: the Exception Handler stands on its own at the top, with nothing leading into it.
      // 42: an External Service can send headers and cookies with every call.
      // 43: Roles belong to the server side, so a frontend project keeps none.
      // 44: a Timer can repeat every few seconds, minutes or hours, and skips a run while the last is still going.
      // 45: a Timer is When published, Daily or Custom (cron); a saved Weekly or repeating one becomes cron.
      // 46: Client Actions are flows, a project can import the services of a backend, and the Invoice examples use them.
      // 47: Screens and Blocks have an address, parameters, lifecycle handlers, events and widgets, and own Client Actions.
      // 51: UI Components belong to a Design System, so a project with screens keeps none of its own.
      // 52: the Shared Data project points at the shared PostgreSQL.
      // 50: there is a Design System project to try.
      // 49: the toolbox lists the project's UI Components, so a saved project with screens gets one for each widget.
      version: 52,
      // Older versions stored elements in shapes that no longer match; start over from the seed.
      migrate: (persisted, version) => {
        // Versions up to 22 kept parameters and variables of any type. Now they are structures, which older
        // projects do not have. The saved projects are demo data at this stage, so they are replaced, not patched.
        if (version < 22) return { projects: seedProjects() };
        // Versions 4 and 5 only lacked newer settings, so keep their projects.
        if (version >= 4) {
          const old = persisted as { projects: Project[] };
          const upgraded = upgradeProjects(old.projects, version < 41).map((project) => {
            const current = version < 49 ? withDefaultUiComponents(project) : project;
            return version < 51 && current.kind !== "design" ? { ...current, elements: current.elements.filter((element) => element.kind !== "uiComponent") } : current;
          });
          // A saved set of projects has no Design System until it is given the one to try.
          const hasSystem = upgraded.some((project) => project.kind === "design");
          const withSystem = version < 50 && !hasSystem ? [...upgraded, withDefaultUiComponents(seedDesignSystem(Date.now()))] : upgraded;
          return { projects: version < 52 ? pointSharedDataAtSharedPostgres(withSystem) : withSystem };
        }
        return { projects: seedProjects() };
      },
      // Only saved edits are stored: a project with unsaved edits is written as it was before them.
      partialize: (state) => ({ projects: revertPending(state.projects, state.pending) }),
    },
    ),
    {
      limit: 100,
      partialize: (state) => ({ projects: state.projects }),
      // Group rapid edits (typing, dragging) into one undo step.
      handleSet: (handleSet) => leadingThrottle(handleSet, 500),
    },
  ),
);
