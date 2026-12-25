package react

import (
	"encoding/json"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

// CoverageReportFile is where the generated tests write the flow coverage they measured.
const CoverageReportFile = ".mawam-coverage.json"

// emitCoverageProbe writes the test-side half of flow coverage: while a case of a suite runs, every node and
// branch edge executed in the suite's own target action is recorded (the same rule the Studio uses), and every
// meaningful assertion that passed is counted per case ID. The run is written to CoverageReportFile once all tests finish.
func emitCoverageProbe(b *strings.Builder, proj ir.IRProject, hasCases bool) {
	targets := map[string]string{}
	for _, suite := range proj.TestSuites {
		targets[suite.ID] = suite.TargetID
	}
	raw, err := json.Marshal(targets)
	if err != nil {
		raw = []byte("{}")
	}
	b.WriteString("const SUITE_TARGETS: Record<string, string> = " + string(raw) + ";\n")
	b.WriteString("const coveredNodes = new Map<string, Set<string>>();\n")
	b.WriteString("const coveredEdges = new Map<string, Set<string>>();\n")
	b.WriteString("let measuredTarget: string | null = null;\n")
	b.WriteString("let currentCaseId: string | null = null;\n")
	b.WriteString("const assertionCount = { passed: 0 };\n")
	b.WriteString("const caseAssertions = new Map<string, number>();\n")
	if hasCases {
		b.WriteString("const countAssertion = (): void => {\n")
		b.WriteString("  assertionCount.passed += 1;\n")
		b.WriteString("  if (currentCaseId) {\n")
		b.WriteString("    caseAssertions.set(currentCaseId, (caseAssertions.get(currentCaseId) ?? 0) + 1);\n")
		b.WriteString("  }\n")
		b.WriteString("};\n")
	}
	b.WriteString("const record = (into: Map<string, Set<string>>, actionId: string, key: string): void => {\n")
	b.WriteString("  if (actionId !== measuredTarget) return;\n")
	b.WriteString("  const set = into.get(actionId) ?? new Set<string>();\n")
	b.WriteString("  set.add(key);\n")
	b.WriteString("  into.set(actionId, set);\n")
	b.WriteString("};\n")
	b.WriteString("setFlowProbe({\n")
	b.WriteString("  node: (actionId, nodeId) => record(coveredNodes, actionId, nodeId),\n")
	b.WriteString("  edge: (actionId, fromNodeId, port) => record(coveredEdges, actionId, `${fromNodeId}:${port}`),\n")
	b.WriteString("});\n")
	b.WriteString("beforeEach((ctx) => {\n")
	b.WriteString("  const suiteId = /\\[suite:([^\\]]+)\\]/.exec(ctx.task.suite?.name ?? \"\")?.[1];\n")
	b.WriteString("  const caseMatch = /\\[case:([^\\]]+)\\]/.exec(ctx.task.name);\n")
	b.WriteString("  currentCaseId = caseMatch?.[1] ?? null;\n")
	b.WriteString("  measuredTarget = suiteId && currentCaseId ? (SUITE_TARGETS[suiteId] ?? null) : null;\n")
	b.WriteString("});\n")
	b.WriteString("afterAll(() => {\n")
	b.WriteString("  const asObject = (m: Map<string, Set<string>>) => Object.fromEntries([...m].map(([k, v]) => [k, [...v]]));\n")
	b.WriteString("  const payload = JSON.stringify({ nodes: asObject(coveredNodes), edges: asObject(coveredEdges), assertions: assertionCount.passed, caseAssertions: Object.fromEntries(caseAssertions) });\n")
	b.WriteString("  mkdirSync(\".mawam-coverage\", { recursive: true });\n")
	b.WriteString("  const tmpShard = `.mawam-coverage/.tmp-react-${process.pid}.json`;\n")
	b.WriteString("  writeFileSync(tmpShard, payload);\n")
	b.WriteString("  renameSync(tmpShard, `.mawam-coverage/react-${process.pid}.json`);\n")
	b.WriteString("  writeFileSync(\"" + CoverageReportFile + "\", payload);\n")
	b.WriteString("});\n\n")
}
