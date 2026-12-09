package nodejs

import (
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"strings"
	"testing"
)

const sampleProjectJSON = `{
  "id": "erp-hr-backend",
  "name": "ERP HR Backend",
  "description": "HR ERP sample",
  "kind": "backend",
  "stackId": "nodejs",
  "frameworkId": "express",
  "database": { "engine": "postgres", "schema": "public" },
  "redis": { "enabled": true, "host": "redis", "port": 6379 },
  "folders": [
    { "id": "f-hr", "name": "HR", "scope": "entities" },
    { "id": "f-leave", "name": "Leave", "scope": "entities", "parentId": "f-hr" },
    { "id": "f-repo-st", "name": "Domain", "scope": "repository-structures" },
    { "id": "f-logic-st", "name": "Auth", "scope": "logic-structures" },
    { "id": "f-repo", "name": "LeaveRepo", "scope": "repository-actions" },
    { "id": "f-act", "name": "Approvals", "scope": "server-actions" },
    { "id": "f-wf", "name": "HRFlows", "scope": "workflows" }
  ],
  "elements": [
    { "id": "r1", "kind": "role", "name": "DirectManager" },
    {
      "id": "e1",
      "kind": "entity",
      "name": "LeaveRequest",
      "folderId": "f-leave",
      "schema": "public",
      "trackTimes": true,
      "attributes": [
        { "id": "a1", "name": "Id", "dataType": "integer", "autoNumber": true, "mandatory": true },
        { "id": "a2", "name": "Reason", "dataType": "text", "mandatory": true }
      ]
    },
    {
      "id": "st-repo",
      "kind": "structure",
      "name": "LeaveRow",
      "layer": "repository",
      "folderId": "f-repo-st",
      "attributes": [
        { "id": "sr1", "name": "Leave", "dataType": "record", "refEntityId": "e1" },
        { "id": "sr2", "name": "Days", "dataType": "integer" }
      ]
    },
    {
      "id": "st-dto",
      "kind": "structure",
      "name": "LeaveDecisionDto",
      "layer": "logic",
      "folderId": "f-logic-st",
      "attributes": [
        { "id": "sd1", "name": "RequestId", "dataType": "identifier", "refEntityId": "e1" },
        { "id": "sd2", "name": "Tags", "dataType": "list", "item": { "dataType": "text" } }
      ]
    },
    {
      "id": "ra1",
      "kind": "repositoryAction",
      "name": "SaveLeaveDecision",
      "folderId": "f-repo",
      "inputs": [{ "id": "ri1", "name": "Row", "dataType": "structure", "refStructureId": "st-repo" }],
      "outputs": [{ "id": "ro1", "name": "Saved", "dataType": "boolean" }],
      "locals": [{ "id": "rl1", "name": "CachedRow", "dataType": "structure", "refStructureId": "st-repo" }],
      "nodes": [],
      "edges": []
    },
    {
      "id": "act1",
      "kind": "serverAction",
      "name": "ApproveLeave",
      "folderId": "f-act",
      "inputs": [{ "id": "i1", "name": "Payload", "dataType": "structure", "refStructureId": "st-dto" }],
      "outputs": [{ "id": "o1", "name": "Approved", "dataType": "boolean" }],
      "locals": [{ "id": "l1", "name": "DraftDto", "dataType": "structure", "refStructureId": "st-dto" }],
      "nodes": [{ "id": "n1", "type": "log", "name": "LogApprove", "props": { "message": "Approved" } }],
      "edges": []
    },
    {
      "id": "wf1",
      "kind": "workflow",
      "name": "LeaveApprovalWorkflow",
      "folderId": "f-wf",
      "nodes": [{ "id": "wn1", "type": "humanApproval", "name": "ManagerApproval", "props": { "roleId": "r1" } }],
      "edges": []
    },
    {
      "id": "svc1",
      "kind": "exposedService",
      "name": "LeaveAPI",
      "protocol": "rest",
      "address": "/api/leaves",
      "operations": [{ "id": "op1", "name": "ListLeaves", "method": "GET", "path": "/", "allowAnonymous": true }]
    },
    { "id": "ev1", "kind": "siteProperty", "name": "JWT_SECRET", "dataType": "text", "value": "super-secret-dev" },
    { "id": "ev2", "kind": "siteProperty", "name": "APP_ENV", "dataType": "text", "value": "development" },
    { "id": "sv1", "kind": "serverVariable", "name": "SessionFilters", "dataType": "structure", "refStructureId": "st-dto" },
    {
      "id": "ts1",
      "kind": "testSuite",
      "name": "LeaveTests",
      "layer": "logic",
      "targetId": "act1",
      "cases": [{ "id": "tc1", "name": "ApprovesLeave" }]
    }
  ]
}`

