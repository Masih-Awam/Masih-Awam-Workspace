import { create } from "zustand";
import { temporal } from "zundo";
import {
  createProjectRequest,
  deleteProjectRequest,
  fetchProjects,
  saveProjectRequest,
  type DeleteProjectResult,
  type ProjectResult,
} from "@/adapters/projects-api";
import {
  createElement,
  createProject,
  type ElementVariant,
  type NewProjectInput,
} from "@/domain/factories";
import { type CompileExtras, compileFrontendModel, type ModelSpec } from "@/domain/frontend-model";
import { type BackendModelSpec, compileBackendModel } from "@/domain/backend-model";
import type { ElementKind, ModelElement, ScreenElement, TestSuiteElement } from "@/domain/model";
import { createId } from "@/domain/ids";
import { sanitizeScreenName } from "@/domain/assistant";
import { newScreen, routeFor } from "@/domain/ui";
import { entitySchema, projectSchemas, redactConnection, supportsSchemas, validateSchemaName, type DbConnection } from "@/domain/database";
import type { Project, RedisConfig, ServiceImport, TableImport } from "@/domain/project";
import { addFolder, moveElement, moveImport, removeFolder, renameFolder, type ProjectFolder } from "@/domain/folders";
import { folderScope } from "@/domain/tree";
import { canImport, importersOfProject, importersOfTable, usesOfTable } from "@/domain/sharing";
import { canImportService, usesOfService } from "@/domain/service-imports";
import { upgradeProjects } from "@/domain/migrate";
import { revertPending, snapshotProject, withoutPending, type PendingEdits } from "@/domain/pending";
import { leadingThrottle } from "@/lib/throttle";

