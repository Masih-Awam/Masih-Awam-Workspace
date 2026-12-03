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

export async function getRuntimeStatusApi(projectId: string): Promise<RuntimeStatus | null> {
  try {
    const res = await fetch(`/api/projects/${encodeURIComponent(projectId)}/runtime/status`, {
      cache: "no-store",
    });
    if (!res.ok) return null;
    return (await res.json()) as RuntimeStatus;
  } catch {
    return null;
  }
}

export async function listRuntimeStatusesApi(): Promise<RuntimeStatus[]> {
  try {
    const res = await fetch("/api/runtime/statuses", { cache: "no-store" });
    if (!res.ok) return [];
    return (await res.json()) as RuntimeStatus[];
  } catch {
    return [];
  }
}

export async function startRuntimeApi(projectId: string): Promise<{ ok: true; status: RuntimeStatus } | { ok: false; message: string }> {
  try {
    const res = await fetch(`/api/projects/${encodeURIComponent(projectId)}/runtime/start`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
    });
    const body = (await res.json().catch(() => ({}))) as Partial<RuntimeStatus> & { error?: string; message?: string };
    if (!res.ok) {
      return { ok: false, message: body.message || body.error || "Failed to start server." };
    }
    return { ok: true, status: body as RuntimeStatus };
  } catch {
    return { ok: false, message: "Could not reach workspace server." };
  }
}

export async function stopRuntimeApi(projectId: string): Promise<{ ok: true; status: RuntimeStatus } | { ok: false; message: string }> {
  try {
    const res = await fetch(`/api/projects/${encodeURIComponent(projectId)}/runtime/stop`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
    });
    const body = (await res.json().catch(() => ({}))) as Partial<RuntimeStatus> & { error?: string; message?: string };
    if (!res.ok) {
      return { ok: false, message: body.message || body.error || "Failed to stop server." };
    }
    return { ok: true, status: body as RuntimeStatus };
  } catch {
    return { ok: false, message: "Could not reach workspace server." };
  }
}