func TestGenerateNodeJSAllFrameworksFoldersAndMigrationJournal(t *testing.T) {
	proj, err := ir.ParseProjectJSON("erp-hr-backend", sampleProjectJSON)
	if err != nil {
		t.Fatalf("ir.ParseProjectJSON: %v", err)
	}
	if !proj.RedisEnabled || len(proj.Workflows) != 1 || len(proj.Entities) != 1 || len(proj.RepositoryActions) != 1 {
		t.Fatalf("unexpected IR summary: %+v", proj)
	}

	for _, fw := range []string{"express", "fastify", "nestjs", "hapi"} {
		proj.FrameworkID = fw
		files, err := Generate(proj)
		if err != nil {
			t.Fatalf("Generate(%s): %v", fw, err)
		}
		paths := map[string]string{}
		for _, f := range files {
			paths[f.Path] = f.Content
		}
		featRoot := "src/features"
		sharedRoot := "src/shared"
		structDir := "structures"
		actionDir := "actions"
		if fw == "nestjs" {
			featRoot = "src/modules"
			sharedRoot = "src/common"
			structDir = "dto"
			actionDir = "services"
		}
		for _, required := range []string{
			featRoot + "/domain/" + structDir + "/leave-row.structure.ts",
			featRoot + "/leave-repo/repository/save-leave-decision.repository.ts",
			featRoot + "/auth/" + structDir + "/leave-decision-dto.structure.ts",
			featRoot + "/approvals/" + actionDir + "/approve-leave.action.ts",
			sharedRoot + "/workflows/engine.ts",
			featRoot + "/hrflows/workflows/leave-approval-workflow.workflow.ts",
			featRoot + "/hr/leave/entities/leave-request.entity.ts",
			sharedRoot + "/migrations/migrator.ts",
			sharedRoot + "/env.ts",
			sharedRoot + "/server-variables.ts",
			sharedRoot + "/index.ts",
			featRoot + "/index.ts",
			"src/handlers/timers/index.ts",
			"src/handlers/index.ts",
			"src/server.ts",
			"migrations/journal.json",
			"migrations/0001_init.up.sql",
			"migrations/0001_init.down.sql",
			"migrations/0002_workflow_tables.up.sql",
			"migrations/0002_workflow_tables.down.sql",
			"tests/data/migrations.test.ts",
			"tests/repository/actions/leave-repo/save-leave-decision.test.ts",
			"tests/logic/workflows/hrflows/leave-approval-workflow.test.ts",
			"tests/logic/actions/approvals/leave-tests.test.ts",
			".env",
			".env.example",
			"docker-compose.yml",
		} {
			if _, ok := paths[required]; !ok {
				t.Fatalf("%s missing required file %s", fw, required)
			}
		}
		for p := range paths {
			if strings.HasPrefix(p, "src/entities/") || strings.HasPrefix(p, "src/dto/") || strings.HasPrefix(p, "src/repository/tables/") {
				t.Fatalf("%s should not emit %s", fw, p)
			}
		}
		if !strings.Contains(paths["docker-compose.yml"], "redis:7-alpine") {
			t.Fatalf("%s expected redis service in docker-compose.yml when RedisEnabled", fw)
		}
		if !strings.Contains(paths[featRoot+"/domain/"+structDir+"/leave-row.structure.ts"], "leave: LeaveRequest;") {
			t.Fatalf("%s expected record field typed as LeaveRequest in repository structure", fw)
		}
		if !strings.Contains(paths[featRoot+"/auth/"+structDir+"/leave-decision-dto.structure.ts"], "tags: string[];") {
			t.Fatalf("%s expected list<text> typed as string[] in logic structure", fw)
		}
		if !strings.Contains(paths[featRoot+"/leave-repo/repository/save-leave-decision.repository.ts"], "row?: LeaveRow;") {
			t.Fatalf("%s expected repository action input typed as LeaveRow", fw)
		}
		if !strings.Contains(paths[featRoot+"/approvals/"+actionDir+"/approve-leave.action.ts"], "payload?: LeaveDecisionDto;") {
			t.Fatalf("%s expected server action input typed as LeaveDecisionDto", fw)
		}
		if !strings.Contains(paths[featRoot+"/leave-repo/repository/save-leave-decision.repository.ts"], "let cachedRow: LeaveRow = {} as LeaveRow;") {
			t.Fatalf("%s expected typed local variable in repository action", fw)
		}
		if !strings.Contains(paths[featRoot+"/approvals/"+actionDir+"/approve-leave.action.ts"], "let draftDto: LeaveDecisionDto = {} as LeaveDecisionDto;") {
			t.Fatalf("%s expected typed local variable in server action", fw)
		}
		if !strings.Contains(paths[sharedRoot+"/env.ts"], "jwtSecret: process.env.JWT_SECRET ?? \"\"") || strings.Contains(paths[sharedRoot+"/env.ts"], "super-secret-dev") {
			t.Fatalf("%s expected studioEnv in %s/env.ts to exclude secret fallback", fw, sharedRoot)
		}
		if !strings.Contains(paths[sharedRoot+"/server-variables.ts"], "sessionFilters: LeaveDecisionDto;") {
			t.Fatalf("%s expected typed ServerVariablesState in server-variables.ts", fw)
		}
		if !strings.Contains(paths[".env"], "JWT_SECRET=\n") || strings.Contains(paths[".env"], "super-secret-dev") || !strings.Contains(paths[".env"], "REDIS_URL=redis://redis:6379") {
			t.Fatalf("%s expected .env to mask JWT_SECRET and include REDIS_URL, got:\n%s", fw, paths[".env"])
		}
		if !strings.Contains(paths[".env.example"], "JWT_SECRET=\n") || !strings.Contains(paths[".env.example"], "APP_ENV=\n") || strings.Contains(paths[".env.example"], "APP_ENV=development") {
			t.Fatalf("%s expected .env.example to mask non-public values, got:\n%s", fw, paths[".env.example"])
		}
	}
}

