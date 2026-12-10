package nodejs

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestAlgorithmic1to1CompilerAndHandlerWiring(t *testing.T) {
	raw := `{
		"id": "algo-1to1",
		"name": "Algo 1to1",
		"kind": "backend",
		"stackId": "nodejs",
		"frameworkId": "express",
		"elements": [
			{ "id": "r1", "kind": "role", "name": "HRAdmin" },
			{
				"id": "ra1",
				"kind": "repositoryAction",
				"name": "SaveAudit",
				"inputs": [{ "id": "ri1", "name": "Item", "dataType": "text" }],
				"outputs": [{ "id": "ro1", "name": "Saved", "dataType": "boolean" }],
				"nodes": [{ "id": "rs", "type": "start", "name": "Start", "props": {} }],
				"edges": []
			},
			{
				"id": "sa1",
				"kind": "serverAction",
				"name": "CreateOrder",
				"inputs": [{ "id": "si1", "name": "Amount", "dataType": "integer" }],
				"outputs": [{ "id": "so1", "name": "Total", "dataType": "integer" }],
				"nodes": [
					{ "id": "n-start", "type": "start", "name": "Start", "props": {} },
					{ "id": "n-role", "type": "checkRole", "name": "CheckHR", "props": { "roleId": "r1" } },
					{ "id": "n-if", "type": "if", "name": "IsPositive", "props": { "condition": "Amount > 0" } },
					{ "id": "n-assign", "type": "assign", "name": "CalcTotal", "props": {}, "assignments": [{ "variableId": "so1", "value": "Amount * 2" }] },
					{ "id": "n-repo", "type": "runRepositoryAction", "name": "PersistAudit", "props": { "actionId": "ra1", "in:ri1": "\"ok\"" } },
					{ "id": "n-end", "type": "end", "name": "End", "props": {} },
					{ "id": "n-deny", "type": "raiseException", "name": "DenyErr", "props": { "status": "403", "message": "Forbidden" } },
					{ "id": "n-bad", "type": "raiseException", "name": "BadAmt", "props": { "status": "400", "message": "Invalid amount" } }
				],
				"edges": [
					{ "id": "e1", "from": "n-start", "port": "out", "to": "n-role" },
					{ "id": "e2", "from": "n-role", "port": "granted", "to": "n-if" },
					{ "id": "e3", "from": "n-role", "port": "denied", "to": "n-deny" },
					{ "id": "e4", "from": "n-if", "port": "true", "to": "n-assign" },
					{ "id": "e5", "from": "n-if", "port": "false", "to": "n-bad" },
					{ "id": "e6", "from": "n-assign", "port": "out", "to": "n-repo" },
					{ "id": "e7", "from": "n-repo", "port": "out", "to": "n-end" }
				]
			},
			{
				"id": "h1",
				"kind": "exposedService",
				"name": "OrdersAPI",
				"protocol": "rest",
				"address": "/api/orders",
				"operations": [{ "id": "op1", "name": "PostOrder", "method": "POST", "path": "/", "actionId": "sa1", "allowAnonymous": true }]
			}
		]
	}`

	proj, err := ir.ParseProjectJSON("algo-1to1", raw)
	if err != nil {
		t.Fatalf("ir.ParseProjectJSON: %v", err)
	}
	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("GenerateNodeJS: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	sa := byPath["src/shared/actions/create-order.action.ts"]
	for _, want := range []string{
		`if ((ctx?.roles ?? []).includes("HRAdmin"))`,
		`if (asTruthy(evalStudioExpr("Amount > 0", scope)))`,
		`evalStudioExpr("Amount * 2", scope)`,
		`saveAudit((ctx?.db ?? new InMemoryDatabase())`,
		`throw new DomainError("create_order_error", "Forbidden", 403`,
		`throw new DomainError("create_order_error", "Invalid amount", 400`,
	} {
		if !strings.Contains(sa, want) {
			t.Fatalf("expected %q in compiled server action, got:\n%s", want, sa)
		}
	}

	handlers := byPath["src/handlers/index.ts"]
	if !strings.Contains(handlers, "createOrder(payload as Parameters<typeof createOrder>[0]") {
		t.Fatalf("expected handler to invoke real server action createOrder, got:\n%s", handlers)
	}
	if _, ok := byPath["tsconfig.build.json"]; !ok {
		t.Fatalf("expected tsconfig.build.json to be emitted")
	}
	pkg := byPath["package.json"]
	if !strings.Contains(pkg, `"@types/express"`) || !strings.Contains(pkg, `"@types/pg"`) || !strings.Contains(pkg, `"tsc -p tsconfig.build.json"`) {
		t.Fatalf("expected @types/express, @types/pg, and tsconfig.build.json build script in package.json, got:\n%s", pkg)
	}
	if strings.Contains(byPath["src/repository/db.ts"], "mysql2/promise") {
		t.Fatalf("did not expect mysql2/promise import in PostgreSQL src/repository/db.ts")
	}
}

func TestOpenAPIFlowAccurateResponses(t *testing.T) {
	baseIR := func(includeSync bool) ir.IRProject {
		actions := []ir.IRFlow{
			{
				ID:   "sa-auth",
				Name: "VerifySession",
				Nodes: []ir.IRNode{
					{ID: "n1", Type: "raiseException", Props: map[string]string{"status": "401", "message": `"Authentication required"`}},
				},
			},
			{
				ID:     "sa-login",
				Name:   "LoginService",
				Inputs: []ir.IRParam{{ID: "in1", Name: "Email", DataType: "Text"}},
				Nodes: []ir.IRNode{
					{ID: "l1", Type: "raiseException", Props: map[string]string{"status": "422", "message": `"Email and password are required."`}},
					{ID: "l2", Type: "raiseException", Props: map[string]string{"status": "401", "message": `"Invalid email or password."`}},
				},
			},
			{
				ID:     "sa-invite",
				Name:   "InviteUserService",
				Inputs: []ir.IRParam{{ID: "in2", Name: "Email", DataType: "Email"}},
				Nodes: []ir.IRNode{
					{ID: "i1", Type: "checkRole", Props: map[string]string{"roleId": "role-hr"}},
					{ID: "i2", Type: "raiseException", Props: map[string]string{"status": "422", "message": `"Invalid invitation email."`}},
					{ID: "i3", Type: "raiseException", Props: map[string]string{"status": "409", "message": `"A user with that email already exists."`}},
					{ID: "i4", Type: "raiseException", Props: map[string]string{"status": "403", "message": `"HRAdmin role is required to invite users."`}},
				},
			},
			{
				ID:   "sa-items",
				Name: "ListItems",
				Nodes: []ir.IRNode{
					{ID: "it1", Type: "end"},
				},
			},
		}
		ops := []ir.IRHandlerOp{
			{ID: "op-login", Name: "Login", Method: "POST", Path: "/auth/login", ActionID: "sa-login", AllowAnonymous: true},
			{ID: "op-invite", Name: "InviteUser", Method: "POST", Path: "/auth/invite", ActionID: "sa-invite"},
			{ID: "op-items", Name: "ListItems", Method: "GET", Path: "/items", ActionID: "sa-items"},
		}
		if includeSync {
			actions = append(actions, ir.IRFlow{
				ID:     "sa-sync",
				Name:   "SyncExternal",
				Inputs: []ir.IRParam{{ID: "in3", Name: "Source", DataType: "Text"}},
				Nodes: []ir.IRNode{
					{ID: "s1", Type: "callExternalService", Props: map[string]string{"url": `"https://example.com"`}},
				},
			})
			ops = append(ops, ir.IRHandlerOp{ID: "op-sync", Name: "SyncExternal", Method: "POST", Path: "/sync", ActionID: "sa-sync"})
		}
		return ir.IRProject{
			ID:            "test-openapi",
			Slug:          "test-openapi",
			Name:          "Test OpenAPI",
			StackID:       "nodejs",
			FrameworkID:   "express",
			RoleDefs:      []ir.IRRole{{ID: "role-hr", Name: "HRAdmin"}},
			ServerActions: actions,
			Handlers: []ir.IRHandler{
				{
					ID:           "h1",
					Name:         "API",
					BasePath:     "/api/v1",
					AuthActionID: "sa-auth",
					Ops:          ops,
				},
			},
		}
	}

	parseSpec := func(proj ir.IRProject) map[string]any {
		files, err := Generate(proj)
		if err != nil {
			t.Fatalf("GenerateNodeJS: %v", err)
		}
		for _, f := range files {
			if f.Path == "openapi.json" {
				var out map[string]any
				if err := json.Unmarshal([]byte(f.Content), &out); err != nil {
					t.Fatalf("unmarshal openapi.json: %v", err)
				}
				return out
			}
		}
		t.Fatalf("openapi.json not found")
		return nil
	}

	// 1. Project without external calls
	specNoExt := parseSpec(baseIR(false))
	servers := specNoExt["servers"].([]any)
	if servers[0].(map[string]any)["url"] != "/" {
		t.Fatalf("expected servers[0].url == '/', got %v", servers[0])
	}
	compsNoExt := specNoExt["components"].(map[string]any)["responses"].(map[string]any)
	for _, banned := range []string{"BadGateway", "ServiceUnavailable", "GatewayTimeout"} {
		if _, ok := compsNoExt[banned]; ok {
			t.Fatalf("did not expect unused %s in components.responses", banned)
		}
	}

	pathsNoExt := specNoExt["paths"].(map[string]any)

	// Login: 200, 400, 401, 422, 500 only; no security
	loginOp := pathsNoExt["/api/v1/auth/login"].(map[string]any)["post"].(map[string]any)
	if _, hasSec := loginOp["security"]; hasSec {
		t.Fatalf("expected anonymous login op to have no security")
	}
	loginResps := loginOp["responses"].(map[string]any)
	for _, want := range []string{"200", "400", "401", "422", "500"} {
		if _, ok := loginResps[want]; !ok {
			t.Fatalf("login: expected response %s, got %v", want, loginResps)
		}
	}
	for _, unwanted := range []string{"403", "404", "409", "502", "503", "504"} {
		if _, ok := loginResps[unwanted]; ok {
			t.Fatalf("login: did not expect response %s", unwanted)
		}
	}
	login422Ref := loginResps["422"].(map[string]any)["content"].(map[string]any)["application/problem+json"].(map[string]any)["schema"].(map[string]any)["$ref"]
	if login422Ref != "#/components/schemas/ValidationProblemDetails" {
		t.Fatalf("login 422: expected ValidationProblemDetails schema ref, got %v", login422Ref)
	}
	schemasNoExt := specNoExt["components"].(map[string]any)["schemas"].(map[string]any)
	if _, ok := schemasNoExt["ValidationError"]; !ok {
		t.Fatalf("expected components.schemas.ValidationError to be emitted")
	}
	if _, ok := schemasNoExt["ValidationProblemDetails"]; !ok {
		t.Fatalf("expected components.schemas.ValidationProblemDetails to be emitted")
	}

	// Invite: 200, 400, 401, 403, 409, 422, 500; bearerAuth; description mentions HRAdmin
	inviteOp := pathsNoExt["/api/v1/auth/invite"].(map[string]any)["post"].(map[string]any)
	if _, hasSec := inviteOp["security"]; !hasSec {
		t.Fatalf("expected invite op to require bearerAuth security")
	}
	if desc, _ := inviteOp["description"].(string); !strings.Contains(desc, "HRAdmin") {
		t.Fatalf("expected invite description to mention HRAdmin, got %q", desc)
	}
	inviteResps := inviteOp["responses"].(map[string]any)
	for _, want := range []string{"200", "400", "401", "403", "409", "422", "500"} {
		if _, ok := inviteResps[want]; !ok {
			t.Fatalf("invite: expected response %s, got %v", want, inviteResps)
		}
	}
	for _, unwanted := range []string{"404", "502", "503", "504"} {
		if _, ok := inviteResps[unwanted]; ok {
			t.Fatalf("invite: did not expect response %s", unwanted)
		}
	}

	// Items GET: 200, 401, 500 only
	itemsOp := pathsNoExt["/api/v1/items"].(map[string]any)["get"].(map[string]any)
	itemsResps := itemsOp["responses"].(map[string]any)
	if len(itemsResps) != 3 {
		t.Fatalf("items: expected exactly 3 responses (200, 401, 500), got %v", itemsResps)
	}
	for _, want := range []string{"200", "401", "500"} {
		if _, ok := itemsResps[want]; !ok {
			t.Fatalf("items: expected response %s", want)
		}
	}

	// 2. Project with callExternalService includes 502, 503, 504 on sync op
	specWithExt := parseSpec(baseIR(true))
	syncResps := specWithExt["paths"].(map[string]any)["/api/v1/sync"].(map[string]any)["post"].(map[string]any)["responses"].(map[string]any)
	for _, want := range []string{"200", "400", "401", "500", "502", "503", "504"} {
		if _, ok := syncResps[want]; !ok {
			t.Fatalf("sync: expected response %s, got %v", want, syncResps)
		}
	}
}

func TestWorkflowCodegen1To1Tests(t *testing.T) {
	proj := ir.IRProject{
		ID:          "wf-test",
		Slug:        "wf-test",
		Name:        "WF Test",
		StackID:     "nodejs",
		FrameworkID: "express",
		RoleDefs: []ir.IRRole{
			{ID: "r-dm", Name: "DirectManager"},
			{ID: "r-hrbp", Name: "HRBP"},
		},
		Workflows: []ir.IRFlow{
			{
				ID:   "wf-leave",
				Name: "LeaveApproval",
				Nodes: []ir.IRNode{
					{ID: "n1", Type: "humanApproval", Name: "ManagerApproval", Props: map[string]string{"roleId": "r-dm"}},
					{ID: "n2", Type: "humanApproval", Name: "HRBPApproval", Props: map[string]string{"roleId": "r-hrbp"}},
				},
			},
		},
		TestSuites: []ir.IRTestSuite{
			{
				ID:       "ts-wf",
				Name:     "LeaveApproval Suite",
				Layer:    "logic",
				TargetID: "wf-leave",
				Cases: []ir.IRTestCase{
					{ID: "c1", Name: "Happy path approved by DirectManager and HRBP", TargetID: "wf-leave"},
					{ID: "c2", Name: "Leave rejected by DirectManager", TargetID: "wf-leave"},
					{ID: "c3", Name: "ManagerApproval SLA timeout escalates", TargetID: "wf-leave"},
				},
			},
		},
	}

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("GenerateNodeJS: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	engineCode := byPath["src/shared/workflows/engine.ts"]
	if !strings.Contains(engineCode, "async timeoutTask(") {
		t.Fatalf("expected timeoutTask in workflow engine.ts")
	}

	var testCode string
	for p, c := range byPath {
		if strings.HasPrefix(p, "tests/logic/") && strings.Contains(c, "LeaveApproval Suite") {
			testCode = c
			break
		}
	}
	if testCode == "" {
		t.Fatalf("expected generated suite test file for LeaveApproval Suite")
	}
	for _, want := range []string{
		"startLeaveApproval(engine,",
		`engine.listTasks("DirectManager")`,
		`engine.listTasks("HRBP")`,
		`"approved"`,
		`"completed"`,
		`"rejected"`,
		`"cancelled"`,
		"engine.timeoutTask(",
		`"timeout"`,
	} {
		if !strings.Contains(testCode, want) {
			t.Fatalf("expected %q in generated workflow test:\n%s", want, testCode)
		}
	}
}

func TestEnvAndHandlerStatus1To1(t *testing.T) {
	proj := ir.IRProject{
		ID:                  "env-status-test",
		Slug:                "env-status-test",
		Name:                "Env Status Test",
		StackID:             "nodejs",
		FrameworkID:         "express",
		HasExplicitDatabase: true,
		DatabaseEngine:      "postgres",
		DatabaseHost:        "127.0.0.1",
		DatabasePort:        5432,
		DatabaseName:        "appdb",
		DatabaseUser:        "appuser",
		DatabaseSchema:      "public",
		RedisEnabled:        true,
		RedisHost:           "redis",
		RedisPort:           6379,
		Environments: []ir.IREnvVar{
			{ID: "ev1", Name: "JWT_SECRET", DataType: "Text", Value: "secret-val"},
		},
		ServerActions: []ir.IRFlow{
			{
				ID:    "sa-create",
				Name:  "CreateWidget",
				Nodes: []ir.IRNode{{ID: "n1", Type: "httpResponse", Props: map[string]string{"status": "201"}}},
			},
			{
				ID:    "sa-delete",
				Name:  "DeleteWidget",
				Nodes: []ir.IRNode{{ID: "n2", Type: "httpResponse", Props: map[string]string{"status": "204"}}},
			},
		},
		Workflows: []ir.IRFlow{
			{ID: "wf1", Name: "SampleWF"},
		},
		Handlers: []ir.IRHandler{
			{
				ID:       "h1",
				Name:     "Widgets",
				BasePath: "/api/v1/widgets",
				Ops: []ir.IRHandlerOp{
					{ID: "op1", Name: "CreateWidget", Method: "POST", Path: "/", ActionID: "sa-create", AllowAnonymous: true},
					{ID: "op2", Name: "DeleteWidget", Method: "DELETE", Path: "/{id}", ActionID: "sa-delete", AllowAnonymous: true},
				},
			},
		},
	}

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("GenerateNodeJS: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	envTS := byPath["src/shared/env.ts"]
	for _, want := range []string{
		"export const ENV =",
		"export const studioEnv =",
		"port: process.env.PORT",
		"databaseUrl: process.env.DATABASE_URL",
		"redisUrl: process.env.REDIS_URL",
		"jwtSecret: process.env.JWT_SECRET",
		"PORT: studioEnv.port",
		"DATABASE_URL: studioEnv.databaseUrl",
		"REDIS_URL: studioEnv.redisUrl",
		"JWT_SECRET: studioEnv.jwtSecret",
	} {
		if !strings.Contains(envTS, want) {
			t.Fatalf("expected %q in src/data/variables/env.ts, got:\n%s", want, envTS)
		}
	}

	if !strings.Contains(byPath["package.json"], `"node --env-file-if-exists=.env dist/server.js"`) {
		t.Fatalf("expected --env-file-if-exists=.env in package.json start script")
	}

	handlers := byPath["src/handlers/index.ts"]
	for _, want := range []string{
		"res.status(201).json(result);",
		"res.status(204).end();",
		`throw new NotFoundError("Workflow task was not found.", "task_not_found");`,
	} {
		if !strings.Contains(handlers, want) {
			t.Fatalf("expected %q in src/handlers/index.ts, got:\n%s", want, handlers)
		}
	}
}

func TestMultiDatabaseConnectorsEnv1To1(t *testing.T) {
	proj, err := ir.ParseProjectJSON("erp-hr", `{
		"id": "erp-hr",
		"name": "ERP HR",
		"kind": "backend",
		"stackId": "nodejs",
		"frameworkId": "express",
		"redis": { "enabled": true, "host": "redis", "port": 6379 },
		"imports": [
			{ "projectId": "shared-postgres", "entityId": "ent-1" },
			{ "projectId": "analytics-mysql", "entityId": "ent-2" }
		],
		"elements": [
			{ "id": "ev1", "kind": "siteProperty", "name": "JWT_SECRET", "dataType": "text", "value": "dev-jwt" }
		]
	}`)
	if err != nil {
		t.Fatalf("ir.ParseProjectJSON: %v", err)
	}

	pgDB, err := ir.ParseProjectJSON("shared-postgres", `{
		"id": "shared-postgres",
		"name": "Shared Postgres",
		"kind": "database",
		"stackId": "postgres",
		"database": { "engine": "postgres", "host": "100.89.159.121", "port": 5432, "database": "erp_hr", "username": "erp_hr", "schema": "public" }
	}`)
	if err != nil {
		t.Fatalf("ir.ParseProjectJSON pgDB: %v", err)
	}
	myDB, err := ir.ParseProjectJSON("analytics-mysql", `{
		"id": "analytics-mysql",
		"name": "Analytics MySQL",
		"kind": "database",
		"stackId": "mysql",
		"database": { "engine": "mysql", "host": "10.0.0.5", "port": 3306, "database": "analytics", "username": "analyst" }
	}`)
	if err != nil {
		t.Fatalf("ir.ParseProjectJSON myDB: %v", err)
	}

	proj.MergeDatabaseProject(pgDB)
	proj.MergeDatabaseProject(myDB)

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("GenerateNodeJS: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	for _, fileKey := range []string{".env", ".env.example"} {
		content := byPath[fileKey]
		for _, want := range []string{
			"PORT=3000",
			"DB_ENGINE=sqlite",
			"DB_FILE=data/app.db",
			"DATABASE_URL=file:data/app.db",
			"DB_SHARED_POSTGRES_ENGINE=postgres",
			"DB_SHARED_POSTGRES_URL=postgresql://erp_hr",
			"DB_ANALYTICS_MYSQL_ENGINE=mysql",
			"DB_ANALYTICS_MYSQL_URL=mysql://analyst",
			"REDIS_URL=redis://redis:6379",
		} {
			if !strings.Contains(content, want) {
				t.Fatalf("%s: expected %q, got:\n%s", fileKey, want, content)
			}
		}
	}
	if !strings.Contains(byPath[".env.example"], "JWT_SECRET=\n") {
		t.Fatalf("expected masked JWT_SECRET in .env.example")
	}

	envTS := byPath["src/shared/env.ts"]
	for _, want := range []string{
		"DB_ENGINE: studioEnv.dbEngine",
		"DB_FILE: studioEnv.dbFile",
		"DATABASE_URL: studioEnv.databaseUrl",
		"DB_SHARED_POSTGRES_URL: studioEnv.dbSharedPostgresUrl",
		"DB_ANALYTICS_MYSQL_URL: studioEnv.dbAnalyticsMysqlUrl",
		"REDIS_URL: studioEnv.redisUrl",
		"JWT_SECRET: studioEnv.jwtSecret",
	} {
		if !strings.Contains(envTS, want) {
			t.Fatalf("env.ts: expected %q, got:\n%s", want, envTS)
		}
	}
}

func TestOpenAPIInfraTestMatchesBearerAuthPresence(t *testing.T) {
	noAuthProj := ir.IRProject{
		ID:          "be-no-auth",
		Name:        "No Auth Backend",
		Kind:        "backend",
		StackID:     "nodejs",
		FrameworkID: "express",
	}
	noAuthFiles, err := Generate(noAuthProj)
	if err != nil {
		t.Fatalf("Generate(noAuthProj): %v", err)
	}
	var noAuthTest string
	for _, f := range noAuthFiles {
		if f.Path == "tests/infra/infra.test.ts" {
			noAuthTest = f.Content
			break
		}
	}
	if !strings.Contains(noAuthTest, "expect(components.securitySchemes).toBeUndefined();") {
		t.Fatalf("expected securitySchemes.toBeUndefined() when no auth handlers exist, got:\n%s", noAuthTest)
	}
	if strings.Contains(noAuthTest, "components.securitySchemes.bearerAuth") {
		t.Fatalf("unexpected bearerAuth dereference when no auth handlers exist")
	}

	authProj := ir.IRProject{
		ID:          "be-with-auth",
		Name:        "Auth Backend",
		Kind:        "backend",
		StackID:     "nodejs",
		FrameworkID: "express",
		ServerActions: []ir.IRFlow{
			{ID: "sa-auth", Name: "RequireAuth", Kind: "serverAction"},
		},
		Handlers: []ir.IRHandler{
			{
				ID:           "h1",
				Name:         "Users",
				BasePath:     "/users",
				AuthActionID: "sa-auth",
				Ops: []ir.IRHandlerOp{
					{ID: "op1", Name: "ListUsers", Method: "GET", Path: "/"},
				},
			},
		},
	}
	authFiles, err := Generate(authProj)
	if err != nil {
		t.Fatalf("Generate(authProj): %v", err)
	}
	var authTest string
	for _, f := range authFiles {
		if f.Path == "tests/infra/infra.test.ts" {
			authTest = f.Content
			break
		}
	}
	if !strings.Contains(authTest, "expect(components.securitySchemes.bearerAuth).toBeDefined();") {
		t.Fatalf("expected bearerAuth assertion when authenticated handler exists, got:\n%s", authTest)
	}
}
