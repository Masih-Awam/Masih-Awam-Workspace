package codegen

import (
	"archive/zip"
	"bytes"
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
      "operations": [{ "id": "op1", "name": "ListLeaves", "method": "GET", "path": "/" }]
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
	ir, err := ParseProjectJSON("erp-hr-backend", sampleProjectJSON)
	if err != nil {
		t.Fatalf("ParseProjectJSON: %v", err)
	}
	if !ir.RedisEnabled || len(ir.Workflows) != 1 || len(ir.Entities) != 1 || len(ir.RepositoryActions) != 1 {
		t.Fatalf("unexpected IR summary: %+v", ir)
	}

	for _, fw := range []string{"express", "fastify", "nestjs", "hapi"} {
		ir.FrameworkID = fw
		files, err := GenerateNodeJS(ir)
		if err != nil {
			t.Fatalf("GenerateNodeJS(%s): %v", fw, err)
		}
		paths := map[string]string{}
		for _, f := range files {
			paths[f.Path] = f.Content
		}
		for _, required := range []string{
			"src/repository/structures/domain/leave-row.structure.ts",
			"src/repository/structures/index.ts",
			"src/repository/services/index.ts",
			"src/repository/actions/index.ts",
			"src/repository/actions/leave-repo/save-leave-decision.repository.ts",
			"src/logic/structures/auth/leave-decision-dto.structure.ts",
			"src/logic/structures/index.ts",
			"src/logic/actions/index.ts",
			"src/logic/actions/approvals/approve-leave.action.ts",
			"src/logic/workflows/engine.ts",
			"src/logic/workflows/index.ts",
			"src/logic/workflows/hrflows/leave-approval-workflow.workflow.ts",
			"src/logic/index.ts",
			"src/data/entities/hr/leave/leave-request.entity.ts",
			"src/data/entities/index.ts",
			"src/data/queries/index.ts",
			"src/data/migrations/migrator.ts",
			"src/data/migrations/index.ts",
			"src/data/variables/env.ts",
			"src/data/variables/server-variables.ts",
			"src/data/variables/index.ts",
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
		if !strings.Contains(paths["src/repository/structures/domain/leave-row.structure.ts"], "leave: LeaveRequest;") {
			t.Fatalf("%s expected record field typed as LeaveRequest in repository structure", fw)
		}
		if !strings.Contains(paths["src/logic/structures/auth/leave-decision-dto.structure.ts"], "tags: string[];") {
			t.Fatalf("%s expected list<text> typed as string[] in logic structure", fw)
		}
		if !strings.Contains(paths["src/repository/actions/leave-repo/save-leave-decision.repository.ts"], "row?: LeaveRow;") {
			t.Fatalf("%s expected repository action input typed as LeaveRow", fw)
		}
		if !strings.Contains(paths["src/logic/actions/approvals/approve-leave.action.ts"], "payload?: LeaveDecisionDto;") {
			t.Fatalf("%s expected server action input typed as LeaveDecisionDto", fw)
		}
		if !strings.Contains(paths["src/repository/actions/leave-repo/save-leave-decision.repository.ts"], "let cachedRow: LeaveRow = {} as LeaveRow;") {
			t.Fatalf("%s expected typed local variable in repository action", fw)
		}
		if !strings.Contains(paths["src/logic/actions/approvals/approve-leave.action.ts"], "let draftDto: LeaveDecisionDto = {} as LeaveDecisionDto;") {
			t.Fatalf("%s expected typed local variable in server action", fw)
		}
		if !strings.Contains(paths["src/data/variables/env.ts"], "jwtSecret: process.env.JWT_SECRET ?? \"super-secret-dev\"") {
			t.Fatalf("%s expected studioEnv in src/data/variables/env.ts", fw)
		}
		if !strings.Contains(paths["src/data/variables/server-variables.ts"], "sessionFilters: LeaveDecisionDto;") {
			t.Fatalf("%s expected typed ServerVariablesState in server-variables.ts", fw)
		}
		if !strings.Contains(paths[".env"], "JWT_SECRET=super-secret-dev") || !strings.Contains(paths[".env"], "REDIS_URL=redis://redis:6379") {
			t.Fatalf("%s expected .env to include JWT_SECRET and REDIS_URL, got:\n%s", fw, paths[".env"])
		}
		if !strings.Contains(paths[".env.example"], "JWT_SECRET=\n") || !strings.Contains(paths[".env.example"], "APP_ENV=development\n") {
			t.Fatalf("%s expected .env.example to mask secret and keep non-secret default, got:\n%s", fw, paths[".env.example"])
		}

		zipBytes, err := BuildZIP(files)
		if err != nil {
			t.Fatalf("BuildZIP(%s): %v", fw, err)
		}
		zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
		if err != nil || len(zr.File) != len(files) {
			t.Fatalf("invalid zip for %s: err=%v count=%d", fw, err, len(zr.File))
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

	backendIR, err := ParseProjectJSON("svc-1", backendRaw)
	if err != nil {
		t.Fatalf("ParseProjectJSON backend: %v", err)
	}
	dbIR, err := ParseProjectJSON("db-mysql", dbRaw)
	if err != nil {
		t.Fatalf("ParseProjectJSON db: %v", err)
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

	files, err := GenerateNodeJS(backendIR)
	if err != nil {
		t.Fatalf("GenerateNodeJS: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	if _, ok := byPath["src/data/entities/core/invoice.entity.ts"]; !ok {
		t.Fatalf("expected merged entity file in folder path")
	}
	for p := range byPath {
		if strings.HasPrefix(p, "src/repository/tables/") {
			t.Fatalf("did not expect auto-generated table repository %s", p)
		}
	}

	migratorCode := byPath["src/data/migrations/migrator.ts"]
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
	ir, err := ParseProjectJSON("svc-empty", backendRaw)
	if err != nil {
		t.Fatalf("ParseProjectJSON: %v", err)
	}
	dbIR, err := ParseProjectJSON("db-1", dbRaw)
	if err != nil {
		t.Fatalf("ParseProjectJSON db: %v", err)
	}
	ir.MergeDatabaseProject(dbIR)
	if len(ir.Entities) != 1 || ir.Entities[0].ID != "ent-keep" {
		t.Fatalf("expected only explicitly imported entity ent-keep, got %+v", ir.Entities)
	}

	files, err := GenerateNodeJS(ir)
	if err != nil {
		t.Fatalf("GenerateNodeJS: %v", err)
	}
	byPath := map[string]bool{}
	for _, f := range files {
		byPath[f.Path] = true
	}
	for _, requiredBarrel := range []string{
		"src/repository/services/index.ts",
		"src/repository/actions/index.ts",
		"src/repository/structures/index.ts",
		"src/logic/structures/index.ts",
		"src/logic/actions/index.ts",
		"src/logic/workflows/index.ts",
		"src/data/entities/index.ts",
		"src/data/queries/index.ts",
		"src/data/migrations/index.ts",
		"src/data/variables/index.ts",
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

	ir, err := ParseProjectJSON("repo-err-demo", raw)
	if err != nil {
		t.Fatalf("ParseProjectJSON: %v", err)
	}
	files, err := GenerateNodeJS(ir)
	if err != nil {
		t.Fatalf("GenerateNodeJS: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}
	if _, ok := byPath["src/repository/errors.ts"]; !ok {
		t.Fatalf("expected src/repository/errors.ts to be generated")
	}
	raCode := byPath["src/repository/actions/fetch-and-log-leave.repository.ts"]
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
		"src/infra/context.ts",
		"src/infra/logger.ts",
		"src/infra/security.ts",
		"src/infra/problem.ts",
		"src/infra/index.ts",
		"tests/infra/infra.test.ts",
	}

	for _, fw := range frameworks {
		t.Run(fw, func(t *testing.T) {
			raw := `{"id":"fw-` + fw + `","name":"FW ` + fw + `","kind":"backend","stackId":"nodejs","frameworkId":"` + fw + `","elements":[]}`
			ir, err := ParseProjectJSON("fw-"+fw, raw)
			if err != nil {
				t.Fatalf("ParseProjectJSON(%s): %v", fw, err)
			}
			files, err := GenerateNodeJS(ir)
			if err != nil {
				t.Fatalf("GenerateNodeJS(%s): %v", fw, err)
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

	ir, err := ParseProjectJSON("logic-err-demo", raw)
	if err != nil {
		t.Fatalf("ParseProjectJSON: %v", err)
	}
	files, err := GenerateNodeJS(ir)
	if err != nil {
		t.Fatalf("GenerateNodeJS: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	errFile := byPath["src/logic/errors.ts"]
	if !strings.Contains(errFile, "toDomainError") || !strings.Contains(errFile, "cause?: unknown") {
		t.Fatalf("expected toDomainError and cause in src/logic/errors.ts, got:\n%s", errFile)
	}

	saCode := byPath["src/logic/actions/billing/process-invoice.action.ts"]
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
				"operations": [{ "id": "op1", "name": "PostOrder", "method": "POST", "path": "/", "actionId": "sa1" }]
			}
		]
	}`

	ir, err := ParseProjectJSON("algo-1to1", raw)
	if err != nil {
		t.Fatalf("ParseProjectJSON: %v", err)
	}
	files, err := GenerateNodeJS(ir)
	if err != nil {
		t.Fatalf("GenerateNodeJS: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	sa := byPath["src/logic/actions/create-order.action.ts"]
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
