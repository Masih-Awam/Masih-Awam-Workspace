export type DependencyKind = "connector" | "toolchain";
export type DependencyAction = "install" | "update" | "repair";
export type DependencyOperationStatus =
  | "queued"
  | "running"
  | "succeeded"
  | "failed"
  | "blocked"
  | "interrupted";

export interface DependencyOperationEvent {
  sequence: number;
  timestamp: string;
  phase?: string;
  level: "info" | "warn" | "error" | string;
  message: string;
}

export interface DependencyOperationError {
  code: string;
  phase?: string;
  message: string;
  remediation?: string;
  retryable: boolean;
}

export interface DependencyOperation {
  id: string;
  kind: DependencyKind;
  targetId: string;
  action: DependencyAction;
  actorId?: string;
  requestedVersion?: string;
  requestedProfiles?: string[];
  resolvedVersion?: string;
  resolvedProfiles?: string[];
  os: string;
  arch: string;
  status: DependencyOperationStatus;
  phase?: string;
  createdAt: string;
  startedAt?: string;
  updatedAt: string;
  finishedAt?: string;
  bytesDone?: number;
  bytesTotal?: number;
  error?: DependencyOperationError;
  retryable: boolean;
  latestSequence: number;
  previousOperationId?: string;
  events?: DependencyOperationEvent[];
  logsTruncated?: boolean;
}

export interface ApiProblem {
  status: number;
  code: string;
  message: string;
  remediation?: string;
  retryable?: boolean;
  phase?: string;
  operationId?: string;
}

export function isActiveOperation(op: Pick<DependencyOperation, "status"> | undefined | null): boolean {
  return op?.status === "queued" || op?.status === "running";
}

export function isTerminalOperation(op: Pick<DependencyOperation, "status"> | undefined | null): boolean {
  return Boolean(op && !isActiveOperation(op));
}

export function operationStatusLabel(op: DependencyOperation): string {
  switch (op.status) {
    case "queued":
      return "Queued";
    case "running":
      return "Running";
    case "succeeded":
      return "Succeeded";
    case "blocked":
      return "Blocked";
    case "interrupted":
      return "Interrupted";
    case "failed":
      return "Failed";
    default:
      return "Unknown";
  }
}

export function actionLabel(action: DependencyAction): string {
  switch (action) {
    case "install":
      return "Install";
    case "update":
      return "Update";
    case "repair":
      return "Repair";
    default:
      return "Action";
  }
}

export function phaseLabel(phase: string | undefined): string {
  switch (phase) {
    case "preflight":
      return "Preflight checks";
    case "resolve":
      return "Resolving reviewed catalog target";
    case "source":
      return "Selecting reviewed source";
    case "download":
      return "Downloading verified artifact";
    case "checksum":
      return "Verifying integrity";
    case "extract":
      return "Extracting into isolated staging";
    case "dependency_install":
      return "Installing locked dependencies";
    case "health_check":
      return "Checking runtime health";
    case "activation":
      return "Activating verified revision";
    case "persist":
      return "Persisting verified metadata";
    case "rollback":
      return "Rolling back activation";
    case "complete":
      return "Complete";
    default:
      return phase ? phase.replace(/_/g, " ") : "Working";
  }
}

export function formatOperationLogs(op: Pick<DependencyOperation, "events">): string {
  return (op.events ?? [])
    .map((event) => `${event.timestamp} [${event.level}]${event.phase ? ` ${event.phase}` : ""} ${event.message}`)
    .join("\n");
}

