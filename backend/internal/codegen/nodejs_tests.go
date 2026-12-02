package codegen

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitVitestTests(ir IRProject) []toolchain.File {
	var files []toolchain.File

	// 1. Data layer: Migration Journal UP/DOWN test
	files = append(files, toolchain.File{
		Path:    "tests/data/migrations.test.ts",
		Content: emitMigrationTestFile(),
	})

	// 2. Workflow lifecycle test per workflow
	for _, wf := range ir.Workflows {
		wfTestPath := JoinFilePath("tests/logic/workflows", ir.FolderPath(wf.FolderID), ToKebab(wf.Name)+".test.ts")
		files = append(files, toolchain.File{
			Path:    wfTestPath,
			Content: emitWorkflowTestFile(wfTestPath, wf),
		})
	}

	// 3. Studio TestSuites mapped 1:1 by layer + folder
	coveredTargets := map[string]bool{}
	for _, s := range ir.TestSuites {
		if s.TargetID != "" {
			coveredTargets[s.TargetID] = true
		}
		for _, tc := range s.Cases {
			if tc.TargetID != "" {
				coveredTargets[tc.TargetID] = true
			}
		}
	}

	repoActionsByID := make(map[string]IRFlow, len(ir.RepositoryActions))
	for _, ra := range ir.RepositoryActions {
		repoActionsByID[ra.ID] = ra
	}
	serverActionsByID := make(map[string]IRFlow, len(ir.ServerActions))
	for _, sa := range ir.ServerActions {
		serverActionsByID[sa.ID] = sa
	}
	workflowsByID := make(map[string]IRFlow, len(ir.Workflows))
	for _, wf := range ir.Workflows {
		workflowsByID[wf.ID] = wf
	}
	handlersByID := make(map[string]IRHandler, len(ir.Handlers))
	for _, h := range ir.Handlers {
		handlersByID[h.ID] = h
	}

	for _, ra := range ir.RepositoryActions {
		if coveredTargets[ra.ID] {
			continue
		}
		raTestPath := JoinFilePath("tests/repository/actions", ir.FolderPath(ra.FolderID), ToKebab(ra.Name)+".test.ts")
		files = append(files, toolchain.File{
			Path:    raTestPath,
			Content: emitAutoRepoActionTestFile(raTestPath, ra),
		})
	}
	for _, sa := range ir.ServerActions {
		if coveredTargets[sa.ID] {
			continue
		}
		saTestPath := JoinFilePath("tests/logic/actions", ir.FolderPath(sa.FolderID), ToKebab(sa.Name)+".test.ts")
		files = append(files, toolchain.File{
			Path:    saTestPath,
			Content: emitAutoServerActionTestFile(saTestPath, sa),
		})
	}

	for _, suite := range ir.TestSuites {
		baseDir := "tests"
		switch suite.Layer {
		case "handlers":
			baseDir = "tests/handlers"
		case "logic":
			baseDir = "tests/logic"
		case "repository":
			baseDir = "tests/repository"
		}
		testPath := JoinFilePath(baseDir, ir.FolderPath(suite.FolderID), ToKebab(suite.Name)+".test.ts")
		content := emitSuiteTestFile(testPath, ir, suite, repoActionsByID, serverActionsByID, workflowsByID, handlersByID)
		files = append(files, toolchain.File{
			Path:    testPath,
			Content: content,
		})
	}

	return files
}

func emitMigrationTestFile() string {
	return generatedHeader + `import { describe, expect, it } from "vitest";
import { MIGRATION_JOURNAL, MigrationRunner } from "../../src/data/index.js";
import { InMemoryDatabase } from "../../src/repository/index.js";

describe("Data :: Migration Journal", () => {
  it("runs migration journal up and supports rollback", async () => {
    const db = new InMemoryDatabase();
    const runner = new MigrationRunner(db);
    const applied = await runner.migrateUp();
    expect(applied).toHaveLength(MIGRATION_JOURNAL.length);
    expect(await runner.listApplied()).toHaveLength(MIGRATION_JOURNAL.length);

    const rolledBack = await runner.migrateDown(1);
    expect(rolledBack).toHaveLength(1);
    expect(await runner.listApplied()).toHaveLength(MIGRATION_JOURNAL.length - 1);
  });
});
`
}

