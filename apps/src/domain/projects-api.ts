import type { Project } from "./project";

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
    typeof raw.colorId !== "string" ||
    typeof raw.updatedAt !== "number" ||
    !Array.isArray(raw.elements)
  ) {
    return null;
  }
  const parsed: Project = {
    ...(raw as unknown as Project),
    description: typeof raw.description === "string" ? raw.description : "",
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

export function projectFailureMessage(status: number, code?: string): string {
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
  if (status === 413) return "The project is too large to save.";
  if (status === 403 || status === 415) return "The backend refused the request.";
  if (status === 503) return "Project storage is not configured on the backend.";
  return "Cannot reach the backend. Check that it is running.";
}