func TestMergeDatabaseProjectAndMySQLDialect(t *testing.T) {
	backendRaw := `{
		"id": "svc-1",
		"name": "Billing Service",
		"kind": "backend",
		"stackId": "nodejs",
		"frameworkId": "express",
		"imports": [{ "projectId": "db-mysql" }],
		"elements": []
	}`
	dbRaw := `{
		"id": "db-mysql",
		"name": "Billing MySQL DB",
		"kind": "database",
		"database": { "engine": "mysql", "schema": "billing" },
		"folders": [{ "id": "f-core", "name": "Core", "scope": "data" }],
		"elements": [
			{
				"id": "ent-inv",
				"kind": "entity",
				"name": "Invoice",
				"folderId": "f-core",
				"tableName": "invoices",
				"attributes": [{ "id": "a1", "name": "Id", "dataType": "long_integer", "autoNumber": true }]
			}
		]
	}`

	backendIR, err := ir.ParseProjectJSON("svc-1", backendRaw)
	if err != nil {
		t.Fatalf("ir.ParseProjectJSON backend: %v", err)
	}
	dbIR, err := ir.ParseProjectJSON("db-mysql", dbRaw)
	if err != nil {
		t.Fatalf("ir.ParseProjectJSON db: %v", err)
	}
	backendIR.MergeDatabaseProject(dbIR)

	if backendIR.DatabaseEngine != "mysql" {
		t.Fatalf("expected inherited engine mysql, got %q", backendIR.DatabaseEngine)
	}
	if backendIR.DatabaseSourceID != "db-mysql" {
		t.Fatalf("expected DatabaseSourceID db-mysql, got %q", backendIR.DatabaseSourceID)
	}
	if len(backendIR.Entities) != 1 || backendIR.Entities[0].Name != "Invoice" {
		t.Fatalf("expected merged Invoice entity, got %+v", backendIR.Entities)
	}

	files, err := Generate(backendIR)
	if err != nil {
		t.Fatalf("GenerateNodeJS: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	if _, ok := byPath["src/features/core/entities/invoice.entity.ts"]; !ok {
		t.Fatalf("expected merged entity file in feature folder path")
	}
	for p := range byPath {
		if strings.HasPrefix(p, "src/repository/tables/") {
			t.Fatalf("did not expect auto-generated table repository %s", p)
		}
	}

	migratorCode := byPath["src/shared/migrations/migrator.ts"]
	if !strings.Contains(migratorCode, "VALUES (?, ?, ?)") {
		t.Fatalf("expected MySQL ? placeholders in migrator.ts")
	}

	journal := byPath["migrations/journal.json"]
	if !strings.Contains(journal, `"sourceProjectId": "db-mysql"`) || !strings.Contains(journal, `"engine": "mysql"`) {
		t.Fatalf("expected sourceProjectId and engine mysql in journal.json, got:\n%s", journal)
	}
}

func TestPrunesEmptyFilesAndFiltersExplicitImports(t *testing.T) {
	backendRaw := `{
		"id": "svc-empty",
		"name": "Minimal Service",
		"kind": "backend",
		"stackId": "nodejs",
		"frameworkId": "express",
		"imports": [{ "projectId": "db-1", "entityId": "ent-keep" }],
		"elements": []
	}`
	dbRaw := `{
		"id": "db-1",
		"name": "Shared DB",
		"kind": "database",
		"database": { "engine": "postgres" },
		"elements": [
			{ "id": "ent-keep", "kind": "entity", "name": "Users", "attributes": [] },
			{ "id": "ent-skip", "kind": "entity", "name": "AuditLogs", "attributes": [] }
		]
	}`
	proj, err := ir.ParseProjectJSON("svc-empty", backendRaw)
	if err != nil {
		t.Fatalf("ir.ParseProjectJSON: %v", err)
	}
	dbIR, err := ir.ParseProjectJSON("db-1", dbRaw)
	if err != nil {
		t.Fatalf("ir.ParseProjectJSON db: %v", err)
	}
	proj.MergeDatabaseProject(dbIR)
	if len(proj.Entities) != 1 || proj.Entities[0].ID != "ent-keep" {
		t.Fatalf("expected only explicitly imported entity ent-keep, got %+v", proj.Entities)
	}

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("GenerateNodeJS: %v", err)
	}
	byPath := map[string]bool{}
	for _, f := range files {
		byPath[f.Path] = true
	}
	for _, requiredBarrel := range []string{
		"src/features/index.ts",
		"src/shared/index.ts",
		"src/infra/index.ts",
		"src/handlers/timers/index.ts",
	} {
		if !byPath[requiredBarrel] {
			t.Fatalf("expected barrel file %s to be emitted", requiredBarrel)
		}
	}
	for _, forbidden := range []string{
		"src/entities/index.ts",
		"src/dto/index.ts",
		"src/logic/services/index.ts",
	} {
		if byPath[forbidden] {
			t.Fatalf("did not expect %s", forbidden)
		}
	}
}

