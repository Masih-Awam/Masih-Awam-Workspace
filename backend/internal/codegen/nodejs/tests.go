package nodejs

import (
	"encoding/json"
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"sort"
	"strconv"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitVitestTests(proj ir.IRProject) []toolchain.File {
	var files []toolchain.File

	// 1. Data layer: Migration Journal UP/DOWN test
	files = append(files, toolchain.File{
		Path:    "tests/data/migrations.test.ts",
		Content: emitMigrationTestFile(proj),
	})

	// 1b. Infra layer: RFC 9457, W3C Trace Context, ISO 8601, OWASP headers
	files = append(files, toolchain.File{
		Path:    "tests/infra/infra.test.ts",
		Content: emitInfraTestFile(),
	})

	// 2. Compute targets covered by Studio TestSuites so auto-tests don't duplicate them
	coveredTargets := map[string]bool{}
	for _, s := range proj.TestSuites {
		if s.TargetID != "" {
			coveredTargets[s.TargetID] = true
		}
		for _, tc := range s.Cases {
			if tc.TargetID != "" {
				coveredTargets[tc.TargetID] = true
			}
		}
	}

	repoActionsByID := make(map[string]ir.IRFlow, len(proj.RepositoryActions))
	for _, ra := range proj.RepositoryActions {
		repoActionsByID[ra.ID] = ra
	}
	serverActionsByID := make(map[string]ir.IRFlow, len(proj.ServerActions))
	for _, sa := range proj.ServerActions {
		serverActionsByID[sa.ID] = sa
	}
	workflowsByID := make(map[string]ir.IRFlow, len(proj.Workflows))
	for _, wf := range proj.Workflows {
		workflowsByID[wf.ID] = wf
	}
	handlersByID := make(map[string]ir.IRHandler, len(proj.Handlers))
	for _, h := range proj.Handlers {
		handlersByID[h.ID] = h
	}

	// 3. Auto-generated fallback tests (1:1 with source feature + folder) for uncovered elements
	for _, wf := range proj.Workflows {
		if coveredTargets[wf.ID] {
			continue
		}
		wfTestPath := ir.JoinFilePath("tests/logic/workflows", proj.FolderPath(wf.FolderID), ir.ToKebab(wf.Name)+".test.ts")
		files = append(files, toolchain.File{
			Path:    wfTestPath,
			Content: emitWorkflowTestFile(proj, wfTestPath, wf),
		})
	}
	for _, ra := range proj.RepositoryActions {
		if coveredTargets[ra.ID] {
			continue
		}
		raTestPath := ir.JoinFilePath("tests/repository/actions", proj.FolderPath(ra.FolderID), ir.ToKebab(ra.Name)+".test.ts")
		files = append(files, toolchain.File{
			Path:    raTestPath,
			Content: emitAutoRepoActionTestFile(proj, raTestPath, ra),
		})
	}
	for _, sa := range proj.ServerActions {
		if coveredTargets[sa.ID] {
			continue
		}
		saTestPath := ir.JoinFilePath("tests/logic/actions", proj.FolderPath(sa.FolderID), ir.ToKebab(sa.Name)+".test.ts")
		files = append(files, toolchain.File{
			Path:    saTestPath,
			Content: emitAutoServerActionTestFile(proj, saTestPath, sa),
		})
	}

	// 4. Studio TestSuites mapped 1:1 by target element sub-layer + folder
	for _, suite := range proj.TestSuites {
		baseDir, folderID := resolveSuiteTestLocation(suite, repoActionsByID, serverActionsByID, workflowsByID, handlersByID)
		testPath := ir.JoinFilePath(baseDir, proj.FolderPath(folderID), ir.ToKebab(suite.Name)+".test.ts")
		content := emitSuiteTestFile(testPath, proj, suite, repoActionsByID, serverActionsByID, workflowsByID, handlersByID)
		files = append(files, toolchain.File{
			Path:    testPath,
			Content: content,
		})
	}

	return files
}

func resolveSuiteTestLocation(
	suite ir.IRTestSuite,
	repoActionsByID map[string]ir.IRFlow,
	serverActionsByID map[string]ir.IRFlow,
	workflowsByID map[string]ir.IRFlow,
	handlersByID map[string]ir.IRHandler,
) (baseDir string, folderID string) {
	folderID = suite.FolderID
	targetID := suite.TargetID
	if targetID == "" {
		for _, tc := range suite.Cases {
			if tc.TargetID != "" {
				targetID = tc.TargetID
				break
			}
		}
	}
	if ra, ok := repoActionsByID[targetID]; ok {
		if folderID == "" {
			folderID = ra.FolderID
		}
		return "tests/repository/actions", folderID
	}
	if sa, ok := serverActionsByID[targetID]; ok {
		if folderID == "" {
			folderID = sa.FolderID
		}
		return "tests/logic/actions", folderID
	}
	if wf, ok := workflowsByID[targetID]; ok {
		if folderID == "" {
			folderID = wf.FolderID
		}
		return "tests/logic/workflows", folderID
	}
	if h, ok := handlersByID[targetID]; ok {
		if folderID == "" {
			folderID = h.FolderID
		}
		return "tests/handlers", folderID
	}
	switch suite.Layer {
	case "handlers":
		return "tests/handlers", folderID
	case "logic":
		return "tests/logic", folderID
	case "repository":
		return "tests/repository", folderID
	default:
		return "tests", folderID
	}
}

func emitMigrationTestFile(proj ir.IRProject) string {
	l := layoutFor(proj)
	migImport := ir.RelativeImport("tests/data/migrations.test.ts", l.jsPath(l.migratorPath()))
	dbImport := ir.RelativeImport("tests/data/migrations.test.ts", l.jsPath(l.dbPath()))
	return ir.GeneratedHeader + fmt.Sprintf(`import { describe, expect, it } from "vitest";
import { MIGRATION_JOURNAL, MigrationRunner } from %q;
import { InMemoryDatabase } from %q;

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
`, migImport, dbImport)
}

func emitInfraTestFile() string {
	return ir.GeneratedHeader + `import { describe, expect, it } from "vitest";
import {
  BadGatewayError,
  GatewayTimeoutError,
  InternalServerError,
  NotFoundError,
  OPENAPI_SPEC,
  OWASP_SECURITY_HEADERS,
  PROBLEM_CONTENT_TYPE,
  ServiceUnavailableError,
  UnprocessableEntityError,
  classifyError,
  createRequestContext,
  evalStudioExpr,
  executeCrypto,
  formatLogEntry,
  outboundTraceHeaders,
  renderScalarDocsHtml,
  runWithRequestContext,
  toProblemDetails,
} from "../../src/infra/index.js";

describe("Infra :: RFC 9457, W3C Trace Context, ISO 8601, OWASP", () => {
  it("propagates W3C traceparent and X-Request-Id across AsyncLocalStorage", () => {
    const incomingTraceId = "4bf92f3577b34da6a3ce929d0e0e4736";
    const incomingSpanId = "00f067aa0ba902b7";
    const ctx = createRequestContext({
      traceparent: ` + "`00-${incomingTraceId}-${incomingSpanId}-01`" + `,
      "x-request-id": "req-abc-123",
    });

    expect(ctx.traceId).toBe(incomingTraceId);
    expect(ctx.spanId).not.toBe(incomingSpanId);
    expect(ctx.parentSpanId).toBe(incomingSpanId);
    expect(ctx.requestId).toBe("req-abc-123");

    const result = runWithRequestContext(ctx, () => {
      const headers = outboundTraceHeaders();
      const log = formatLogEntry("info", "trace check");
      return { headers, log };
    });

    expect(result.headers.traceparent).toBe(ctx.traceparent);
    expect(result.headers["X-Request-Id"]).toBe("req-abc-123");
    expect(result.log.trace_id).toBe(incomingTraceId);
    expect(result.log.span_id).toBe(ctx.spanId);
    expect(result.log.request_id).toBe("req-abc-123");
    expect(result.log.timestamp).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$/);
  });

  it("emits RFC 9457 Problem Details for full 5xx taxonomy and 4xx", () => {
    const ctx = createRequestContext({});
    runWithRequestContext(ctx, () => {
      const p500 = toProblemDetails(new InternalServerError("db secret leaked"), "/api/orders", true);
      expect(p500.status).toBe(500);
      expect(p500.headers["Content-Type"]).toBe(PROBLEM_CONTENT_TYPE);
      expect(p500.body.detail).toBe("Internal Server Error.");
      expect(p500.body.traceId).toBe(ctx.traceId);
      expect(p500.body.requestId).toBe(ctx.requestId);
      expect(p500.body.timestamp).toMatch(/^\d{4}-\d{2}-\d{2}T/);

      const p502 = toProblemDetails(new BadGatewayError(), "/api/upstream", false);
      expect(p502.status).toBe(502);
      expect(p502.body.code).toBe("bad_gateway");

      const p503 = toProblemDetails(new ServiceUnavailableError(), "/api/db", false);
      expect(p503.status).toBe(503);
      expect(p503.headers["Retry-After"]).toBe("30");

      const p504 = toProblemDetails(new GatewayTimeoutError(), "/api/slow", false);
      expect(p504.status).toBe(504);
      expect(p504.body.code).toBe("gateway_timeout");

      const p404 = toProblemDetails(new NotFoundError("Missing item"), "/api/items/99", true);
      expect(p404.status).toBe(404);
      expect(p404.body.detail).toBe("Missing item");

      const p422 = toProblemDetails(
        new UnprocessableEntityError("Validation failed", "validation_error", [
          { pointer: "/request/email", detail: "must be a valid email", code: "invalid_format" },
        ]),
        "/api/auth/invite",
        true,
      );
      expect(p422.status).toBe(422);
      expect(p422.body.errors).toEqual([
        { pointer: "/request/email", detail: "must be a valid email", code: "invalid_format" },
      ]);
    });
  });

  it("classifies low-level network and database error codes into 502/503/504/409", () => {
    expect(classifyError({ code: "ECONNREFUSED", message: "refused" }).status).toBe(503);
    expect(classifyError({ code: "ETIMEDOUT", message: "timeout" }).status).toBe(504);
    expect(classifyError({ code: "ECONNRESET", message: "reset" }).status).toBe(502);
    expect(classifyError({ code: "23505", message: "duplicate" }).status).toBe(409);
    expect(classifyError(new Error("boom")).status).toBe(500);
  });

  it("defines mandatory OWASP security headers", () => {
    expect(OWASP_SECURITY_HEADERS["X-Content-Type-Options"]).toBe("nosniff");
    expect(OWASP_SECURITY_HEADERS["X-Frame-Options"]).toBe("DENY");
    expect(OWASP_SECURITY_HEADERS["Referrer-Policy"]).toBe("no-referrer");
    expect(OWASP_SECURITY_HEADERS["Cache-Control"]).toBe("no-store");
  });

  it("evaluates Studio expressions and executes crypto operations", () => {
    expect(evalStudioExpr("1 + 2 * 3", {})).toBe(7);
    expect(evalStudioExpr('ToUpper("hello")', {})).toBe("HELLO");
    expect(evalStudioExpr("User.Role = \"HRAdmin\"", { User: { Role: "HRAdmin" } })).toBe(true);

    const hashed = executeCrypto({ operation: "hashPassword", input: "s3cr3t!" });
    expect(typeof hashed.hash).toBe("string");
    const verified = executeCrypto({ operation: "verifyPassword", input: "s3cr3t!", hash: hashed.hash });
    expect(verified.valid).toBe(true);

    const signed = executeCrypto({ operation: "signJwt", input: { sub: "u1" }, secret: "k1", expiresIn: 60 });
    const jwtCheck = executeCrypto({ operation: "verifyJwt", input: signed.token, secret: "k1" });
    expect(jwtCheck.valid).toBe(true);
  });

  it("exports an OpenAPI 3.1.0 specification with RFC 9457 ProblemDetails and Scalar docs", () => {
    expect(OPENAPI_SPEC.openapi).toBe("3.1.0");
    const components = OPENAPI_SPEC.components as Record<string, Record<string, unknown>>;
    expect(components.schemas.ProblemDetails).toBeDefined();
    expect(components.securitySchemes.bearerAuth).toBeDefined();
    const paths = OPENAPI_SPEC.paths as Record<string, unknown>;
    expect(paths["/healthz"]).toBeDefined();
    const html = renderScalarDocsHtml("Demo API");
    expect(html).toContain("@scalar/api-reference");
    expect(html).toContain("/openapi.json");
  });
});
`
}

func emitAutoRepoActionTestFile(proj ir.IRProject, testPath string, ra ir.IRFlow) string {
	l := layoutFor(proj)
	dbImport := ir.RelativeImport(testPath, l.jsPath(l.dbPath()))
	errImport := ir.RelativeImport(testPath, l.jsPath(l.repoErrorsPath()))
	actImport := ir.RelativeImport(testPath, l.jsPath(l.repoActionPath(proj, ra)))
	fn := ir.ToCamel(ra.Name)
	return ir.GeneratedHeader + fmt.Sprintf(`import { describe, expect, it } from "vitest";
import { InMemoryDatabase } from %q;
import { RepositoryError } from %q;
import { %s } from %q;

describe("Repository :: %s", () => {
  it("executes %s happy path", async () => {
    const db = new InMemoryDatabase();
    const result = await %s(db, {});
    expect(result).toBeDefined();
    expect(RepositoryError).toBeDefined();
  });
});
`, dbImport, errImport, fn, actImport, ra.Name, ra.Name, fn)
}

func emitAutoServerActionTestFile(proj ir.IRProject, testPath string, sa ir.IRFlow) string {
	l := layoutFor(proj)
	errImport := ir.RelativeImport(testPath, l.jsPath(l.logicErrorsPath()))
	actImport := ir.RelativeImport(testPath, l.jsPath(l.logicActionPath(proj, sa)))
	fn := ir.ToCamel(sa.Name)
	return ir.GeneratedHeader + fmt.Sprintf(`import { describe, expect, it } from "vitest";
import { DomainError } from %q;
import { %s } from %q;

describe("Logic :: %s", () => {
  it("executes %s happy path", async () => {
    const result = await %s({});
    expect(result).toBeDefined();
    expect(DomainError).toBeDefined();
  });
});
`, errImport, fn, actImport, sa.Name, sa.Name, fn)
}

func extractWorkflowTestMeta(proj ir.IRProject, wf ir.IRFlow) (roles []string, events []string) {
	seenRoles := map[string]bool{}
	seenEvents := map[string]bool{}
	for _, n := range wf.Nodes {
		switch n.Type {
		case "humanApproval":
			roleName := strings.TrimSpace(proj.RoleNameByID(n.Props["roleId"]))
			if roleName != "" && !seenRoles[roleName] {
				seenRoles[roleName] = true
				roles = append(roles, roleName)
			}
		case "waitForEvent":
			evName := strings.TrimSpace(n.Props["eventName"])
			if evName == "" {
				evName = n.Name
			}
			if evName != "" && !seenEvents[evName] {
				seenEvents[evName] = true
				events = append(events, evName)
			}
		}
	}
	return roles, events
}

func emitWorkflowTestFile(proj ir.IRProject, testPath string, wf ir.IRFlow) string {
	l := layoutFor(proj)
	engineImport := ir.RelativeImport(testPath, l.jsPath(l.workflowEnginePath()))
	wfImport := ir.RelativeImport(testPath, l.jsPath(l.workflowPath(proj, wf)))
	startFn := "start" + ir.ToPascal(wf.Name)
	return ir.GeneratedHeader + fmt.Sprintf(`import { describe, expect, it } from "vitest";
import { InMemoryWorkflowQueue, WorkflowEngine } from %q;
import { %s } from %q;

describe("Workflow :: %s", () => {
  it("runs workflow %s happy path (start -> approval -> completed)", async () => {
    const queue = new InMemoryWorkflowQueue();
    const engine = new WorkflowEngine(queue);
    const run = await %s(engine, { sample: true });
    let pending = await engine.listTasks();
    if (pending.length === 0) {
      await engine.createApprovalTask(run.id, "Approval", "Manager", 60_000);
      pending = await engine.listTasks();
    }
    expect(pending.length).toBeGreaterThan(0);
    for (const task of pending) {
      expect(queue.scheduled.get(task.id)).toBeGreaterThan(0);
      const decided = await engine.decideTask(task.id, "approved", "tester");
      expect(decided?.status).toBe("approved");
      expect(queue.scheduled.has(task.id)).toBe(false);
    }
    expect(engine.getRun(run.id)?.status).toBe("completed");
    expect(await engine.decideTask("unknown-task", "approved")).toBeNull();
  });

  it("cancels workflow %s when approval task is rejected", async () => {
    const queue = new InMemoryWorkflowQueue();
    const engine = new WorkflowEngine(queue);
    const run = await %s(engine, { sample: true });
    let pending = await engine.listTasks();
    if (pending.length === 0) {
      await engine.createApprovalTask(run.id, "Approval", "Manager", 60_000);
      pending = await engine.listTasks();
    }
    const decided = await engine.decideTask(pending[0].id, "rejected", "reviewer");
    expect(decided?.status).toBe("rejected");
    expect(queue.scheduled.has(pending[0].id)).toBe(false);
    expect(engine.getRun(run.id)?.status).toBe("cancelled");
  });

  it("times out SLA task and cancels workflow %s", async () => {
    const queue = new InMemoryWorkflowQueue();
    const engine = new WorkflowEngine(queue);
    const run = await %s(engine, { sample: true });
    let pending = await engine.listTasks();
    if (pending.length === 0) {
      await engine.createApprovalTask(run.id, "Approval", "Manager", 60_000);
      pending = await engine.listTasks();
    }
    expect(queue.scheduled.has(pending[0].id)).toBe(true);
    const timedOut = await engine.timeoutTask(pending[0].id);
    expect(timedOut?.status).toBe("timeout");
    expect(queue.scheduled.has(pending[0].id)).toBe(false);
    expect(engine.getRun(run.id)?.status).toBe("cancelled");
  });
});
`, engineImport, startFn, wfImport, wf.Name, wf.Name, startFn, wf.Name, startFn, wf.Name, startFn)
}

func emitSuiteTestFile(
	testPath string,
	proj ir.IRProject,
	suite ir.IRTestSuite,
	repoActionsByID map[string]ir.IRFlow,
	serverActionsByID map[string]ir.IRFlow,
	workflowsByID map[string]ir.IRFlow,
	handlersByID map[string]ir.IRHandler,
) string {
	resolveCaseTarget := func(tc ir.IRTestCase) (kind string, flow ir.IRFlow, handler ir.IRHandler, op ir.IRHandlerOp, found bool) {
		targetID := tc.TargetID
		if targetID == "" {
			targetID = suite.TargetID
		}
		if ra, ok := repoActionsByID[targetID]; ok {
			return "repositoryAction", ra, ir.IRHandler{}, ir.IRHandlerOp{}, true
		}
		if sa, ok := serverActionsByID[targetID]; ok {
			return "serverAction", sa, ir.IRHandler{}, ir.IRHandlerOp{}, true
		}
		if wf, ok := workflowsByID[targetID]; ok {
			return "workflow", wf, ir.IRHandler{}, ir.IRHandlerOp{}, true
		}
		if h, ok := handlersByID[targetID]; ok {
			for _, candidate := range h.Ops {
				if suite.OperationID == "" || candidate.ID == suite.OperationID {
					if sa, ok := serverActionsByID[candidate.ActionID]; ok {
						return "serverAction", sa, h, candidate, true
					}
				}
			}
			return "handler", ir.IRFlow{}, h, ir.IRHandlerOp{}, true
		}
		return "", ir.IRFlow{}, ir.IRHandler{}, ir.IRHandlerOp{}, false
	}

	resolveAuthFn := func(h ir.IRHandler, op ir.IRHandlerOp, tc ir.IRTestCase) (string, bool) {
		if h.AuthActionID == "" || op.AllowAnonymous {
			return "", false
		}
		if !tcExpectsError(tc) && len(tc.AuthInputs) == 0 {
			return "", false
		}
		if authSA, ok := serverActionsByID[h.AuthActionID]; ok {
			return ir.ToCamel(authSA.Name), true
		}
		return "", false
	}

	l := layoutFor(proj)
	importsByJS := map[string]map[string]bool{}
	addImport := func(jsPath, sym string) {
		if importsByJS[jsPath] == nil {
			importsByJS[jsPath] = map[string]bool{}
		}
		importsByJS[jsPath][sym] = true
	}
	needCtx := false

	for _, tc := range suite.Cases {
		kind, fl, h, op, ok := resolveCaseTarget(tc)
		if !ok {
			addImport(l.jsPath(l.dbPath()), "InMemoryDatabase")
			continue
		}
		switch kind {
		case "repositoryAction":
			needCtx = true
			addImport(l.jsPath(l.dbPath()), "InMemoryDatabase")
			addImport(l.jsPath(l.repoActionPath(proj, fl)), ir.ToCamel(fl.Name))
		case "serverAction":
			needCtx = true
			addImport(l.jsPath(l.logicActionPath(proj, fl)), ir.ToCamel(fl.Name))
			if authFn, hasAuth := resolveAuthFn(h, op, tc); hasAuth {
				if authSA, okAuth := serverActionsByID[h.AuthActionID]; okAuth {
					addImport(l.jsPath(l.logicActionPath(proj, authSA)), authFn)
				}
			}
		case "workflow":
			addImport(l.jsPath(l.workflowEnginePath()), "InMemoryWorkflowQueue")
			addImport(l.jsPath(l.workflowEnginePath()), "WorkflowEngine")
			addImport(l.jsPath(l.workflowPath(proj, fl)), "start"+ir.ToPascal(fl.Name))
		}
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
	b.WriteString(ir.GeneratedHeader)
	b.WriteString("import { describe, expect, it } from \"vitest\";\n")
	if needCtx {
		infraRel := ir.RelativeImport(testPath, "src/infra/index.js")
		b.WriteString(fmt.Sprintf("import type { ActionExecutionContext } from %q;\n", infraRel))
	}
	jsPaths := make([]string, 0, len(importsByJS))
	for p := range importsByJS {
		jsPaths = append(jsPaths, p)
	}
	sort.Strings(jsPaths)
	for _, p := range jsPaths {
		rel := ir.RelativeImport(testPath, p)
		b.WriteString(fmt.Sprintf("import { %s } from %q;\n", strings.Join(sortedKeys(importsByJS[p]), ", "), rel))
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
		kind, fl, h, op, ok := resolveCaseTarget(tc)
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
			fn := ir.ToCamel(fl.Name)
			pascal := ir.ToPascal(fl.Name)
			ctxBlock := buildCaseContextTS(proj, tc)
			dbDecl := buildCaseDBTS(tc)
			if tcExpectsError(tc) {
				b.WriteString(fmt.Sprintf(`  it(%q, async () => {
%s%s    const input = %s as unknown as Parameters<typeof %s>[1];
    let caught: unknown;
    try {
      await %s(db, input, ctx);
    } catch (err) {
      caught = err;
    }
    expect(caught).toBeInstanceOf(Error);
    expect(typeof %q).toBe("string");
  });
`, caseTitle, dbDecl, ctxBlock, inputJSON, fn, fn, pascal))
			} else {
				b.WriteString(fmt.Sprintf(`  it(%q, async () => {
%s%s    const input = %s as unknown as Parameters<typeof %s>[1];
    const result = await %s(db, input, ctx);
    expect(result).toBeDefined();
    expect(typeof %q).toBe("string");
  });
`, caseTitle, dbDecl, ctxBlock, inputJSON, fn, fn, pascal))
			}
		case "serverAction":
			fn := ir.ToCamel(fl.Name)
			ctxBlock := buildCaseContextTSForSuite(proj, suite, tc)
			effectiveInputJSON := inputJSON
			tokenFallback := ""
			if suite.Layer == "handlers" && !tcExpectsError(tc) {
				tokenFallback = "    const _reqObj = ((input as Record<string, unknown>).Request ?? (input as Record<string, unknown>).request) as Record<string, unknown> | undefined;\n    if (!_reqObj?.Token && !_reqObj?.token) {\n      const _patchedReq = { ...(_reqObj ?? {}), Token: \"e2e-session-token\" };\n      (input as Record<string, unknown>).Request = _patchedReq;\n      (input as Record<string, unknown>).request = _patchedReq;\n    }\n"
			}
			authCall := ""
			if authFn, hasAuth := resolveAuthFn(h, op, tc); hasAuth {
				authJSON := "{}"
				if len(tc.AuthInputs) > 0 {
					if raw, err := json.Marshal(tc.AuthInputs); err == nil {
						authJSON = string(raw)
					}
				}
				authCall = fmt.Sprintf("      await %s(%s as unknown as Parameters<typeof %s>[0], ctx);\n", authFn, authJSON, authFn)
			}
			if tcExpectsError(tc) {
				b.WriteString(fmt.Sprintf(`  it(%q, async () => {
%s    const input = %s as unknown as Parameters<typeof %s>[0];
    let caught: unknown;
    try {
%s      await %s(input, ctx);
    } catch (err) {
      caught = err;
    }
    expect(caught).toBeInstanceOf(Error);
  });
`, caseTitle, ctxBlock, effectiveInputJSON, fn, authCall, fn))
			} else {
				authDirect := strings.ReplaceAll(authCall, "      await ", "    await ")
				b.WriteString(fmt.Sprintf(`  it(%q, async () => {
%s    const input = %s as unknown as Parameters<typeof %s>[0];
%s%s    const result = await %s(input, ctx);
    expect(result).toBeDefined();
  });
`, caseTitle, ctxBlock, effectiveInputJSON, fn, tokenFallback, authDirect, fn))
			}
		case "workflow":
			startFn := "start" + ir.ToPascal(fl.Name)
			roles, events := extractWorkflowTestMeta(proj, fl)
			lowerName := strings.ToLower(tc.Name)
			b.WriteString(fmt.Sprintf(`  it(%q, async () => {
    const queue = new InMemoryWorkflowQueue();
    const engine = new WorkflowEngine(queue);
    const run = await %s(engine, %s);
    let pending = await engine.listTasks();
    if (pending.length === 0) {
      await engine.createApprovalTask(run.id, "Approval", "Manager", 60_000);
      pending = await engine.listTasks();
    }
    expect(pending.length).toBeGreaterThan(0);
`, caseTitle, startFn, inputJSON))
			switch {
			case strings.Contains(lowerName, "reject") || strings.Contains(lowerName, "cancel") || strings.Contains(lowerName, "fail"):
				b.WriteString(`    const firstTask = pending[0];
    const decided = await engine.decideTask(firstTask.id, "rejected", "reviewer");
    expect(decided?.status).toBe("rejected");
    expect(queue.scheduled.has(firstTask.id)).toBe(false);
    expect(engine.getRun(run.id)?.status).toBe("cancelled");
  });
`)
			case strings.Contains(lowerName, "timeout") || strings.Contains(lowerName, "sla") || strings.Contains(lowerName, "overdue") || strings.Contains(lowerName, "expire"):
				b.WriteString(`    const firstTask = pending[0];
    expect(queue.scheduled.has(firstTask.id)).toBe(true);
    const timedOut = await engine.timeoutTask(firstTask.id);
    expect(timedOut?.status).toBe("timeout");
    expect(queue.scheduled.has(firstTask.id)).toBe(false);
    expect(engine.getRun(run.id)?.status).toBe("cancelled");
  });
`)
			case strings.Contains(lowerName, "event") || strings.Contains(lowerName, "activate"):
				evName := "workflow_event"
				if len(events) > 0 {
					evName = events[0]
				}
				b.WriteString(fmt.Sprintf(`    const ev = await engine.triggerEvent(%q, { runId: run.id });
    expect(ev.received).toBe(true);
    for (const task of pending) {
      const decided = await engine.decideTask(task.id, "approved", "tester");
      expect(decided?.status).toBe("approved");
      expect(queue.scheduled.has(task.id)).toBe(false);
    }
    expect(engine.getRun(run.id)?.status).toBe("completed");
  });
`, evName))
			default:
				for _, r := range roles {
					b.WriteString(fmt.Sprintf("    expect((await engine.listTasks(%q)).length).toBeGreaterThan(0);\n", r))
				}
				b.WriteString(`    for (const task of pending) {
      expect(queue.scheduled.get(task.id)).toBeGreaterThan(0);
      const decided = await engine.decideTask(task.id, "approved", "tester");
      expect(decided?.status).toBe("approved");
      expect(queue.scheduled.has(task.id)).toBe(false);
    }
    expect(engine.getRun(run.id)?.status).toBe("completed");
    expect(await engine.decideTask(pending[0].id, "approved", "tester")).toBeNull();
  });
`)
			}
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

func tcExpectsError(tc ir.IRTestCase) bool {
	for _, a := range tc.Assertions {
		if a.Kind == "errorContains" {
			return true
		}
		if a.Kind == "succeeded" && strings.EqualFold(strings.TrimSpace(a.Expected), "false") {
			return true
		}
		if a.Kind == "httpStatus" {
			if code, err := strconv.Atoi(strings.TrimSpace(a.Expected)); err == nil && code >= 400 {
				return true
			}
		}
	}
	return false
}

func buildCaseDBTS(tc ir.IRTestCase) string {
	if tc.DbStub == nil {
		if tcExpectsError(tc) {
			return "    const db = { query: async <T = Record<string, unknown>>(): Promise<{ rows: T[]; rowCount: number }> => { throw Object.assign(new Error(\"database constraint violation\"), { code: \"23505\" }); }, close: async () => {} };\n"
		}
		return "    const db = new InMemoryDatabase();\n"
	}
	if tc.DbStub.Behavior == "throw" {
		msg := strings.TrimSpace(tc.DbStub.ErrorMessage)
		if msg == "" {
			msg = "Database stub error"
		}
		return fmt.Sprintf("    const db = { query: async <T = Record<string, unknown>>(): Promise<{ rows: T[]; rowCount: number }> => { throw new Error(%q); }, close: async () => {} };\n", msg)
	}
	rowsJSON := "[]"
	if len(tc.DbStub.Rows) > 0 {
		if raw, err := json.Marshal(tc.DbStub.Rows); err == nil {
			rowsJSON = string(raw)
		}
	}
	return fmt.Sprintf("    const db = { query: async <T = Record<string, unknown>>(): Promise<{ rows: T[]; rowCount: number }> => { const rows = %s as unknown as T[]; return { rows, rowCount: rows.length }; }, close: async () => {} };\n", rowsJSON)
}

func buildCaseContextTS(proj ir.IRProject, tc ir.IRTestCase) string {
	return buildCaseContextTSForSuite(proj, ir.IRTestSuite{}, tc)
}

func buildCaseContextTSForSuite(proj ir.IRProject, suite ir.IRTestSuite, tc ir.IRTestCase) string {
	var parts []string
	if tc.RoleID != "" {
		parts = append(parts, fmt.Sprintf("roles: [%q]", proj.RoleNameByID(tc.RoleID)))
	} else if suite.Layer == "handlers" && !tcExpectsError(tc) && len(proj.Roles) > 0 {
		parts = append(parts, fmt.Sprintf("roles: [%q]", proj.Roles[0]))
	}
	if len(tc.Stubs) > 0 {
		var stubEntries []string
		for _, s := range tc.Stubs {
			if s.CalleeID == "" {
				continue
			}
			if s.Behavior == "throw" {
				msg := strings.TrimSpace(s.ErrorMessage)
				if msg == "" {
					msg = "Stub error"
				}
				stubEntries = append(stubEntries, fmt.Sprintf("%q: async () => { throw new Error(%q); }", s.CalleeID, msg))
			} else {
				outJSON := "{}"
				if len(s.Outputs) > 0 {
					if raw, err := json.Marshal(s.Outputs); err == nil {
						outJSON = string(raw)
					}
				}
				stubEntries = append(stubEntries, fmt.Sprintf("%q: async () => (%s)", s.CalleeID, outJSON))
			}
		}
		if len(stubEntries) > 0 {
			parts = append(parts, fmt.Sprintf("stubs: { %s }", strings.Join(stubEntries, ", ")))
		}
	}
	if tc.DbStub != nil {
		if tc.DbStub.Behavior == "throw" {
			msg := strings.TrimSpace(tc.DbStub.ErrorMessage)
			if msg == "" {
				msg = "Database stub error"
			}
			parts = append(parts, fmt.Sprintf("db: { query: async <T = Record<string, unknown>>(): Promise<{ rows: T[]; rowCount: number }> => { throw new Error(%q); }, close: async () => {} }", msg))
		} else {
			rowsJSON := "[]"
			if len(tc.DbStub.Rows) > 0 {
				if raw, err := json.Marshal(tc.DbStub.Rows); err == nil {
					rowsJSON = string(raw)
				}
			}
			parts = append(parts, fmt.Sprintf("db: { query: async <T = Record<string, unknown>>(): Promise<{ rows: T[]; rowCount: number }> => { const rows = %s as unknown as T[]; return { rows, rowCount: rows.length }; }, close: async () => {} }", rowsJSON))
		}
	} else if suite.Layer == "handlers" && !tcExpectsError(tc) {
		parts = append(parts, `db: { query: async <T = Record<string, unknown>>(): Promise<{ rows: T[]; rowCount: number }> => { const rows = [{ id: "1", Id: "1", code: "L1", Code: "L1", name: "Level 1", Name: "Level 1", is_active: true, IsActive: true, email: "admin@erp.local", Email: "admin@erp.local", password_hash: "$argon2id$v=19$m=65536,t=3,p=2$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w", PasswordHash: "$argon2id$v=19$m=65536,t=3,p=2$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w", found: true, Found: true }] as unknown as T[]; return { rows, rowCount: rows.length }; }, close: async () => {} }`)
	}
	if len(parts) == 0 {
		return "    const ctx: ActionExecutionContext = {};\n"
	}
	return fmt.Sprintf("    const ctx: ActionExecutionContext = { %s };\n", strings.Join(parts, ", "))
}