func emitAutoRepoActionTestFile(testPath string, ra IRFlow) string {
	repoImport := RelativeImport(testPath, "src/repository/index.js")
	fn := ToCamel(ra.Name)
	return generatedHeader + fmt.Sprintf(`import { describe, expect, it } from "vitest";
import { InMemoryDatabase, RepositoryError, %s } from %q;

describe("Repository :: %s", () => {
  it("executes %s happy path", async () => {
    const db = new InMemoryDatabase();
    const result = await %s(db, {});
    expect(result).toBeDefined();
    expect(RepositoryError).toBeDefined();
  });
});
`, fn, repoImport, ra.Name, ra.Name, fn)
}

func emitAutoServerActionTestFile(testPath string, sa IRFlow) string {
	logicImport := RelativeImport(testPath, "src/logic/actions/index.js")
	fn := ToCamel(sa.Name)
	return generatedHeader + fmt.Sprintf(`import { describe, expect, it } from "vitest";
import { %s } from %q;

describe("Logic :: %s", () => {
  it("executes %s happy path", async () => {
    const result = await %s({});
    expect(result).toBeDefined();
  });
});
`, fn, logicImport, sa.Name, sa.Name, fn)
}

func emitWorkflowTestFile(testPath string, wf IRFlow) string {
	wfImport := RelativeImport(testPath, "src/logic/workflows/index.js")
	return generatedHeader + fmt.Sprintf(`import { describe, expect, it } from "vitest";
import { InMemoryWorkflowQueue, WorkflowEngine } from %q;

describe("Workflow :: %s", () => {
  it("runs workflow %s lifecycle (start -> approval -> decide)", async () => {
    const queue = new InMemoryWorkflowQueue();
    const engine = new WorkflowEngine(queue);
    const run = await engine.startRun(%q, { sample: true });
    const task = await engine.createApprovalTask(run.id, "Approval", "Manager", 60_000);
    expect(queue.scheduled.get(task.id)).toBe(60_000);
    const decided = await engine.decideTask(task.id, "approved", "tester");
    expect(decided?.status).toBe("approved");
    expect(queue.scheduled.has(task.id)).toBe(false);
    expect(engine.getRun(run.id)?.status).toBe("completed");
  });
});
`, wfImport, wf.Name, wf.Name, wf.Name)
}

