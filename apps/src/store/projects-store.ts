import { create } from "zustand";
import { temporal } from "zundo";
import {
  createProjectRequest,
  deleteProjectRequest,
  fetchProject,
  fetchProjects,
  saveProjectRequest,
  type DeleteProjectResult,
  type ProjectResult,
  type ProjectsResult,
} from "@/adapters/projects-api";
import {
  createElement,
  createProject,
  type ElementVariant,
  type NewProjectInput,
} from "@/domain/factories";
import { type CompileExtras, compileFrontendModel, type ModelSpec } from "@/domain/frontend-model";
import { type BackendModelSpec, compileBackendModel } from "@/domain/backend-model";
import type { ElementKind, ModelElement, TestSuiteElement } from "@/domain/model";
import { entitySchema, projectSchemas, redactConnection, supportsSchemas, validateSchemaName, type DbConnection } from "@/domain/database";
import type { Project, RedisConfig, ServiceImport, TableImport } from "@/domain/project";
import { addFolder, moveElement, moveImport, removeFolder, renameFolder, type ProjectFolder } from "@/domain/folders";
import { folderScope } from "@/domain/tree";
import { canImport, importersOfProject, importersOfTable, usesOfTable } from "@/domain/sharing";
import { canImportService, usesOfService } from "@/domain/service-imports";
import { upgradeProjects } from "@/domain/migrate";
import { revertPending, snapshotProject, withoutPending, type PendingEdits } from "@/domain/pending";
import { leadingThrottle } from "@/lib/throttle";
import {
  applyCatalogSnapshot,
  applyRemoteProjectSnapshot,
  applySaveSuccess,
  clearProjectSyncState,
  highestVersion,
  remoteFailureState,
  withoutKey,
  type ProjectConflict,
} from "./projects-sync";

export type { ProjectConflict };

export type RemoteProjectEvent =
  | { type: "updated"; version: number }
  | { type: "deleted" };

interface ProjectsState {
  projects: Project[];
  /** Projects with edits that are not saved yet, as they were when last saved. Cancel restores them. */
  pending: PendingEdits;
  status: "unknown" | "loading" | "ready" | "error";
  error: string | null;
  saving: readonly string[];
  saveError: Record<string, string>;
  conflicts: Record<string, ProjectConflict | undefined>;
  remoteVersion: Record<string, number | undefined>;
  remoteDeleted: Record<string, boolean | undefined>;
  remoteError: Record<string, string | undefined>;
  catalogError: string | null;
  load: (force?: boolean) => Promise<void>;
  reset: () => void;
  /** Saves the edits of a project to the backend. */
  saveProject: (projectId: string) => Promise<ProjectResult>;
  /** Fetches the latest server version of a single project, replacing only that project and clearing its local conflict/pending state. */
  reloadProject: (projectId: string) => Promise<ProjectResult>;
  /** Fetches the latest server version number and saves local edits on top of it. */
  forceSaveProject: (projectId: string) => Promise<ProjectResult>;
  /** Fetches the latest server version, applying it only when no local draft overlaps it. */
  reconcileRemoteProject: (projectId: string, expectedVersion?: number) => Promise<"synced" | "conflict" | "skipped">;
  /** Applies an incoming SSE project event without clobbering dirty edits or other projects' pending state. */
  handleRemoteProjectEvent: (projectId: string, evt: RemoteProjectEvent) => Promise<"synced" | "conflict" | void>;
  /** Reconciles the authorized project catalog while preserving local drafts and pending edits. */
  reconcileCatalog: () => Promise<ProjectsResult>;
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
  /** `folderId` puts the new element straight into a folder of its section. */
  addElement: (projectId: string, kind: ElementKind, variant?: ElementVariant, folderId?: string, schema?: string) => ModelElement | null;
  addTestSuite: (projectId: string, suite: TestSuiteElement) => TestSuiteElement | null;
  addSchema: (projectId: string, name: string) => string | null;
  renameSchema: (projectId: string, oldName: string, newName: string) => string | null;
  deleteSchema: (projectId: string, name: string) => string[];
  syncSchemas: (projectId: string, discovered: readonly string[]) => void;
  setEntitySchema: (projectId: string, elementId: string, schema: string) => void;
  editProject: (projectId: string, next: (project: Project) => Project) => void;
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
    saveError: withoutKey(state.saveError, projectId),
  };
}