export function elapsedLabel(op: DependencyOperation, now = Date.now()): string {
  const start = new Date(op.startedAt ?? op.createdAt).getTime();
  const end = op.finishedAt ? new Date(op.finishedAt).getTime() : now;
  if (!Number.isFinite(start) || !Number.isFinite(end)) return "";
  const seconds = Math.max(0, Math.round((end - start) / 1000));
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.floor(seconds / 60);
  return `${minutes}m ${seconds % 60}s`;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function parseEvent(value: unknown): DependencyOperationEvent | null {
  if (!isRecord(value)) return null;
  if (typeof value.sequence !== "number" || typeof value.message !== "string") return null;
  return {
    sequence: value.sequence,
    timestamp: typeof value.timestamp === "string" ? value.timestamp : "",
    level: typeof value.level === "string" ? value.level : "info",
    message: value.message,
    ...(typeof value.phase === "string" ? { phase: value.phase } : {}),
  };
}

export function parseDependencyOperation(value: unknown): DependencyOperation | null {
  if (!isRecord(value)) return null;
  if (
    typeof value.id !== "string" ||
    (value.kind !== "connector" && value.kind !== "toolchain") ||
    typeof value.targetId !== "string" ||
    (value.action !== "install" && value.action !== "update" && value.action !== "repair") ||
    typeof value.status !== "string"
  ) {
    return null;
  }
  const status = value.status as DependencyOperationStatus;
  if (!["queued", "running", "succeeded", "failed", "blocked", "interrupted"].includes(status)) return null;
  let error: DependencyOperationError | undefined;
  if (isRecord(value.error) && typeof value.error.code === "string") {
    error = {
      code: value.error.code,
      message: typeof value.error.message === "string" ? value.error.message : "Dependency operation failed.",
      retryable: value.error.retryable === true,
      ...(typeof value.error.phase === "string" ? { phase: value.error.phase } : {}),
      ...(typeof value.error.remediation === "string" ? { remediation: value.error.remediation } : {}),
    };
  }
  const profiles = (raw: unknown): string[] | undefined =>
    Array.isArray(raw) ? raw.filter((entry): entry is string => typeof entry === "string") : undefined;
  const events = Array.isArray(value.events)
    ? value.events.map(parseEvent).filter((event): event is DependencyOperationEvent => event !== null)
    : undefined;
  return {
    id: value.id,
    kind: value.kind,
    targetId: value.targetId,
    action: value.action,
    ...(typeof value.actorId === "string" ? { actorId: value.actorId } : {}),
    os: typeof value.os === "string" ? value.os : "",
    arch: typeof value.arch === "string" ? value.arch : "",
    status,
    createdAt: typeof value.createdAt === "string" ? value.createdAt : "",
    updatedAt: typeof value.updatedAt === "string" ? value.updatedAt : "",
    retryable: value.retryable === true,
    latestSequence: typeof value.latestSequence === "number" ? value.latestSequence : 0,
    ...(typeof value.requestedVersion === "string" ? { requestedVersion: value.requestedVersion } : {}),
    ...(typeof value.requestedProfiles !== "undefined" ? { requestedProfiles: profiles(value.requestedProfiles) } : {}),
    ...(typeof value.resolvedVersion === "string" ? { resolvedVersion: value.resolvedVersion } : {}),
    ...(typeof value.resolvedProfiles !== "undefined" ? { resolvedProfiles: profiles(value.resolvedProfiles) } : {}),
    ...(typeof value.phase === "string" ? { phase: value.phase } : {}),
    ...(typeof value.startedAt === "string" ? { startedAt: value.startedAt } : {}),
    ...(typeof value.finishedAt === "string" ? { finishedAt: value.finishedAt } : {}),
    ...(typeof value.bytesDone === "number" ? { bytesDone: value.bytesDone } : {}),
    ...(typeof value.bytesTotal === "number" ? { bytesTotal: value.bytesTotal } : {}),
    ...(error ? { error } : {}),
    ...(typeof value.previousOperationId === "string" ? { previousOperationId: value.previousOperationId } : {}),
    ...(events ? { events } : {}),
    ...(value.logsTruncated === true ? { logsTruncated: true } : {}),
  };
}

export function parseDependencyOperations(value: unknown): DependencyOperation[] {
  if (!Array.isArray(value)) return [];
  return value.map(parseDependencyOperation).filter((op): op is DependencyOperation => op !== null);
}

export function mergeOperationEvents(
  previous: DependencyOperation | undefined,
  incoming: DependencyOperation,
): DependencyOperation {
  if (!previous?.events?.length) return incoming;
  const bySequence = new Map<number, DependencyOperationEvent>();
  for (const event of previous.events) bySequence.set(event.sequence, event);
  for (const event of incoming.events ?? []) bySequence.set(event.sequence, event);
  const events = [...bySequence.values()].sort((a, b) => a.sequence - b.sequence);
  return {
    ...incoming,
    events,
    latestSequence: Math.max(incoming.latestSequence, previous.latestSequence, ...events.map((e) => e.sequence), 0),
  };
}

export const NODE_PROFILE_OPTIONS = ["backend", "frontend", "fullstack"] as const;
export type NodeProfile = (typeof NODE_PROFILE_OPTIONS)[number];
