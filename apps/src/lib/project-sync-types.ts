import type {
  ProjectSyncEvent,
  ProjectSyncHead,
  ProjectSyncTransport,
  SyncApplyResult,
} from "@/domain/sync";
import type { ProjectHeadResult } from "@/adapters/projects-api";

export interface ProjectSyncConnectedMeta {
  reset: boolean;
  reconnected: boolean;
}

export type SyncResourceErrorResult = { state: "error"; error: string };
export type SyncResourceResult = SyncApplyResult | SyncResourceErrorResult;
export type SyncResourceResults = Partial<Record<string, SyncResourceResult>>;
export type SyncHandlerValue = SyncApplyResult | SyncResourceResults;
export type SyncHandlerResult = SyncHandlerValue | Promise<SyncHandlerValue>;
export type CatalogSyncHandlerResult = SyncApplyResult | Promise<SyncApplyResult>;

export type ProjectSyncCallbackKind =
  | "connected"
  | "reconcile"
  | "projectUpdated"
  | "sourceUpdated"
  | "resourceUpdated";

export interface ProjectSyncHandlers {
  /** Independent resources this subscriber applies during reconciliation. */
  ownedResources?: readonly string[];
  /** Optional per-callback resource overrides; defaults to ownedResources. */
  resourcesByCallback?: Partial<Record<ProjectSyncCallbackKind, readonly string[]>>;
  onConnected?: (head: ProjectSyncHead, meta: ProjectSyncConnectedMeta) => SyncHandlerResult;
  onReconcile?: (head: ProjectSyncHead | null, reason: string) => SyncHandlerResult;
  onProjectUpdated?: (event: ProjectSyncEvent, head: ProjectSyncHead) => SyncHandlerResult;
  onSourceUpdated?: (batch: import("@/domain/sync").SourceSyncBatch) => SyncHandlerResult;
  onResourceUpdated?: (event: ProjectSyncEvent) => SyncHandlerResult;
  onDeleted?: () => void | Promise<void>;
}

export interface CatalogSyncHandlers {
  onConnected?: (event: ProjectSyncEvent) => CatalogSyncHandlerResult;
  onReconcile?: (reason: string, event?: ProjectSyncEvent) => CatalogSyncHandlerResult;
  onUpdated?: (event: ProjectSyncEvent) => CatalogSyncHandlerResult;
}

export interface Subscriber {
  handlers: ProjectSyncHandlers;
  active: boolean;
}

export interface ConsumerResourceOutcome {
  token: number;
  state: "pending" | "synced" | "conflict" | "error";
  error?: string;
}

export interface CoordinatedResourceState {
  token: number;
  pending: boolean;
  outcomes: Map<Subscriber, ConsumerResourceOutcome>;
  previous?: { state: "synced" | "conflict" | "error"; error?: string };
}

export interface PendingSource {
  revision: number;
  treeDigest?: string;
  changedPaths: Set<string>;
  broad: boolean;
  firstAt: number;
}

export interface PendingResource {
  event: ProjectSyncEvent;
  firstAt: number;
}

export interface PendingReconcile {
  head: ProjectSyncHead | null;
  reason: string;
  force?: boolean;
}

export interface ConnectedJob {
  head: ProjectSyncHead;
  meta: ProjectSyncConnectedMeta;
}

export interface HeadCheckJob {
  reason: string;
  reconnect?: boolean;
  reconcile?: boolean;
  force?: boolean;
  reset?: boolean;
  presence?: boolean;
  safety?: boolean;
  onFailureReconcile?: boolean;
}

export interface Outcome {
  state: "pending" | "synced" | "conflict" | "error" | "skipped";
  error?: string;
}

export interface ProjectSession {
  projectId: string;
  subscribers: Subscriber[];
  active: boolean;
  deleted: boolean;
  unauthorized: boolean;
  source: EventSource | null;
  sourceListeners: Array<[string, (event: Event) => void]>;
  transport: ProjectSyncTransport;
  hadConnected: boolean;
  sawIssue: boolean;
  lastEpoch: string;
  lastCursor: string;
  lastHead: ProjectSyncHead | null;
  lastRevisionSeen: number;
  lastActivity: number;
  work: Promise<void>;
  pendingSource: PendingSource | null;
  sourceTimer: ReturnType<typeof setTimeout> | null;
  pendingProject: ProjectSyncEvent | null;
  projectFirstAt: number;
  projectTimer: ReturnType<typeof setTimeout> | null;
  pendingResources: Map<string, PendingResource>;
  resourceStates: Map<string, CoordinatedResourceState>;
  resourceFirstAt: number;
  resourceTimer: ReturnType<typeof setTimeout> | null;
  pendingReconcile: PendingReconcile | null;
  reconcileQueued: boolean;
  pendingConnected: ConnectedJob | null;
  connectedQueued: boolean;
  headCheckPending: HeadCheckJob | null;
  headCheckRunning: boolean;
  headPromise: Promise<ProjectHeadResult> | null;
  headAbort: AbortController | null;
  watchdogTimer: ReturnType<typeof setTimeout> | null;
  safetyTimer: ReturnType<typeof setTimeout> | null;
  safetyFailures: number;
  reconnectTimer: ReturnType<typeof setTimeout> | null;
  reconnectAttempts: number;
  visibilityListener: (() => void) | null;
  onlineListener: (() => void) | null;
  ensureSource: () => void;
}

export const sessions = new Map<string, ProjectSession>();

export function isCurrent(session: ProjectSession): boolean {
  return session.active && sessions.get(session.projectId) === session;
}
