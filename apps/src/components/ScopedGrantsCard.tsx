import { useEffect, useState } from "react";
import { KeyRound, ShieldAlert } from "lucide-react";
import { issueIdeGrantApi, listIdeGrantsApi, revokeIdeGrantApi } from "@/adapters/ide-api";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { IdeExecutionGrant, IdeGrantAuditEvent, IdeMCPCredential } from "@/domain/ide";
import { authoringModeOf } from "@/domain/project";
import { useProjectsStore } from "@/store/projects-store";

export function ScopedGrantsCard() {
  const projects = useProjectsStore((s) => s.projects);
  const highCodeProjects = projects.filter((p) => authoringModeOf(p) === "highcode");
  const [selectedProjectId, setSelectedProjectId] = useState("");
  const projectId = selectedProjectId || highCodeProjects[0]?.id || "";

  const [grants, setGrants] = useState<Array<IdeExecutionGrant & { statusLabel: string }>>([]);
  const [audit, setAudit] = useState<IdeGrantAuditEvent[]>([]);
  const [credentials, setCredentials] = useState<IdeMCPCredential[]>([]);
  const [selectedCredId, setSelectedCredId] = useState("");
  const [busy, setBusy] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const toGrantRows = (items: IdeExecutionGrant[]) => {
    const now = new Date().getTime();
    return items.map((g) => ({
      ...g,
      statusLabel: g.revokedAt ? "revoked" : Date.parse(g.expiresAt) <= now ? "expired" : g.consumedAt ? "consumed" : "active",
    }));
  };

  useEffect(() => {
    if (!projectId) return;
    let cancelled = false;
    void listIdeGrantsApi(projectId).then((res) => {
      if (cancelled) return;
      if (!res.ok) {
        setErrorMsg(res.message);
        return;
      }
      setErrorMsg(null);
      setGrants(toGrantRows(res.data.grants));
      setAudit(res.data.audit);
      setCredentials(res.data.credentials);
      setSelectedCredId((prev) => prev || res.data.credentials[0]?.credentialId || "");
    });
    return () => {
      cancelled = true;
    };
  }, [projectId]);

  if (highCodeProjects.length === 0) return null;

  const activeCredId = selectedCredId || credentials[0]?.credentialId || "";

  const reload = async () => {
    if (!projectId) return;
    const res = await listIdeGrantsApi(projectId);
    if (res.ok) {
      setGrants(toGrantRows(res.data.grants));
      setAudit(res.data.audit);
      setCredentials(res.data.credentials);
    }
  };

  const handleIssue = async () => {
    if (!projectId || !activeCredId) return;
    setBusy(true);
    setErrorMsg(null);
    const res = await issueIdeGrantApi(projectId, {
      kind: "dev_session",
      credentialId: activeCredId,
      capability: "sandbox.dev",
      tasks: ["go_test", "go_build", "go_vet", "go_run_cli", "cargo_check", "cargo_test", "cargo_build", "node_test", "node_run_cli", "lsp"],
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
            onChange={(e) => setSelectedProjectId(e.target.value)}
            className="h-7 rounded border border-border bg-background px-2 text-xs"
          >
            {highCodeProjects.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
          <select
            aria-label="Target agent credential"
            value={activeCredId}
            onChange={(e) => setSelectedCredId(e.target.value)}
            className="h-7 max-w-44 rounded border border-border bg-background px-2 font-mono text-[11px]"
          >
            {credentials.length === 0 ? (
              <option value="">No active MCP token</option>
            ) : (
              credentials.map((c) => (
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

      {errorMsg && (
        <div role="alert" className="flex items-center gap-1.5 rounded border border-destructive/30 bg-destructive/10 px-2.5 py-1.5 text-[11px] text-destructive">
          <ShieldAlert className="size-3.5 shrink-0" />
          <span>{errorMsg}</span>
        </div>
      )}

      {grants.length > 0 && (
        <div className="space-y-1">
          {grants.slice(0, 5).map((g) => {
            const st = g.statusLabel;
            return (
              <div key={g.id} className="flex items-center justify-between gap-2 rounded border border-border/70 bg-background/50 px-2.5 py-1.5">
                <div className="flex min-w-0 items-center gap-2">
                  <Badge variant={st === "active" ? "secondary" : "outline"} className="text-[10px]">
                    {st}
                  </Badge>
                  <span className="truncate font-mono text-[11px]">{g.credentialId}</span>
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

      {audit.length > 0 && (
        <div className="max-h-24 overflow-y-auto rounded border border-border/60 bg-background/40 p-2 font-mono text-[10px] text-muted-foreground">
          {audit.slice(0, 5).map((ev) => (
            <div key={`${ev.timestamp}:${ev.grantId}:${ev.action}`} className="truncate">
              {ev.action} · {ev.capability} · {ev.grantId}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