function withoutUndo(apply: () => void) {
  const temporal = useProjectsStore.temporal.getState();
  const wasTracking = temporal.isTracking;
  if (wasTracking) temporal.pause();
  try {
    apply();
  } finally {
    if (wasTracking) useProjectsStore.temporal.getState().resume();
  }
}

let loading: Promise<void> | null = null;
let loadGen = 0;
let catalogSeq = 0;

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
      conflicts: {},
      remoteVersion: {},
      remoteDeleted: {},
      remoteError: {},
      catalogError: null,
      load: (force = false) => {
        if (!force && get().status === "ready") return Promise.resolve();
        if (loading) return loading;
        const gen = ++loadGen;
        catalogSeq++;
        loading = (async () => {
          set({ status: "loading", error: null });
          const result = await fetchProjects();
          if (gen !== loadGen) return;
          if (result.ok) {
            const projects = upgradeProjects(result.projects, false);
            set({
              projects,
              pending: {},
              status: "ready",
              error: null,
              saveError: {},
              conflicts: {},
              remoteVersion: {},
              remoteDeleted: {},
              remoteError: {},
              catalogError: null,
            });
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
        loadGen++;
        catalogSeq++;
        loading = null;
        set({
          projects: [],
          pending: {},
          status: "unknown",
          error: null,
          saving: [],
          saveError: {},
          conflicts: {},
          remoteVersion: {},
          remoteDeleted: {},
          remoteError: {},
          catalogError: null,
        });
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
        const expectedVersion = get().pending[projectId]?.version ?? current.version;
        set((state) => ({
          saving: [...state.saving, projectId],
          saveError: withoutKey(state.saveError, projectId),
        }));
        const result = await saveProjectRequest(current, expectedVersion);
        if (result.ok) catalogSeq++;
        set((state) => {
          const saving = state.saving.filter((id) => id !== projectId);
          if (!result.ok) {
            if (result.conflict) {
              return {
                saving,
                conflicts: {
                  ...state.conflicts,
                  [projectId]: { message: result.message, currentVersion: result.currentVersion },
                },
                saveError: withoutKey(state.saveError, projectId),
              };
            }
            return {
              saving,
              saveError: { ...state.saveError, [projectId]: result.message },
            };
          }
          return {
            saving,
            ...applySaveSuccess(state, projectId, current, result.project),
          };
        });
        return result;
      },
      reloadProject: async (projectId) => {
        const requestProject = get().projects.find((project) => project.id === projectId);
        const result = await fetchProject(projectId);
        if (!result.ok) {
          set((state) => ({
            saveError: { ...state.saveError, [projectId]: result.message },
          }));
          return result;
        }
        set((state) => {
          const exists = state.projects.some((p) => p.id === projectId);
          const current = state.projects.find((project) => project.id === projectId);
          const changedDuringReload = requestProject !== undefined && current !== requestProject && Boolean(state.pending[projectId]);
          const fetchedBehindRemote = state.remoteVersion[projectId] !== undefined && result.project.version !== undefined && state.remoteVersion[projectId]! > result.project.version;
          const fetchedBehindCurrent = current?.version !== undefined && result.project.version !== undefined && current.version > result.project.version;
          const localBaseVersion = state.pending[projectId]?.version ?? current?.version;
          const candidateRemoteVersion = highestVersion(state.remoteVersion[projectId], result.project.version);
          const usefulRemoteVersion = candidateRemoteVersion !== undefined && localBaseVersion !== undefined && candidateRemoteVersion > localBaseVersion
            ? candidateRemoteVersion
            : undefined;
          if (requestProject !== undefined && !current) {
            return {
              projects: state.projects,
              pending: withoutPending(state.pending, [projectId]),
              ...clearProjectSyncState(state, projectId),
            };
          }
          if (changedDuringReload || fetchedBehindRemote || fetchedBehindCurrent) {
            return {
              projects: state.projects,
              // A reload does not merge the fetched model into the user's edits, so it cannot
              // advance the saved base used by the next If-Match write.
              pending: state.pending,
              remoteVersion: usefulRemoteVersion === undefined
                ? withoutKey(state.remoteVersion, projectId)
                : { ...state.remoteVersion, [projectId]: usefulRemoteVersion },
            };
          }
          return {
            projects: exists
              ? state.projects.map((p) => (p.id === projectId ? result.project : p))
              : [result.project, ...state.projects],
            pending: withoutPending(state.pending, [projectId]),
            ...clearProjectSyncState(state, projectId),
          };
        });
        return result;
      },
      forceSaveProject: async (projectId) => {
        if (get().saving.includes(projectId)) {
          return { ok: false, message: "Save is already in progress." };
        }
        const current = get().projects.find((p) => p.id === projectId);
        if (!current) {
          return { ok: false, message: "Project not found." };
        }
        set((state) => ({
          saving: [...state.saving, projectId],
          saveError: withoutKey(state.saveError, projectId),
        }));
        const latest = await fetchProject(projectId);
        if (!latest.ok) {
          set((state) => ({
            saving: state.saving.filter((id) => id !== projectId),
            saveError: { ...state.saveError, [projectId]: latest.message },
          }));
          return latest;
        }
        const currentAfterFetch = get().projects.find((project) => project.id === projectId);
        if (!currentAfterFetch) {
          set((state) => ({ saving: state.saving.filter((id) => id !== projectId) }));
          return { ok: false, message: "Project not found." };
        }
        const result = await saveProjectRequest(currentAfterFetch, latest.project.version);
        if (result.ok) catalogSeq++;
        set((state) => {
          const saving = state.saving.filter((id) => id !== projectId);
          if (!result.ok) {
            if (result.conflict) {
              return {
                saving,
                conflicts: {
                  ...state.conflicts,
                  [projectId]: { message: result.message, currentVersion: result.currentVersion },
                },
                saveError: withoutKey(state.saveError, projectId),
              };
            }
            return {
              saving,
              saveError: { ...state.saveError, [projectId]: result.message },
            };
          }
          return {
            saving,
            ...applySaveSuccess(state, projectId, currentAfterFetch, result.project),
          };
        });
        return result;
      },
      reconcileRemoteProject: async (projectId, expectedVersion) => {
        const current = get().projects.find((project) => project.id === projectId);
        if (!current) return "skipped";
        const result = await fetchProject(projectId);
        if (!result.ok) {
          withoutUndo(() => set((state) => remoteFailureState(state, projectId, result.message)));
          throw new Error(result.message);
        }
        const { next, outcome } = applyRemoteProjectSnapshot(get(), projectId, result.project, expectedVersion);
        if (outcome === "behind") {
          const message = "The latest project revision is not available yet.";
          withoutUndo(() => set((state) => remoteFailureState(state, projectId, message)));
          throw new Error(message);
        }
        withoutUndo(() => set(next));
        return outcome === "conflict" ? "conflict" : "synced";
      },
      handleRemoteProjectEvent: async (projectId, evt) => {
        if (evt.type === "deleted") {
          withoutUndo(() => set((state) => ({
            remoteDeleted: { ...state.remoteDeleted, [projectId]: true },
          })));
          return "conflict";
        }
        const stateAtStart = get();
        const current = stateAtStart.projects.find((project) => project.id === projectId);
        if (!current) return "synced";
        const localVersion = stateAtStart.pending[projectId]?.version ?? current.version ?? 0;
        const dirty =
          Boolean(stateAtStart.pending[projectId]) ||
          stateAtStart.saving.includes(projectId) ||
          Boolean(stateAtStart.conflicts[projectId]);
        const hadError = Boolean(stateAtStart.remoteError[projectId]);
        if (evt.version <= localVersion && !hadError) {
          return stateAtStart.conflicts[projectId] ? "conflict" : "synced";
        }
        if (dirty && evt.version > localVersion) {
          withoutUndo(() => set((state) => ({
            remoteVersion: {
              ...state.remoteVersion,
              [projectId]: highestVersion(state.remoteVersion[projectId], evt.version),
            },
            saveError: withoutKey(state.saveError, projectId),
            remoteError: withoutKey(state.remoteError, projectId),
          })));
          return "conflict";
        }
        let result = await fetchProject(projectId);
        if (result.ok) {
          const fetchedVersion = result.project.version;
          if (fetchedVersion !== undefined && fetchedVersion < evt.version) {
            result = await fetchProject(projectId);
          }
        }
        if (!result.ok) {
          withoutUndo(() => set((state) => remoteFailureState(state, projectId, result.message)));
          throw new Error(result.message);
        }
        const { next, outcome } = applyRemoteProjectSnapshot(get(), projectId, result.project, evt.version);
        if (outcome === "behind") {
          const message = `The server reported version v${evt.version}, but that revision could not be loaded yet.`;
          withoutUndo(() => set((state) => remoteFailureState(state, projectId, message)));
          throw new Error(message);
        }
        withoutUndo(() => set(next));
        return outcome === "conflict" ? "conflict" : "synced";
      },
      reconcileCatalog: async () => {
        const seq = ++catalogSeq;
        const result = await fetchProjects();
        if (seq !== catalogSeq) return { ok: true, projects: get().projects };
        if (!result.ok) {
          withoutUndo(() => set({ catalogError: result.message }));
          return result;
        }
        const next = applyCatalogSnapshot(get(), result.projects);
        withoutUndo(() => set(next));
        return { ok: true, projects: get().projects };
      },
      cancelProject: (projectId) =>
        set((state) => ({
          projects: revertPending(state.projects, state.pending, [projectId]),
          pending: withoutPending(state.pending, [projectId]),
          saveError: withoutKey(state.saveError, projectId),
          conflicts: withoutKey(state.conflicts, projectId),
        })),
      createProject: async (input) => {
        const draft = createProject(input);
        const result = await createProjectRequest(draft);
        if (result.ok) {
          catalogSeq++;
          set((state) => ({ projects: [result.project, ...state.projects] }));
        }
        return result;
      },
      renameProjectImmediately: async (projectId, name) => {
        const current = get().projects.find((p) => p.id === projectId);
        if (!current) return { ok: false, message: "Project not found." };
        const trimmed = name.trim();
        const updated: Project = { ...current, name: trimmed, updatedAt: Date.now() };
        const expectedVersion = get().pending[projectId]?.version ?? current.version;
        if (get().saving.includes(projectId)) return { ok: false, message: "Save is already in progress." };
        set((state) => ({ saving: [...state.saving, projectId], saveError: withoutKey(state.saveError, projectId) }));
        const result = await saveProjectRequest(updated, expectedVersion);
        if (result.ok) {
          catalogSeq++;
          set((state) => ({
            saving: state.saving.filter((id) => id !== projectId),
            ...applySaveSuccess(state, projectId, current, result.project, updated),
          }));
        } else if (result.conflict) {
          set((state) => ({
            saving: state.saving.filter((id) => id !== projectId),
            conflicts: {
              ...state.conflicts,
              [projectId]: { message: result.message, currentVersion: result.currentVersion },
            },
            saveError: withoutKey(state.saveError, projectId),
          }));
        } else {
          set((state) => ({
            saving: state.saving.filter((id) => id !== projectId),
            saveError: { ...state.saveError, [projectId]: result.message },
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
          catalogSeq++;
          set((state) => ({
            projects: state.projects.filter((p) => p.id !== projectId),
            pending: withoutPending(state.pending, [projectId]),
            ...clearProjectSyncState(state, projectId),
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
      editProject: (projectId, next) =>
        set((state) => edit(state, projectId, next)),
      replaceProject: (project) =>
        set((state) => ({
          projects: state.projects.map((p) => (p.id === project.id ? project : p)),
          pending: withoutPending(state.pending, [project.id]),
          ...clearProjectSyncState(state, project.id),
        })),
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
