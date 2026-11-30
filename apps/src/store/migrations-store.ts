import { create } from "zustand";
import { fetchMigrations, publishProjectApi } from "@/adapters/migrations-api";
import type { MigrationEntry, PublishOutcome } from "@/domain/migrations";
import type { Project } from "@/domain/project";
import { databaseSchemaSignature, type PublishSyncSnapshot } from "@/domain/publish-state";

interface PublishCheckState extends PublishSyncSnapshot {
  projectId: string | null;
}

const INITIAL_PUBLISH_CHECK: PublishCheckState = {
  projectId: null,
  status: "idle",
  serverHasChanges: false,
  serverChangeCount: 0,
  checkedSignature: null,
};

function countExecutableChanges(outcome: PublishOutcome): number {
  const count = outcome.statements.filter((s) => s.sql !== "" && s.action !== "skip").length;
  if (count > 0) return count;
  return outcome.hasChanges ? 1 : 0;
}

interface MigrationsState {
  projectId: string | null;
  items: MigrationEntry[];
  loading: boolean;
  error: string | null;
  publishCheck: PublishCheckState;
  simulatedPublished: Record<string, string>;
  load: (projectId: string) => Promise<void>;
  checkPublishStatus: (project: Project, savedProject?: Project) => Promise<void>;
  syncPublishPreview: (projectId: string, outcome: PublishOutcome, signature: string) => void;
  markPublished: (projectId: string, signature: string) => void;
  markSimulatedPublished: (projectId: string, signature: string) => void;
  reset: () => void;
}

let latestSeq = 0;
let publishCheckSeq = 0;

export const useMigrationsStore = create<MigrationsState>()((set) => ({
  projectId: null,
  items: [],
  loading: false,
  error: null,
  publishCheck: INITIAL_PUBLISH_CHECK,
  simulatedPublished: {},
  load: async (projectId) => {
    const seq = ++latestSeq;
    set({ projectId, loading: true, error: null });
    const res = await fetchMigrations(projectId);
    if (seq !== latestSeq) return;
    if (res.ok) {
      set({ items: res.items, loading: false, error: null });
    } else {
      set({ loading: false, error: res.message });
    }
  },
  checkPublishStatus: async (project, savedProject) => {
    if (!project.database) return;
    const seq = ++publishCheckSeq;
    const sigAtStart = databaseSchemaSignature(savedProject ?? project);
    set({
      publishCheck: {
        projectId: project.id,
        status: "checking",
        serverHasChanges: false,
        serverChangeCount: 0,
        checkedSignature: null,
      },
    });
    const res = await publishProjectApi(project.id, { dryRun: true, confirmDestructive: false });
    if (seq !== publishCheckSeq) return;
    if (res.ok && res.outcome.ok) {
      set({
        publishCheck: {
          projectId: project.id,
          status: "ready",
          serverHasChanges: res.outcome.hasChanges,
          serverChangeCount: countExecutableChanges(res.outcome),
          checkedSignature: sigAtStart,
        },
      });
    } else {
      set({
        publishCheck: {
          projectId: project.id,
          status: "error",
          serverHasChanges: true,
          serverChangeCount: 0,
          checkedSignature: sigAtStart,
        },
      });
    }
  },
  syncPublishPreview: (projectId, outcome, signature) => {
    publishCheckSeq++;
    set({
      publishCheck: outcome.ok
        ? {
            projectId,
            status: "ready",
            serverHasChanges: outcome.hasChanges,
            serverChangeCount: countExecutableChanges(outcome),
            checkedSignature: signature,
          }
        : {
            projectId,
            status: "error",
            serverHasChanges: true,
            serverChangeCount: 0,
            checkedSignature: signature,
          },
    });
  },
  markPublished: (projectId, signature) => {
    publishCheckSeq++;
    set({
      publishCheck: {
        projectId,
        status: "ready",
        serverHasChanges: false,
        serverChangeCount: 0,
        checkedSignature: signature,
      },
    });
  },
  markSimulatedPublished: (projectId, signature) =>
    set((state) => ({
      simulatedPublished: { ...state.simulatedPublished, [projectId]: signature },
    })),
  reset: () =>
    set({
      projectId: null,
      items: [],
      loading: false,
      error: null,
      publishCheck: INITIAL_PUBLISH_CHECK,
      simulatedPublished: {},
    }),
}));
