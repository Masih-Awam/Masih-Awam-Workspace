import { useMemo, useState } from "react";
import {
  Check,
  Copy,
  ExternalLink,
  FileCode2,
  FileLock2,
  PanelRightClose,
  ShieldAlert,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  auditStatusCopy,
  buildAgentTaskPrompt,
  ecosystemLabel,
  findingCountForNode,
  nodeLabel,
  resolveSeverityTone,
  severityLabel,
  sortFindings,
  type DependencyAuditRecord,
  type DependencyExplain,
  type DependencyFinding,
  type DependencyGraphData,
  type DependencyNode,
} from "@/domain/dependency-graph";
import { cn } from "@/lib/utils";
import { copyTextToClipboard, nodeDisplayName, pathText } from "./helpers";

interface BodyProps {
  summary: DependencyGraphData;
  node: DependencyNode | null;
  nodesById: ReadonlyMap<string, DependencyNode>;
  explain: DependencyExplain | null;
  explainLoading: boolean;
  explainError: string | null;
  findings: DependencyFinding[];
  isLastKnown: boolean;
  audit: DependencyAuditRecord | null;
  onSelectNode: (nodeId: string) => void;
  onOpenFile: (path: string, line?: number) => void;
  onShowPath?: () => void;
}

export function DependencyInspectorBody({
  summary,
  node,
  nodesById,
  explain,
  explainLoading,
  explainError,
  findings,
  isLastKnown,
  audit,
  onSelectNode,
  onOpenFile,
  onShowPath,
}: BodyProps) {
  const [copied, setCopied] = useState(false);
  const [copyError, setCopyError] = useState<string | null>(null);

  const root = useMemo(() => summary.roots.find((r) => r.rootId === node?.rootId), [summary.roots, node?.rootId]);
  const nodeFindings = useMemo(
    () => (node ? sortFindings(findings.filter((f) => f.instances.some((i) => i.nodeId === node.instanceId))) : []),
    [findings, node],
  );
  const matchingEvidence = useMemo(() => {
    if (!node) return [];
    const refs = node.evidenceRefs ?? [];
    return (summary.evidence ?? []).filter((e) => refs.includes(`evidence:${e.id}`) || (e.ecosystem === node.ecosystem && e.manifestPath === root?.manifestPath));
  }, [node, summary.evidence, root?.manifestPath]);

  if (!node) {
    return (
      <div className="flex flex-1 items-center justify-center p-6 text-center text-xs text-muted-foreground">
        Select a dependency to inspect its details.
      </div>
    );
  }

  const explainMatches = explain && explain.nodeId === node.instanceId;
  const auditCopy = auditStatusCopy(audit ?? summary.audit ?? null);
  const nodeFindingCount = findingCountForNode(findings, node.instanceId);

  const copyTask = async () => {
    setCopied(false);
    setCopyError(null);
    const names = new Map<string, string>();
    for (const [id, n] of nodesById) names.set(id, nodeDisplayName(n));
    const prompt = buildAgentTaskPrompt({
      projectId: summary.projectId,
      revision: summary.revision,
      treeDigest: summary.treeDigest,
      snapshotId: summary.snapshotId,
      node,
      explain: explainMatches ? explain : null,
      finding: nodeFindings[0] ?? null,
      findings: nodeFindings,
      nodeNames: names,
    });
    const ok = await copyTextToClipboard(prompt);
    if (ok) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } else {
      setCopyError("Clipboard unavailable. Select the task text manually from the agent workflow.");
    }
  };

  return (
    <div className="min-h-0 flex-1 space-y-3 overflow-y-auto p-3 text-xs">
      <div>
        <div className="break-all text-sm font-semibold text-foreground">{node.name}</div>
        <div className="mt-0.5 flex flex-wrap items-center gap-1.5 font-mono text-[11px] text-muted-foreground">
          <span>{node.version || node.declaredRange || "Unresolved"}</span>
          {node.version && node.declaredRange ? <span>· declared {node.declaredRange}</span> : null}
        </div>
        {node.purl ? <p className="mt-1 break-all font-mono text-[10px] text-muted-foreground">{node.purl}</p> : null}
        <p className="mt-1 text-[11px] text-muted-foreground">
          {ecosystemLabel(node.ecosystem)} · {node.rootId}
          {node.direct ? " · direct" : " · transitive"}
        </p>
      </div>

      <section>
        <SectionHeading>Status</SectionHeading>
        <div className="space-y-1 text-[11px]">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <span className={cn("font-medium", node.status === "resolved" ? "text-success" : "text-warning")}>
              {node.status === "resolved" ? "Resolved" : node.status === "declared" ? "Declared only" : "Unresolved"}
            </span>
            <span className="text-muted-foreground">· scope {node.scope || "unknown"}</span>
            <span className="text-muted-foreground">· source {node.sourceKind}</span>
          </div>
          {explainMatches && explain?.statusExplanation ? <p className="leading-snug text-muted-foreground">{explain.statusExplanation}</p> : null}
          {!node.auditEligible && node.category !== "root" ? (
            <p className="leading-snug text-muted-foreground">
              Excluded from OSV scan: {node.auditExcluded || "public registry source not established"}.
            </p>
          ) : null}
          {matchingEvidence.map((e) => (
            <p key={e.id} className="rounded border border-border bg-muted/25 px-2 py-1 text-[10px] leading-snug text-muted-foreground">
              Agent-reported resolution · r{e.revision} · {new Date(e.reportedAt).toLocaleString()} · {e.collector}
              {e.collectorVersion ? ` ${e.collectorVersion}` : ""} · <span className="font-medium text-foreground">AGENT_REPORTED</span>, not TRUSTED_VERIFIED
            </p>
          ))}
        </div>
      </section>

      <section>
        <SectionHeading>Sources</SectionHeading>
        <div className="flex flex-wrap gap-1.5">
          <Button
            type="button"
            size="xs"
            variant="outline"
            className="h-6 text-[11px]"
            disabled={!node.manifestPath}
            title={node.manifestPath ? node.manifestPath : "No manifest file anchor recorded for this instance."}
            onClick={() => node.manifestPath && onOpenFile(node.manifestPath, node.line || undefined)}
          >
            <FileCode2 className="size-3" /> Open manifest
          </Button>
          <Button
            type="button"
            size="xs"
            variant="outline"
            className="h-6 text-[11px]"
            disabled={!root?.lockfilePath}
            title={root?.lockfilePath ? root.lockfilePath : "No lockfile recorded for this root."}
            onClick={() => root?.lockfilePath && onOpenFile(root.lockfilePath)}
          >
            <FileLock2 className="size-3" /> Open lockfile
          </Button>
        </div>
        <dl className="mt-1.5 space-y-0.5 text-[10px] text-muted-foreground">
          {node.manifestPath ? (
            <div className="flex min-w-0 gap-1">
              <dt className="shrink-0">Manifest:</dt>
              <dd className="break-all font-mono">{node.manifestPath}{node.line ? `:${node.line}` : ""}</dd>
            </div>
          ) : null}
          {root?.lockfilePath ? (
            <div className="flex min-w-0 gap-1">
              <dt className="shrink-0">Lockfile:</dt>
              <dd className="break-all font-mono">{root.lockfilePath}</dd>
            </div>
          ) : null}
          {node.sourceKind !== "root" && node.source ? (
            <div className="flex min-w-0 gap-1">
              <dt className="shrink-0">Source:</dt>
              <dd className="break-all font-mono">{node.source}</dd>
            </div>
          ) : null}
          {node.evidenceRefs && node.evidenceRefs.length > 0 ? (
            <div className="flex min-w-0 gap-1">
              <dt className="shrink-0">Evidence:</dt>
              <dd className="break-all font-mono">{node.evidenceRefs.join(", ")}</dd>
            </div>
          ) : null}
        </dl>
      </section>

      <section>
        <div className="mb-1 flex items-center justify-between gap-2">
          <SectionHeading className="mb-0">Why installed?</SectionHeading>
          {onShowPath ? (
            <Button type="button" size="xs" variant="ghost" className="h-5 px-1.5 text-[10px]" onClick={onShowPath}>
              Show path
            </Button>
          ) : null}
        </div>
        {explainLoading ? (
          <p className="text-[11px] text-muted-foreground">Loading dependency paths...</p>
        ) : explainError ? (
          <p className="text-[11px] text-destructive">{explainError}</p>
        ) : explainMatches ? (
          <div className="space-y-1">
            <p className="text-[10px] text-muted-foreground">
              Root context: {explain.rootContext || node.rootId} · {explain.direct ? "direct dependency" : "transitive dependency"}
            </p>
            {explain.paths.length === 0 ? (
              <p className="text-[11px] text-muted-foreground">
                {node.status === "unresolved" ? "No resolved path is available for this unresolved requirement." : "No root-to-instance path found within the bounded search."}
              </p>
            ) : (
              explain.paths.map((p, i) => (
                <p key={i} className="break-words rounded border border-border/70 bg-muted/20 px-1.5 py-1 font-mono text-[10px] leading-relaxed">
                  {pathText(p.nodeIds, nodesById)}
                </p>
              ))
            )}
            {explain.pathsTruncated ? (
              <p className="text-[10px] text-muted-foreground">More paths omitted (bounded to 10 paths and 20 hops).</p>
            ) : null}
          </div>
        ) : (
          <p className="text-[11px] text-muted-foreground">Select this dependency to load its bounded root paths.</p>
        )}
      </section>

      <section>
        <SectionHeading>Used by / Depends on</SectionHeading>
        {explainMatches ? (
          <div className="space-y-1.5">
            <NodeLinkGroup label="Used by" nodes={explain.parents} onSelectNode={onSelectNode} />
            <NodeLinkGroup label="Depends on" nodes={explain.children} onSelectNode={onSelectNode} />
            <div className="space-y-1 border-t border-border/60 pt-1.5">
              <p className="text-[10px] text-muted-foreground">
                Impact paths (reverse dependents; not a claim that an upgrade is safe or reachable):
              </p>
              {explain.impact.length === 0 ? (
                <p className="text-[11px] text-muted-foreground">No reverse dependent path is recorded.</p>
              ) : (
                explain.impact.map((p, i) => (
                  <p key={i} className="break-words rounded border border-border/70 bg-muted/20 px-1.5 py-1 font-mono text-[10px] leading-relaxed">
                    {pathText(p.nodeIds, nodesById)}
                  </p>
                ))
              )}
              {explain.impactTruncated ? (
                <p className="text-[10px] text-muted-foreground">More impact paths omitted (bounded to 10 paths and 20 hops).</p>
              ) : null}
            </div>
          </div>
        ) : (
          <p className="text-[11px] text-muted-foreground">Relationships load with the dependency explanation.</p>
        )}
      </section>

      <section>
        <SectionHeading>Findings</SectionHeading>
        {node.category !== "root" && !node.auditEligible ? (
          <p className="text-[11px] text-muted-foreground">
            Not scanned for this instance: {node.auditExcluded || "public registry source not established"}.
          </p>
        ) : null}
        {nodeFindings.length > 0 ? (
          <div className="space-y-1.5">
            {isLastKnown ? <p className="text-[10px] text-warning">Last known findings (retained after scan failure).</p> : null}
            {nodeFindings.map((f) => (
              <div key={`${f.advisoryId}:${f.package.name}@${f.package.version}`} className="rounded border border-border p-2">
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className={cn("inline-flex items-center gap-1 text-[11px] font-medium", resolveSeverityTone(f.severity))}>
                    <ShieldAlert className="size-3.5" /> {severityLabel(f.severity)}
                  </span>
                  <span className="font-mono text-[10px] text-foreground">{f.advisoryId}</span>
                  {f.advisoryIds && f.advisoryIds.length > 1 ? (
                    <span className="truncate font-mono text-[9px] text-muted-foreground">+{f.advisoryIds.length - 1}</span>
                  ) : null}
                </div>
                <p className="mt-1 text-[11px] leading-snug text-foreground">{f.summary}</p>
                {f.affectedRange ? <p className="mt-0.5 font-mono text-[10px] text-muted-foreground">Affected: {f.affectedRange}</p> : null}
                <p className="mt-0.5 text-[10px] text-muted-foreground">
                  {f.fixedVersions && f.fixedVersions.length > 0
                    ? `Fixed candidates: ${f.fixedVersions.join(", ")}`
                    : "No fixed version reported"}
                </p>
                <a
                  className="mt-1 inline-flex items-center gap-1 text-[10px] text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
                  href={f.sourceUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  OSV advisory <ExternalLink className="size-3" />
                </a>
              </div>
            ))}
          </div>
        ) : nodeFindings.length === 0 && node.category !== "root" ? (
          <p className="text-[11px] text-muted-foreground">
            {node.auditEligible
              ? auditCopy.tone === "success"
                ? "No known vulnerabilities in the scanned scope."
                : auditCopy.tone === "warning" && audit?.status === "partial"
                  ? "No findings in scanned subset."
                  : audit?.status === "failed"
                    ? "Scan failed; this instance has not been confirmed clean."
                    : audit?.status === "scanning"
                      ? "Scanning vulnerabilities..."
                      : "Not scanned."
              : "Not scanned for this instance."}
          </p>
        ) : null}
      </section>

      <div className="space-y-1 border-t border-border pt-3">
        <Button type="button" size="sm" variant="outline" className="h-7 w-full gap-1.5 text-xs" onClick={() => void copyTask()}>
          {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
          {copied ? "Copied agent task" : "Copy agent task"}
        </Button>
        {copyError ? <p className="text-[10px] text-destructive">{copyError}</p> : null}
        <p className="text-[10px] leading-snug text-muted-foreground">
          Copy this task into the agent/task workflow you choose. Nothing is sent or executed from the Workspace UI.
        </p>
      </div>
      {nodeFindingCount > 0 ? <span className="sr-only">{nodeFindingCount} findings affect this instance</span> : null}
    </div>
  );
}

export function DependencyInspectorPanel(props: BodyProps & { onCollapse?: () => void; width?: number }) {
  return (
    <aside
      aria-label="Dependency details"
      className="flex h-full min-h-0 shrink-0 flex-col border-l border-border bg-card"
      style={{ width: props.width ?? 300 }}
    >
      <div className="flex h-10 shrink-0 items-center justify-between border-b border-border px-3">
        <span className="text-xs font-semibold">Details</span>
        {props.onCollapse ? (
          <Button type="button" variant="ghost" size="icon-xs" aria-label="Collapse details" onClick={props.onCollapse}>
            <PanelRightClose className="size-3.5" />
          </Button>
        ) : null}
      </div>
      <DependencyInspectorBody {...props} />
    </aside>
  );
}

function SectionHeading({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <h4 className={cn("mb-1 text-[10px] font-semibold uppercase tracking-wide text-muted-foreground", className)}>
      {children}
    </h4>
  );
}

function NodeLinkGroup({
  label,
  nodes,
  onSelectNode,
}: {
  label: string;
  nodes: DependencyNode[];
  onSelectNode: (id: string) => void;
}) {
  return (
    <div>
      <p className="mb-0.5 text-[10px] text-muted-foreground">{label} ({nodes.length})</p>
      {nodes.length === 0 ? (
        <p className="text-[11px] text-muted-foreground">None in the resolved graph.</p>
      ) : (
        <div className="flex flex-wrap gap-1">
          {nodes.map((n) => (
            <button
              key={n.instanceId}
              type="button"
              title={nodeLabel(n)}
              onClick={() => onSelectNode(n.instanceId)}
              className="max-w-full truncate rounded border border-border bg-muted/30 px-1.5 py-0.5 font-mono text-[10px] hover:border-ring"
            >
              {nodeLabel(n)}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
