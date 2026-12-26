import { sanitizeWidgets } from "./migrate";
import type { Project } from "./project";

export interface ProjectValidationIssue {
  pointer: string;
  detail: string;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/** Validates the top-level shape of a Project returned by the backend. */
export function parseProject(raw: unknown): Project | null {
  if (!isRecord(raw)) return null;
  if (
    typeof raw.id !== "string" ||
    typeof raw.name !== "string" ||
    typeof raw.kind !== "string" ||
    typeof raw.stackId !== "string" ||
    !Array.isArray(raw.elements)
  ) {
    return null;
  }
  const elements = raw.elements.map((el) => {
    if (isRecord(el) && (el.kind === "screen" || el.kind === "block")) {
      return { ...el, widgets: sanitizeWidgets(el.widgets) };
    }
    return el;
  });
  const parsed: Project = {
    ...(raw as unknown as Project),
    colorId: typeof raw.colorId === "string" && raw.colorId ? raw.colorId : "teal",
    updatedAt: typeof raw.updatedAt === "number" ? raw.updatedAt : Date.now(),
    authoringMode: raw.authoringMode === "highcode" ? "highcode" : "lowcode",
    description: typeof raw.description === "string" ? raw.description : "",
    elements: elements as Project["elements"],
  };
  if (typeof raw.version === "number" && Number.isInteger(raw.version) && raw.version > 0) {
    parsed.version = raw.version;
  } else {
    delete parsed.version;
  }
  return parsed;
}

export function parseProjects(raw: unknown): Project[] {
  if (!Array.isArray(raw)) return [];
  return raw.map(parseProject).filter((item): item is Project => item !== null);
}

export function projectFailureMessage(status: number, code?: string, issues: readonly ProjectValidationIssue[] = []): string {
  if (status === 401) return "Your session has expired. Sign in again and retry.";
  if (status === 429) return "Too many requests. Wait a minute and try again.";
  if (status === 404 && code === "not_found") return "This project no longer exists on the server.";
  if (status === 404 || status === 405) return "This page is not served by the Masih Awam backend.";
  if (status === 409 && code === "version_conflict") {
    return "This project was updated elsewhere. Reload the latest version or overwrite to resolve the conflict.";
  }
  if (status === 409) return "A project with this ID already exists.";
  if (status === 400 && code === "unsupported_stack") return "This project type or stack is not available yet.";
  if (status === 400) return "The server rejected the project data.";
  if (status === 422 && code === "validation_error") {
    const summary = issues.slice(0, 3).map((issue) => {
      const pointer = issue.pointer.trim().slice(0, 180);
      const detail = issue.detail.trim().slice(0, 240);
      return `${pointer || "Project"}${detail ? ` — ${detail}` : ""}`;
    });
    if (summary.length > 0) {
      const more = issues.length > summary.length ? `; and ${issues.length - summary.length} more issue${issues.length - summary.length === 1 ? "" : "s"}` : "";
      return `Project validation failed: ${summary.join("; ")}${more}`;
    }
    return "The project data failed server validation. Review its tables, fields, and bindings.";
  }
  if (status === 413) return "The project is too large to save.";
  if (status === 403 || status === 415) return "The backend refused the request.";
  if (status === 503) return "Project storage is not configured on the backend.";
  return "Cannot reach the backend. Check that it is running.";
}
