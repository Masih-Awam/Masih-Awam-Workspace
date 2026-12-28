import type { Project } from "@/domain/project";
import type { ProjectSyncHead } from "@/domain/sync";
import { parseProject, parseProjects, projectFailureMessage, type ProjectValidationIssue } from "@/domain/projects-api";

export type ProjectsResult =
  | { ok: true; projects: Project[] }
  | { ok: false; message: string; status?: number; unauthorized?: boolean };
export type ProjectHeadResult =
  | { ok: true; head: ProjectSyncHead }
  | { ok: false; message: string; status?: number; unauthorized?: boolean };
export type ProjectResult =
  | { ok: true; project: Project }
  | {
      ok: false;
      message: string;
      status?: number;
      code?: string;
      conflict?: boolean;
      currentVersion?: number;
    };
export type DeleteProjectResult = { ok: true } | { ok: false; message: string };

export interface SourceUpdatedEventPayload {
  revision: number;
  source: string;
  changedPaths?: string[];
  treeDigest?: string;
  cursor?: string;
  epoch?: string;
}

export interface ProjectEventHandlers {
  onUpdated?: (version: number) => void;
  onSourceUpdated?: (payload: SourceUpdatedEventPayload) => void;
  onDeleted?: () => void;
  onConnected?: () => void;
  onError?: () => void;
}

const JSON_HEADERS = { "Content-Type": "application/json" };

function isPositiveInt(value: unknown): value is number {
  return typeof value === "number" && Number.isInteger(value) && value > 0;
}

/** Parses strong (`"v3"`) or weak (`W/"v3"`) ETag revision headers into a positive integer version. */
export function parseETagVersion(etag: string | null): number | undefined {
  if (!etag) return undefined;
  const match = /^(?:W\/)?"v([1-9]\d*)"$/.exec(etag.trim());
  if (!match) return undefined;
  const parsed = Number(match[1]);
  return Number.isSafeInteger(parsed) && parsed > 0 ? parsed : undefined;
}

function applyETagVersion(project: Project, response: Response): Project {
  const etagVersion = parseETagVersion(response.headers.get("ETag"));
  if (etagVersion === undefined) return project;
  return { ...project, version: etagVersion };
}

function sanitizeValidationDetail(value: string): string {
  return Array.from(value, (character) => {
    const codePoint = character.codePointAt(0) ?? 0;
    return codePoint <= 0x1f || codePoint === 0x7f ? " " : character;
  })
    .join("")
    .slice(0, 240);
}

async function readErrorInfo(response: Response): Promise<{ code: string; currentVersion?: number; issues: ProjectValidationIssue[] }> {
  const etagVersion = parseETagVersion(response.headers.get("ETag"));
  try {
    const body = (await response.json()) as {
      code?: unknown;
      error?: unknown;
      currentVersion?: unknown;
      errors?: unknown;
    };
    const code =
      typeof body.code === "string" && body.code
        ? body.code
        : typeof body.error === "string"
          ? body.error
          : "";
    const currentVersion = isPositiveInt(body.currentVersion) ? body.currentVersion : etagVersion;
    const issues = Array.isArray(body.errors)
      ? body.errors.flatMap((issue): ProjectValidationIssue[] => {
          if (typeof issue !== "object" || issue === null || Array.isArray(issue)) return [];
          const record = issue as Record<string, unknown>;
          return typeof record.pointer === "string" && typeof record.detail === "string"
            ? [{ pointer: record.pointer.slice(0, 180), detail: sanitizeValidationDetail(record.detail) }]
            : [];
        }).slice(0, 20)
      : [];
    return { code, currentVersion, issues };
  } catch {
    return { code: "", currentVersion: etagVersion, issues: [] };
  }
}

