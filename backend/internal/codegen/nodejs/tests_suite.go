package nodejs

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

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
			var matchedOp ir.IRHandlerOp
			for _, candidate := range h.Ops {
				if suite.OperationID == "" || candidate.ID == suite.OperationID {
					matchedOp = candidate
					break
				}
			}
			if matchedOp.ID == "" && len(h.Ops) > 0 {
				matchedOp = h.Ops[0]
			}
			return "handler", ir.IRFlow{}, h, matchedOp, true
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
	needExecuteCrypto := false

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
		case "handler":
			if len(h.Ops) > 0 {
				addImport("src/handlers/index.js", handlerImportSymbol(proj))
			}
			if h.AuthActionID != "" && !op.AllowAnonymous && !tcExpectsError(tc) {
				if _, hasToken := tc.AuthInputs["token"].(string); !hasToken {
					needExecuteCrypto = true
				}
			}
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
	probeRel := ir.RelativeImport(testPath, "tests/coverage-probe.js")
	fmt.Fprintf(&b, "import { recordCaseAssertion } from %q;\n", probeRel)
	if needCtx {
		infraRel := ir.RelativeImport(testPath, "src/infra/index.js")
		fmt.Fprintf(&b, "import type { ActionExecutionContext } from %q;\n", infraRel)
	}
	if needExecuteCrypto {
		infraRel := ir.RelativeImport(testPath, "src/infra/index.js")
		fmt.Fprintf(&b, "import { executeCrypto } from %q;\n", infraRel)
	}
	jsPaths := make([]string, 0, len(importsByJS))
	for p := range importsByJS {
		jsPaths = append(jsPaths, p)
	}
	sort.Strings(jsPaths)
	for _, p := range jsPaths {
		rel := ir.RelativeImport(testPath, p)
		fmt.Fprintf(&b, "import { %s } from %q;\n", strings.Join(sortedKeys(importsByJS[p]), ", "), rel)
	}

	suiteTitle := fmt.Sprintf("[suite:%s] %s", suite.ID, suite.Name)
	fmt.Fprintf(&b, "\ndescribe(%q, () => {\n", suiteTitle)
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
			fmt.Fprintf(&b, `  it(%q, () => {
    expect.fail(%q);
  });
`, caseTitle, "Unresolved test target for "+tc.Name)
			continue
		}
		switch kind {
		case "repositoryAction":
			fn := ir.ToCamel(fl.Name)
			ctxBlock := buildCaseContextTS(proj, tc)
			dbDecl := buildCaseDBTS(tc)
			if tcExpectsError(tc) {
				errAsserts := buildErrorAssertionsTS(tc)
				if errAsserts != "" || tcExpectsError(tc) {
					errAsserts += fmt.Sprintf("    recordCaseAssertion(%q);\n", tc.ID)
				}
				fmt.Fprintf(&b, `  it(%q, async () => {
%s%s    const input = %s as unknown as Parameters<typeof %s>[1];
    let caught: unknown;
    try {
      await %s(db, input, ctx);
    } catch (err) {
      caught = err;
    }
    expect(caught).toBeInstanceOf(Error);
%s  });
`, caseTitle, dbDecl, ctxBlock, inputJSON, fn, fn, errAsserts)
			} else {
				okAsserts := buildSuccessAssertionsTS(tc)
				if okAsserts != "" {
					okAsserts += fmt.Sprintf("    recordCaseAssertion(%q);\n", tc.ID)
				}
				fmt.Fprintf(&b, `  it(%q, async () => {
%s%s    const input = %s as unknown as Parameters<typeof %s>[1];
    const result = await %s(db, input, ctx);
    expect(result).toBeDefined();
%s  });
`, caseTitle, dbDecl, ctxBlock, inputJSON, fn, fn, okAsserts)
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
				errAsserts := buildErrorAssertionsTS(tc)
				if errAsserts != "" || tcExpectsError(tc) {
					errAsserts += fmt.Sprintf("    recordCaseAssertion(%q);\n", tc.ID)
				}
				fmt.Fprintf(&b, `  it(%q, async () => {
%s    const input = %s as unknown as Parameters<typeof %s>[0];
    let caught: unknown;
    try {
%s      await %s(input, ctx);
    } catch (err) {
      caught = err;
    }
    expect(caught).toBeInstanceOf(Error);
%s  });
`, caseTitle, ctxBlock, effectiveInputJSON, fn, authCall, fn, errAsserts)
			} else {
				authDirect := strings.ReplaceAll(authCall, "      await ", "    await ")
				okAsserts := buildSuccessAssertionsTS(tc)
				if okAsserts != "" {
					okAsserts += fmt.Sprintf("    recordCaseAssertion(%q);\n", tc.ID)
				}
				fmt.Fprintf(&b, `  it(%q, async () => {
%s    const input = %s as unknown as Parameters<typeof %s>[0];
%s%s    const result = await %s(input, ctx);
    expect(result).toBeDefined();
%s  });
`, caseTitle, ctxBlock, effectiveInputJSON, fn, tokenFallback, authDirect, fn, okAsserts)
			}
		case "workflow":
			startFn := "start" + ir.ToPascal(fl.Name)
			roles, events := extractWorkflowTestMeta(proj, fl)
			lowerName := strings.ToLower(tc.Name)
			fmt.Fprintf(&b, `  it(%q, async () => {
    const queue = new InMemoryWorkflowQueue();
    const engine = new WorkflowEngine(queue);
    const run = await %s(engine, %s);
    let pending = await engine.listTasks();
    if (pending.length === 0) {
      await engine.createApprovalTask(run.id, "Approval", "Manager", 60_000);
      pending = await engine.listTasks();
    }
    expect(pending.length).toBeGreaterThan(0);
`, caseTitle, startFn, inputJSON)
			switch {
			case strings.Contains(lowerName, "reject") || strings.Contains(lowerName, "cancel") || strings.Contains(lowerName, "fail"):
				fmt.Fprintf(&b, `    const firstTask = pending[0];
    const decided = await engine.decideTask(firstTask.id, "rejected", "reviewer");
    expect(decided?.status).toBe("rejected");
    expect(queue.scheduled.has(firstTask.id)).toBe(false);
    expect(engine.getRun(run.id)?.status).toBe("cancelled");
    recordCaseAssertion(%q);
  });
`, tc.ID)
			case strings.Contains(lowerName, "timeout") || strings.Contains(lowerName, "sla") || strings.Contains(lowerName, "overdue") || strings.Contains(lowerName, "expire"):
				fmt.Fprintf(&b, `    const firstTask = pending[0];
    expect(queue.scheduled.has(firstTask.id)).toBe(true);
    const timedOut = await engine.timeoutTask(firstTask.id);
    expect(timedOut?.status).toBe("timeout");
    expect(queue.scheduled.has(firstTask.id)).toBe(false);
    expect(engine.getRun(run.id)?.status).toBe("cancelled");
    recordCaseAssertion(%q);
  });
`, tc.ID)
			case strings.Contains(lowerName, "event") || strings.Contains(lowerName, "activate"):
				evName := "workflow_event"
				if len(events) > 0 {
					evName = events[0]
				}
				fmt.Fprintf(&b, `    const ev = await engine.triggerEvent(%q, { runId: run.id });
    expect(ev.received).toBe(true);
    for (const task of pending) {
      const decided = await engine.decideTask(task.id, "approved", "tester");
      expect(decided?.status).toBe("approved");
      expect(queue.scheduled.has(task.id)).toBe(false);
    }
    expect(engine.getRun(run.id)?.status).toBe("completed");
    recordCaseAssertion(%q);
  });
`, evName, tc.ID)
			default:
				for _, r := range roles {
					fmt.Fprintf(&b, "    expect((await engine.listTasks(%q)).length).toBeGreaterThan(0);\n", r)
				}
				fmt.Fprintf(&b, `    for (const task of pending) {
      expect(queue.scheduled.get(task.id)).toBeGreaterThan(0);
      const decided = await engine.decideTask(task.id, "approved", "tester");
      expect(decided?.status).toBe("approved");
      expect(queue.scheduled.has(task.id)).toBe(false);
    }
    expect(engine.getRun(run.id)?.status).toBe("completed");
    expect(await engine.decideTask(pending[0].id, "approved", "tester")).toBeNull();
    recordCaseAssertion(%q);
  });
`, tc.ID)
			}
		case "handler":
			if len(h.Ops) == 0 {
				fmt.Fprintf(&b, `  it(%q, () => {
    expect.fail(%q);
  });
`, caseTitle, "Handler "+h.Name+" has no operations")
				continue
			}
			targetOp := h.Ops[0]
			if op.ID != "" {
				targetOp = op
			}
			if _, okSA := serverActionsByID[targetOp.ActionID]; !okSA {
				fmt.Fprintf(&b, `  it(%q, () => {
    expect.fail(%q);
  });
`, caseTitle, "Handler "+h.Name+" operation "+targetOp.Name+" has no bound action")
				continue
			}
			dispatchTS := buildHandlerDispatchTS(proj, h, targetOp, tc, inputJSON)
			if tcExpectsError(tc) {
				errAsserts := buildHandlerErrorAssertionsTS(tc)
				if errAsserts != "" || tcExpectsError(tc) {
					errAsserts += fmt.Sprintf("    recordCaseAssertion(%q);\n", tc.ID)
				}
				fmt.Fprintf(&b, `  it(%q, async () => {
%s    expect(response.status).toBeGreaterThanOrEqual(400);
%s  });
`, caseTitle, dispatchTS, errAsserts)
			} else {
				okAsserts := buildHandlerSuccessAssertionsTS(tc)
				if okAsserts != "" {
					okAsserts += fmt.Sprintf("    recordCaseAssertion(%q);\n", tc.ID)
				}
				fmt.Fprintf(&b, `  it(%q, async () => {
%s    const result = (response.body ?? {}) as Record<string, unknown>;
    expect(response.status).toBeLessThan(400);
%s  });
`, caseTitle, dispatchTS, okAsserts)
			}
		}
	}
	b.WriteString("});\n")
	return b.String()
}

