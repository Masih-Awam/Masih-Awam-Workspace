import {
  isFlowElement,
  type FlowElement,
  type TestLayer,
  type TestSuiteElement,
} from "./model";
import type { Project } from "./project";
import type { TestSuiteResult } from "./test-runner";

export const BRANCH_NODE_TYPES = new Set(["if", "switch", "checkRole", "forEach"]);

export type CoverageStatus = "pass" | "fail" | "not_applicable" | "not_run";

export interface CoverageMetric {
  covered: number;
  total: number;
  pct: number;
  exactPass: boolean;
  status: CoverageStatus;
}

export interface FlowCoverageReport {
  nodes: CoverageMetric & { uncoveredNames: string[] };
  branches: CoverageMetric & { uncoveredLabels: string[] };
}

export interface LayerCoverageReport {
  layer: TestLayer;
  targets: CoverageMetric;
  nodes: CoverageMetric;
  branches: CoverageMetric;
}

export interface ProjectCoverageReport {
  targets: CoverageMetric;
  nodes: CoverageMetric;
  branches: CoverageMetric;
  exactPass: boolean;
  byLayer: Record<TestLayer, LayerCoverageReport>;
  bySuiteId: Record<string, FlowCoverageReport>;
}

function metric(covered: number, total: number, hasExecuted = true): CoverageMetric {
  if (total <= 0) return { covered: 0, total: 0, pct: 100, exactPass: true, status: "not_applicable" };
  if (!hasExecuted) return { covered: 0, total, pct: 0, exactPass: false, status: "not_run" };
  const exactPass = covered === total;
  return {
    covered,
    total,
    pct: Math.round((covered / total) * 100),
    exactPass,
    status: exactPass ? "pass" : "fail",
  };
}

/** Computes node & branch coverage for a single flow given the set of executed node & edge IDs. */
export function computeFlowCoverage(
  flow: FlowElement,
  executedNodeIds: ReadonlySet<string>,
  executedEdgeIds: ReadonlySet<string>,
): FlowCoverageReport {
  const uncoveredNames: string[] = [];
  let nodesCovered = 0;
  for (const node of flow.nodes) {
    if (executedNodeIds.has(node.id)) nodesCovered += 1;
    else uncoveredNames.push(node.name);
  }

  const branchNodeById = new Map(
    flow.nodes.filter((n) => BRANCH_NODE_TYPES.has(n.type)).map((n) => [n.id, n]),
  );
  const branchEdges = flow.edges.filter((edge) => branchNodeById.has(edge.from));
  const uncoveredLabels: string[] = [];
  let branchesCovered = 0;
  for (const edge of branchEdges) {
    if (executedEdgeIds.has(edge.id)) {
      branchesCovered += 1;
    } else {
      const source = branchNodeById.get(edge.from);
      uncoveredLabels.push(`${source?.name ?? edge.from} (${edge.port})`);
    }
  }

  return {
    nodes: { ...metric(nodesCovered, flow.nodes.length), uncoveredNames },
    branches: { ...metric(branchesCovered, branchEdges.length), uncoveredLabels },
  };
}