export async function fetchProjects(signal?: AbortSignal): Promise<ProjectsResult> {
  try {
    const init: RequestInit = signal ? { cache: "no-store", signal } : { cache: "no-store" };
    const response = await fetch("/api/v1/projects", init);
    if (!response.ok) {
      const { code, issues } = await readErrorInfo(response);
      return {
        ok: false,
        message: projectFailureMessage(response.status, code, issues),
        status: response.status,
        ...(response.status === 401 || response.status === 403 ? { unauthorized: true } : {}),
      };
    }
    return { ok: true, projects: parseProjects(await response.json()) };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}

export async function fetchProject(projectId: string): Promise<ProjectResult> {
  try {
    const response = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}`, { cache: "no-store" });
    if (!response.ok) {
      const { code, issues } = await readErrorInfo(response);
      return {
        ok: false,
        message: projectFailureMessage(response.status, code, issues),
        status: response.status,
        ...(code ? { code } : {}),
      };
    }
    const parsed = parseProject(await response.json());
    if (!parsed) return { ok: false, message: projectFailureMessage(0) };
    const project = parsed.version === undefined ? applyETagVersion(parsed, response) : parsed;
    return { ok: true, project };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}

export async function createProjectRequest(project: Project): Promise<ProjectResult> {
  try {
    const response = await fetch("/api/v1/projects", {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify(project),
    });
    if (!response.ok) {
      const { code, issues } = await readErrorInfo(response);
      return {
        ok: false,
        message: projectFailureMessage(response.status, code, issues),
        status: response.status,
        ...(code ? { code } : {}),
      };
    }
    const saved = parseProject(await response.json());
    return saved
      ? { ok: true, project: applyETagVersion(saved, response) }
      : { ok: false, message: projectFailureMessage(0) };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}

export async function saveProjectRequest(project: Project, expectedVersion?: number): Promise<ProjectResult> {
  try {
    const headers: Record<string, string> = isPositiveInt(expectedVersion)
      ? { ...JSON_HEADERS, "If-Match": `"v${expectedVersion}"` }
      : { ...JSON_HEADERS };
    const response = await fetch(`/api/v1/projects/${encodeURIComponent(project.id)}`, {
      method: "PUT",
      headers,
      body: JSON.stringify(project),
    });
    if (!response.ok) {
      const { code, currentVersion, issues } = await readErrorInfo(response);
      const conflict = response.status === 409 && code === "version_conflict";
      return {
        ok: false,
        message: projectFailureMessage(response.status, code, issues),
        status: response.status,
        ...(code ? { code } : {}),
        ...(conflict ? { conflict: true } : {}),
        ...(conflict && currentVersion !== undefined ? { currentVersion } : {}),
      };
    }
    const saved = parseProject(await response.json());
    return saved
      ? { ok: true, project: applyETagVersion(saved, response) }
      : { ok: false, message: projectFailureMessage(0) };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}

export async function deleteProjectRequest(projectId: string): Promise<DeleteProjectResult> {
  try {
    const response = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}`, {
      method: "DELETE",
      headers: JSON_HEADERS,
      body: "{}",
    });
    if (!response.ok) {
      const { code } = await readErrorInfo(response);
      return { ok: false, message: projectFailureMessage(response.status, code) };
    }
    return { ok: true };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}

function nonNegativeInt(value: unknown): number | undefined {
  return typeof value === "number" && Number.isInteger(value) && value >= 0 ? value : undefined;
}

