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
  loadConnection: () => Promise<void>;
  disconnect: () => Promise<void>;
  loadProjectStatus: (projectId: string) => Promise<void>;
}

export const useGitHubStore = create<GitHubStoreState>((set) => ({
  connection: null,
  connectionLoading: false,
  connectionError: null,
  projectStatuses: {},
  projectLoading: {},
  projectErrors: {},

  async loadConnection() {
    set({ connectionLoading: true, connectionError: null });
    try {
      const connection = await getGitHubStatusApi();
      set({ connection, connectionLoading: false });
    } catch (err) {
      set({
        connectionLoading: false,
        connectionError: err instanceof Error ? err.message : "Failed to load GitHub status.",
      });
    }
  },

  async disconnect() {
    set({ connectionLoading: true, connectionError: null });
    try {
      await disconnectGitHubApi();
      const connection = await getGitHubStatusApi();
      set({ connection, connectionLoading: false, projectStatuses: {} });
    } catch (err) {
      set({
        connectionLoading: false,
        connectionError: err instanceof Error ? err.message : "Failed to disconnect GitHub.",
      });
    }
  },

  async loadProjectStatus(projectId: string) {
    set((s) => ({
      projectLoading: { ...s.projectLoading, [projectId]: true },
      projectErrors: { ...s.projectErrors, [projectId]: null },
    }));
    try {
      const status = await getProjectGitHubStatusApi(projectId);
      set((s) => ({
        projectStatuses: { ...s.projectStatuses, [projectId]: status },
        projectLoading: { ...s.projectLoading, [projectId]: false },
      }));
    } catch (err) {
      set((s) => ({
        projectLoading: { ...s.projectLoading, [projectId]: false },
        projectErrors: {
          ...s.projectErrors,
          [projectId]: err instanceof Error ? err.message : "Failed to load project GitHub status.",
        },
      }));
    }
  },
}));
