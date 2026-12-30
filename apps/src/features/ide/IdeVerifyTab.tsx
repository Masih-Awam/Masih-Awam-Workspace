import { useCallback, useEffect, useState } from "react";
import { CheckCircle2, Download, Rocket, ShieldCheck } from "lucide-react";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  getIdeCurrentPublishedApi,
  listIdeReceiptsApi,
  publishIdeSourceApi,
  verifyIdeSourceApi,
} from "@/features/ide/api/ide-workloads-api";
import type { IdePublishedArtifact, IdeVerificationReceipt } from "@/features/ide/domain/ide";

export function IdeVerifyTab({ projectId, revision, diagnosticIssues = 0, onPublished }: { projectId: string; revision: number; diagnosticIssues?: number; onPublished?: () => void }) {
  const [receipts, setReceipts] = useState<IdeVerificationReceipt[]>([]);
  const [published, setPublished] = useState<IdePublishedArtifact | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);

  const loadVerifyState = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setLoadError(null);
    const [recRes, pubRes] = await Promise.all([
      listIdeReceiptsApi(projectId, signal),
      getIdeCurrentPublishedApi(projectId, signal),
    ]);
    if (signal?.aborted) return;
    setLoading(false);
    if (!recRes.ok) {
      setLoadError(recRes.message);
    } else {
      setReceipts(recRes.data.receipts);
    }
    if (pubRes.ok) setPublished(pubRes.data.published);
  }, [projectId]);

  useEffect(() => {
    const ac = new AbortController();
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void loadVerifyState(ac.signal);
    });
    return () => {
      cancelled = true;
      ac.abort();
    };
  }, [loadVerifyState, revision]);

  const handleVerify = async () => {
    setBusy(true);
    setStatusMsg(null);
    const res = await verifyIdeSourceApi(projectId, revision);
    setBusy(false);
    if (!res.ok) {
      setStatusMsg(res.message);
      return;
    }
    setReceipts((prev) => [res.data, ...prev]);
    setStatusMsg(`Receipt ${res.data.id} (${res.data.status})`);
  };

  const handlePublish = async (receiptId: string) => {
    setBusy(true);
    setStatusMsg(null);
    const res = await publishIdeSourceApi(projectId, receiptId);
    setBusy(false);
    if (!res.ok) {
      setStatusMsg(res.message);
      return;
    }
    setPublished(res.data);
    setStatusMsg(`Published r${res.data.revision} (${res.data.generationId})`);
    onPublished?.();
  };

  const handleExportZip = async () => {
    setBusy(true);
    setStatusMsg(null);
    try {
      const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/ide/export.zip`, {
        credentials: "same-origin",
      });
      const contentType = res.headers.get("content-type") ?? "";
      if (!res.ok || !contentType.includes("application/zip")) {
        const body = (await res.json().catch(() => null)) as { detail?: string; message?: string; error?: string } | null;
        setStatusMsg(body?.detail ?? body?.message ?? body?.error ?? `Export ZIP failed (${res.status})`);
        return;
      }
      const blob = await res.blob();
      const disposition = res.headers.get("content-disposition") ?? "";
      const match = /filename="([^"]+)"/.exec(disposition);
      const filename = match?.[1] ?? `${projectId}-r${revision}-source.zip`;
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
    } catch (err) {
      setStatusMsg(err instanceof Error ? err.message : "Export ZIP failed");
    } finally {
      setBusy(false);
    }
  };

  const currentReceipts = receipts.filter((r) => !r.stale && r.revision === revision);
  const staleReceipts = receipts.filter((r) => r.stale || r.revision !== revision);
  const latestPass = currentReceipts.find((r) => r.publishReady && r.status === "passed");
  const latestCurrent = currentReceipts[0];
  const hasIssues = diagnosticIssues > 0;

  const renderReceiptRow = (r: IdeVerificationReceipt) => {
    const issueDetail = r.checks.find((c) => c.status === "blocked" || c.status === "failed")?.detail;
    const displayStatus = r.stale || r.revision !== revision ? "stale" : r.status;
    return (
      <div key={r.id} className="flex flex-wrap items-center justify-between gap-2 rounded border border-border px-2 py-1">
        <div className="flex flex-wrap items-center gap-1.5">
          <Badge variant={displayStatus === "passed" ? "secondary" : "outline"}>{displayStatus}</Badge>
          <span className="font-mono text-[11px]">r{r.revision}</span>
          <span className="font-mono text-[11px] text-muted-foreground">{r.provenance}</span>
          {typeof r.coveragePercent === "number" && (
            <span className="text-[11px] text-muted-foreground">cov {r.coveragePercent.toFixed(1)}%</span>
          )}
          {issueDetail && <span className="text-[11px] text-destructive">{issueDetail}</span>}
        </div>
        {displayStatus === "passed" && r.publishReady && !hasIssues && (
          <Button type="button" size="xs" variant="ghost" disabled={busy} onClick={() => void handlePublish(r.id)}>
            Promote
          </Button>
        )}
      </div>
    );
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto p-3 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <Button type="button" size="xs" disabled={busy} onClick={() => void handleVerify()}>
            <ShieldCheck className="size-3" /> Run Trusted Verify
          </Button>
          {latestPass && !hasIssues && (
            <Button type="button" size="xs" variant="secondary" disabled={busy} onClick={() => void handlePublish(latestPass.id)}>
              <Rocket className="size-3" /> Publish Verified r{latestPass.revision}
            </Button>
          )}
          <Button type="button" size="xs" variant="outline" disabled={busy} onClick={() => void handleExportZip()}>
            <Download className="size-3" /> Export Source ZIP
          </Button>
        </div>
        {published && (
          <Badge variant="secondary" className="gap-1">
            <CheckCircle2 className="size-3" /> Published r{published.revision} ({published.provenance})
          </Badge>
        )}
      </div>
      {latestPass && hasIssues && (
        <p className="text-[11px] text-destructive">Cannot publish: {diagnosticIssues} error/warning(s) in Problems.</p>
      )}
      {loadError && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded border border-destructive/30 bg-destructive/10 px-2.5 py-1.5 text-[11px] text-destructive">
          <span>{loadError}</span>
          <Button type="button" size="xs" variant="ghost" onClick={() => void loadVerifyState()}>
            Retry
          </Button>
        </div>
      )}
      {statusMsg && <p className="text-[11px] text-muted-foreground">{statusMsg}</p>}
      {loading && receipts.length === 0 ? (
        <PanelListSkeleton rows={2} label="Loading verification receipts..." />
      ) : latestCurrent ? (
        <div className="space-y-1">{renderReceiptRow(latestCurrent)}</div>
      ) : (
        <p className="text-muted-foreground">No trusted verification receipts yet for r{revision}.</p>
      )}
      {staleReceipts.length > 0 && (
        <details className="text-[11px] text-muted-foreground">
          <summary className="cursor-pointer select-none hover:text-foreground">
            Previous revisions ({staleReceipts.length})
          </summary>
          <div className="mt-1 space-y-1">{staleReceipts.slice(0, 6).map(renderReceiptRow)}</div>
        </details>
      )}
    </div>
  );
}
