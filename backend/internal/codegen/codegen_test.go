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
			"tests/logic/leave-tests.test.ts",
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
		if !strings.Contains(paths["src/repository/actions/leave-repo/save-leave-decision.repository.ts"], "const cachedRow: LeaveRow = {} as LeaveRow;") {
			t.Fatalf("%s expected typed local variable in repository action", fw)
		}
		if !strings.Contains(paths["src/logic/actions/approvals/approve-leave.action.ts"], "const draftDto: LeaveDecisionDto = {} as LeaveDecisionDto;") {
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
		`await db.query("SELECT * FROM leave_request")`,
		"} catch (err) {",
		`console.error("DB failed", err);`,
		`throw new RepositoryError("fetch_and_log_leave_error", "Leave query failed", 502, err);`,
	} {
		if !strings.Contains(raCode, want) {
			t.Fatalf("expected %q in generated repository action, got:\n%s", want, raCode)
		}
	}
}
