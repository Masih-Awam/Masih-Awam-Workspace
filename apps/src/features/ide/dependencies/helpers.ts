import {
  auditMatchesSummary,
  auditScopeLabel,
  normalizeDependencyRootId,
  type DependencyAuditRecord,
  type DependencyAuditSummary,
  type DependencyFinding,
  type DependencyNode,
  type DependencyRoot,
  type DependencySummaryResponse,
} from "@/domain/dependency-graph";

export function findingsForCurrentSnapshot(
  summary: DependencySummaryResponse | null | undefined,
  audit: DependencyAuditRecord | null | undefined,
  lastKnownAudit: DependencyAuditRecord | null | undefined,
  expectedRootId: string | null | undefined = "",
): { findings: DependencyFinding[]; isLastKnown: boolean; staleRevision?: number } {
  if (!summary) return { findings: [], isLastKnown: false };
  const findingsOf = (record: DependencyAuditRecord | null | undefined): DependencyFinding[] =>
    Array.isArray(record?.findings) ? record.findings : [];
  const matches = (record: DependencyAuditRecord | null | undefined) =>
    auditMatchesSummary(record, summary, expectedRootId);
  if (matches(audit)) {
    const currentFindings = findingsOf(audit);
    const previousFindings = findingsOf(lastKnownAudit);
    if (audit!.status === "failed" && currentFindings.length === 0 && matches(lastKnownAudit)) {
      return { findings: previousFindings, isLastKnown: true };
    }
    if (
      audit!.status === "scanning" &&
      matches(lastKnownAudit) &&
      previousFindings.length > 0
    ) {
      return { findings: previousFindings, isLastKnown: true };
    }
    return { findings: currentFindings, isLastKnown: false };
  }
  if (matches(lastKnownAudit) && lastKnownAudit!.status !== "scanning") {
    return { findings: findingsOf(lastKnownAudit), isLastKnown: true };
  }
  const expectedRoot = normalizeDependencyRootId(expectedRootId);
  const staleSource =
    audit &&
    audit.projectId === summary.projectId &&
    normalizeDependencyRootId(audit.rootId) === expectedRoot &&
    audit.revision !== summary.revision
      ? audit
      : lastKnownAudit &&
          lastKnownAudit.projectId === summary.projectId &&
          normalizeDependencyRootId(lastKnownAudit.rootId) === expectedRoot &&
          lastKnownAudit.revision !== summary.revision
        ? lastKnownAudit
        : null;
  if (staleSource) {
    return { findings: [], isLastKnown: false, staleRevision: staleSource.revision };
  }
  return { findings: [], isLastKnown: false };
}

export function rootHeading(root: DependencyRoot): string {
  return root.manifestPath || root.rootId;
}

export function rootNoticeText(state: string | null): string | null {
  if (state === "missing_lock") return "Lockfile missing";
  if (state === "missing_go_evidence") return "Evidence needed";
  if (state === "unsupported") return "Unsupported";
  if (state === "error") return "Unreadable";
  if (state === "empty") return "Empty";
  return null;
}

export function rootNoticeHint(state: string | null): string | null {
  if (state === "missing_lock") return "Resolve and commit the lockfile with your agent.";
  if (state === "missing_go_evidence") return "Ask your agent to collect the Go module graph for this revision.";
  return null;
}

export function auditDetailText(input: {
  summary: DependencySummaryResponse;
  auditForDisplay: DependencyAuditSummary | null;
  rootsEmpty: boolean;
  scanning: boolean;
  findingsPending: boolean;
  unloadedFindings: boolean;
  effectiveStatus: string;
  staleRevision?: number;
  skipped: number;
}): string {
  const { summary, auditForDisplay, rootsEmpty, scanning, findingsPending, unloadedFindings, effectiveStatus, staleRevision, skipped } = input;
  if (rootsEmpty) return `No supported manifests found in r${summary.revision}. Not audited.`;
  if (scanning) {
    const requested = auditForDisplay?.queried || auditForDisplay?.eligible || summary.consentPreview?.eligible || 0;
    return requested > 0
      ? `Checking ${requested} coordinate${requested === 1 ? "" : "s"}...`
      : "Starting scan...";
  }
  if (findingsPending) return "Loading findings...";
  if (unloadedFindings) return "Findings could not be loaded. Retry the scan.";
  if (effectiveStatus === "not_scanned") return "No scan yet.";
  if (effectiveStatus === "failed") return auditForDisplay?.error?.detail || "OSV scan failed.";
  if (effectiveStatus === "partial") {
    const succeeded = auditForDisplay?.succeeded ?? 0;
    const queried = auditForDisplay?.queried ?? 0;
    const excluded = skipped > 0 ? ` · ${skipped} excluded` : "";
    return `${succeeded} of ${queried} checked${excluded}. Not a clean result.${auditForDisplay?.error?.detail ? ` ${auditForDisplay.error.detail}` : ""}`;
  }
  if (effectiveStatus === "stale" || staleRevision !== undefined) {
    return `Last known result for r${auditForDisplay?.revision ?? staleRevision ?? summary.revision}. Rescan to refresh.`;
  }
  if (effectiveStatus === "unsupported") return auditForDisplay?.error?.detail || "Scanning is not supported for this project.";
  if (effectiveStatus === "completed" && auditForDisplay) {
    const scope = auditScopeLabel({
      revision: auditForDisplay.revision,
      queried: auditForDisplay.queried,
      skipped: auditForDisplay.skipped,
      exclusions: auditForDisplay.exclusions ?? [],
    });
    const completedAt = auditForDisplay.completedAt ? ` · ${new Date(auditForDisplay.completedAt).toLocaleString()}` : "";
    return `${scope}${completedAt}`;
  }
  return auditForDisplay?.error?.detail || "No scan yet.";
}

export function placeholderAudit(
  projectId: string,
  revision: number,
  summary: DependencySummaryResponse | null | undefined,
  rootId = "",
): DependencyAuditSummary {
  return {
    id: "",
    projectId,
    revision: summary?.revision ?? revision,
    treeDigest: summary?.treeDigest ?? "",
    snapshotId: summary?.snapshotId ?? "",
    rootId: rootId || undefined,
    scope: "all_eligible",
    scopeDigest: summary?.consentPreview?.scopeDigest,
    provider: "OSV",
    status: "not_scanned",
    queried: 0,
    succeeded: 0,
    skipped: 0,
    failed: 0,
    eligible: summary?.consentPreview?.eligible ?? 0,
    findingCount: 0,
    affectedInstances: 0,
    distinctAdvisories: 0,
    auditComplete: false,
  };
}

export function nodeDisplayName(node: DependencyNode | undefined | null): string {
  if (!node) return "Unknown package";
  return node.version ? `${node.name}@${node.version}` : node.name;
}

export async function copyTextToClipboard(text: string): Promise<boolean> {
  try {
    if (typeof window !== "undefined" && window.isSecureContext && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // fall through to legacy fallback
  }
  try {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand("copy");
    ta.remove();
    return ok;
  } catch {
    return false;
  }
}
