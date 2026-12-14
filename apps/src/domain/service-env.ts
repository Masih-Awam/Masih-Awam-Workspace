import type { RuntimeStatus } from "@/adapters/runtime-api";
import type { VariableElement } from "./model";
import type { Project } from "./project";

export function backendEnvPrefix(backend: Pick<Project, "id" | "name">): string {
  const cleaned = backend.name
    .trim()
    .toUpperCase()
    .replace(/[^A-Z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "");
  return cleaned || backend.id.toUpperCase().replace(/[^A-Z0-9]+/g, "_");
}

export function backendUrlEnvName(backend: Pick<Project, "id" | "name">): string {
  return `${backendEnvPrefix(backend)}_URL`;
}

export function backendPortEnvName(backend: Pick<Project, "id" | "name">): string {
  return `${backendEnvPrefix(backend)}_PORT`;
}

export function runtimeProxyUrl(backendId: string): string {
  return `/api/v1/runtime/${backendId}`;
}

export function importedBackendProjects(frontend: Project, allProjects: readonly Project[]): Project[] {
  const seen = new Set<string>();
  const out: Project[] = [];
  for (const ref of frontend.serviceImports ?? []) {
    if (seen.has(ref.projectId)) continue;
    const target = allProjects.find((p) => p.id === ref.projectId);
    if (target) {
      seen.add(ref.projectId);
      out.push(target);
    }
  }
  return out;
}

/**
 * Ensures the frontend project's own Environments (`siteProperty`) contain `<BACKEND>_URL` and `<BACKEND>_PORT`
 * mapped to each imported backend's runtime proxy URL and current random port (empty string if stopped).
 */
export function syncBackendServiceEnvs(
  frontend: Project,
  allProjects: readonly Project[],
  statuses: readonly RuntimeStatus[] = [],
): Project {
  if (frontend.kind !== "frontend") return frontend;
  const backends = importedBackendProjects(frontend, allProjects);
  if (backends.length === 0) return frontend;

  const statusById = new Map(statuses.map((st) => [st.projectId, st]));
  const nextElements = [...frontend.elements];
  let changed = false;

  const upsertEnv = (id: string, name: string, value: string) => {
    const idx = nextElements.findIndex((el) => el.kind === "siteProperty" && (el.id === id || el.name === name));
    if (idx === -1) {
      const el: VariableElement = {
        id,
        kind: "siteProperty",
        name,
        dataType: "text",
        value,
        visibility: "public",
      };
      nextElements.push(el);
      changed = true;
      return;
    }
    const existing = nextElements[idx] as VariableElement;
    if (existing.value !== value || existing.name !== name || existing.visibility !== "public") {
      nextElements[idx] = { ...existing, name, value, visibility: "public" };
      changed = true;
    }
  };

  for (const be of backends) {
    const st = statusById.get(be.id);
    const urlName = backendUrlEnvName(be);
    const portName = backendPortEnvName(be);
    const urlVal = st?.proxyUrl || runtimeProxyUrl(be.id);
    const portVal = st?.running && st.port > 0 ? String(st.port) : "";
    upsertEnv(`env-svc-url-${be.id}`, urlName, urlVal);
    upsertEnv(`env-svc-port-${be.id}`, portName, portVal);
  }

  return changed ? { ...frontend, elements: nextElements } : frontend;
}