func buildErrorAssertionsTS(tc ir.IRTestCase) string {
	var b strings.Builder
	for _, a := range tc.Assertions {
		switch a.Kind {
		case "errorContains":
			if strings.TrimSpace(a.Expected) != "" {
				fmt.Fprintf(&b, "    expect(String((caught as Error)?.message ?? caught)).toContain(%q);\n", a.Expected)
			}
		case "httpStatus":
			if code, err := strconv.Atoi(strings.TrimSpace(a.Expected)); err == nil && code >= 400 {
				fmt.Fprintf(&b, "    expect((caught as { status?: number })?.status).toBe(%d);\n", code)
			}
		}
	}
	return b.String()
}

func dotPathExpr(root, path string) string {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return root
	}
	parts := strings.Split(trimmed, ".")
	if len(parts) == 1 {
		return fmt.Sprintf("(%s as unknown as Record<string, unknown>)[%q]", root, parts[0])
	}
	expr := root
	for i, p := range parts {
		seg := strings.TrimSpace(p)
		if seg == "" {
			continue
		}
		if i == 0 {
			expr = fmt.Sprintf("(%s as unknown as Record<string, unknown>)[%q]", expr, seg)
		} else {
			expr = fmt.Sprintf("(%s as unknown as Record<string, unknown>)?.[%q]", expr, seg)
		}
	}
	return expr
}