interface ProjectsState {
  projects: Project[];
  /** Projects with edits that are not saved yet, as they were when last saved. Cancel restores them. */
  pending: PendingEdits;
  status: "unknown" | "loading" | "ready" | "error";
  error: string | null;
  saving: readonly string[];
  saveError: Record<string, string>;
  load: (force?: boolean) => Promise<void>;
  reset: () => void;
  /** Saves the edits of a project to the backend. */
  saveProject: (projectId: string) => Promise<ProjectResult>;
  /** Puts a project back the way it was when last saved. */
  cancelProject: (projectId: string) => void;
  createProject: (input: NewProjectInput) => Promise<ProjectResult>;
  renameProjectImmediately: (projectId: string, name: string) => Promise<ProjectResult>;
  renameProject: (projectId: string, name: string) => void;
  setDatabase: (projectId: string, database: DbConnection) => void;
  setRedis: (projectId: string, redis: RedisConfig | undefined) => void;
  /** The Design System a Frontend or Full-stack project uses, or none. */
  setDesignSystem: (projectId: string, systemId: string | undefined) => void;
  /** Does nothing while another project imports tables of this one. */
  deleteProject: (projectId: string) => Promise<DeleteProjectResult>;
  addImport: (projectId: string, table: TableImport) => void;
  /** Returns where the table is still used and keeps the import in that case. */
  removeImport: (projectId: string, table: TableImport) => string[];
  addServiceImport: (projectId: string, service: ServiceImport) => void;
  /** Returns where the service is still called and keeps the import in that case. */
  removeServiceImport: (projectId: string, service: ServiceImport) => string[];
  addUiuxImport: (projectId: string, refProjectId: string) => void;
  removeUiuxImport: (projectId: string, refProjectId: string) => void;
  /** `folderId` puts the new element straight into a folder of its section. */
  addElement: (projectId: string, kind: ElementKind, variant?: ElementVariant, folderId?: string, schema?: string) => ModelElement | null;
  addTestSuite: (projectId: string, suite: TestSuiteElement) => TestSuiteElement | null;
  addSchema: (projectId: string, name: string) => string | null;
  renameSchema: (projectId: string, oldName: string, newName: string) => string | null;
  deleteSchema: (projectId: string, name: string) => string[];
  syncSchemas: (projectId: string, discovered: readonly string[]) => void;
  setEntitySchema: (projectId: string, elementId: string, schema: string) => void;
  replaceProject: (project: Project) => void;
  /** Returns null when the folder would sit more than two levels deep. */
  addFolder: (projectId: string, scope: string, parentId?: string) => ProjectFolder | null;
  renameFolder: (projectId: string, folderId: string, name: string) => void;
  /** What was inside moves up one level. Elements are never deleted with a folder. */
  deleteFolder: (projectId: string, folderId: string) => void;
  /** `folderId` undefined moves it to the top level of its section. */
  moveElement: (projectId: string, elementId: string, folderId?: string) => void;
  /** `folderId` undefined moves an imported table to the top level of Imported Tables. */
  moveImport: (projectId: string, table: TableImport, folderId?: string) => void;
  renameElement: (projectId: string, elementId: string, name: string) => void;
  /** Does nothing while another project imports the table. */
  deleteElement: (projectId: string, elementId: string) => void;
  /** The caller must pass a change that matches the element's kind. */
  updateElement: <T extends ModelElement>(
    projectId: string,
    elementId: string,
    change: (element: T) => T,
  ) => void;
  /** Inserts or updates UI/UX screens in a project from assistant-generated `<screen>` blocks and optionally the shared App Shell. */
  upsertUiuxScreens: (
    projectId: string,
    screens: readonly { name: string; route: string; html: string; shell?: "app" }[],
    uiuxShell?: string | null,
  ) => ScreenElement[];
  /** Updates the shared HTML5 App Shell for a UI/UX project. */
  setUiuxShell: (projectId: string, uiuxShell: string) => void;
  /** Builds a Frontend project's structures, variables, blocks, actions and screens from an assistant's model; returns what it could not build. */
  applyFrontendModel: (projectId: string, spec: ModelSpec, extras?: CompileExtras) => string[];
  /** Builds a Backend project's entities, structures, roles, actions, services and timers from an assistant's model; returns what it could not build. */
  applyBackendModel: (projectId: string, spec: BackendModelSpec) => string[];
  /** Commits a pre-compiled and validated project candidate in one atomic store update without recompiling. */
  commitCompiledProject: (
    projectId: string,
    compiled: {
      elements: ModelElement[];
      folders: ProjectFolder[];
      fontStylesheets?: readonly string[];
      prototypeCss?: string;
      motionScript?: string;
    },
  ) => void;
  /** Remembers the Google Fonts stylesheets the project's classes name fonts from. */
  addFontStylesheets: (projectId: string, urls: readonly string[]) => void;
  /** Stores the linked UI/UX prototype's stylesheet CSS so generated React apps render 1:1. */
  setPrototypeCss: (projectId: string, css: string) => void;
  /** Stores GSAP / Three.js page choreography script executed in 1-Click Publish React builds. */
  setMotionScript: (projectId: string, script: string) => void;
}

function withoutSaveError(errors: Record<string, string>, projectId: string): Record<string, string> {
  if (!(projectId in errors)) return errors;
  return Object.fromEntries(Object.entries(errors).filter(([id]) => id !== projectId));
}

/** Applies an edit to one project and remembers its saved state, so the edit can be cancelled. */
function edit(
  state: ProjectsState,
  projectId: string,
  change: (project: Project) => Project,
): Pick<ProjectsState, "projects" | "pending" | "saveError"> {
  return {
    pending: snapshotProject(state.pending, state.projects, projectId),
    projects: state.projects.map((project) =>
      project.id === projectId ? { ...change(project), updatedAt: Date.now() } : project,
    ),
    saveError: withoutSaveError(state.saveError, projectId),
  };
}

let loading: Promise<void> | null = null;

