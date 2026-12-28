import { runCodegenApi, type CodegenArtifact } from "@/adapters/codegen-api";
import { isDesktopMode, openAppDestination } from "@/adapters/desktop-api";
export interface RuntimeStatus {
  projectId: string;
  stack: string;
  running: boolean;
  port: number;
  proxyUrl?: string;
  startedAt?: string;
  error?: string;
  logs?: string[];
}

/**
 * Where a running project is opened. A React app has a port of its own, so it is a page of its own origin; anything else
 * (a UI/UX prototype, a backend) is reached through the workspace.
 */
export function appAddress(status: Pick<RuntimeStatus, "stack" | "port" | "proxyUrl" | "projectId">): string {
  if (status.stack === "react" && status.port > 0) return `${window.location.protocol}//${window.location.hostname}:${status.port}/`;
  return `${status.proxyUrl ?? `/api/v1/runtime/${status.projectId}`}/`;
}

/** Opens a published app in a new tab, starting it first if it is not running (after the sandbox restarted, say). */
export async function viewAppApi(projectId: string): Promise<{ ok: true } | { ok: false; message: string; url?: string }> {
  const desktop = isDesktopMode();
  // The tab opens while the click still counts, so the browser does not block it.
  const tab = desktop ? null : window.open("about:blank", "_blank");
  if (tab) {
    try {
      tab.document.title = "Starting app...";
      if (tab.document.body && tab.document.body.childElementCount === 0) {
        const msg = tab.document.createElement("p");
        msg.textContent = "Starting app, please wait...";
        msg.style.cssText = "font-family:system-ui,sans-serif;padding:24px;color:#52525b;";
        tab.document.body.appendChild(msg);
      }
    } catch {
      // Ignore cross-origin restrictions on blank window if any.
    }
  }
  let status = await getRuntimeStatusApi(projectId);
  if (!status?.running) {
    const started = await startRuntimeApi(projectId);
    if (!started.ok) {
      tab?.close();
      return { ok: false, message: started.message };
    }
    status = started.status;
  }
  if (!status.running) {
    tab?.close();
    return { ok: false, message: status.error || "The app did not start." };
  }
  const url = appAddress(status);
  if (desktop) {
    if (!openAppDestination(url)) {
      return { ok: false, message: "Could not open the app destination.", url };
    }
    return { ok: true };
  }
  if (!tab || tab.closed) {
    return { ok: false, message: "Popup blocked by browser.", url };
  }
  tab.opener = null;
  tab.location.href = url;
  return { ok: true };
}

export async function getRuntimeStatusApi(projectId: string, signal?: AbortSignal): Promise<RuntimeStatus | null> {
  try {
    const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/runtime/status`, {
      cache: "no-store",
      signal,
    });
    if (!res.ok) return null;
    return (await res.json()) as RuntimeStatus;
  } catch {
    return null;
  }
}

export async function listRuntimeStatusesApi(signal?: AbortSignal): Promise<RuntimeStatus[]> {
  try {
    const res = await fetch("/api/v1/runtimes", { cache: "no-store", signal });
    if (!res.ok) return [];
    return (await res.json()) as RuntimeStatus[];
  } catch {
    return [];
  }
}

export async function startRuntimeApi(projectId: string): Promise<{ ok: true; status: RuntimeStatus } | { ok: false; message: string }> {
  try {
    const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/runtime/start`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
    });
    const body = (await res.json().catch(() => ({}))) as Partial<RuntimeStatus> & {
      error?: string;
      message?: string;
      detail?: string;
    };
    if (!res.ok) {
      return { ok: false, message: body.message || body.detail || body.error || "Failed to start server." };
    }
    return { ok: true, status: body as RuntimeStatus };
  } catch {
    return { ok: false, message: "Could not reach workspace server." };
  }
}

export type RunAppResult =
  | { ok: true; url: string; artifact: CodegenArtifact; runtime: RuntimeStatus }
  | {
      ok: false;
      message: string;
      code?: string;
      artifact?: CodegenArtifact;
      runtime?: RuntimeStatus;
      logs?: string[];
    };

/**
 * Runs a project as the real app: saves it, generates and builds its code, starts its server, and gives the address.
 * Nothing here is a preview inside Studio, so the page runs without Studio's limits.
 */
export async function runAppApi(
  projectId: string,
  saveFirst: () => Promise<{ ok: boolean; message?: string }>,
): Promise<RunAppResult> {
  const saved = await saveFirst();
  if (!saved.ok) return { ok: false, message: saved.message || "Could not save the project." };
  const built = await runCodegenApi(projectId);
  if (!built.ok) return { ok: false, code: built.code, message: built.message };
  if (built.artifact.stale) {
    return {
      ok: false,
      artifact: built.artifact,
      message: "Project changed during verification. The completed build was saved as historical only; publish again to run the latest revision.",
    };
  }
  if (!built.artifact.ok || built.artifact.verified === false || built.artifact.publishReady === false) {
    const failed = built.artifact.steps?.find((step) => !step.ok);
    return {
      ok: false,
      artifact: built.artifact,
      message: built.artifact.message || `The app did not build${failed ? `: ${failed.name} failed` : ""}.`,
      logs: failed?.output ? [failed.output] : undefined,
    };
  }
  const started = await startRuntimeApi(projectId);
  if (!started.ok) return { ok: false, artifact: built.artifact, message: started.message };
  if (started.status.error || !started.status.running) {
    return {
      ok: false,
      artifact: built.artifact,
      runtime: started.status,
      message: started.status.error || "The server did not start.",
      logs: started.status.logs,
    };
  }
  return { ok: true, url: appAddress(started.status), artifact: built.artifact, runtime: started.status };
}

export async function stopRuntimeApi(projectId: string): Promise<{ ok: true; status: RuntimeStatus } | { ok: false; message: string }> {
  try {
    const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/runtime/stop`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
    });
    const body = (await res.json().catch(() => ({}))) as Partial<RuntimeStatus> & {
      error?: string;
      message?: string;
      detail?: string;
    };
    if (!res.ok) {
      return { ok: false, message: body.message || body.detail || body.error || "Failed to stop server." };
    }
    return { ok: true, status: body as RuntimeStatus };
  } catch {
    return { ok: false, message: "Could not reach workspace server." };
  }
}