func TestRepositoryFlowExceptionHandlingAndSQL(t *testing.T) {
	raw := `{
		"id": "repo-err-demo",
		"name": "Repo Error Demo",
		"kind": "backend",
		"stackId": "nodejs",
		"frameworkId": "express",
		"elements": [
			{
				"id": "e1",
				"kind": "entity",
				"name": "LeaveRequest",
				"attributes": [{ "id": "a1", "name": "Id", "dataType": "integer", "autoNumber": true }]
			},
			{
				"id": "ra1",
				"kind": "repositoryAction",
				"name": "FetchAndLogLeave",
				"inputs": [{ "id": "in1", "name": "Id", "dataType": "integer" }],
				"outputs": [{ "id": "out1", "name": "Ok", "dataType": "boolean" }],
				"nodes": [
					{ "id": "n-start", "type": "start", "name": "Start", "props": {} },
					{ "id": "n-agg", "type": "aggregate", "name": "GetLeave", "props": { "entityId": "e1" } },
					{ "id": "n-end", "type": "end", "name": "End", "props": {} },
					{ "id": "n-eh", "type": "exceptionHandler", "name": "ExceptionHandler", "props": {} },
					{ "id": "n-log", "type": "log", "name": "LogErr", "props": { "message": "DB failed" } },
					{ "id": "n-raise", "type": "raiseException", "name": "RaiseErr", "props": { "status": "502", "message": "Leave query failed" } }
				],
				"edges": [
					{ "id": "ed1", "from": "n-start", "port": "out", "to": "n-agg" },
					{ "id": "ed2", "from": "n-agg", "port": "out", "to": "n-end" },
					{ "id": "ed3", "from": "n-eh", "port": "out", "to": "n-log" },
					{ "id": "ed4", "from": "n-log", "port": "out", "to": "n-raise" }
				]
			}
		]
	}`

	proj, err := ir.ParseProjectJSON("repo-err-demo", raw)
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
	if _, ok := byPath["src/shared/repository-errors.ts"]; !ok {
		t.Fatalf("expected src/shared/repository-errors.ts to be generated")
	}
	raCode := byPath["src/shared/repository/fetch-and-log-leave.repository.ts"]
	for _, want := range []string{
		"try {",
		`await db.query("SELECT * FROM leave_request", [])`,
		"} catch (err) {",
		`logger.error("DB failed", { action: "FetchAndLogLeave", err: scope.Error });`,
		`throw new RepositoryError("fetch_and_log_leave_error", "Leave query failed", 502, err);`,
	} {
		if !strings.Contains(raCode, want) {
			t.Fatalf("expected %q in generated repository action, got:\n%s", want, raCode)
		}
	}
}

