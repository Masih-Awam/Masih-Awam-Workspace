import { useCallback, useEffect, useRef, useState } from "react";
import { Check, Copy, KeyRound, ShieldCheck, Trash2 } from "lucide-react";
import {
  issueProjectGitHubGrantApi,
  listProjectGitHubGrantsApi,
  revokeProjectGitHubGrantApi,
  type GitHubGrantRecord,
  type McpCredentialOption,
} from "@/adapters/github-api";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from "@/components/ui/select";

interface Props {
  projectId: string;
  branch: string;
  localRevision: number;
  remoteHeadSha?: string;
}

export function GitHubGrantsSection({ projectId, branch, localRevision, remoteHeadSha }: Props) {
  const [expanded, setExpanded] = useState(false);
  const [grants, setGrants] = useState<GitHubGrantRecord[]>([]);
  const [credentials, setCredentials] = useState<McpCredentialOption[]>([]);
  const [selectedCred, setSelectedCred] = useState("");
  const [operation, setOperation] = useState<"commit_push" | "pull" | "create_branch" | "create_pr">("commit_push");
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const genRef = useRef(0);

  const load = useCallback(async () => {
    const gen = ++genRef.current;
    setLoading(true);
    setError(null);
    try {
      const res = await listProjectGitHubGrantsApi(projectId);
      if (gen !== genRef.current) return;
      setGrants(res.grants ?? []);
      setCredentials(res.credentials ?? []);
      if (res.credentials?.length) {
        setSelectedCred((prev) =>
          prev && res.credentials.some((c) => c.credentialId === prev)
            ? prev
            : res.credentials[0].credentialId,
        );
      }
    } catch (err) {
      if (gen !== genRef.current) return;
      setError(err instanceof Error ? err.message : "Failed to load GitHub grants.");
    } finally {
      if (gen === genRef.current) setLoading(false);
    }
  }, [projectId]);

  const cancelLoad = useCallback(() => {
    genRef.current++;
  }, []);

  useEffect(() => {
    if (!expanded) return;
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void load();
    });
    return () => {
      cancelled = true;
      cancelLoad();
    };
  }, [expanded, load, cancelLoad]);

  const handleIssue = async () => {
    if (!selectedCred) return;
    setBusy(true);
    setError(null);
    try {
      await issueProjectGitHubGrantApi(projectId, {
        credentialId: selectedCred,
        operation,
        branch,
        expectedLocalRevision: localRevision,
        expectedRemoteHead: remoteHeadSha || "",
        expectEmptyRemote: !remoteHeadSha && operation === "commit_push",
      });
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to issue GitHub grant.");
    } finally {
      setBusy(false);
    }
  };

  const handleRevoke = async (grantId: string) => {
    setBusy(true);
    setError(null);
    try {
      await revokeProjectGitHubGrantApi(projectId, grantId);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to revoke grant.");
    } finally {
      setBusy(false);
    }
  };

  const handleCopy = async (id: string) => {
    try {
      await navigator.clipboard.writeText(id);
      setCopiedId(id);
      window.setTimeout(() => setCopiedId(null), 1500);
    } catch {
      // Ignore clipboard failure
    }
  };

  const activeGrants = grants.filter((g) => !g.consumedAt && !g.revokedAt);

  return (
    <div className="rounded-md border border-border bg-muted/20 p-2.5">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-[11px] font-medium text-foreground">
          <ShieldCheck className="size-3.5 text-primary" />
          <span>MCP Agent Write Grants ({activeGrants.length} active)</span>
        </div>
        <Button type="button" size="xs" variant="ghost" onClick={() => setExpanded((v) => !v)}>
          {expanded ? "Hide" : "Manage"}
        </Button>
      </div>

      {expanded && (
        <div className="mt-2.5 space-y-2 border-t border-border pt-2.5">
          {error && (
            <div role="alert" className="flex items-center justify-between gap-2 text-[11px] text-destructive">
              <span>{error}</span>
              <Button type="button" size="xs" variant="ghost" onClick={() => void load()}>
                Retry
              </Button>
            </div>
          )}
          {loading && grants.length === 0 && credentials.length === 0 ? (
            <PanelListSkeleton rows={2} label="Loading GitHub grants..." />
          ) : credentials.length === 0 ? (
            <p className="text-[11px] text-muted-foreground">
              No active MCP Bearer credentials found. Generate one in Workspace Settings first.
            </p>
          ) : (
            <div className="flex flex-wrap items-center gap-2">
              <Select value={selectedCred} onValueChange={setSelectedCred}>
                <SelectTrigger className="h-7 w-40 text-[11px]"><SelectValue placeholder="Credential" /></SelectTrigger>
                <SelectContent>
                  {credentials.map((c) => (
                    <SelectItem key={c.credentialId} value={c.credentialId}>{c.label}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Select value={operation} onValueChange={(v) => setOperation(v as typeof operation)}>
                <SelectTrigger className="h-7 w-32 text-[11px]"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="commit_push">commit_push</SelectItem>
                  <SelectItem value="pull">pull</SelectItem>
                  <SelectItem value="create_branch">create_branch</SelectItem>
                  <SelectItem value="create_pr">create_pr</SelectItem>
                </SelectContent>
              </Select>
              <Button type="button" size="xs" disabled={busy || !selectedCred} onClick={() => void handleIssue()}>
                <KeyRound className="size-3" /> Issue Single-Use Grant
              </Button>
            </div>
          )}

          {activeGrants.length > 0 && (
            <ul className="space-y-1">
              {activeGrants.map((g) => (
                <li key={g.id} className="flex items-center justify-between gap-2 rounded border border-border bg-background/60 px-2 py-1 text-[11px]">
                  <div className="flex min-w-0 items-center gap-1.5">
                    <code className="truncate font-mono">{g.id}</code>
                    <Badge variant="outline" className="text-[10px]">{g.operation}</Badge>
                  </div>
                  <div className="flex items-center gap-1">
                    <Button type="button" size="xs" variant="ghost" onClick={() => void handleCopy(g.id)}>
                      {copiedId === g.id ? <Check className="size-3 text-primary" /> : <Copy className="size-3" />}
                    </Button>
                    <Button type="button" size="xs" variant="ghost" disabled={busy} onClick={() => void handleRevoke(g.id)}>
                      <Trash2 className="size-3 text-destructive" />
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  );
}
