package nodejs

import (
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestNodeJSFlowCompilerAndGeneratorsComprehensive(t *testing.T) {
	proj := ir.IRProject{
		ID:                  "full-node-test",
		Slug:                "full-node-test",
		Name:                "Full Node Test",
		Kind:                "backend",
		StackID:             "nodejs",
		FrameworkID:         "fastify",
		HasExplicitDatabase: true,
		DatabaseEngine:      "postgres",
		DatabaseHost:        "db.internal",
		DatabasePort:        5432,
		DatabaseName:        "orders",
		DatabaseUser:        "svc",
		DatabaseSchema:      "app",
		ServerVariables: []ir.IRParam{
			{ID: "sv1", Name: "FeatureEnabled", DataType: "boolean", Value: "true"},
		},
		Environments: []ir.IREnvVar{
			{ID: "ev-pub", Name: "APP_ORIGIN", DataType: "text", Value: "https://app.example.com", Visibility: ir.EnvVisibilityPublic},
			{ID: "ev-sec", Name: "AUTH_SECRET", DataType: "text", Value: "super-secret-jwt-key", Visibility: ir.EnvVisibilitySecret},
		},
		RoleDefs: []ir.IRRole{
			{ID: "role-admin", Name: "Admin"},
		},
		Structures: []ir.IRStructure{
			{
				ID:   "st-empty",
				Name: "EmptyPayload",
			},
			{
				ID:   "st-order",
				Name: "OrderDTO",
				Attributes: []ir.IRParam{
					{ID: "a1", Name: "Total", DataType: "decimal"},
				},
			},
		},
		Entities: []ir.IREntity{
			{
				ID:         "ent-users",
				Name:       "User",
				TableName:  "users",
				Schema:     "app",
				TrackTimes: true,
				Attributes: []ir.IRAttribute{
					{ID: "u-id", Name: "Id", ColName: "id", DataType: "text", AutoNumber: true, Mandatory: true},
					{ID: "u-email", Name: "Email", ColName: "email", DataType: "text", Mandatory: true, Unique: true},
				},
			},
			{
				ID:         "ent-orders",
				Name:       "Order",
				TableName:  "orders",
				Schema:     "app",
				TrackTimes: true,
				Attributes: []ir.IRAttribute{
					{ID: "o-uid", Name: "UserId", ColName: "user_id", DataType: "identifier", RefEntity: "User", Mandatory: true},
				},
			},
		},
		Queries: []ir.IRQuery{
			{
				ID:     "q1",
				Name:   "FindOrdersByUser",
				SQL:    "SELECT *\nFROM `orders`\nWHERE user_id = $1",
				Inputs: []ir.IRParam{{ID: "qi1", Name: "UserId", DataType: "text"}},
			},
		},
		Timers: []ir.IRTimer{
			{ID: "tm1", Name: "HourlyCleanup", Schedule: "every 1h", Cron: "0 * * * *"},
		},
		Workflows: []ir.IRFlow{
			{
				ID:   "wf-approve",
				Name: "OrderApproval",
				Nodes: []ir.IRNode{
					{ID: "w1", Type: "humanApproval", Name: "ManagerGate", Props: map[string]string{"roleId": "role-admin"}},
					{ID: "w2", Type: "waitForEvent", Name: "PaymentSettled", Props: map[string]string{"eventName": ""}},
					{ID: "w3", Type: "log", Name: "AuditStep", Props: map[string]string{}},
				},
			},
		},
		RepositoryActions: []ir.IRFlow{
			{
				ID:   "ra-complex",
				Name: "ExecuteOrderQueries",
				Kind: "repositoryAction",
				Inputs: []ir.IRParam{
					{ID: "rin1", Name: "UserId", DataType: "text"},
				},
				Outputs: []ir.IRParam{
					{ID: "rout1", Name: "Result", DataType: "structure", RefStructureID: "st-order"},
				},
				Locals: []ir.IRParam{
					{ID: "rloc1", Name: "Temp", DataType: "structure", RefStructureID: "st-order"},
				},
				Nodes: []ir.IRNode{
					{ID: "s", Type: "start", Name: "Start"},
					{ID: "a1", Type: "assign", Name: "AssignVars", Assignments: []ir.IRAssignment{
						{VariableID: "rout1", Field: "Total", Value: "100"},
						{VariableID: "rloc1", Value: "Input"},
						{VariableID: "rloc1", Field: "Total", Value: "50"},
						{VariableID: "rin1", Value: `"u-1"`},
						{VariableID: "", Value: `"ok"`},
					}},
					{ID: "sql1", Type: "sql", Name: "RunMultiSQL", Props: map[string]string{"sql": "SELECT 1\nFROM orders"}},
					{ID: "sql2", Type: "sql", Name: "RunEmptySQL", Props: map[string]string{"sql": ""}},
					{ID: "agg1", Type: "aggregate", Name: "FetchUsers", Props: map[string]string{"entityId": "ent-users"}},
					{ID: "ea1", Type: "entityAction", Name: "ListUsers", Props: map[string]string{"entityId": "ent-users", "action": "list"}},
					{ID: "ea2", Type: "entityAction", Name: "GetUser", Props: map[string]string{"entityId": "ent-users", "action": "get", "filter": "UserId"}},
					{ID: "ea3", Type: "entityAction", Name: "CreateOrder", Props: map[string]string{"entityId": "ent-orders", "action": "create"}},
					{ID: "ea4", Type: "entityAction", Name: "UpdateOrder", Props: map[string]string{"entityId": "ent-orders", "action": "update", "filter": "UserId"}},
					{ID: "ea5", Type: "entityAction", Name: "DeleteOrder", Props: map[string]string{"entityId": "ent-orders", "action": "delete"}},
					{ID: "e", Type: "end", Name: "End"},
				},
				Edges: []ir.IREdge{
					{From: "s", Port: "out", To: "a1"},
					{From: "a1", Port: "out", To: "sql1"},
					{From: "sql1", Port: "out", To: "sql2"},
					{From: "sql2", Port: "out", To: "agg1"},
					{From: "agg1", Port: "out", To: "ea1"},
					{From: "ea1", Port: "out", To: "ea2"},
					{From: "ea2", Port: "out", To: "ea3"},
					{From: "ea3", Port: "out", To: "ea4"},
					{From: "ea4", Port: "out", To: "ea5"},
					{From: "ea5", Port: "out", To: "e"},
				},
			},
		},
		ServerActions: []ir.IRFlow{
			{
				ID:      "sa-helper",
				Name:    "HelperStep",
				Kind:    "serverAction",
				Inputs:  []ir.IRParam{{ID: "hin1", Name: "Code", DataType: "text"}},
				Outputs: []ir.IRParam{{ID: "hout1", Name: "Status", DataType: "text"}},
				Nodes: []ir.IRNode{
					{ID: "hs", Type: "start"},
					{ID: "he", Type: "end"},
				},
				Edges: []ir.IREdge{{From: "hs", Port: "out", To: "he"}},
			},
			{
				ID:   "sa-main",
				Name: "ProcessOrderFlow",
				Kind: "serverAction",
				Inputs: []ir.IRParam{
					{ID: "sin1", Name: "OrderID", DataType: "text"},
				},
				Outputs: []ir.IRParam{
					{ID: "sout1", Name: "Result", DataType: "text"},
				},
				Nodes: []ir.IRNode{
					{ID: "ms", Type: "start"},
					{ID: "sw", Type: "switch", Props: map[string]string{
						"cases": `[{"id":"c1","condition":"OrderID == \"vip\""},{"id":"c2","condition":""}]`,
					}},
					{ID: "fe", Type: "forEach", Name: "EachItem", Props: map[string]string{"source": ""}},
					{ID: "cal-repo", Type: "runRepositoryAction", Name: "CallRepo", Props: map[string]string{
						"actionId": "ra-complex", "in:rin1": "OrderID", "out:rout1": "sout1.Total",
					}},
					{ID: "cal-sa", Type: "runServerAction", Name: "CallHelper", Props: map[string]string{
						"actionId": "sa-helper", "in:hin1": `"ok"`, "out:hout1": "sout1",
					}},
					{ID: "cal-miss", Type: "runServerAction", Name: "MissingCallee", Props: map[string]string{"actionId": "missing"}},
					{ID: "cr", Type: "crypto", Name: "SignJWT", Props: map[string]string{
						"operation": "signJwt", "algorithm": "HS256", "input": `{"sub":"1"}`,
						"secretEnvId": "ev-sec", "expiresIn": "900", "typ": "JWT",
						"issuer": "app", "audience": "web", "subject": "user", "requiredClaims": "sub,iss",
					}},
					{ID: "ext", Type: "callExternalService", Name: "WebhookCall", Props: map[string]string{"url": `"https://hooks.example.com"`}},
					{ID: "wf", Type: "startWorkflow", Name: "KickApproval", Props: map[string]string{"workflowId": "wf-approve"}},
					{ID: "lg", Type: "log", Name: "WarnLog", Props: map[string]string{"severity": "warn", "message": `"done:" + OrderID`}},
					{ID: "hr", Type: "httpResponse", Name: "Reply201", Props: map[string]string{"status": "201", "body": "Output"}},
				},
				Edges: []ir.IREdge{
					{From: "ms", Port: "out", To: "sw"},
					{From: "sw", Port: "case:c1", To: "fe"},
					{From: "sw", Port: "case:c2", To: "cal-sa"},
					{From: "sw", Port: "otherwise", To: "cal-miss"},
					{From: "fe", Port: "each", To: "cal-repo"},
					{From: "fe", Port: "done", To: "cr"},
					{From: "cal-sa", Port: "out", To: "cr"},
					{From: "cal-miss", Port: "out", To: "cr"},
					{From: "cr", Port: "out", To: "ext"},
					{From: "ext", Port: "out", To: "wf"},
					{From: "wf", Port: "out", To: "lg"},
					{From: "lg", Port: "out", To: "hr"},
				},
			},
		},
		Handlers: []ir.IRHandler{
			{
				ID:       "h1",
				Name:     "Orders",
				BasePath: "api/orders",
				Ops: []ir.IRHandlerOp{
					{ID: "op1", Name: "ProcessOrder", Method: "POST", Path: "{orderId}", ActionID: "sa-main", AllowAnonymous: true},
				},
			},
		},
	}

	for _, fw := range []string{"express", "fastify", "nestjs", "hapi"} {
		p := proj
		p.FrameworkID = fw
		files, err := Generate(p)
		if err != nil {
			t.Fatalf("Generate(%s): %v", fw, err)
		}
		byPath := map[string]string{}
		for _, f := range files {
			byPath[f.Path] = f.Content
		}
		l := layoutFor(p)
		if _, ok := byPath["src/handlers/timers/index.ts"]; !ok {
			t.Fatalf("%s: expected timers barrel", fw)
		}
		if !strings.Contains(byPath["src/handlers/timers/index.ts"], "hourlyCleanupTimer") {
			t.Fatalf("%s: expected hourlyCleanupTimer", fw)
		}
		if _, ok := byPath[l.serverVarsPath()]; !ok {
			t.Fatalf("%s: expected %s", fw, l.serverVarsPath())
		}
		qp := l.queryPath(p, p.Queries[0])
		if qf, ok := byPath[qp]; !ok || !strings.Contains(qf, "FindOrdersByUserQuery") {
			t.Fatalf("%s: expected emitted query class at %s, got %q", fw, qp, qf)
		}
		rp := l.repoActionPath(p, p.RepositoryActions[0])
		if repo, ok := byPath[rp]; !ok ||
			!strings.Contains(repo, "INSERT INTO orders DEFAULT VALUES RETURNING *") ||
			!strings.Contains(repo, "SELECT * FROM users") {
			t.Fatalf("%s: expected repository SQL/entityAction branches at %s, got:\n%s", fw, rp, repo)
		}
		sp := l.logicActionPath(p, p.ServerActions[1])
		if act, ok := byPath[sp]; !ok ||
			!strings.Contains(act, "outboundTraceHeaders()") ||
			!strings.Contains(act, "workflowEngine.startRun") {
			t.Fatalf("%s: expected external call and startWorkflow at %s, got:\n%s", fw, sp, act)
		}
	}

	if got := parseStatusCode("bad", 400); got != 400 {
		t.Fatalf("parseStatusCode bad = %d", got)
	}
	if got := parseStatusCode("999", 500); got != 500 {
		t.Fatalf("parseStatusCode out of range = %d", got)
	}
	if optionalQuoted(" ") != "undefined" || optionalQuoted("Field") != `"Field"` {
		t.Fatalf("unexpected optionalQuoted output")
	}
	if isJSIdent("") || isJSIdent("1abc") || isJSIdent("a-b") || !isJSIdent("$valid_1") {
		t.Fatalf("unexpected isJSIdent result")
	}
	if normalizeHandlerPath("", "") != "/api" || normalizeHandlerPath("v1/", "users") != "/v1/users" {
		t.Fatalf("unexpected normalizeHandlerPath result")
	}
	if qfp := queryFilePath(proj, proj.Queries[0]); qfp == "" {
		t.Fatalf("expected non-empty queryFilePath")
	}
	emptyUp, emptyDown := baselineUpDownSQL(ir.IRProject{})
	if !strings.Contains(emptyUp, "SELECT 1;") || !strings.Contains(emptyDown, "SELECT 1;") {
		t.Fatalf("unexpected empty baselineUpDownSQL")
	}
	if formatSQLLiteral("") != `"SELECT 1"` {
		t.Fatalf("unexpected empty formatSQLLiteral")
	}
	if alg, ok := canonicalJWTAlgorithm("hs512"); !ok || alg != "HS512" || resolveJWTKeyID(proj, "ev-sec") != "AUTH_SECRET" {
		t.Fatalf("unexpected jwt policy helper result")
	}
	if _, ok := canonicalJWTAlgorithm("rs256"); ok {
		t.Fatalf("expected rs256 to be rejected")
	}
	_ = parseRequiredClaimsProp(`["sub","aud"]`)
	_ = parseRequiredClaimsProp(`bad-json`)
	_ = formatDatabaseURL(ir.IRProject{DatabaseEngine: "sqlite"}, false)
	_ = formatExternalDatabaseURL(ir.IRExternalDatabase{Engine: "postgres", Host: "db", Port: 5432, Database: "d", Username: "u"}, false)
}