func TestInfraStandardsAllFrameworks(t *testing.T) {
	frameworks := []string{"express", "fastify", "nestjs", "hapi"}
	requiredFiles := []string{
		"openapi.json",
		"src/infra/context.ts",
		"src/infra/logger.ts",
		"src/infra/security.ts",
		"src/infra/problem.ts",
		"src/infra/openapi.ts",
		"src/infra/index.ts",
		"tests/infra/infra.test.ts",
	}

	for _, fw := range frameworks {
		t.Run(fw, func(t *testing.T) {
			raw := `{"id":"fw-` + fw + `","name":"FW ` + fw + `","kind":"backend","stackId":"nodejs","frameworkId":"` + fw + `","elements":[]}`
			proj, err := ir.ParseProjectJSON("fw-"+fw, raw)
			if err != nil {
				t.Fatalf("ir.ParseProjectJSON(%s): %v", fw, err)
			}
			files, err := Generate(proj)
			if err != nil {
				t.Fatalf("Generate(%s): %v", fw, err)
			}
			byPath := map[string]string{}
			for _, f := range files {
				byPath[f.Path] = f.Content
			}
			for _, req := range requiredFiles {
				if _, ok := byPath[req]; !ok {
					t.Fatalf("%s: expected %s to be generated", fw, req)
				}
			}
			serverCode := byPath["src/server.ts"]
			for _, snippet := range []string{"./infra/index.js", "OWASP_SECURITY_HEADERS", "toProblemDetails"} {
				if !strings.Contains(serverCode, snippet) {
					t.Fatalf("%s: expected %q in src/server.ts, got:\n%s", fw, snippet, serverCode)
				}
			}
			handlerCode := byPath["src/handlers/index.ts"]
			for _, snippet := range []string{"OPENAPI_SPEC", "renderScalarDocsHtml", "openapi.json", "docs"} {
				if !strings.Contains(handlerCode, snippet) {
					t.Fatalf("%s: expected %q in src/handlers/index.ts, got:\n%s", fw, snippet, handlerCode)
				}
			}
			if !strings.Contains(byPath["openapi.json"], `"openapi": "3.1.0"`) || !strings.Contains(byPath["openapi.json"], `"ProblemDetails"`) {
				t.Fatalf("%s: expected valid OpenAPI 3.1.0 spec with ProblemDetails in openapi.json", fw)
			}
		})
	}
}

