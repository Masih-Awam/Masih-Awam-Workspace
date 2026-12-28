import { useMemo, useState } from "react";
import {
  Check,
  Copy,
  ExternalLink,
  Loader2,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  TriangleAlert,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  auditScopeLabel,
  buildAgentTaskPrompt,
  ecosystemLabel,
  resolveSeverityTone,
  severityLabel,
  sortFindings,
  type DependencyFinding,
} from "@/domain/dependency-graph";
import { cn } from "@/lib/utils";
import { useDependencyStore } from "@/store/dependency-store";
import { copyTextToClipboard, findingsForCurrentSnapshot, nodeDisplayName, pathText } from "./helpers";

interface Props {
  onOpenScan: () => void;
}

export function DependencyFindingsView({ onOpenScan }: Props) {
  const summary = useDependencyStore((s) => s.summary);
  const graph = useDependencyStore((s) => s.graph);
  const projectId = useDependencyStore((s) => s.projectId);
  const rootId = useDependencyStore((s) => s.rootId);
  const audit = useDependencyStore((s) => s.audit);
  const lastKnownAudit = useDependencyStore((s) => s.lastKnownAudit);
  const scanStarting = useDependencyStore((s) => s.scanStarting);
  const scanError = useDependencyStore((s) => s.scanError);
  const explain = useDependencyStore((s) => s.explain);
  const explainLoading = useDependencyStore((s) => s.explainLoading);
  const auditLoading = useDependencyStore((s) => s.auditLoading);
  const selectedNodeId = useDependencyStore((s) => s.selectedNodeId);
  const selectNode = useDependencyStore((s) => s.selectNode);
  const loadExplain = useDependencyStore((s) => s.loadExplain);
  const startAudit = useDependencyStore((s) => s.startAudit);
  const clearScanError = useDependencyStore((s) => s.clearScanError);
  const [expanded, setExpanded] = useState<string | null>(null);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [copyError, setCopyError] = useState<string | null>(null);

  const data = graph ?? summary;
  const { findings: snapshotFindings, isLastKnown } = findingsForCurrentSnapshot(summary, audit, lastKnownAudit);
  const activeAudit = audit ?? (summary?.audit ? { ...summary.audit, findings: [] } : null);
  const staleByRevision = Boolean(summary && activeAudit && activeAudit.revision !== summary.revision);

  const ordered = sortFindings(snapshotFindings);
  const nodeById = useMemo(() => new Map((data?.nodes ?? []).map((n) => [n.instanceId, n])), [data?.nodes]);

  if (!summary || !data) return null;
  const workingRevision = summary.revision;
  const status = scanStarting ? "scanning" : activeAudit?.status ?? "not_scanned";
  const scanning = status === "scanning";
  const queried = activeAudit?.queried || activeAudit?.eligible || summary.consentPreview?.eligible || 0;
  const skipped = activeAudit?.skipped ?? activeAudit?.exclusions?.length ?? 0;
  const incompleteCompleted = status === "completed" && (activeAudit?.skipped ?? 0) > 0;
  const effectiveStatus = incompleteCompleted ? "partial" : status;
  const exclusions = activeAudit?.exclusions ?? [];
  const auditComplete = activeAudit?.auditComplete ?? false;
  const showClean = effectiveStatus === "completed" && auditComplete && ordered.length === 0 && skipped === 0;

  const retryScan = () => {
    clearScanError();
    void startAudit(projectId || summary.projectId, workingRevision, rootId);
  };

  const showPath = (f: DependencyFinding, key: string) => {
    if (expanded === key) {
      setExpanded(null);
      return;
    }
    const first = f.instances[0];
    if (!first) return;
    setExpanded(key);
    selectNode(first.nodeId, { openInspector: false });
    void loadExplain(projectId || summary.projectId, workingRevision, first.nodeId);
  };

  const copyTask = async (f: DependencyFinding, key: string) => {
    setCopyError(null);
    const first = f.instances[0];
    const node = first ? nodeById.get(first.nodeId) : undefined;
    if (!node) {
      setCopyError("No dependency instance is available for this advisory.");
      return;
    }
    const names = new Map<string, string>();
    for (const [id, n] of nodeById) names.set(id, nodeDisplayName(n));
    const prompt = buildAgentTaskPrompt({
      projectId: summary.projectId,
      revision: summary.revision,
      treeDigest: summary.treeDigest,
      snapshotId: summary.snapshotId,
      node,
      explain: explain?.nodeId === node.instanceId ? explain : null,
      finding: f,
      findings: [f],
      nodeNames: names,
    });
    const ok = await copyTextToClipboard(prompt);
    if (ok) {
      setCopiedKey(key);
      window.setTimeout(() => setCopiedKey((cur) => (cur === key ? null : cur)), 1800);
    } else {
      setCopyError("Clipboard unavailable.");
    }
  };

  const renderFinding = (f: DependencyFinding, idx: number, lastKnown = false) => {
    const key = `${lastKnown ? "last" : "cur"}:${f.advisoryId}:${f.package.name}@${f.package.version}:${idx}`;
    const first = f.instances[0];
    const isOpen = expanded === key;
    const explainMatches = Boolean(explain && first && explain.nodeId === first.nodeId);
    const names = new Map((data.nodes ?? []).map((n) => [n.instanceId, nodeDisplayName(n)]));
    return (
      <div key={key} className="border-b border-border/60 px-3 py-2.5 last:border-b-0" role="listitem">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className={cn("inline-flex items-center gap-1 text-[11px] font-semibold", resolveSeverityTone(f.severity))}>
                <ShieldAlert className="size-3.5" /> {severityLabel(f.severity)}
              </span>
              <span className="font-mono text-xs text-foreground">{f.advisoryId}</span>
              {lastKnown ? <span className="text-[10px] text-warning">last known</span> : null}
            </div>
            <p className="mt-0.5 break-all font-mono text-[10px] text-muted-foreground">
              {ecosystemLabel(f.package.ecosystem)}:{f.package.name}@{f.package.version}
              {f.instances.length > 1 ? ` · ${f.instances.length} instances` : ""}
            </p>
            <p className="mt-1 text-xs leading-snug text-foreground">{f.summary}</p>
            <div className="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 text-[10px] text-muted-foreground">
              {f.affectedRange ? <span>Affected: <span className="font-mono">{f.affectedRange}</span></span> : null}
              <span>
                {f.fixedVersions && f.fixedVersions.length > 0
                  ? `Fixed candidates: ${f.fixedVersions.join(", ")}`
                  : "No fixed version reported"}
              </span>
              {f.aliases && f.aliases.length > 0 ? <span>Aliases: {f.aliases.join(", ")}</span> : null}
            </div>
            {f.instances.length > 0 ? (
              <p className="mt-1 break-all font-mono text-[10px] text-muted-foreground">
                Instances: {f.instances.map((i) => `${i.name}@${i.version} (${i.rootId})`).join(", ")}
              </p>
            ) : null}
          </div>
          <a
            className="inline-flex shrink-0 items-center gap-1 text-[10px] text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
            href={f.sourceUrl}
            target="_blank"
            rel="noopener noreferrer"
          >
            OSV <ExternalLink className="size-3" />
          </a>
        </div>
        <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
          <Button
            type="button"
            size="xs"
            variant="outline"
            className="h-6 px-2 text-[11px]"
            disabled={!first}
            onClick={() => showPath(f, key)}
          >
            {isOpen ? "Hide path" : "Show path"}
          </Button>
          <Button
            type="button"
            size="xs"
            variant="ghost"
            className="h-6 px-2 text-[11px]"
            onClick={() => void copyTask(f, key)}
          >
            {copiedKey === key ? <Check className="size-3" /> : <Copy className="size-3" />}
            {copiedKey === key ? "Copied agent task" : "Copy agent task"}
          </Button>
        </div>
        {isOpen && first ? (
          <div className="mt-1.5 rounded border border-border bg-muted/20 p-2 text-[10px]">
            {explainLoading && selectedNodeId === first.nodeId ? (
              <p className="text-muted-foreground">Loading dependency path...</p>
            ) : explainMatches && explain ? (
              <div className="space-y-1">
                {explain.paths.length === 0 ? (
                  <p className="text-muted-foreground">No bounded root path is recorded for this instance.</p>
                ) : (
                  explain.paths.map((p, i) => (
                    <p key={i} className="break-words font-mono leading-relaxed text-foreground">
                      {pathText(p.nodeIds, names)}
                    </p>
                  ))
                )}
                {explain.pathsTruncated ? (
                  <p className="text-muted-foreground">More paths omitted (bounded search).</p>
                ) : null}
                <p className="text-muted-foreground">
                  Path evidence only; this is not a claim that vulnerable code is reachable at runtime.
                </p>
              </div>
            ) : (
              <p className="text-muted-foreground">Path unavailable for this instance.</p>
            )}
          </div>
        ) : null}
      </div>
    );
  };

  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="border-b border-border p-3">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <div className="flex min-w-0 items-start gap-2">
              {scanning ? (
                <Loader2 className="mt-0.5 size-4 shrink-0 animate-spin text-warning" />
              ) : showClean ? (
                <ShieldCheck className="mt-0.5 size-4 shrink-0 text-success" />
              ) : effectiveStatus === "failed" || (effectiveStatus === "completed" && ordered.length > 0) ? (
                <ShieldAlert className="mt-0.5 size-4 shrink-0 text-destructive" />
              ) : (
                <TriangleAlert className="mt-0.5 size-4 shrink-0 text-warning" />
              )}
              <div className="min-w-0">
                <h3 className={cn(
                  "text-xs font-semibold",
                  showClean ? "text-success" : effectiveStatus === "failed" || (effectiveStatus === "completed" && ordered.length > 0) ? "text-destructive" : effectiveStatus === "partial" || effectiveStatus === "scanning" || effectiveStatus === "stale" ? "text-warning" : "text-foreground",
                )}>
                  {scanning
                    ? `Scanning vulnerabilities...${queried > 0 ? ` (${queried} coordinate${queried === 1 ? "" : "s"})` : ""}`
                    : staleByRevision && activeAudit
                      ? `This result is for r${activeAudit.revision}. Refresh the graph to inspect r${summary.revision}.`
                      : effectiveStatus === "completed" && ordered.length === 0 && !showClean
                        ? "No findings in scanned subset"
                        : effectiveStatus === "partial" && ordered.length === 0
                          ? "No findings in scanned subset"
                          : effectiveStatus === "partial"
                            ? "Partial scan"
                            : effectiveStatus === "failed"
                              ? "Scan failed"
                              : effectiveStatus === "stale"
                                ? "Stale scan result"
                                : effectiveStatus === "completed"
                                  ? ordered.length === 0 ? "No known vulnerabilities" : `${ordered.length} finding${ordered.length === 1 ? "" : "s"}`
                                  : "Not scanned"}
                </h3>
                <p className="mt-0.5 text-[11px] leading-snug text-muted-foreground">
                  {scanning
                    ? `Requested ${queried} eligible coordinate${queried === 1 ? "" : "s"}; waiting for bounded OSV response.`
                    : effectiveStatus === "not_scanned"
                      ? "Not scanned. Public package coordinates are sent to OSV only after explicit confirmation."
                      : effectiveStatus === "failed"
                        ? `${activeAudit?.error?.detail || "The OSV scan did not complete."} Last known findings are kept labeled if available.`
                        : effectiveStatus === "partial" || (effectiveStatus === "completed" && !showClean)
                          ? `${activeAudit?.succeeded ?? 0} of ${activeAudit?.queried ?? queried} coordinates checked${skipped > 0 ? ` · ${skipped} excluded` : ""}. This is not a whole-project clean result.`
                          : effectiveStatus === "completed"
                            ? `${auditScopeLabel({ revision: activeAudit!.revision, queried: activeAudit!.queried, skipped: activeAudit!.skipped, exclusions: activeAudit!.exclusions ?? [] })}${activeAudit?.completedAt ? ` · ${new Date(activeAudit.completedAt).toLocaleString()}` : ""}`
                            : activeAudit?.error?.detail || ""}
                </p>
                {activeAudit?.error && effectiveStatus === "partial" ? (
                  <p className="mt-0.5 text-[10px] text-muted-foreground">{activeAudit.error.detail}</p>
                ) : null}
              </div>
            </div>
            <div className="flex shrink-0 items-center gap-1.5">
              {effectiveStatus === "not_scanned" ? (
                <Button type="button" size="sm" className="h-7 text-xs" onClick={onOpenScan}>
                  Scan vulnerabilities
                </Button>
              ) : effectiveStatus === "failed" ? (
                <Button type="button" size="sm" variant="outline" className="h-7 gap-1 text-xs" disabled={scanStarting} onClick={retryScan}>
                  <RefreshCw className={cn("size-3.5", scanStarting && "animate-spin")} /> Retry scan (same approved scope)
                </Button>
              ) : null}
            </div>
          </div>

          {scanError ? (
            <div role="alert" className="mt-2 flex flex-wrap items-center justify-between gap-2 rounded border border-destructive/30 bg-destructive/10 px-2 py-1.5 text-[11px] text-destructive">
              <span>Scan failed: {scanError}</span>
              <Button type="button" size="xs" variant="outline" onClick={clearScanError}>Close</Button>
            </div>
          ) : null}

          {exclusions.length > 0 && effectiveStatus !== "not_scanned" ? (
            <div className="mt-2 rounded border border-border bg-muted/20 p-2 text-[10px]">
              <p className="font-medium text-foreground">Excluded from scan ({activeAudit?.skipped ?? exclusions.length})</p>
              <div className="mt-1 space-y-0.5 text-muted-foreground">
                {exclusions.slice(0, 6).map((e) => (
                  <div key={`${e.ecosystem}:${e.name}@${e.version}:${e.reason}`} className="break-words">
                    <span className="font-mono text-foreground">{e.name}{e.version ? `@${e.version}` : ""}</span> — {e.reason}
                  </div>
                ))}
                {exclusions.length > 6 ? <div>…and {exclusions.length - 6} more exclusions</div> : null}
              </div>
            </div>
          ) : null}
        </div>

        {auditLoading && !activeAudit ? (
          <p className="p-3 text-xs text-muted-foreground">Loading audit result...</p>
        ) : null}

        <div role="list" aria-label="Vulnerability findings">
          {isLastKnown && ordered.length > 0 ? (
            <div className="border-b border-border bg-warning/10 px-3 py-1.5 text-[10px] text-warning">
              Last known findings for r{lastKnownAudit?.revision} — scan failed, so these are retained and labeled, not re-verified.
            </div>
          ) : null}
          {ordered.length > 0 ? ordered.map((f, idx) => renderFinding(f, idx, isLastKnown)) : null}
          {ordered.length === 0 && effectiveStatus === "not_scanned" ? (
            <p className="p-4 text-center text-xs text-muted-foreground">Not scanned. Scan vulnerabilities to check public package coordinates.</p>
          ) : null}
          {copyError ? <p className="p-3 text-xs text-destructive">{copyError}</p> : null}
        </div>
      </div>
    </div>
  );
}
