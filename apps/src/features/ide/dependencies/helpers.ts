import type {
  DependencyAuditRecord,
  DependencyFinding,
  DependencyGraphData,
  DependencyNode,
} from "@/domain/dependency-graph";

export function findingsForCurrentSnapshot(
  summary: DependencyGraphData | null | undefined,
  audit: DependencyAuditRecord | null | undefined,
  lastKnownAudit: DependencyAuditRecord | null | undefined,
): { findings: DependencyFinding[]; isLastKnown: boolean; staleRevision?: number } {
  if (!summary) return { findings: [], isLastKnown: false };
  const findingsOf = (record: DependencyAuditRecord | null | undefined): DependencyFinding[] =>
    Array.isArray(record?.findings) ? record.findings : [];
  const matches = (a: DependencyAuditRecord | null | undefined) =>
    Boolean(a && a.revision === summary.revision && a.treeDigest === summary.treeDigest);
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
  const staleSource =
    audit && audit.projectId === summary.projectId && audit.revision !== summary.revision
      ? audit
      : lastKnownAudit &&
          lastKnownAudit.projectId === summary.projectId &&
          lastKnownAudit.revision !== summary.revision
        ? lastKnownAudit
        : null;
  if (staleSource) {
    return { findings: [], isLastKnown: false, staleRevision: staleSource.revision };
  }
  return { findings: [], isLastKnown: false };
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
