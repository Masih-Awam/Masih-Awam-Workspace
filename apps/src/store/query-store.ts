import { create } from "zustand";
import {
  clearQueryHistoryApi,
  executeQueryApi,
  fetchQueryHistoryApi,
  type ExecuteQueryCallResult,
} from "@/adapters/query-api";
import type { QueryExecutionResult, QueryHistoryEntry } from "@/domain/sql-query";

interface QueryState {
  results: Record<string, QueryExecutionResult>;
  running: Record<string, boolean>;
  historyProjectId: string | null;
  history: QueryHistoryEntry[];
  historyLoading: boolean;
  historyError: string | null;
  runQuery: (
    tabKey: string,
    projectId: string,
    payload: {
      sql: string;
      schema?: string;
      readOnly: boolean;
      maxRows: number;
      confirmDestructive: boolean;
    },
  ) => Promise<ExecuteQueryCallResult>;
  loadHistory: (projectId: string) => Promise<void>;
  clearHistory: (projectId: string) => Promise<boolean>;
  reset: () => void;
}

let historySeq = 0;

export const useQueryStore = create<QueryState>()((set) => ({
  results: {},
  running: {},
  historyProjectId: null,
  history: [],
  historyLoading: false,
  historyError: null,
  runQuery: async (tabKey, projectId, payload) => {
    set((state) => ({ running: { ...state.running, [tabKey]: true } }));
    const res = await executeQueryApi(projectId, payload);
    set((state) => {
      const nextRunning = { ...state.running, [tabKey]: false };
      if (!res.ok) {
        if (res.confirmationRequired) {
          return { running: nextRunning };
        }
        return {
          running: nextRunning,
          results: {
            ...state.results,
            [tabKey]: {
              ok: false,
              message: res.message,
              columns: [],
              rows: [],
              rowsAffected: 0,
              truncated: false,
              durationMs: 0,
              commandTag: "",
            },
          },
        };
      }
      const nextHistory =
        res.result.history && state.historyProjectId === projectId
          ? [res.result.history, ...state.history.filter((h) => h.id !== res.result.history?.id)].slice(0, 200)
          : state.history;
      return {
        running: nextRunning,
        results: { ...state.results, [tabKey]: res.result },
        history: nextHistory,
      };
    });
    return res;
  },
  loadHistory: async (projectId) => {
    const seq = ++historySeq;
    set({ historyProjectId: projectId, historyLoading: true, historyError: null });
    const res = await fetchQueryHistoryApi(projectId);
    if (seq !== historySeq) return;
    if (res.ok) {
      set({ history: res.items, historyLoading: false, historyError: null });
    } else {
      set({ historyLoading: false, historyError: res.message });
    }
  },
  clearHistory: async (projectId) => {
    const res = await clearQueryHistoryApi(projectId);
    if (res.ok) {
      set((state) => (state.historyProjectId === projectId ? { history: [], historyError: null } : state));
      return true;
    }
    set({ historyError: res.message });
    return false;
  },
  reset: () =>
    set({
      results: {},
      running: {},
      historyProjectId: null,
      history: [],
      historyLoading: false,
      historyError: null,
    }),
}));