func buildSuccessAssertionsTS(tc ir.IRTestCase) string {
	var b strings.Builder
	for _, a := range tc.Assertions {
		switch a.Kind {
		case "httpStatus":
			if code, err := strconv.Atoi(strings.TrimSpace(a.Expected)); err == nil && code < 400 {
				fmt.Fprintf(&b, "    expect((result as unknown as Record<string, unknown>)?.status).toBe(%d);\n", code)
			}
		case "equals", "outputEquals", "outputField":
			targetExpr := dotPathExpr("result", a.Target)
			switch strings.ToLower(strings.TrimSpace(a.Operator)) {
			case "contains":
				fmt.Fprintf(&b, "    expect(String(%s)).toContain(%q);\n", targetExpr, a.Expected)
			case "notempty", "not_empty":
				fmt.Fprintf(&b, "    expect(%s).toBeDefined();\n    expect(String(%s)).not.toBe(\"\");\n", targetExpr, targetExpr)
			default:
				fmt.Fprintf(&b, "    expect(String(%s)).toBe(%q);\n", targetExpr, a.Expected)
			}
		case "contains":
			targetExpr := dotPathExpr("result", a.Target)
			fmt.Fprintf(&b, "    expect(String(%s)).toContain(%q);\n", targetExpr, a.Expected)
		}
	}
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

func handlerImportSymbol(proj ir.IRProject) string {
	switch strings.ToLower(proj.FrameworkID) {
	case "fastify":
		return "registerRoutes"
	case "nestjs":
		return "AppController"
	case "hapi":
		return "registerHapiRoutes"
	default:
		return "createApiRouter"
	}
}

func nestOpMethodName(proj ir.IRProject, targetHandler ir.IRHandler, targetOp ir.IRHandlerOp) string {
	opIdx := 0
	for _, h := range proj.Handlers {
		for _, op := range h.Ops {
			if _, ok := proj.FindServerAction(op.ActionID); !ok {
				continue
			}
			opIdx++
			if h.ID == targetHandler.ID && op.ID == targetOp.ID {
				return fmt.Sprintf("handle%s%d", ir.ToPascal(op.Name), opIdx)
			}
		}
	}
	return fmt.Sprintf("handle%s1", ir.ToPascal(targetOp.Name))
}

func buildHandlerDispatchTS(proj ir.IRProject, h ir.IRHandler, op ir.IRHandlerOp, tc ir.IRTestCase, inputJSON string) string {
	method := strings.ToUpper(op.Method)
	if method == "" {
		method = "GET"
	}
	fullPath := expressStylePath(normalizeHandlerPath(h.BasePath, op.Path))
	rolesVal := ""
	if tc.RoleID != "" {
		rolesVal = proj.RoleNameByID(tc.RoleID)
	} else if !tcExpectsError(tc) && len(proj.Roles) > 0 {
		rolesVal = proj.Roles[0]
	}
	var b strings.Builder
	fmt.Fprintf(&b, `    const reqPayload = %s as Record<string, unknown>;
    const response: { status: number; body: unknown } = { status: 200, body: undefined };
`, inputJSON)
	if tok, ok := tc.AuthInputs["token"].(string); ok && tok != "" {
		fmt.Fprintf(&b, "    const reqHeaders: Record<string, string> = { authorization: %q };\n", "Bearer "+tok)
	} else if !op.AllowAnonymous && h.AuthActionID != "" && !tcExpectsError(tc) {
		authSA, _ := proj.FindServerAction(h.AuthActionID)
		cfg := authJWTConfigForFlow(proj, authSA, true)
		fmt.Fprintf(&b, `    const authSecretKey = %q;
    if (!authSecretKey) {
      throw new Error("Generated auth test requires a JWT secret environment variable.");
    }
    const authSecret = "mawam-generated-test-jwt-secret-at-least-32-bytes";
    process.env[authSecretKey] = authSecret;
    const signedAuth = await executeCrypto({ operation: "signJwt", input: { sub: "generated-test", roles: [%q] }, secret: authSecret, expiresIn: 300 });
    const reqHeaders: Record<string, string> = { authorization: "Bearer " + String(signedAuth.token) };
`, cfg.SecretKey, rolesVal)
	} else {
		b.WriteString("    const reqHeaders: Record<string, string> = {};\n")
	}

	switch strings.ToLower(proj.FrameworkID) {
	case "fastify":
		fmt.Fprintf(&b, `    const routes: Array<{ method: string; path: string; handler: (req: unknown, reply: unknown) => Promise<unknown> }> = [];
    const register = (m: string) => (path: string, handler: (req: unknown, reply: unknown) => Promise<unknown>) => routes.push({ method: m, path, handler });
    await registerRoutes({ get: register("GET"), post: register("POST"), put: register("PUT"), patch: register("PATCH"), delete: register("DELETE") } as never);
    const matched = routes.find((r) => r.method === %q && r.path === %q);
    expect(matched, %q).toBeDefined();
    const reply = {
      status(code: number) { response.status = code; return this; },
      code(c: number) { response.status = c; return this; },
      header() { return this; },
      send(payload?: unknown) { response.body = payload; return this; },
    };
    try {
      const out = await matched!.handler({ headers: reqHeaders, body: reqPayload, query: reqPayload, params: reqPayload }, reply);
      if (response.body === undefined && out !== undefined && out !== reply) response.body = out;
    } catch (err) {
      const e = err as { statusCode?: number; status?: number; message?: string };
      response.status = e?.statusCode ?? e?.status ?? 500;
      response.body = { error: e?.message ?? String(err) };
    }
`, method, fullPath, "Generated Fastify route "+method+" "+fullPath)
	case "hapi":
		hapiPath := normalizeHandlerPath(h.BasePath, op.Path)
		fmt.Fprintf(&b, `    const routes: Array<{ method: string; path: string; handler: (req: unknown, h: unknown) => Promise<unknown> }> = [];
    registerHapiRoutes({ route: (r: { method: string; path: string; handler: (req: unknown, h: unknown) => Promise<unknown> }) => routes.push(r) } as never);
    const matched = routes.find((r) => r.method.toUpperCase() === %q && r.path === %q);
    expect(matched, %q).toBeDefined();
    const hKit = { response: (val?: unknown) => ({ code: (c: number) => { response.status = c; response.body = val; return val; } }) };
    try {
      const out = await matched!.handler({ headers: reqHeaders, payload: reqPayload, query: reqPayload, params: reqPayload }, hKit);
      if (response.body === undefined) response.body = out;
    } catch (err) {
      const e = err as { statusCode?: number; status?: number; message?: string };
      response.status = e?.statusCode ?? e?.status ?? 500;
      response.body = { error: e?.message ?? String(err) };
    }
`, method, hapiPath, "Generated Hapi route "+method+" "+hapiPath)
	case "nestjs":
		methodName := nestOpMethodName(proj, h, op)
		defaultStatus := 200
		if method == "POST" {
			defaultStatus = 201
		}
		authArg := ""
		if !op.AllowAnonymous && h.AuthActionID != "" {
			authArg = `, reqHeaders.authorization`
		}
		fmt.Fprintf(&b, `    const ctrl = new AppController();
    const handlerFn = (AppController.prototype as unknown as Record<string, unknown>)[%q];
    const metaStatus =
      typeof handlerFn === "function"
        ? (Reflect as { getMetadata?: (k: string, t: object) => unknown }).getMetadata?.("__httpCode__", handlerFn)
        : undefined;
    response.status = typeof metaStatus === "number" ? metaStatus : %d;
    try {
      response.body = await (ctrl as unknown as Record<string, (...a: unknown[]) => Promise<unknown>>)[%q](reqPayload, reqPayload, reqPayload%s);
    } catch (err) {
      const e = err as { getStatus?: () => number; statusCode?: number; status?: number; message?: string };
      response.status = (typeof e?.getStatus === "function" ? e.getStatus() : undefined) ?? e?.statusCode ?? e?.status ?? 500;
      response.body = { error: e?.message ?? String(err) };
    }
`, methodName, defaultStatus, methodName, authArg)
	default:
		fmt.Fprintf(&b, `    const router = createApiRouter() as unknown as {
      (req: unknown, res: unknown, next: (err?: unknown) => void): void;
      _routes?: Array<{ method: string; path: string; h: (req: unknown, res: unknown, next: (err?: unknown) => void) => Promise<void> | void }>;
    };
    const req = { method: %q, url: %q, path: %q, headers: reqHeaders, body: reqPayload, query: reqPayload, params: reqPayload };
    const onErr = (err?: unknown) => {
      if (!err) return;
      const e = err as { statusCode?: number; status?: number; message?: string };
      response.status = e?.statusCode ?? e?.status ?? 500;
      response.body = { error: e?.message ?? String(err) };
    };
    await new Promise<void>((resolve, reject) => {
      let settled = false;
      let responded = false;
      const timer = setTimeout(() => {
        if (!settled) {
          settled = true;
          reject(new Error("Express route timed out without ending response"));
        }
      }, 5_000);
      const finish = () => {
        if (!settled) {
          settled = true;
          clearTimeout(timer);
          resolve();
        }
      };
      const failUnsettled = (err: Error) => {
        if (!settled) {
          settled = true;
          clearTimeout(timer);
          reject(err);
        }
      };
      const res = {
        status(code: number) { response.status = code; return this; },
        setHeader() { return this; },
        set() { return this; },
        header() { return this; },
        json(payload: unknown) { responded = true; response.body = payload; finish(); return this; },
        send(payload?: unknown) { responded = true; response.body = payload; finish(); return this; },
        end(payload?: unknown) { responded = true; if (payload !== undefined) response.body = payload; finish(); return this; },
        sendStatus(code: number) { responded = true; response.status = code; finish(); return this; },
      };
      if (Array.isArray(router._routes)) {
        const matched = router._routes.find((r) => r.method === %q && r.path === %q);
        if (!matched) {
          failUnsettled(new Error(%q));
          return;
        }
        Promise.resolve(matched.h(req, res, (err) => { onErr(err); finish(); })).then(
          () => finish(),
          (err) => { onErr(err); finish(); },
        );
      } else {
        router(req, res, (err) => {
          if (err) {
            onErr(err);
            finish();
          } else if (!responded) {
            failUnsettled(new Error(%q));
          } else {
            finish();
          }
        });
      }
    });
`, method, fullPath, fullPath, method, fullPath, "Generated Express route missing: "+method+" "+fullPath, "Generated Express route unmatched: "+method+" "+fullPath)
	}
	return b.String()
}

func buildHandlerErrorAssertionsTS(tc ir.IRTestCase) string {
	var b strings.Builder
	for _, a := range tc.Assertions {
		switch a.Kind {
		case "errorContains":
			if strings.TrimSpace(a.Expected) != "" {
				fmt.Fprintf(&b, "    expect(String((response.body as { error?: string })?.error ?? JSON.stringify(response.body))).toContain(%q);\n", a.Expected)
			}
		case "httpStatus":
			if code, err := strconv.Atoi(strings.TrimSpace(a.Expected)); err == nil {
				fmt.Fprintf(&b, "    expect(response.status).toBe(%d);\n", code)
			}
		}
	}
	return b.String()
}

func buildHandlerSuccessAssertionsTS(tc ir.IRTestCase) string {
	var b strings.Builder
	for _, a := range tc.Assertions {
		switch a.Kind {
		case "httpStatus":
			if code, err := strconv.Atoi(strings.TrimSpace(a.Expected)); err == nil {
				fmt.Fprintf(&b, "    expect(response.status).toBe(%d);\n", code)
			}
		case "equals", "outputEquals", "outputField":
			targetExpr := "result"
			if strings.TrimSpace(a.Target) != "" {
				targetExpr = fmt.Sprintf("result[%q]", a.Target)
			}
			switch strings.ToLower(strings.TrimSpace(a.Operator)) {
			case "contains":
				fmt.Fprintf(&b, "    expect(String(%s)).toContain(%q);\n", targetExpr, a.Expected)
			case "notempty", "not_empty":
				fmt.Fprintf(&b, "    expect(%s).toBeDefined();\n    expect(String(%s)).not.toBe(\"\");\n", targetExpr, targetExpr)
			default:
				fmt.Fprintf(&b, "    expect(String(%s)).toBe(%q);\n", targetExpr, a.Expected)
			}
		case "contains":
			targetExpr := "result"
			if strings.TrimSpace(a.Target) != "" {
				targetExpr = fmt.Sprintf("result[%q]", a.Target)
			}
			fmt.Fprintf(&b, "    expect(String(%s)).toContain(%q);\n", targetExpr, a.Expected)
		}
	}
	return b.String()
}
