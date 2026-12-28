import { useState } from "react";
import { Check, Copy, FileCode2, FileLock2, TriangleAlert } from "lucide-react";
import {
  DependencyPackageRow,
  DependencyRelationshipSection,
  DependencyVulnerabilityCard,
} from "@/components/DependencyPresentation";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  buildAgentTaskPrompt,
  ecosystemLabel,
  nodeFindingSeverity,
  nodeLabel,
  normalizeSeverity,
  severityLabel,
  sortFindings,
  type DependencyFinding,
  type DependencyNode,
  type DependencyRoot,
  type DependencySummaryResponse,
} from "@/domain/dependency-graph";
import { cn } from "@/lib/utils";
import { useDependencyStore } from "@/store/dependency-store";
import { copyTextToClipboard, nodeDisplayName } from "./helpers";

interface Props {
  node: DependencyNode;
  root?: DependencyRoot;
  summary: DependencySummaryResponse;
  findings: readonly DependencyFinding[];
  visibleFindings: readonly DependencyFinding[];
  nodesById: ReadonlyMap<string, DependencyNode>;
  isOpen: boolean;
  onToggle: (node: DependencyNode) => void;
  onOpenFile?: (path: string, line?: number) => void;
  onJumpToNode: (instanceId: string) => void;
  scanning: boolean;
  findingsPending: boolean;
  unloadedFindings: boolean;
  isLastKnown: boolean;
  effectiveStatus: string;
  effectiveStale: boolean;
  coverageVerified: boolean;
  showRootPath?: boolean;
  compact?: boolean;
}

function severityTone(sev: string | null): "destructive" | "warning" | "muted" {
  if (sev === "critical" || sev === "high") return "destructive";
  if (sev === "moderate" || sev === "low") return "warning";
  return "muted";
}

