import { create } from "zustand";
import { disconnectGitHubApi, getGitHubStatusApi, getProjectGitHubStatusApi } from "@/adapters/github-api";
import type { GitHubConnectionStatus, GitHubProjectStatus } from "@/domain/github";

interface GitHubStoreState {
  connection: GitHubConnectionStatus | null;
  connectionLoading: boolean;
  connectionError: string | null;
  projectStatuses: Record<string, GitHubProjectStatus>;
  projectLoading: Record<string, boolean>;
  projectErrors: Record<string, string | null>;
  loadConnection: (force?: boolean) => Promise<void>;
  disconnect: () => Promise<void>;
  loadProjectStatus: (projectId: string, force?: boolean) => Promise<void>;
  invalidate: () => void;
}

let connectionInFlight: Promise<void> | null = null;
let connectionController: AbortController | null = null;
let connectionGen = 0;

const projectInFlight = new Map<string, Promise<void>>();
const projectControllers = new Map<string, AbortController>();
const projectGens = new Map<string, number>();

export const useGitHubStore = create<GitHubStoreState>((set, get) => ({
  connection: null,
  connectionLoading: false,
  connectionError: null,
  projectStatuses: {},
  projectLoading: {},
  projectErrors: {},

  async loadConnection(force = false) {
    if (!force && connectionInFlight) return connectionInFlight;
    if (force) {
      connectionController?.abort();
      connectionController = null;
    }
    const gen = ++connectionGen;
    const ac = new AbortController();
    connectionController = ac;
    set({ connectionLoading: true, connectionError: null });

    let task: Promise<void> | null = null;
    task = (async () => {
      try {
        const connection = await getGitHubStatusApi(ac.signal);
        if (ac.signal.aborted || gen !== connectionGen) return;
        set({ connection, connectionLoading: false, connectionError: null });
      } catch (err) {
        if (ac.signal.aborted || gen !== connectionGen) return;
        set({
          connectionLoading: false,
          connectionError: err instanceof Error ? err.message : "Failed to load GitHub status.",
        });
      } finally {
        if (connectionController === ac) connectionController = null;
        if (connectionInFlight === task) connectionInFlight = null;
      }
    })();

    connectionInFlight = task;
    return task;
  },

  async disconnect() {
    const gen = ++connectionGen;
    connectionController?.abort();
    const ac = new AbortController();
    connectionController = ac;
    connectionInFlight = null;
    for (const [id, projAc] of projectControllers.entries()) {
      projAc.abort();
      projectControllers.delete(id);
      projectGens.set(id, (projectGens.get(id) ?? 0) + 1);
    }
    projectInFlight.clear();

    set({
      connectionLoading: true,
      connectionError: null,
      projectStatuses: {},
      projectLoading: {},
      projectErrors: {},
    });
    try {
      await disconnectGitHubApi();
      if (ac.signal.aborted || gen !== connectionGen) return;
      const connection = await getGitHubStatusApi(ac.signal);
      if (ac.signal.aborted || gen !== connectionGen) return;
      set({
        connection,
        connectionLoading: false,
        connectionError: null,
        projectStatuses: {},
        projectLoading: {},
        projectErrors: {},
      });
    } catch (err) {
      if (ac.signal.aborted || gen !== connectionGen) return;
      set({
        connectionLoading: false,
        connectionError: err instanceof Error ? err.message : "Failed to disconnect GitHub.",
      });
    } finally {
      if (connectionController === ac) connectionController = null;
    }
  },

  async loadProjectStatus(projectId: string, force = false) {
    if (!projectId) return;
    const existing = projectInFlight.get(projectId);
    if (!force && existing) return existing;
    if (force) {
      projectControllers.get(projectId)?.abort();
    }
    const gen = (projectGens.get(projectId) ?? 0) + 1;
    projectGens.set(projectId, gen);
    const ac = new AbortController();
    projectControllers.set(projectId, ac);

    set((s) => ({
      projectLoading: { ...s.projectLoading, [projectId]: true },
      projectErrors: { ...s.projectErrors, [projectId]: null },
    }));

    let task: Promise<void> | null = null;
    task = (async () => {
      try {
        const status = await getProjectGitHubStatusApi(projectId, ac.signal);
        if (ac.signal.aborted || projectGens.get(projectId) !== gen) return;
        const prevConn = get().connection;
        set((s) => ({
          connection: prevConn ?? status.connection,
          projectStatuses: { ...s.projectStatuses, [projectId]: status },
          projectLoading: { ...s.projectLoading, [projectId]: false },
        }));
      } catch (err) {
        if (ac.signal.aborted || projectGens.get(projectId) !== gen) return;
        set((s) => ({
          projectLoading: { ...s.projectLoading, [projectId]: false },
          projectErrors: {
            ...s.projectErrors,
            [projectId]: err instanceof Error ? err.message : "Failed to load project GitHub status.",
          },
        }));
      } finally {
        if (projectControllers.get(projectId) === ac) projectControllers.delete(projectId);
        if (projectInFlight.get(projectId) === task) projectInFlight.delete(projectId);
        if (projectGens.get(projectId) === gen && get().projectLoading[projectId]) {
          set((s) => ({ projectLoading: { ...s.projectLoading, [projectId]: false } }));
        }
      }
    })();

    projectInFlight.set(projectId, task);
    return task;
  },

  invalidate() {
    connectionGen++;
    connectionController?.abort();
    connectionController = null;
    connectionInFlight = null;
    for (const [id, ac] of projectControllers.entries()) {
      ac.abort();
      projectControllers.delete(id);
      projectGens.set(id, (projectGens.get(id) ?? 0) + 1);
    }
    projectInFlight.clear();
    set({
      connection: null,
      connectionLoading: false,
      connectionError: null,
      projectStatuses: {},
      projectLoading: {},
      projectErrors: {},
    });
  },
}));
