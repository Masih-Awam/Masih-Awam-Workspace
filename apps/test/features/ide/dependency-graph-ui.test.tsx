// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { DependencyInspectorBody } from "../../../src/features/ide/dependencies/DependencyInspector";
import { DependencyAuditDialog } from "../../../src/features/ide/dependencies/DependencyAuditDialog";
import { DependencyListView } from "../../../src/features/ide/dependencies/DependencyListView";
import type {
  DependencyAuditRecord,
  DependencyExplain,
  DependencyFinding,
  DependencyGraphData,
  DependencyNode,
} from "../../../src/domain/dependency-graph";
import { useDependencyStore } from "../../../src/store/dependency-store";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  useDependencyStore.getState().reset();
});

function setupGraph() {
  const nodes: DependencyNode[] = [
    {
      instanceId: "npm:.::root", rootId: "npm:.", ecosystem: "npm", name: "atlas", version: "1.0.0",
      sourceKind: "root", direct: false, scope: "runtime", status: "resolved", category: "root", manifestPath: "package.json",
    },
    {
      instanceId: "npm:.::node_modules/lodash", rootId: "npm:.", ecosystem: "npm", name: "lodash", version: "4.17.20",
      purl: "pkg:npm/lodash@4.17.20", sourceKind: "registry", direct: true, scope: "runtime", status: "resolved",
      category: "direct", manifestPath: "package.json", line: 6, auditEligible: true,
    },
    {
      instanceId: "npm:.::node_modules/minimist", rootId: "npm:.", ecosystem: "npm", name: "minimist", version: "1.2.5",
      sourceKind: "registry", direct: true, scope: "runtime", status: "resolved", category: "direct",
      manifestPath: "package.json", line: 7, auditEligible: true,
    },
    {
      instanceId: "go:svc::mod", rootId: "go:svc", ecosystem: "go", name: "golang.org/x/text", version: "",
      declaredRange: "v0.14.0", sourceKind: "module", direct: true, scope: "runtime", status: "declared",
      category: "direct", manifestPath: "svc/go.mod", auditEligible: false, auditExcluded: "selected version not resolved",
    },
  ];
  const summary: DependencyGraphData = {
    schemaVersion: "projectdeps.graph.v1", parserSchemaVersion: "1", snapshotId: "snap-1", projectId: "hc-1",
    authoringMode: "highcode", revision: 3, treeDigest: "tree-1", capturedAt: "2026-12-28T00:00:00Z",
    roots: [{
      rootId: "npm:.", ecosystem: "npm", manifestPath: "package.json", lockfilePath: "package-lock.json",
      resolutionSource: "canonical_lockfile", completeness: "resolved", declaredCount: 2,
    }],
    nodes, edges: [],
    issues: [],
    counts: { instances: 3, uniqueCoordinates: 3, direct: 3, unresolved: 1, findings: 1, distinctAdvisories: 1, roots: 1 },
    coverage: { completeness: "partial", truncated: false, hiddenNodes: 0, hiddenEdges: 0, totalNodes: 4, totalEdges: 0, page: 1, pageSize: 200, hasMore: false },
    evidence: [],
  };
  const finding: DependencyFinding = {
    advisoryId: "GHSA-test-1", aliases: ["CVE-2026-0001"], summary: "Prototype pollution", severity: "high",
    affectedRange: ">=0 <4.17.21", fixedVersions: ["4.17.21"], sourceUrl: "https://osv.dev/vulnerability/GHSA-test-1",
    package: { ecosystem: "npm", name: "lodash", version: "4.17.20" },
    instances: [{ nodeId: "npm:.::node_modules/lodash", rootId: "npm:.", name: "lodash", version: "4.17.20", ecosystem: "npm" }],
  };
  const audit: DependencyAuditRecord = {
    id: "aud-1", projectId: "hc-1", revision: 3, treeDigest: "tree-1", snapshotId: "snap-1", provider: "OSV",
    status: "partial", queried: 2, succeeded: 2, skipped: 1, failed: 0, eligible: 2,
    exclusions: [{ ecosystem: "go", name: "golang.org/x/text", version: "", reason: "unresolved version" }],
    findingCount: 1, affectedInstances: 1, distinctAdvisories: 1, auditComplete: false, findings: [finding],
  };
  return { nodes, summary, finding, audit };
}