export function HighCodeDependencyRow({
  node,
  root,
  summary,
  findings,
  visibleFindings,
  nodesById,
  isOpen,
  onToggle,
  onOpenFile,
  onJumpToNode,
  scanning,
  findingsPending,
  unloadedFindings,
  isLastKnown,
  effectiveStatus,
  effectiveStale,
  coverageVerified,
  showRootPath = true,
  compact = false,
}: Props) {
  const explain = useDependencyStore((s) => s.explain);
  const explainLoading = useDependencyStore((s) => s.explainLoading);
  const explainError = useDependencyStore((s) => s.explainError);
  const selectedNodeId = useDependencyStore((s) => s.selectedNodeId);
  const selectNode = useDependencyStore((s) => s.selectNode);
  const loadExplain = useDependencyStore((s) => s.loadExplain);
  const [copied, setCopied] = useState(false);
  const [copyError, setCopyError] = useState<string | null>(null);

  const nodeFindings = sortFindings(visibleFindings.filter((f) => f.instances.some((i) => i.nodeId === node.instanceId)));
  const allNodeFindings = sortFindings(findings.filter((f) => f.instances.some((i) => i.nodeId === node.instanceId)));
  const highestSeverity = nodeFindingSeverity(visibleFindings, node.instanceId);
  const explainMatches = Boolean(explain && explain.nodeId === node.instanceId);
  const loadingExplain = explainLoading && (selectedNodeId === node.instanceId || !explainMatches);
  const rootHeading = root ? root.manifestPath || root.rootId : node.rootId;
  const nodeStatusLabel =
    node.status === "resolved" ? "Resolved" : node.status === "declared" ? "Declared only" : "Unresolved";

  const linkable = (n: DependencyNode) => {
    const target = nodesById.get(n.instanceId);
    return Boolean(target && target.category !== "root");
  };
  const childItems = (explainMatches ? explain?.children ?? [] : []).map((n) => ({
    key: n.instanceId,
    label: nodeLabel(n),
    title: `${nodeLabel(n)} · ${n.rootId}`,
    onClick: linkable(n) ? () => onJumpToNode(n.instanceId) : undefined,
  }));
  const parentItems = (explainMatches ? explain?.parents ?? [] : []).map((n) => ({
    key: n.instanceId,
    label: nodeLabel(n),
    title: `${nodeLabel(n)} · ${n.rootId}`,
    onClick: linkable(n) ? () => onJumpToNode(n.instanceId) : undefined,
  }));

  const retryExplain = () => {
    selectNode(node.instanceId);
    void loadExplain(summary.projectId, summary.revision, node.instanceId);
  };

  const copyTask = async () => {
    setCopyError(null);
    const nodeNames = new Map<string, string>();
    for (const n of summary.nodes) nodeNames.set(n.instanceId, nodeDisplayName(n));
    if (explainMatches && explain) {
      for (const n of [...explain.parents, ...explain.children]) {
        nodeNames.set(n.instanceId, nodeDisplayName(n));
      }
    }
    const prompt = buildAgentTaskPrompt({
      projectId: summary.projectId,
      revision: summary.revision,
      treeDigest: summary.treeDigest,
      snapshotId: summary.snapshotId,
      node,
      explain: explainMatches ? explain : null,
      finding: allNodeFindings[0] ?? null,
      findings: allNodeFindings,
      nodeNames,
    });
    const ok = await copyTextToClipboard(prompt);
    if (ok) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } else {
      setCopyError("Clipboard unavailable.");
    }
  };

  const vulnBadge = nodeFindings.length > 0 ? (
    <Badge
      variant="destructive"
      className="h-4 px-1 text-[9px]"
      title={highestSeverity ? `Highest severity: ${severityLabel(highestSeverity)}` : undefined}
    >
      {nodeFindings.length} vuln
    </Badge>
  ) : null;
  const versionText = (
    <span
      className="max-w-[4.75rem] truncate font-mono text-[10px] text-muted-foreground tabular-nums"
      title={node.version || node.declaredRange || "Unresolved"}
    >
      {node.version || node.declaredRange || "Unresolved"}
    </span>
  );

  return (
    <div data-instance-id={node.instanceId}>
    <DependencyPackageRow
      name={node.name}
      title={`${nodeLabel(node)} · ${node.rootId} · ${node.instanceId}`}
      expanded={isOpen}
      onToggle={() => onToggle(node)}
      meta={
        <>
          <span>{node.direct ? "Direct" : "Transitive"}</span>
          <span>{node.scope || "unknown"}</span>
          {showRootPath ? <span className="truncate font-mono">{rootHeading}</span> : null}
          {node.status !== "resolved" ? (
            <span className="inline-flex items-center gap-0.5 text-warning">
              <TriangleAlert className="size-2.5" /> {node.status === "declared" ? "Declared" : "Unresolved"}
            </span>
          ) : null}
        </>
      }
      trailing={
        compact ? (
          <div className="flex flex-col items-end gap-0.5">
            {vulnBadge}
            {versionText}
          </div>
        ) : (
          <>
            {vulnBadge}
            {versionText}
          </>
        )
      }
    >
      <div className="flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-[10px] text-muted-foreground">
        <span>{ecosystemLabel(node.ecosystem)}</span>
        {root ? <span className="break-all font-mono">{rootHeading}</span> : null}
        <span>{node.direct ? "Direct" : "Transitive"}</span>
        <span>{node.scope || "unknown"}</span>
        <span className={cn(node.status === "resolved" ? "text-success" : "text-warning")}>{nodeStatusLabel}</span>
        {node.declaredRange ? <span className="font-mono">declared {node.declaredRange}</span> : null}
      </div>

      {node.category !== "root" && node.auditEligible === false ? (
        <p className="text-[10px] leading-snug text-muted-foreground">
          Excluded: {node.auditExcluded || "public registry source not established"}.
        </p>
      ) : null}

      {nodeFindings.length > 0 ? (
        <div className="flex flex-col gap-1.5">
          {nodeFindings.map((finding, idx) => (
            <InlineFindingCard
              key={`${finding.advisoryId}:${finding.package.name}@${finding.package.version}:${idx}`}
              finding={finding}
            />
          ))}
        </div>
      ) : node.auditEligible === false ? null : (
        <p className="text-[10px] leading-snug text-muted-foreground">
          {scanning
            ? "Scanning…"
            : findingsPending
              ? "Loading findings…"
              : unloadedFindings
                ? "Findings unavailable"
                : isLastKnown
                  ? "No retained finding · not clean"
                  : coverageVerified
                    ? "No known vulnerabilities"
                    : effectiveStale || effectiveStatus === "stale"
                      ? "Stale result · rescan"
                      : effectiveStatus === "partial"
                        ? "Partial scan · not clean"
                        : effectiveStatus === "failed"
                          ? "Scan failed · not checked"
                          : "Not scanned"}
        </p>
      )}

      {explainMatches ? (
        <>
          <DependencyRelationshipSection
            label="Uses"
            items={childItems}
            emptyText="Leaf package (no sub-dependencies)"
          />
          <DependencyRelationshipSection
            label="Used by"
            items={parentItems}
            emptyText="Root project dependency"
          />
        </>
      ) : explainError && selectedNodeId === node.instanceId ? (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-1 rounded border border-destructive/30 bg-destructive/10 px-1.5 py-1 text-[10px] text-destructive"
        >
          <span>Could not load relationships: {explainError}</span>
          <Button type="button" size="xs" variant="outline" className="h-5 px-1.5 text-[10px]" onClick={retryExplain}>
            Retry
          </Button>
        </div>
      ) : (
        <>
          <DependencyRelationshipSection
            label="Uses"
            items={[]}
            loading={loadingExplain}
            loadingText="Loading relationships..."
            emptyText=""
          />
          <DependencyRelationshipSection
            label="Used by"
            items={[]}
            loading={loadingExplain}
            loadingText="Loading relationships..."
            emptyText=""
          />
        </>
      )}

      <div className="flex flex-wrap items-center gap-1 border-t border-border/60 pt-1.5">
        {node.manifestPath ? (
          <Button
            type="button"
            size="xs"
            variant="outline"
            className="h-6 px-1.5 text-[10px]"
            disabled={!onOpenFile}
            title={node.manifestPath}
            onClick={() => onOpenFile?.(node.manifestPath!, node.line || undefined)}
          >
            <FileCode2 className="size-3" /> Open manifest
          </Button>
        ) : null}
        {root?.lockfilePath ? (
          <Button
            type="button"
            size="xs"
            variant="outline"
            className="h-6 px-1.5 text-[10px]"
            disabled={!onOpenFile}
            title={root.lockfilePath}
            onClick={() => onOpenFile?.(root.lockfilePath!)}
          >
            <FileLock2 className="size-3" /> Open lockfile
          </Button>
        ) : null}
        <Button type="button" size="xs" variant="ghost" className="h-6 px-1.5 text-[10px]" onClick={() => void copyTask()}>
          {copied ? <Check className="size-3" /> : <Copy className="size-3" />}
          {copied ? "Copied agent task" : "Copy agent task"}
        </Button>
      </div>
      {copyError ? <p className="text-[10px] text-destructive">{copyError}</p> : null}
      {allNodeFindings.length > 0 ? (
        <span className="sr-only">{allNodeFindings.length} findings affect this instance</span>
      ) : null}
    </DependencyPackageRow>
    </div>
  );
}

function InlineFindingCard({ finding }: { finding: DependencyFinding }) {
  const sev = normalizeSeverity(finding.severity);
  return (
    <DependencyVulnerabilityCard
      severity={severityLabel(finding.severity)}
      title={finding.summary}
      tone={severityTone(sev)}
      metadata={
        <>
          <div className="font-mono break-all text-foreground/80">{finding.advisoryId}</div>
          {finding.affectedRange ? (
            <div>
              Affected: <span className="font-mono">{finding.affectedRange}</span>
            </div>
          ) : null}
          <div>
            {finding.fixedVersions && finding.fixedVersions.length > 0
              ? `Fixed candidates: ${finding.fixedVersions.join(", ")}`
              : "No fixed version reported"}
          </div>
          {finding.aliases && finding.aliases.length > 0 ? <div>Aliases: {finding.aliases.join(", ")}</div> : null}
          {finding.instances.length > 1 ? <div>{finding.instances.length} affected instances</div> : null}
        </>
      }
      link={{ href: finding.sourceUrl, label: "OSV advisory" }}
    />
  );
}
