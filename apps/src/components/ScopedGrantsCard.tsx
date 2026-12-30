import { useCallback, useEffect, useRef, useState } from "react";
import { KeyRound, ShieldAlert } from "lucide-react";
import { getIdeWorkspaceApi, issueIdeGrantApi, listIdeGrantsApi, revokeIdeGrantApi } from "@/features/ide";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { IdeExecutionGrant, IdeGrantAuditEvent, IdeMCPCredential } from "@/features/ide";
import { authoringModeOf } from "@/domain/project";
import { useProjectsStore } from "@/shared/state/projects-store";

const BASE_DEV_TASKS = [
  "go_test",
  "go_build",
  "go_vet",
  "go_run_cli",
  "cargo_check",
  "cargo_test",
  "cargo_build",
  "node_test",
  "node_run_cli",
  "lsp",
] as const;

export function ScopedGrantsCard() {
  const projects = useProjectsStore((s) => s.projects);
  const highCodeProjects = projects.filter((p) => authoringModeOf(p) === "highcode");
  const [selectedProjectId, setSelectedProjectId] = useState("");
  const projectId = selectedProjectId || highCodeProjects[0]?.id || "";

  const [loadedProjectId, setLoadedProjectId] = useState("");
  const [grants, setGrants] = useState<Array<IdeExecutionGrant & { statusLabel: string }>>([]);
  const [audit, setAudit] = useState<IdeGrantAuditEvent[]>([]);
  const [credentials, setCredentials] = useState<IdeMCPCredential[]>([]);
  const [selectedCredId, setSelectedCredId] = useState("");
  const [allowPreview, setAllowPreview] = useState(true);
  const [allowVerify, setAllowVerify] = useState(true);
  const [components, setComponents] = useState<Array<{ id: string; language: string; manifest: string }>>([]);
  const [selectedComponent, setSelectedComponent] = useState("");
  const [busy, setBusy] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const genRef = useRef(0);
  const abortRef = useRef<AbortController | null>(null);

  const toGrantRows = (items: IdeExecutionGrant[]) => {
    const now = new Date().getTime();
    return items.map((g) => ({
      ...g,
      statusLabel: g.revokedAt ? "revoked" : Date.parse(g.expiresAt) <= now ? "expired" : g.consumedAt ? "consumed" : "active",
    }));
  };

  const loadGrants = useCallback(async (targetProjectId: string) => {
    if (!targetProjectId) return;
    const gen = ++genRef.current;
    abortRef.current?.abort();
    const ac = new AbortController();
    abortRef.current = ac;
    const res = await listIdeGrantsApi(targetProjectId, ac.signal);
    if (ac.signal.aborted || gen !== genRef.current) return;
    setLoadedProjectId(targetProjectId);
    if (!res.ok) {
      setGrants([]);
      setAudit([]);
      setCredentials([]);
      setSelectedCredId("");
      setErrorMsg(res.message);
      return;
    }
    setErrorMsg(null);
    setGrants(toGrantRows(res.data.grants));
    setAudit(res.data.audit);
    setCredentials(res.data.credentials);
    setSelectedCredId((prev) =>
      res.data.credentials.some((c) => c.credentialId === prev)
        ? prev
        : (res.data.credentials[0]?.credentialId || ""),
    );
  }, []);

  const cancelGrantsLoad = useCallback(() => {
    genRef.current++;
    abortRef.current?.abort();
    abortRef.current = null;
  }, []);

  useEffect(() => {
    if (!projectId) return;
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void loadGrants(projectId);
    });
    return () => {
      cancelled = true;
      cancelGrantsLoad();
    };
  }, [projectId, loadGrants, cancelGrantsLoad]);

  useEffect(() => {
    if (!projectId) return;
    let cancelled = false;
    const ac = new AbortController();
    void Promise.resolve().then(() => {
      if (cancelled || ac.signal.aborted) return;
      setComponents([]);
      setSelectedComponent("");
      return getIdeWorkspaceApi(projectId, undefined, ac.signal).then((res) => {
        if (cancelled || ac.signal.aborted) return;
        setComponents(res.ok ? res.data.project.components.map((c) => ({ id: c.id, language: c.language, manifest: c.manifest })) : []);
      });
    });
    return () => {
      cancelled = true;
      ac.abort();
    };
  }, [projectId]);

  if (highCodeProjects.length === 0) return null;

  const isCurrentProject = loadedProjectId === projectId;
  const visibleGrants = isCurrentProject ? grants : [];
  const visibleAudit = isCurrentProject ? audit : [];
  const visibleCredentials = isCurrentProject ? credentials : [];
  const visibleComponents = isCurrentProject ? components : [];
  const visibleErrorMsg = isCurrentProject ? errorMsg : null;

  const activeCredId = visibleCredentials.some((c) => c.credentialId === selectedCredId)
    ? selectedCredId
    : (visibleCredentials[0]?.credentialId || "");

  const reload = async () => {
    if (!projectId) return;
    await loadGrants(projectId);
  };

  const handleIssue = async () => {
    if (!projectId || !activeCredId) return;
    const tasks: string[] = [...BASE_DEV_TASKS];
    if (allowPreview) tasks.push("preview");
    if (allowVerify) tasks.push("verify");
    setBusy(true);
    setErrorMsg(null);
    const res = await issueIdeGrantApi(projectId, {
      kind: "dev_session",
      credentialId: activeCredId,
      capability: "sandbox.dev",
      tasks,
      ...(selectedComponent ? { component: selectedComponent } : {}),
      ttlSeconds: 900,
    });
    setBusy(false);
    if (!res.ok) {
      setErrorMsg(res.message);
      return;
    }
    await reload();
  };

  const handleRevoke = async (grantId: string) => {
    if (!projectId) return;
    setBusy(true);
    const res = await revokeIdeGrantApi(projectId, grantId, "revoked in Workspace Settings");
    setBusy(false);
    if (!res.ok) {
      setErrorMsg(res.message);
      return;
    }
    await reload();
  };

  return (
    <div className="space-y-3 rounded-lg border border-border bg-card p-3.5 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 font-semibold text-foreground">
          <KeyRound className="size-3.5 text-primary" />
          <span>Scoped Execution Grants</span>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <select
            aria-label="Target High-Code project"
            value={projectId}
            onChange={(e) => {
              setSelectedProjectId(e.target.value);
              setSelectedCredId("");
              setErrorMsg(null);
            }}
            className="h-7 rounded border border-border bg-background px-2 text-xs"
          >
            {highCodeProjects.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
          {visibleComponents.length > 0 && (
            <select
              aria-label="Grant component scope"
              value={selectedComponent}
              disabled={!isCurrentProject || busy}
              onChange={(e) => setSelectedComponent(e.target.value)}
              className="h-7 max-w-44 rounded border border-border bg-background px-2 font-mono text-[11px]"
            >
              <option value="">Project-wide (all components)</option>
              {visibleComponents.map((component) => (
                <option key={component.id} value={component.id}>
                  {component.id} ({component.language})
                </option>
              ))}
            </select>
          )}
          <select
            aria-label="Target agent credential"
            value={activeCredId}
            disabled={!isCurrentProject}
            onChange={(e) => setSelectedCredId(e.target.value)}
            className="h-7 max-w-44 rounded border border-border bg-background px-2 font-mono text-[11px]"
          >
            {!isCurrentProject ? (
              <option value="">Loading tokens...</option>
            ) : visibleCredentials.length === 0 ? (
              <option value="">No active MCP token</option>
            ) : (
              visibleCredentials.map((c) => (
                <option key={c.credentialId} value={c.credentialId}>
                  {c.label}
                </option>
              ))
            )}
          </select>
          <Button type="button" size="xs" disabled={busy || !activeCredId} onClick={() => void handleIssue()}>
            Start Dev Session (15m)
          </Button>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-3 text-[11px] text-muted-foreground">
        <span className="font-medium text-foreground">Session tasks:</span>
        <span>dev + lsp</span>
        <label className="inline-flex cursor-pointer items-center gap-1">
          <input type="checkbox" checked={allowPreview} onChange={(e) => setAllowPreview(e.target.checked)} />
          <span>preview</span>
        </label>
        <label className="inline-flex cursor-pointer items-center gap-1">
          <input type="checkbox" checked={allowVerify} onChange={(e) => setAllowVerify(e.target.checked)} />
          <span>verify</span>
        </label>
      </div>

      {!isCurrentProject && <PanelListSkeleton rows={2} label="Loading scoped execution grants..." />}

      {visibleErrorMsg && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded border border-destructive/30 bg-destructive/10 px-2.5 py-1.5 text-[11px] text-destructive">
          <div className="flex items-center gap-1.5">
            <ShieldAlert className="size-3.5 shrink-0" />
            <span>{visibleErrorMsg}</span>
          </div>
          <Button type="button" size="xs" variant="ghost" onClick={() => void loadGrants(projectId)}>
            Retry
          </Button>
        </div>
      )}

      {visibleGrants.length > 0 && (
        <div className="max-h-56 space-y-1 overflow-y-auto pr-0.5">
          {visibleGrants.map((g) => {
            const st = g.statusLabel;
            return (
              <div key={g.id} className="flex items-center justify-between gap-2 rounded border border-border/70 bg-background/50 px-2.5 py-1.5">
                <div className="flex min-w-0 flex-wrap items-center gap-2">
                  <Badge variant={st === "active" ? "secondary" : "outline"} className="text-[10px]">
                    {st}
                  </Badge>
                  <span className="truncate font-mono text-[11px]">{g.credentialId}</span>
                  <span className="text-[10px] text-muted-foreground">exp {new Date(g.expiresAt).toLocaleTimeString()}</span>
                  <span className="truncate text-[10px] text-muted-foreground">{g.tasks.join(", ")}</span>
                  <span className="truncate font-mono text-[10px] text-muted-foreground" title="Grant component scope">
                    Component scope: {g.component || "project-wide"}
                  </span>
                </div>
                {st === "active" && (
                  <Button type="button" size="xs" variant="destructive" disabled={busy} onClick={() => void handleRevoke(g.id)}>
                    Revoke
                  </Button>
                )}
              </div>
            );
          })}
        </div>
      )}

      {visibleAudit.length > 0 && (
        <div className="max-h-24 overflow-y-auto rounded border border-border/60 bg-background/40 p-2 font-mono text-[10px] text-muted-foreground">
          {visibleAudit.slice(0, 5).map((ev) => (
            <div key={`${ev.timestamp}:${ev.grantId}:${ev.action}`} className="truncate">
              {ev.action} · {ev.capability} · {ev.grantId}{ev.component ? ` · ${ev.component}` : ""}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