describe("High-Code dependency UI states", () => {
  it("renders placeholder without selection and inspector details with paths, findings and copy task", async () => {
    const { nodes, summary, finding } = setupGraph();
    const map = new Map(nodes.map((n) => [n.instanceId, n]));
    const { rerender } = render(
      <DependencyInspectorBody
        summary={summary}
        node={null}
        nodesById={map}
        explain={null}
        explainLoading={false}
        explainError={null}
        findings={[finding]}
        isLastKnown={false}
        audit={null}
        onSelectNode={() => {}}
        onOpenFile={() => {}}
      />,
    );
    expect(screen.getByText("Select a dependency to inspect its details.")).toBeInTheDocument();

    const writeText = vi.fn<(text: string) => Promise<void>>(async () => {});
    Object.defineProperty(window, "isSecureContext", { value: true, configurable: true });
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    const onOpenFile = vi.fn();
    const explain: DependencyExplain = {
      nodeId: "npm:.::node_modules/lodash", rootId: "npm:.", rootContext: "atlas", direct: true, scope: "runtime",
      parents: [nodes[0]], children: [], paths: [{ nodeIds: ["npm:.::root", "npm:.::node_modules/lodash"] }],
      impact: [{ nodeIds: ["npm:.::node_modules/lodash", "npm:.::root"] }], pathsTruncated: false, impactTruncated: false,
      evidenceRefs: ["lockfile:package-lock.json"], manifestPath: "package.json", line: 6, auditEligible: true,
    };
    rerender(
      <DependencyInspectorBody
        summary={summary}
        node={nodes[1]}
        nodesById={map}
        explain={explain}
        explainLoading={false}
        explainError={null}
        findings={[finding]}
        isLastKnown={false}
        audit={{ ...setupGraph().audit, findings: [finding] }}
        onSelectNode={() => {}}
        onOpenFile={onOpenFile}
        onShowPath={() => {}}
      />,
    );
    expect(screen.getByText("lodash")).toBeInTheDocument();
    expect(screen.getByText("4.17.20")).toBeInTheDocument();
    expect(screen.getByText(/atlas@1\.0\.0 → lodash@4\.17\.20/)).toBeInTheDocument();
    expect(screen.getByText("Prototype pollution")).toBeInTheDocument();
    expect(screen.getByText("Fixed candidates: 4.17.21")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /Open manifest/i }));
    expect(onOpenFile).toHaveBeenCalledWith("package.json", 6);
    fireEvent.click(screen.getByRole("button", { name: /Copy agent task/i }));
    await waitFor(() => expect(writeText).toHaveBeenCalledTimes(1));
    const prompt = String(writeText.mock.calls[0][0]);
    expect(prompt).toContain("Revision: r3 (treeDigest tree-1)");
    expect(prompt).toContain("GHSA-test-1");
    expect(prompt).toContain("source_dependency_audit");
    expect(prompt).toContain("untrusted third-party text");
    expect(await screen.findByRole("button", { name: /Copied agent task/i })).toBeInTheDocument();
  });

  it("renders compact list rows, truthful partial state, sorting and selection", () => {
    const { summary, audit } = setupGraph();
    useDependencyStore.setState({
      projectId: "hc-1",
      summary: { ...summary, audit },
      audit,
      graph: null,
      filter: "all",
    });
    render(<DependencyListView />);
    expect(screen.getByText("lodash")).toBeInTheDocument();
    expect(screen.getByText("golang.org/x/text")).toBeInTheDocument();
    expect(screen.getByText("Declared")).toBeInTheDocument();
    expect(screen.getByText(/High/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /Status/ }));
    fireEvent.click(screen.getAllByText("minimist")[0].closest("button")!);
    expect(useDependencyStore.getState().selectedNodeId).toBe("npm:.::node_modules/minimist");
    expect(useDependencyStore.getState().inspectorOpen).toBe(true);
  });

  it("renders the paginated disclosure preview with accurate counts, omissions and scope approval", () => {
    const preview = {
      projectId: "hc-1", revision: 3, treeDigest: "tree-1", snapshotId: "snap-1", rootId: "",
      scope: "all_eligible", scopeDigest: "digest-scope", eligible: 120,
      coordinates: Array.from({ length: 50 }, (_, i) => ({ ecosystem: "npm", name: `pkg-${i}`, version: "1.0.0" })),
      page: 1, pageSize: 50, hasMore: true, nextCursor: "2",
      exclusions: [{ ecosystem: "go", name: "private", version: "", reason: "unresolved version" }],
      excludedCount: 4, exclusionsTruncated: false, destination: "api.osv.dev",
    };
    const onConfirm = vi.fn();
    const onPageChange = vi.fn();
    render(
      <DependencyAuditDialog
        open
        onOpenChange={() => {}}
        revision={3}
        preview={preview}
        loading={false}
        error={null}
        page={1}
        scanning={false}
        onPageChange={onPageChange}
        onRetryPreview={() => {}}
        onConfirm={onConfirm}
        onCancel={() => {}}
      />,
    );
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("Send the selected public package names and versions to OSV (api.osv.dev). Source files and credentials are not sent.");
    expect(dialog).toHaveTextContent("1–50 of 120");
    expect(dialog).toHaveTextContent("Not sent (exclusions 1–1 of 4)");
    expect(dialog).toHaveTextContent("3 more exclusions not listed here");
    expect(dialog).toHaveTextContent("pkg-0");
    expect(dialog).not.toHaveTextContent("pkg-50");
    fireEvent.click(screen.getByRole("button", { name: /Next/i }));
    expect(onPageChange).toHaveBeenCalledWith(2);
    fireEvent.click(screen.getByRole("button", { name: "Scan" }));
    expect(onConfirm).toHaveBeenCalledWith({ scope: "all_eligible", eligibleCount: 120, scopeDigest: "digest-scope" });
  });
});