/** Fetches the authoritative sync head for a project without caching. */
export async function fetchProjectHead(projectId: string, signal?: AbortSignal): Promise<ProjectHeadResult> {
  try {
    const response = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/head`, {
      cache: "no-store",
      signal,
    });
    if (!response.ok) {
      const { code } = await readErrorInfo(response);
      return {
        ok: false,
        message: projectFailureMessage(response.status, code),
        status: response.status,
        ...(response.status === 401 || response.status === 403 ? { unauthorized: true } : {}),
      };
    }
    const raw = (await response.json()) as Record<string, unknown> | null;
    if (!raw || typeof raw !== "object" || Array.isArray(raw)) {
      return { ok: false, message: projectFailureMessage(0) };
    }
    const version = nonNegativeInt(raw.version);
    const revision = nonNegativeInt(raw.revision);
    if (version === undefined || revision === undefined) {
      return { ok: false, message: projectFailureMessage(0) };
    }
    const rawResources =
      raw.resources && typeof raw.resources === "object" && !Array.isArray(raw.resources)
        ? (raw.resources as Record<string, unknown>)
        : null;
    const resources = rawResources
      ? Object.fromEntries(
          Object.entries(rawResources).filter((entry): entry is [string, string] => typeof entry[1] === "string"),
        )
      : undefined;
    return {
      ok: true,
      head: {
        projectId: typeof raw.projectId === "string" && raw.projectId ? raw.projectId : projectId,
        version,
        revision,
        treeDigest: typeof raw.treeDigest === "string" ? raw.treeDigest : "",
        ...(resources ? { resources } : {}),
        cursor: typeof raw.cursor === "string" ? raw.cursor : "",
        epoch: typeof raw.epoch === "string" ? raw.epoch : "",
      },
    };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}

/** Subscribes to Server-Sent Events for a single project's updates and deletion. */
export function subscribeProjectEvents(projectId: string, handlers: ProjectEventHandlers): () => void {
  if (typeof EventSource === "undefined") {
    return () => {};
  }
  const source = new EventSource(`/api/v1/projects/${encodeURIComponent(projectId)}/events`);
  const onUpdatedEvent = (event: Event) => {
    const raw = (event as MessageEvent<string>).data;
    try {
      const payload = JSON.parse(raw) as { version?: unknown };
      if (isPositiveInt(payload.version)) {
        handlers.onUpdated?.(payload.version);
      }
    } catch {
      // Ignore malformed SSE payloads.
    }
  };
  const onConnectedEvent = (event: Event) => {
    handlers.onConnected?.();
    onUpdatedEvent(event);
  };
  const onSourceUpdatedEvent = (event: Event) => {
    const raw = (event as MessageEvent<string>).data;
    try {
      const payload = JSON.parse(raw) as {
        revision?: unknown;
        source?: unknown;
        changedPaths?: unknown;
        treeDigest?: unknown;
        cursor?: unknown;
        epoch?: unknown;
      };
      if (isPositiveInt(payload.revision)) {
        const changedPaths = Array.isArray(payload.changedPaths)
          ? payload.changedPaths.filter((p): p is string => typeof p === "string")
          : undefined;
        handlers.onSourceUpdated?.({
          revision: payload.revision,
          source: typeof payload.source === "string" ? payload.source : "http",
          changedPaths,
          ...(typeof payload.treeDigest === "string" ? { treeDigest: payload.treeDigest } : {}),
          ...(typeof payload.cursor === "string" ? { cursor: payload.cursor } : {}),
          ...(typeof payload.epoch === "string" ? { epoch: payload.epoch } : {}),
        });
      }
    } catch {
      // Ignore malformed SSE payloads.
    }
  };
  const onDeletedEvent = () => {
    handlers.onDeleted?.();
  };
  const onErrorEvent = () => {
    handlers.onError?.();
  };
  source.addEventListener("project.updated", onUpdatedEvent);
  source.addEventListener("connected", onConnectedEvent);
  source.addEventListener("source.updated", onSourceUpdatedEvent);
  source.addEventListener("project.deleted", onDeletedEvent);
  source.addEventListener("error", onErrorEvent);
  return () => {
    source.removeEventListener("project.updated", onUpdatedEvent);
    source.removeEventListener("connected", onConnectedEvent);
    source.removeEventListener("source.updated", onSourceUpdatedEvent);
    source.removeEventListener("project.deleted", onDeletedEvent);
    source.removeEventListener("error", onErrorEvent);
    source.close();
  };
}