/** Aggregates target, node, and branch coverage across Handlers, Logic, and Repository. */
export function computeProjectCoverage(
  project: Project,
  testResults: Readonly<Record<string, TestSuiteResult>>,
): ProjectCoverageReport {
  const suites = project.elements.filter((e): e is TestSuiteElement => e.kind === "testSuite");
  const executedPassingKeys = new Set(
    suites
      .filter((s) => {
        const res = testResults[s.id];
        return Boolean(res && res.cases.length > 0 && res.failedCount === 0);
      })
      .map((s) => `${s.layer}:${s.targetId}:${s.operationId ?? ""}`),
  );

  const handlerTargets: { targetId: string; operationId?: string }[] = [];
  for (const el of project.elements) {
    if (el.kind === "exposedService") {
      for (const op of el.operations) {
        handlerTargets.push({ targetId: el.id, operationId: op.id });
      }
    } else if (el.kind === "timer") {
      handlerTargets.push({ targetId: el.id });
    }
  }

  const interfaceScreens = project.elements.filter((e) => e.kind === "screen");
  const logicFlows = project.elements.filter(
    (e): e is FlowElement => e.kind === "serverAction" || e.kind === "workflow" || e.kind === "clientAction",
  );
  const repoFlows = project.elements.filter(
    (e): e is FlowElement => e.kind === "repositoryAction" || e.kind === "externalService",
  );

  // Union executed nodes & edges per target flow across all matching suite results.
  const executedNodesByFlow = new Map<string, Set<string>>();
  const executedEdgesByFlow = new Map<string, Set<string>>();
  const bySuiteId: Record<string, FlowCoverageReport> = {};

  for (const suite of suites) {
    const res = testResults[suite.id];
    if (!res) continue;
    const nodeSet = executedNodesByFlow.get(suite.targetId) ?? new Set<string>();
    const edgeSet = executedEdgesByFlow.get(suite.targetId) ?? new Set<string>();
    const suiteNodeSet = new Set<string>();
    const suiteEdgeSet = new Set<string>();

    for (const c of res.cases) {
      for (const nid of c.outcome.executedNodeIds ?? []) {
        nodeSet.add(nid);
        suiteNodeSet.add(nid);
      }
      for (const eid of c.outcome.executedEdgeIds ?? []) {
        edgeSet.add(eid);
        suiteEdgeSet.add(eid);
      }
    }
    executedNodesByFlow.set(suite.targetId, nodeSet);
    executedEdgesByFlow.set(suite.targetId, edgeSet);

    const targetEl = project.elements.find((e) => e.id === suite.targetId);
    if (isFlowElement(targetEl)) {
      bySuiteId[suite.id] = computeFlowCoverage(targetEl, suiteNodeSet, suiteEdgeSet);
    }
  }

  const computeFlowLayer = (layer: "logic" | "repository", flows: readonly FlowElement[]): LayerCoverageReport => {
    const hasAnyExec = flows.some((f) => executedPassingKeys.has(`${layer}:${f.id}:`));
    const coveredTargets = flows.filter((f) => executedPassingKeys.has(`${layer}:${f.id}:`)).length;
    let nodesCov = 0;
    let nodesTot = 0;
    let branchesCov = 0;
    let branchesTot = 0;
    for (const flow of flows) {
      const cov = computeFlowCoverage(
        flow,
        executedNodesByFlow.get(flow.id) ?? new Set<string>(),
        executedEdgesByFlow.get(flow.id) ?? new Set<string>(),
      );
      nodesCov += cov.nodes.covered;
      nodesTot += cov.nodes.total;
      branchesCov += cov.branches.covered;
      branchesTot += cov.branches.total;
    }
    return {
      layer,
      targets: metric(coveredTargets, flows.length, flows.length === 0 || hasAnyExec || Object.keys(testResults).length > 0),
      nodes: metric(nodesCov, nodesTot, nodesTot === 0 || hasAnyExec || Object.keys(testResults).length > 0),
      branches: metric(branchesCov, branchesTot, branchesTot === 0 || hasAnyExec || Object.keys(testResults).length > 0),
    };
  };

  const interfaceCovered = interfaceScreens.filter((s) => executedPassingKeys.has(`interface:${s.id}:`)).length;
  const interfaceReport: LayerCoverageReport = {
    layer: "interface",
    targets: metric(interfaceCovered, interfaceScreens.length),
    nodes: metric(0, 0),
    branches: metric(0, 0),
  };
  const handlersCovered = handlerTargets.filter((t) =>
    executedPassingKeys.has(`handlers:${t.targetId}:${t.operationId ?? ""}`),
  ).length;
  const handlersReport: LayerCoverageReport = {
    layer: "handlers",
    targets: metric(handlersCovered, handlerTargets.length),
    nodes: metric(0, 0),
    branches: metric(0, 0),
  };
  const logicReport = computeFlowLayer("logic", logicFlows);
  const repoReport = computeFlowLayer("repository", repoFlows);

  const targetsMetric = metric(
    interfaceReport.targets.covered + handlersReport.targets.covered + logicReport.targets.covered + repoReport.targets.covered,
    interfaceReport.targets.total + handlersReport.targets.total + logicReport.targets.total + repoReport.targets.total,
  );
  const nodesMetric = metric(
    logicReport.nodes.covered + repoReport.nodes.covered,
    logicReport.nodes.total + repoReport.nodes.total,
  );
  const branchesMetric = metric(
    logicReport.branches.covered + repoReport.branches.covered,
    logicReport.branches.total + repoReport.branches.total,
  );

  return {
    targets: targetsMetric,
    nodes: nodesMetric,
    branches: branchesMetric,
    exactPass:
      targetsMetric.total > 0 &&
      targetsMetric.exactPass &&
      nodesMetric.exactPass &&
      branchesMetric.exactPass,
    byLayer: {
      interface: interfaceReport,
      handlers: handlersReport,
      logic: logicReport,
      repository: repoReport,
    },
    bySuiteId,
  };
}