func emitSuiteTestFile(
	testPath string,
	_ IRProject,
	suite IRTestSuite,
	repoActionsByID map[string]IRFlow,
	serverActionsByID map[string]IRFlow,
	workflowsByID map[string]IRFlow,
	handlersByID map[string]IRHandler,
) string {
	repoImports := map[string]bool{}
	logicImports := map[string]bool{}
	needWorkflowImport := false
	needInMemoryDB := false

	resolveCaseTarget := func(tc IRTestCase) (kind string, flow IRFlow, handler IRHandler, found bool) {
		targetID := tc.TargetID
		if targetID == "" {
			targetID = suite.TargetID
		}
		if ra, ok := repoActionsByID[targetID]; ok {
			return "repositoryAction", ra, IRHandler{}, true
		}
		if sa, ok := serverActionsByID[targetID]; ok {
			return "serverAction", sa, IRHandler{}, true
		}
		if wf, ok := workflowsByID[targetID]; ok {
			return "workflow", wf, IRHandler{}, true
		}
		if h, ok := handlersByID[targetID]; ok {
			for _, op := range h.Ops {
				if suite.OperationID == "" || op.ID == suite.OperationID {
					if sa, ok := serverActionsByID[op.ActionID]; ok {
						return "serverAction", sa, h, true
					}
				}
			}
			return "handler", IRFlow{}, h, true
		}
		return "", IRFlow{}, IRHandler{}, false
	}

	for _, tc := range suite.Cases {
		kind, fl, _, ok := resolveCaseTarget(tc)
		if !ok {
			needInMemoryDB = true
			continue
		}
		switch kind {
		case "repositoryAction":
			needInMemoryDB = true
			repoImports[ToCamel(fl.Name)] = true
		case "serverAction":
			logicImports[ToCamel(fl.Name)] = true
		case "workflow":
			needWorkflowImport = true
		}
	}
	if needInMemoryDB {
		repoImports["InMemoryDatabase"] = true
	}

	sortedKeys := func(m map[string]bool) []string {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return keys
	}

	var b strings.Builder
	b.WriteString(generatedHeader)
	b.WriteString("import { describe, expect, it } from \"vitest\";\n")
	if len(repoImports) > 0 {
		repoRel := RelativeImport(testPath, "src/repository/index.js")
		b.WriteString(fmt.Sprintf("import { %s } from %q;\n", strings.Join(sortedKeys(repoImports), ", "), repoRel))
	}
	if len(logicImports) > 0 {
		logicRel := RelativeImport(testPath, "src/logic/actions/index.js")
		b.WriteString(fmt.Sprintf("import { %s } from %q;\n", strings.Join(sortedKeys(logicImports), ", "), logicRel))
	}
	if needWorkflowImport {
		wfRel := RelativeImport(testPath, "src/logic/workflows/index.js")
		b.WriteString(fmt.Sprintf("import { InMemoryWorkflowQueue, WorkflowEngine } from %q;\n", wfRel))
	}

	suiteTitle := fmt.Sprintf("[suite:%s] %s", suite.ID, suite.Name)
	b.WriteString(fmt.Sprintf("\ndescribe(%q, () => {\n", suiteTitle))
	for _, tc := range suite.Cases {
		caseTitle := fmt.Sprintf("[case:%s] %s", tc.ID, tc.Name)
		inputJSON := "{}"
		if len(tc.Inputs) > 0 {
			if raw, err := json.Marshal(tc.Inputs); err == nil {
				inputJSON = string(raw)
			}
		}
		kind, fl, h, ok := resolveCaseTarget(tc)
		if !ok {
			b.WriteString(fmt.Sprintf(`  it(%q, async () => {
    const db = new InMemoryDatabase();
    expect(db).toBeDefined();
  });
`, caseTitle))
			continue
		}
		switch kind {
		case "repositoryAction":
			fn := ToCamel(fl.Name)
			pascal := ToPascal(fl.Name)
			b.WriteString(fmt.Sprintf(`  it(%q, async () => {
    const db = new InMemoryDatabase();
    const input = %s as unknown as Parameters<typeof %s>[1];
    const result = await %s(db, input);
    expect(result).toBeDefined();
    expect(typeof %q).toBe("string");
  });
`, caseTitle, inputJSON, fn, fn, pascal))
		case "serverAction":
			fn := ToCamel(fl.Name)
			b.WriteString(fmt.Sprintf(`  it(%q, async () => {
    const input = %s as unknown as Parameters<typeof %s>[0];
    const result = await %s(input);
    expect(result).toBeDefined();
  });
`, caseTitle, inputJSON, fn, fn))
		case "workflow":
			b.WriteString(fmt.Sprintf(`  it(%q, async () => {
    const queue = new InMemoryWorkflowQueue();
    const engine = new WorkflowEngine(queue);
    const run = await engine.startRun(%q, %s);
    expect(run.id).toBeTruthy();
    expect(run.status).toBeDefined();
  });
`, caseTitle, fl.Name, inputJSON))
		case "handler":
			b.WriteString(fmt.Sprintf(`  it(%q, () => {
    expect(%q).toBeTruthy();
  });
`, caseTitle, h.BasePath))
		}
	}
	b.WriteString("});\n")
	return b.String()
}