func TestLogicFlowExceptionHandlingAndMirroring(t *testing.T) {
	raw := `{
		"id": "logic-err-demo",
		"name": "Logic Error Demo",
		"kind": "backend",
		"stackId": "nodejs",
		"frameworkId": "express",
		"folders": [
			{ "id": "f-act", "name": "Billing", "scope": "serverActions" },
			{ "id": "f-wf", "name": "Approvals", "scope": "workflows" }
		],
		"elements": [
			{
				"id": "sa1",
				"kind": "serverAction",
				"name": "ProcessInvoice",
				"folderId": "f-act",
				"inputs": [{ "id": "in1", "name": "InvoiceId", "dataType": "integer" }],
				"outputs": [{ "id": "out1", "name": "Ok", "dataType": "boolean" }],
				"nodes": [
					{ "id": "n-start", "type": "start", "name": "Start", "props": {} },
					{ "id": "n-log-ok", "type": "log", "name": "LogStart", "props": { "severity": "info", "message": "Starting invoice" } },
					{ "id": "n-end", "type": "end", "name": "End", "props": {} },
					{ "id": "n-eh", "type": "exceptionHandler", "name": "ExceptionHandler", "props": {} },
					{ "id": "n-log-err", "type": "log", "name": "LogErr", "props": { "message": "Invoice failed" } },
					{ "id": "n-raise", "type": "raiseException", "name": "RaiseErr", "props": { "status": "422", "message": "Invalid invoice state" } }
				],
				"edges": [
					{ "id": "ed1", "from": "n-start", "port": "out", "to": "n-log-ok" },
					{ "id": "ed2", "from": "n-log-ok", "port": "out", "to": "n-end" },
					{ "id": "ed3", "from": "n-eh", "port": "out", "to": "n-log-err" },
					{ "id": "ed4", "from": "n-log-err", "port": "out", "to": "n-raise" }
				]
			},
			{
				"id": "wf1",
				"kind": "workflow",
				"name": "InvoiceApproval",
				"folderId": "f-wf",
				"nodes": [{ "id": "w-start", "type": "start", "name": "Start", "props": {} }],
				"edges": []
			},
			{
				"id": "ts-sa",
				"kind": "testSuite",
				"name": "ProcessInvoiceSuite",
				"layer": "logic",
				"targetId": "sa1",
				"cases": [{ "id": "c1", "name": "Happy", "targetId": "sa1" }]
			},
			{
				"id": "ts-wf",
				"kind": "testSuite",
				"name": "InvoiceWorkflowSuite",
				"layer": "logic",
				"targetId": "wf1",
				"cases": [{ "id": "c2", "name": "Lifecycle", "targetId": "wf1" }]
			}
		]
	}`

	proj, err := ir.ParseProjectJSON("logic-err-demo", raw)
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

	errFile := byPath["src/shared/errors.ts"]
	if !strings.Contains(errFile, "toDomainError") || !strings.Contains(errFile, "cause?: unknown") {
		t.Fatalf("expected toDomainError and cause in src/shared/errors.ts, got:\n%s", errFile)
	}

	saCode := byPath["src/features/billing/actions/process-invoice.action.ts"]
	for _, want := range []string{
		"try {",
		`logger.info("Starting invoice", { action: "ProcessInvoice" });`,
		"} catch (err) {",
		`logger.error("Invoice failed", { action: "ProcessInvoice", err: scope.Error });`,
		`throw new DomainError("process_invoice_error", "Invalid invoice state", 422, err);`,
	} {
		if !strings.Contains(saCode, want) {
			t.Fatalf("expected %q in generated server action, got:\n%s", want, saCode)
		}
	}

	// 1:1 mirrored Studio test suites & no duplicate auto-generated workflow test
	if _, ok := byPath["tests/logic/actions/billing/process-invoice-suite.test.ts"]; !ok {
		t.Fatalf("expected Studio suite to mirror src/logic/actions/billing/ -> tests/logic/actions/billing/")
	}
	if _, ok := byPath["tests/logic/workflows/approvals/invoice-workflow-suite.test.ts"]; !ok {
		t.Fatalf("expected Studio workflow suite to mirror src/logic/workflows/approvals/")
	}
	if _, dup := byPath["tests/logic/workflows/approvals/invoice-approval.test.ts"]; dup {
		t.Fatalf("did not expect duplicate auto-generated workflow test when covered by Studio TestSuite")
	}
}

