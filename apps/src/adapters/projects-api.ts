import type { Project } from "@/domain/project";
import { parseProject, parseProjects, projectFailureMessage } from "@/domain/projects-api";

export type ProjectsResult = { ok: true; projects: Project[] } | { ok: false; message: string };
export type ProjectResult = { ok: true; project: Project } | { ok: false; message: string };
export type DeleteProjectResult = { ok: true } | { ok: false; message: string };

const JSON_HEADERS = { "Content-Type": "application/json" };

async function readErrorCode(response: Response): Promise<string> {
  try {
    return ((await response.json()) as { error?: string }).error ?? "";
  } catch {
    return "";
  }
}

export async function fetchProjects(): Promise<ProjectsResult> {
  try {
    const response = await fetch("/api/v1/projects", { cache: "no-store" });
    if (!response.ok) return { ok: false, message: projectFailureMessage(response.status, await readErrorCode(response)) };
    return { ok: true, projects: parseProjects(await response.json()) };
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
    if (!response.ok) return { ok: false, message: projectFailureMessage(response.status, await readErrorCode(response)) };
    const saved = parseProject(await response.json());
    return saved ? { ok: true, project: saved } : { ok: false, message: projectFailureMessage(0) };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}

export async function saveProjectRequest(project: Project): Promise<ProjectResult> {
  try {
    const response = await fetch(`/api/v1/projects/${encodeURIComponent(project.id)}`, {
      method: "PUT",
      headers: JSON_HEADERS,
      body: JSON.stringify(project),
    });
    if (!response.ok) return { ok: false, message: projectFailureMessage(response.status, await readErrorCode(response)) };
    const saved = parseProject(await response.json());
    return saved ? { ok: true, project: saved } : { ok: false, message: projectFailureMessage(0) };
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
    if (!response.ok) return { ok: false, message: projectFailureMessage(response.status, await readErrorCode(response)) };
    return { ok: true };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}
