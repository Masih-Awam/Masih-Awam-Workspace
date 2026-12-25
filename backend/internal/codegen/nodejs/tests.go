package nodejs

import (
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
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
		Content: emitInfraTestFile(proj),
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
	if len(proj.TestSuites) > 0 {
		files = append(files, toolchain.File{
			Path:    "tests/coverage-probe.ts",
			Content: emitNodeCoverageProbeTS(),
		})
	}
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

func projectUsesBearerAuth(proj ir.IRProject) bool {
	for _, h := range proj.Handlers {
		if h.AuthActionID == "" {
			continue
		}
		for _, op := range h.Ops {
			if !op.AllowAnonymous {
				return true
			}
		}
	}
	return false
}

func emitInfraTestFile(proj ir.IRProject) string {
	securityAssertion := "expect(components.securitySchemes).toBeUndefined();"
	if projectUsesBearerAuth(proj) {
		securityAssertion = "expect(components.securitySchemes.bearerAuth).toBeDefined();"
	}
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

  it("evaluates Studio expressions and executes crypto operations", async () => {
    expect(evalStudioExpr("1 + 2 * 3", {})).toBe(7);
    expect(evalStudioExpr('ToUpper("hello")', {})).toBe("HELLO");
    expect(evalStudioExpr("User.Role = \"HRAdmin\"", { User: { Role: "HRAdmin" } })).toBe(true);

    const hashed = await executeCrypto({ operation: "hashPassword", input: "s3cr3t!" });
    expect(typeof hashed.hash).toBe("string");
    expect(String(hashed.hash)).toMatch(/^\$argon2id\$v=19\$m=65536,t=3,p=2\$/);
    const verified = await executeCrypto({ operation: "verifyPassword", input: "s3cr3t!", hash: hashed.hash });
    expect(verified.valid).toBe(true);
    expect((await executeCrypto({ operation: "verifyPassword", input: "wrong-password", hash: hashed.hash })).valid).toBe(false);

    const scryptHashed = await executeCrypto({ operation: "hashPassword", algorithm: "scrypt", input: "s3cr3t!" });
    expect(String(scryptHashed.hash)).toMatch(/^\$scrypt\$ln=17,r=8,p=1\$/);
    expect((await executeCrypto({ operation: "verifyPassword", input: "s3cr3t!", hash: scryptHashed.hash })).valid).toBe(true);
    expect((await executeCrypto({ operation: "verifyPassword", input: "wrong-password", hash: scryptHashed.hash })).valid).toBe(false);
    for (const badScrypt of ["", "nosalt", "salt:nothex", "salt:abcd", "a:b:c", "$scrypt$ln=10,r=8,p=1$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w", "$scrypt$bad$a$b"]) {
      expect((await executeCrypto({ operation: "verifyPassword", input: "s3cr3t!", hash: badScrypt })).valid).toBe(false);
    }

    const argonHashed = await executeCrypto({ operation: "hashPassword", algorithm: "argon2id", input: "CorrectHorseBatteryStaple!" });
    expect(String(argonHashed.hash)).toMatch(/^\$argon2id\$v=19\$/);
    expect((await executeCrypto({ operation: "verifyPassword", input: "CorrectHorseBatteryStaple!", hash: argonHashed.hash })).valid).toBe(true);
    for (const wrongPass of ["AnotherLongPassword123!", "Wrong", ""]) {
      expect((await executeCrypto({ operation: "verifyPassword", input: wrongPass, hash: argonHashed.hash })).valid).toBe(false);
    }
    for (const badArgon of [
      "$argon2i$v=19$m=65536,t=3,p=2$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
      "$argon2id$v=16$m=65536,t=3,p=2$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
      "$argon2id$v=19$m=4294967295,t=3,p=2$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
      "$argon2id$v=19$m=65536,t=3,p=0$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
      "$argon2id$v=19$m=65536,t=3,p=2$!!$!!",
      "$argon2id$v=19$m=65536,t=3,p=2$aIArD+rnBm0999tu+BkvCQ$",
      "$argon2id$v=19$m=65536,t=3,p=2",
      "$2b$10$abcdefghijklmnopqrstuv",
    ]) {
      expect((await executeCrypto({ operation: "verifyPassword", input: "CorrectHorseBatteryStaple!", hash: badArgon })).valid).toBe(false);
    }

    const jwtSecret = "test-jwt-signing-secret-at-least-32-bytes-long";
    await expect(executeCrypto({ operation: "signJwt", input: { sub: "u1" }, expiresIn: 60 })).rejects.toThrow();
    await expect(executeCrypto({ operation: "signJwt", input: { sub: "u1" }, secret: "   ", expiresIn: 60 })).rejects.toThrow();
    await expect(executeCrypto({ operation: "signJwt", input: { sub: "u1" }, secret: "too-short-secret", expiresIn: 60 })).rejects.toThrow();
    await expect(executeCrypto({ operation: "signJwt", algorithm: "none", input: { sub: "u1" }, secret: jwtSecret, expiresIn: 60 })).rejects.toThrow();
    await expect(executeCrypto({ operation: "signJwt", algorithm: "RS256", input: { sub: "u1" }, secret: jwtSecret, expiresIn: 60 })).rejects.toThrow();

    const signed = await executeCrypto({
      operation: "signJwt",
      input: { sub: "u1", role: "admin" },
      secret: jwtSecret,
      expiresIn: 60,
      issuer: "urn:app:issuer",
      audience: "urn:app:api",
    });
    const jwtCheck = await executeCrypto({
      operation: "verifyJwt",
      input: signed.token,
      secret: jwtSecret,
      issuer: "urn:app:issuer",
      audience: "urn:app:api",
      requiredClaims: ["role"],
    });
    expect(jwtCheck.valid).toBe(true);
    expect((jwtCheck.payload as Record<string, unknown>).sub).toBe("u1");

    // Negative JWT checks: missing secret, short secret, wrong secret, wrong algorithm/typ/claims, and malformed tokens
    expect((await executeCrypto({ operation: "verifyJwt", input: signed.token })).valid).toBe(false);
    expect((await executeCrypto({ operation: "verifyJwt", input: signed.token, secret: "too-short-secret" })).valid).toBe(false);
    expect((await executeCrypto({ operation: "verifyJwt", input: signed.token, secret: "wrong-jwt-signing-secret-value-123456" })).valid).toBe(false);
    expect((await executeCrypto({ operation: "verifyJwt", input: signed.token, secret: jwtSecret, algorithm: "HS512" })).valid).toBe(false);
    expect((await executeCrypto({ operation: "verifyJwt", input: signed.token, secret: jwtSecret, typ: "at+jwt" })).valid).toBe(false);
    expect((await executeCrypto({ operation: "verifyJwt", input: signed.token, secret: jwtSecret, issuer: "urn:other:issuer" })).valid).toBe(false);
    expect((await executeCrypto({ operation: "verifyJwt", input: signed.token, secret: jwtSecret, audience: "urn:other:api" })).valid).toBe(false);
    expect((await executeCrypto({ operation: "verifyJwt", input: signed.token, secret: jwtSecret, requiredClaims: ["missingClaim"] })).valid).toBe(false);

    const algNoneHeader = Buffer.from(JSON.stringify({ alg: "none", typ: "JWT" })).toString("base64url");
    const algNonePayload = Buffer.from(JSON.stringify({ sub: "u1", iat: Math.floor(Date.now() / 1000), exp: Math.floor(Date.now() / 1000) + 60 })).toString("base64url");
    for (const badToken of ["", "not-a-jwt", "a.b", "!!!.!!!.!!!", algNoneHeader + "." + algNonePayload + "."]) {
      expect((await executeCrypto({ operation: "verifyJwt", input: badToken, secret: jwtSecret })).valid).toBe(false);
    }
  });

  it("exports an OpenAPI 3.1.0 specification with RFC 9457 ProblemDetails and Scalar docs", () => {
    expect(OPENAPI_SPEC.openapi).toBe("3.1.0");
    const components = OPENAPI_SPEC.components as Record<string, Record<string, unknown>>;
    expect(components.schemas.ProblemDetails).toBeDefined();
    ` + securityAssertion + `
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

func emitNodeCoverageProbeTS() string {
	return ir.GeneratedHeader + `import { mkdirSync, renameSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { setFlowProbe } from "../src/infra/index.js";

const SHARD_DIR = ".mawam-coverage";
const shardId = ` + "`node-${process.pid}-${Math.random().toString(36).slice(2, 10)}`" + `;
const coveredNodes = new Map<string, Set<string>>();
const coveredEdges = new Map<string, Set<string>>();
const localCaseAssertions = new Map<string, number>();

function record(into: Map<string, Set<string>>, actionId: string, key: string): void {
  if (!actionId || !key) return;
  const set = into.get(actionId) ?? new Set<string>();
  set.add(key);
  into.set(actionId, set);
}

setFlowProbe({
  node: (actionId, nodeId) => record(coveredNodes, actionId, nodeId),
  edge: (actionId, fromNodeId, port) => record(coveredEdges, actionId, ` + "`${fromNodeId}:${port}`" + `),
});

export function recordCaseAssertion(caseId: string): void {
  if (!caseId) return;
  localCaseAssertions.set(caseId, (localCaseAssertions.get(caseId) ?? 0) + 1);
  flushCoverageReport();
}

export function flushCoverageReport(): void {
  mkdirSync(SHARD_DIR, { recursive: true });
  const asObject = (m: Map<string, Set<string>>) => Object.fromEntries([...m].map(([k, v]) => [k, [...v]]));
  const caseAssertions = Object.fromEntries(localCaseAssertions);
  const totalAssertions = Object.values(caseAssertions).reduce((sum, n) => sum + n, 0);
  const tmpPath = join(SHARD_DIR, ` + "`.tmp-${shardId}.json`" + `);
  const finalPath = join(SHARD_DIR, ` + "`${shardId}.json`" + `);
  writeFileSync(
    tmpPath,
    JSON.stringify({
      nodes: asObject(coveredNodes),
      edges: asObject(coveredEdges),
      assertions: totalAssertions,
      caseAssertions,
    }),
  );
  renameSync(tmpPath, finalPath);
}
`
}