func TestEnvVisibilityClassificationInNodeJSCodegen(t *testing.T) {
	raw := `{
		"id": "svc-vis",
		"name": "Visibility Service",
		"kind": "backend",
		"stackId": "nodejs",
		"frameworkId": "express",
		"elements": [
			{"id": "e1", "kind": "siteProperty", "name": "PUBLIC_REGION", "dataType": "text", "visibility": "public", "value": "ap-southeast-1"},
			{"id": "e2", "kind": "siteProperty", "name": "INTERNAL_TIMEOUT_MS", "dataType": "text", "visibility": "private", "value": "CANARY_OPAQUE_PRIV_5000"},
			{"id": "e3", "kind": "siteProperty", "name": "SIGNING_SECRET", "dataType": "text", "visibility": "secret", "value": "CANARY_OPAQUE_SEC_9911"}
		]
	}`
	proj, err := ir.ParseProjectJSON("svc-vis", raw)
	if err != nil {
		t.Fatalf("ParseProjectJSON failed: %v", err)
	}
	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	envTS := byPath["src/shared/env.ts"]
	if !strings.Contains(envTS, `publicRegion: process.env.PUBLIC_REGION ?? "ap-southeast-1"`) {
		t.Fatalf("expected public env default in env.ts, got:\n%s", envTS)
	}
	if !strings.Contains(envTS, `internalTimeoutMs: process.env.INTERNAL_TIMEOUT_MS ?? ""`) || strings.Contains(envTS, "CANARY_OPAQUE_PRIV_5000") {
		t.Fatalf("expected private env to omit hardcoded source fallback in env.ts, got:\n%s", envTS)
	}
	if !strings.Contains(envTS, `signingSecret: process.env.SIGNING_SECRET ?? ""`) || strings.Contains(envTS, "CANARY_OPAQUE_SEC_9911") {
		t.Fatalf("expected secret env to omit hardcoded source fallback in env.ts, got:\n%s", envTS)
	}

	for _, envFile := range []string{".env", ".env.example"} {
		content := byPath[envFile]
		for _, canary := range []string{"CANARY_OPAQUE_PRIV_5000", "CANARY_OPAQUE_SEC_9911"} {
			if strings.Contains(content, canary) {
				t.Fatalf("%s must not emit non-public canary %q, got:\n%s", envFile, canary, content)
			}
		}
		if !strings.Contains(content, "PUBLIC_REGION=ap-southeast-1\n") ||
			!strings.Contains(content, "INTERNAL_TIMEOUT_MS=\n") ||
			!strings.Contains(content, "SIGNING_SECRET=\n") {
			t.Fatalf("%s must emit only public values and empty placeholders for private/secret, got:\n%s", envFile, content)
		}
	}
}