// Nothing here is persisted in browser storage: the backend is the source of truth for projects.
export const useProjectsStore = create<ProjectsState>()(
  temporal(
    (set, get) => ({
      projects: [],
      pending: {},
      status: "unknown",
      error: null,
      saving: [],
      saveError: {},
      load: (force = false) => {
        if (!force && get().status === "ready") return Promise.resolve();
        loading ??= (async () => {
          set({ status: "loading", error: null });
          const result = await fetchProjects();
          if (result.ok) {
            const projects = upgradeProjects(result.projects, false);
            set({ projects, pending: {}, status: "ready", error: null, saveError: {} });
            useProjectsStore.temporal.getState().clear();
          } else {
            set({ status: "error", error: result.message });
          }
        })().finally(() => {
          loading = null;
        });
        return loading;
      },
      reset: () => {
        set({ projects: [], pending: {}, status: "unknown", error: null, saving: [], saveError: {} });
        useProjectsStore.temporal.getState().clear();
      },
      saveProject: async (projectId) => {
        if (get().saving.includes(projectId)) {
          return { ok: false, message: "Save is already in progress." };
        }
        const current = get().projects.find((p) => p.id === projectId);
        if (!current) {
          return { ok: false, message: "Project not found." };
        }
        set((state) => ({
          saving: [...state.saving, projectId],
          saveError: withoutSaveError(state.saveError, projectId),
        }));
        const result = await saveProjectRequest(current);
        set((state) => {
          const saving = state.saving.filter((id) => id !== projectId);
          if (!result.ok) {
            return {
              saving,
              saveError: { ...state.saveError, [projectId]: result.message },
            };
          }
          return {
            saving,
            projects: state.projects.map((p) => (p.id === projectId ? result.project : p)),
            pending: withoutPending(state.pending, [projectId]),
          };
        });
        return result;
      },
      cancelProject: (projectId) =>
        set((state) => ({
          projects: revertPending(state.projects, state.pending, [projectId]),
          pending: withoutPending(state.pending, [projectId]),
          saveError: withoutSaveError(state.saveError, projectId),
        })),
      createProject: async (input) => {
        const draft = createProject(input);
        const result = await createProjectRequest(draft);
        if (result.ok) {
          set((state) => ({ projects: [result.project, ...state.projects] }));
        }
        return result;
      },
      renameProjectImmediately: async (projectId, name) => {
        const current = get().projects.find((p) => p.id === projectId);
        if (!current) return { ok: false, message: "Project not found." };
        const trimmed = name.trim();
        const updated: Project = { ...current, name: trimmed, updatedAt: Date.now() };
        const result = await saveProjectRequest(updated);
        if (result.ok) {
          set((state) => ({
            projects: state.projects.map((p) => (p.id === projectId ? result.project : p)),
            pending: withoutPending(state.pending, [projectId]),
          }));
        }
        return result;
      },
      renameProject: (projectId, name) =>
        set((state) => edit(state, projectId, (p) => ({ ...p, name }))),
      setDatabase: (projectId, database) =>
        set((state) => edit(state, projectId, (p) => ({ ...p, database: redactConnection(database) }))),
      setRedis: (projectId, redis) =>
        set((state) =>
          edit(state, projectId, (p) => ({
            ...p,
            redis: redis?.enabled
              ? { enabled: true, host: redis.host?.trim() || "redis", port: redis.port ?? 6379 }
              : undefined,
          })),
        ),
      setDesignSystem: (projectId, systemId) =>
        set((state) => edit(state, projectId, (p) => ({ ...p, designSystemId: systemId }))),
      deleteProject: async (projectId) => {
        if (importersOfProject(get().projects, projectId).length > 0) {
          return { ok: false, message: "Other projects still import tables from this project." };
        }
        const result = await deleteProjectRequest(projectId);
        if (result.ok) {
          set((state) => ({
            projects: state.projects.filter((p) => p.id !== projectId),
            pending: withoutPending(state.pending, [projectId]),
          }));
        }
        return result;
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
      addUiuxImport: (projectId, refProjectId) =>
        set((state) => {
          const source = state.projects.find((p) => p.id === refProjectId);
          const target = state.projects.find((p) => p.id === projectId);
          if (!source || !target || source.kind !== "uiux" || (target.kind !== "frontend" && target.kind !== "fullstack")) return state;
          if (target.uiuxImports?.some((i) => i.projectId === refProjectId)) return state;
          return edit(state, projectId, (p) => ({ ...p, uiuxImports: [...(p.uiuxImports ?? []), { projectId: refProjectId }] }));
        }),
      removeUiuxImport: (projectId, refProjectId) =>
        set((state) => edit(state, projectId, (p) => ({
          ...p,
          uiuxImports: (p.uiuxImports ?? []).filter((i) => i.projectId !== refProjectId),
        }))),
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
            const next = removeFolder(p.folders ?? [], p.elements, folderId, p.imports);
            return {
              ...p,
              folders: next.folders,
              elements: next.elements,
              ...(p.imports ? { imports: next.imports } : {}),
            };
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
      moveImport: (projectId, table, folderId) =>
        set((state) =>
          edit(state, projectId, (p) => ({
            ...p,
            imports: moveImport(p.folders ?? [], p.imports ?? [], table, folderId),
          })),
        ),
      addElement: (projectId, kind, variant, folderId, schema) => {
        const project = get().projects.find((p) => p.id === projectId);
        if (!project) return null;
        const created = createElement(kind, project.elements, variant);
        const scope = folderScope(kind, created.kind === "structure" ? created.layer : undefined);
        const inFolder = folderId && scope && (project.folders ?? []).some((f) => f.id === folderId && f.scope === scope);
        let element = inFolder ? { ...created, folderId } : created;
        if (element.kind === "entity" && supportsSchemas(project)) {
          element = { ...element, schema: schema?.trim() || projectSchemas(project)[0] || "public" };
        }
        set((state) => edit(state, projectId, (p) => ({ ...p, elements: [...p.elements, element] })));
        return element;
      },
      addTestSuite: (projectId, suite) => {
        const project = get().projects.find((p) => p.id === projectId);
        if (!project) return null;
        set((state) => edit(state, projectId, (p) => ({ ...p, elements: [...p.elements, suite] })));
        return suite;
      },
      addSchema: (projectId, name) => {
        const project = get().projects.find((p) => p.id === projectId);
        if (!project || !supportsSchemas(project)) return "This project does not support schemas.";
        const existing = projectSchemas(project);
        const problem = validateSchemaName(name, existing);
        if (problem) return problem;
        const trimmed = name.trim();
        set((state) =>
          edit(state, projectId, (p) => ({
            ...p,
            schemas: [...projectSchemas(p), trimmed],
          })),
        );
        return null;
      },
      renameSchema: (projectId, oldName, newName) => {
        if (oldName === "public") return "The public schema cannot be renamed.";
        const project = get().projects.find((p) => p.id === projectId);
        if (!project || !supportsSchemas(project)) return "This project does not support schemas.";
        const existing = projectSchemas(project).filter((s) => s !== oldName);
        const problem = validateSchemaName(newName, existing);
        if (problem) return problem;
        const trimmed = newName.trim();
        set((state) =>
          edit(state, projectId, (p) => ({
            ...p,
            schemas: projectSchemas(p).map((s) => (s === oldName ? trimmed : s)),
            elements: p.elements.map((e) =>
              e.kind === "entity" && entitySchema(e, p) === oldName ? { ...e, schema: trimmed } : e,
            ),
          })),
        );
        return null;
      },
      deleteSchema: (projectId, name) => {
        const project = get().projects.find((p) => p.id === projectId);
        if (!project) return [];
        const tablesInSchema = project.elements.filter(
          (e) => e.kind === "entity" && entitySchema(e, project) === name,
        );
        const usedBy = new Set<string>();
        for (const table of tablesInSchema) {
          for (const importer of importersOfTable(get().projects, projectId, table.id)) {
            usedBy.add(importer.name);
          }
        }
        if (usedBy.size > 0) return [...usedBy];
        const removedIds = new Set(tablesInSchema.map((t) => t.id));
        set((state) =>
          edit(state, projectId, (p) => ({
            ...p,
            schemas: projectSchemas(p).filter((s) => s !== name),
            elements: p.elements.filter((e) => !removedIds.has(e.id)),
          })),
        );
        return [];
      },
      syncSchemas: (projectId, discovered) => {
        const project = get().projects.find((p) => p.id === projectId);
        if (!project || !supportsSchemas(project)) return;
        const current = projectSchemas(project);
        const merged = [...current];
        for (const s of discovered) {
          const trimmed = s.trim();
          if (trimmed && !merged.some((item) => item.toLowerCase() === trimmed.toLowerCase())) {
            merged.push(trimmed);
          }
        }
        if (merged.length === current.length) return;
        set((state) => edit(state, projectId, (p) => ({ ...p, schemas: merged })));
      },
      setEntitySchema: (projectId, elementId, schema) =>
        set((state) =>
          edit(state, projectId, (p) => ({
            ...p,
            schemas: projectSchemas(p).includes(schema) ? projectSchemas(p) : [...projectSchemas(p), schema],
            elements: p.elements.map((e) => (e.id === elementId && e.kind === "entity" ? { ...e, schema } : e)),
          })),
        ),
      replaceProject: (project) =>
        set((state) => ({
          projects: state.projects.map((p) => (p.id === project.id ? project : p)),
          pending: withoutPending(state.pending, [project.id]),
          saveError: withoutSaveError(state.saveError, project.id),
        })),
      upsertUiuxScreens: (projectId, screens, uiuxShell) => {
        const project = get().projects.find((p) => p.id === projectId);
        const nextShell = uiuxShell?.trim() || undefined;
        if (!project || (screens.length === 0 && !nextShell)) return [];
        const elements = [...project.elements];
        const applied: ScreenElement[] = [];
        for (const s of screens) {
          const name = sanitizeScreenName(s.name, "Screen");
          const route = s.route.trim().startsWith("/") ? s.route.trim() : routeFor(name);
          const idx = elements.findIndex(
            (e): e is ScreenElement =>
              e.kind === "screen" &&
              (e.route.toLowerCase() === route.toLowerCase() || e.name.toLowerCase() === name.toLowerCase()),
          );
          if (idx >= 0) {
            const prev = elements[idx] as ScreenElement;
            const updated: ScreenElement = { ...prev, name, route, html: s.html, shell: s.shell };
            elements[idx] = updated;
            applied.push(updated);
          } else {
            const created: ScreenElement = {
              ...newScreen(createId(), name),
              route,
              html: s.html,
              ...(s.shell ? { shell: s.shell } : {}),
            };
            elements.push(created);
            applied.push(created);
          }
        }
        set((state) =>
          edit(state, projectId, (p) => ({
            ...p,
            elements,
            ...(nextShell ? { uiuxShell: nextShell } : {}),
          })),
        );
        return applied;
      },
      setUiuxShell: (projectId, uiuxShell) =>
        set((state) => edit(state, projectId, (p) => ({ ...p, uiuxShell }))),
      applyFrontendModel: (projectId, spec, extras) => {
        const project = get().projects.find((p) => p.id === projectId);
        if (!project) return [];
        const { elements, folders, problems } = compileFrontendModel(spec, project, extras);
        set((state) => edit(state, projectId, (p) => ({ ...p, elements, folders })));
        return problems;
      },
      applyBackendModel: (projectId, spec) => {
        const project = get().projects.find((p) => p.id === projectId);
        if (!project) return [];
        const { elements, folders, problems } = compileBackendModel(spec, project);
        set((state) => edit(state, projectId, (p) => ({ ...p, elements, folders })));
        return problems;
      },
      commitCompiledProject: (projectId, compiled) => {
        set((state) =>
          edit(state, projectId, (p) => ({
            ...p,
            elements: compiled.elements,
            folders: compiled.folders,
            ...(compiled.fontStylesheets && compiled.fontStylesheets.length > 0
              ? { fontStylesheets: [...new Set([...(p.fontStylesheets ?? []), ...compiled.fontStylesheets])].slice(0, 4) }
              : {}),
            ...(compiled.prototypeCss !== undefined ? { prototypeCss: compiled.prototypeCss || undefined } : {}),
            ...(compiled.motionScript !== undefined ? { motionScript: compiled.motionScript || undefined } : {}),
          })),
        );
      },
      addFontStylesheets: (projectId, urls) => {
        if (urls.length === 0) return;
        set((state) =>
          edit(state, projectId, (p) => ({ ...p, fontStylesheets: [...new Set([...(p.fontStylesheets ?? []), ...urls])].slice(0, 4) })),
        );
      },
      setPrototypeCss: (projectId, css) => {
        set((state) => edit(state, projectId, (p) => ({ ...p, prototypeCss: css || undefined })));
      },
      setMotionScript: (projectId, script) => {
        set((state) => edit(state, projectId, (p) => ({ ...p, motionScript: script || undefined })));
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
      limit: 100,
      partialize: (state) => ({ projects: state.projects }),
      // Group rapid edits (typing, dragging) into one undo step.
      handleSet: (handleSet) => leadingThrottle(handleSet, 500),
    },
  ),
);
