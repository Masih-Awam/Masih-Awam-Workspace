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
  const matches = (a: DependencyAuditRecord | null | undefined) =>
    Boolean(a && a.revision === summary.revision && a.treeDigest === summary.treeDigest);
  if (matches(audit)) {
    if (audit!.status === "failed" && audit!.findings.length === 0 && matches(lastKnownAudit)) {
      return { findings: lastKnownAudit!.findings, isLastKnown: true };
    }
    return { findings: audit!.findings, isLastKnown: false };
  }
  if (matches(lastKnownAudit) && lastKnownAudit!.status !== "scanning") {
    return { findings: lastKnownAudit!.findings, isLastKnown: true };
  }
  return { findings: [], isLastKnown: false };
}

export function nodeDisplayName(node: DependencyNode | undefined | null): string {
  if (!node) return "Unknown package";
  return node.version ? `${node.name}@${node.version}` : node.name;
}

export function pathText(nodeIds: readonly string[], lookup: ReadonlyMap<string, DependencyNode | string>): string {
  return nodeIds
    .map((id) => {
      const n = lookup.get(id);
      if (!n) return id;
      if (typeof n === "string") return n;
      return n.version ? `${n.name}@${n.version}` : n.name;
    })
    .join(" → ");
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
