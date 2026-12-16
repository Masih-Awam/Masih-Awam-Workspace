package ir_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestCaseAndTypeHelpers(t *testing.T) {
	if got := ir.ToPascal("hello_world-fooBar"); got != "HelloWorldFooBar" {
		t.Fatalf("ToPascal = %q", got)
	}
	if got := ir.ToPascal("!!!"); got != "Item" {
		t.Fatalf("ToPascal empty = %q", got)
	}
	if got := ir.ToCamel("UserProfile"); got != "userProfile" {
		t.Fatalf("ToCamel = %q", got)
	}
	if got := ir.ToCamel("   "); got != "item" {
		t.Fatalf("ToCamel empty = %q", got)
	}
	if got := ir.ToKebab("UserProfile_v2"); got != "user-profile-v2" {
		t.Fatalf("ToKebab = %q", got)
	}
	if got := ir.ToSnake("UserProfile-v2"); got != "user_profile_v2" {
		t.Fatalf("ToSnake = %q", got)
	}

	tsCases := map[string]string{
		"integer":     "number",
		"longInteger": "number",
		"decimal":     "number",
		"currency":    "number",
		"boolean":     "boolean",
		"date":        "string",
		"datetime":    "string",
		"time":        "string",
		"text":        "string",
		"email":       "string",
		"environment": "string",
		"binary":      "Uint8Array",
		"identifier":  "number | string",
		"list":        "unknown[]",
		"record":      "Record<string, unknown>",
		"structure":   "Record<string, unknown>",
		"unknownType": "string",
	}
	for in, want := range tsCases {
		if got := ir.MapTSType(in); got != want {
			t.Fatalf("MapTSType(%q) = %q, want %q", in, got, want)
		}
	}

	sqlCases := [][3]string{
		{"integer", "postgres", "INTEGER"},
		{"longinteger", "postgres", "BIGINT"},
		{"decimal", "postgres", "NUMERIC(18,2)"},
		{"currency", "sqlite", "NUMERIC(18,2)"},
		{"boolean", "mysql", "TINYINT(1)"},
		{"boolean", "mariadb", "TINYINT(1)"},
		{"boolean", "postgres", "BOOLEAN"},
		{"date", "postgres", "DATE"},
		{"datetime", "postgres", "TIMESTAMP"},
		{"text", "postgres", "TEXT"},
	}
	for _, tc := range sqlCases {
		if got := ir.MapSQLType(tc[0], tc[1]); got != tc[2] {
			t.Fatalf("MapSQLType(%q,%q) = %q, want %q", tc[0], tc[1], got, tc[2])
		}
	}
}

func TestLookupAndPathHelpers(t *testing.T) {
	proj := ir.IRProject{
		Folders: []ir.IRFolder{
			{ID: "f1", Name: "HR"},
			{ID: "f2", Name: "LeaveMgmt", ParentID: "f1"},
			{ID: "fcyc1", Name: "C1", ParentID: "fcyc2"},
			{ID: "fcyc2", Name: "C2", ParentID: "fcyc1"},
			{ID: "fblank", Name: "   ", ParentID: "fmissing"},
		},
		Structures:        []ir.IRStructure{{ID: "s1", Name: "Payload"}},
		Entities:          []ir.IREntity{{ID: "e1", Name: "User", Attributes: []ir.IRAttribute{{Name: "id", DataType: "text"}}}, {ID: "e2", Name: "NoID"}},
		RoleDefs:          []ir.IRRole{{ID: "r1", Name: "Admin"}},
		ServerActions:     []ir.IRFlow{{ID: "sa1", Name: "DoWork"}},
		RepositoryActions: []ir.IRFlow{{ID: "ra1", Name: "RepoWork"}},
		Workflows:         []ir.IRFlow{{ID: "wf1", Name: "FlowWork"}},
		Environments:      []ir.IREnvVar{{ID: "ev1", Name: "API_KEY"}},
	}

	if _, ok := proj.FindStructure(""); ok {
		t.Fatal("expected false for empty structure id")
	}
	if s, ok := proj.FindStructure("s1"); !ok || s.Name != "Payload" {
		t.Fatalf("FindStructure failed: %+v %v", s, ok)
	}
	if _, ok := proj.FindStructure("missing"); ok {
		t.Fatal("expected missing structure")
	}
	if _, ok := proj.FindEntity(""); ok {
		t.Fatal("expected false for empty entity id")
	}
	if e, ok := proj.FindEntity("e1"); !ok || e.Name != "User" {
		t.Fatalf("FindEntity failed")
	}
	if _, ok := proj.FindEntity("missing"); ok {
		t.Fatal("expected missing entity")
	}
	if got := proj.RoleNameByID("r1"); got != "Admin" {
		t.Fatalf("RoleNameByID = %q", got)
	}
	if got := proj.RoleNameByID("r-missing"); got != "r-missing" {
		t.Fatalf("RoleNameByID fallback = %q", got)
	}
	if _, ok := proj.FindServerAction("sa1"); !ok {
		t.Fatal("FindServerAction failed")
	}
	if _, ok := proj.FindServerAction("nope"); ok {
		t.Fatal("expected missing server action")
	}
	if _, ok := proj.FindRepositoryAction("ra1"); !ok {
		t.Fatal("FindRepositoryAction failed")
	}
	if _, ok := proj.FindRepositoryAction("nope"); ok {
		t.Fatal("expected missing repo action")
	}
	if _, ok := proj.FindWorkflow("wf1"); !ok {
		t.Fatal("FindWorkflow failed")
	}
	if _, ok := proj.FindWorkflow("nope"); ok {
		t.Fatal("expected missing workflow")
	}
	if _, ok := proj.FindEnvVar("ev1"); !ok {
		t.Fatal("FindEnvVar failed")
	}
	if _, ok := proj.FindEnvVar("nope"); ok {
		t.Fatal("expected missing env var")
	}
	if got := proj.EntityIdentifierTSType("e1"); got != "string" {
		t.Fatalf("EntityIdentifierTSType e1 = %q", got)
	}
	if got := proj.EntityIdentifierTSType("e2"); got != "number" {
		t.Fatalf("EntityIdentifierTSType e2 = %q", got)
	}
	if got := proj.EntityIdentifierTSType("missing"); got != "number | string" {
		t.Fatalf("EntityIdentifierTSType missing = %q", got)
	}

	if got := proj.FolderPath(""); got != "" {
		t.Fatalf("FolderPath empty = %q", got)
	}
	if got := proj.FolderPath("f2"); got != "hr/leave-mgmt" {
		t.Fatalf("FolderPath f2 = %q", got)
	}
	if got := proj.FolderPath("fcyc1"); got != "c2/c1" {
		t.Fatalf("FolderPath cycle = %q", got)
	}
	if got := proj.FolderPath("fblank"); got != "" {
		t.Fatalf("FolderPath blank/missing = %q", got)
	}

	if got := ir.JoinFilePath("src/data", "", "user.ts"); got != "src/data/user.ts" {
		t.Fatalf("JoinFilePath = %q", got)
	}
	if got := ir.JoinFilePath("src/data", "hr", "user.ts"); got != "src/data/hr/user.ts" {
		t.Fatalf("JoinFilePath folder = %q", got)
	}
	if got := ir.RelativeImport("src/a.ts", "src/b.ts"); got != "./b.ts" {
		t.Fatalf("RelativeImport same dir = %q", got)
	}
	if got := ir.RelativeImport("src/repo/hr/leave.ts", "src/data/user.ts"); got != "../../data/user.ts" {
		t.Fatalf("RelativeImport nested = %q", got)
	}
	if got := ir.HTMLEscapeText(`<a href="x">'&'</a>`); !strings.Contains(got, "&lt;a") || !strings.Contains(got, "&#39;&amp;&#39;") {
		t.Fatalf("HTMLEscapeText = %q", got)
	}
}

func TestSafeAssetFileNameAndMergeDatabase(t *testing.T) {
	mimes := map[string]string{
		"image/png":         ".png",
		"image/jpeg":        ".jpg",
		"image/webp":        ".webp",
		"image/svg+xml":     ".svg",
		"image/gif":         ".gif",
		"font/woff2":        ".woff2",
		"video/mp4":         ".mp4",
		"video/webm":        ".webm",
		"model/gltf-binary": ".glb",
		"model/gltf+json":   ".gltf",
		"application/other": "",
	}
	for m, ext := range mimes {
		got := ir.SafeAssetFileName("", "Hero Image", m)
		if !strings.HasSuffix(got, ext) {
			t.Fatalf("SafeAssetFileName(%q) = %q, expected suffix %q", m, got, ext)
		}
	}
	if got := ir.SafeAssetFileName("...", "", "image/png"); got != "asset.png" {
		t.Fatalf("SafeAssetFileName blank = %q", got)
	}
	if got := ir.SafeAssetFileName("dir/logo.svg", "x", "image/png"); got != "logo.svg" {
		t.Fatalf("SafeAssetFileName with ext = %q", got)
	}

	app := ir.IRProject{
		ID: "app1",
		ExternalDatabases: []ir.IRExternalDatabase{
			{ID: "already"},
		},
		Folders: []ir.IRFolder{{ID: "f0", Name: "Core"}},
		ImportedTables: []ir.ImportedTableRef{
			{ProjectID: "other", EntityID: "ignored"},
			{ProjectID: "db1", EntityID: "e_keep", FolderID: "f_custom"},
		},
		Entities:   []ir.IREntity{{ID: "local1", Name: "Existing"}},
		Structures: []ir.IRStructure{{ID: "st0", Name: "Shared"}},
	}
	db1 := ir.IRProject{
		ID:             "db1",
		Name:           "PrimaryDB",
		DatabaseEngine: "postgres",
		DatabaseHost:   "localhost",
		DatabasePort:   5432,
		DatabaseName:   "main",
		DatabaseUser:   "app",
		DatabaseSchema: "public",
		Folders:        []ir.IRFolder{{ID: "f0", Name: "Dup"}, {ID: "f1", Name: "Sales"}},
		Entities: []ir.IREntity{
			{ID: "e_keep", Name: "Order"},
			{ID: "e_skip", Name: "Skipped"},
		},
		Structures: []ir.IRStructure{
			{ID: "st0b", Name: "Shared"},
			{ID: "st1", Name: "OrderRow"},
		},
	}
	app.MergeDatabaseProject(db1)
	if app.DatabaseEngine != "postgres" || app.DatabaseHost != "localhost" || app.DatabasePort != 5432 || app.DatabaseName != "main" || app.DatabaseUser != "app" || app.DatabaseSchema != "public" {
		t.Fatalf("unexpected merged db metadata: %+v", app)
	}
	if len(app.Entities) != 2 || app.Entities[1].Name != "Order" || app.Entities[1].FolderID != "f_custom" {
		t.Fatalf("unexpected merged entities: %+v", app.Entities)
	}
	if len(app.Structures) != 2 || len(app.Folders) != 2 || len(app.ExternalDatabases) != 2 {
		t.Fatalf("unexpected merged counts")
	}

	// Already exists + wildcard + engine fallback
	dbAlready := ir.IRProject{ID: "already", Name: "Already"}
	app.MergeDatabaseProject(dbAlready)
	app.ImportedTables = append(app.ImportedTables, ir.ImportedTableRef{ProjectID: "db2", EntityID: ""})
	app.MergeDatabaseProject(ir.IRProject{
		ID:       "db2",
		Name:     "FallbackDB",
		Entities: []ir.IREntity{{ID: "e_wild", Name: "WildcardEnt"}},
	})
	if len(app.ExternalDatabases) != 3 || app.ExternalDatabases[2].Engine != "postgres" {
		t.Fatalf("unexpected fallback external db: %+v", app.ExternalDatabases)
	}
	app.MergeDatabaseProject(ir.IRProject{ID: "db3", StackID: "mysql"})
	if app.ExternalDatabases[3].Engine != "mysql" {
		t.Fatalf("expected stack fallback engine mysql, got %+v", app.ExternalDatabases[3])
	}
}

func TestMergeDesignSystemAndResolveWidgets(t *testing.T) {
	p := ir.IRProject{}
	// Empty components early return
	p.ResolveComponentWidgets()

	ds := ir.IRProject{
		DesignTokens: &ir.IRDesignTokens{Radius: "0.5rem"},
		UiComponents: []ir.IRUiComponent{
			{
				ID:      "c1",
				Name:    "PrimaryBtn",
				Shadcn:  "button",
				Classes: "px-4 py-2",
				Props:   map[string]string{"variant": "default", "size": "md"},
			},
		},
	}
	p.MergeDesignSystem(ds)
	p.Screens = []ir.IRScreen{
		{
			ID: "sc1",
			Widgets: []ir.IRWidget{
				{
					ID:          "w1",
					ComponentID: "c1",
					Props:       map[string]string{"size": "lg"},
					Children: []ir.IRWidget{
						{ID: "w2", ComponentID: "c1", Classes: "custom", Shadcn: "link"},
					},
				},
			},
		},
	}
	p.Blocks = []ir.IRBlock{
		{ID: "b1", Widgets: nil},
		{ID: "b2", Widgets: []ir.IRWidget{{ID: "bw1", ComponentID: "c1"}}},
	}
	p.ResolveComponentWidgets()
	w1 := p.Screens[0].Widgets[0]
	if w1.Shadcn != "button" || w1.Classes != "px-4 py-2" || w1.Props["variant"] != "default" || w1.Props["size"] != "lg" {
		t.Fatalf("resolved w1 mismatch: %+v", w1)
	}
	w2 := w1.Children[0]
	if w2.Classes != "custom" || w2.Shadcn != "link" {
		t.Fatalf("w2 explicit overrides lost: %+v", w2)
	}
}

func TestParseProjectJSON(t *testing.T) {
	if _, err := ir.ParseProjectJSON("p1", "{bad"); err == nil {
		t.Fatal("expected error for malformed JSON")
	}

	b64 := base64.StdEncoding.EncodeToString([]byte("PNGDATA"))
	raw := `{
		"name": "",
		"kind": "fullstack",
		"stackId": "nodejs",
		"redis": {"enabled": true, "host": "cache", "port": 6380},
		"imports": [{"projectId": "db1", "entityId": "e1", "folderId": "f1"}],
		"serviceImports": [{"id": "si1", "name": "Pay"}],
		"fontStylesheets": ["https://fonts.googleapis.com/css2?family=Inter", "https://evil.example/font.css"],
		"folders": [{"id": "f1", "name": "Auth", "scope": "server", "parentId": ""}],
		"elements": [
			"bad-element-ignored",
			{"id": "a1", "kind": "asset", "name": "Logo", "assetKind": "image", "dataUrl": "data:image/png;base64,` + b64 + `", "url": "https://cdn.example/a.png"},
			{"id": "a2", "kind": "asset", "name": "Font", "assetKind": "font", "url": "https://fonts.googleapis.com/css2?family=Mono"},
			{"id": "a_bad", "kind": "asset", "name": "Bad"},
			{"id": "r1", "kind": "role", "name": "Admin"},
			{"id": "e1", "kind": "entity", "name": "User", "attributes": [{"id": "at1", "name": "OrgID", "dataType": "identifier", "refEntityId": "e1"}]},
			{"id": "st1", "kind": "structure", "name": "DTO", "layer": "other", "attributes": [{"id": "p1", "name": "Count", "dataType": "integer", "item": {"dataType": "text"}}]},
			{"id": "q1", "kind": "sqlQuery", "name": "FindUsers", "sql": "SELECT 1", "readOnly": true, "inputs": [{"id": "qi1", "name": "id", "dataType": "integer"}]},
			{"id": "sa1", "kind": "serverAction", "name": "Act", "inputs": [{"id": "i1", "name": "x"}], "outputs": [{"id": "o1", "name": "y"}], "locals": [{"id": "l1", "name": "z"}], "nodes": [{"id": "n1", "type": "assign", "name": "Assign", "assignments": [{"variableId": "o1", "field": "v", "value": "1"}]}]},
			{"id": "ra1", "kind": "repositoryAction", "name": "RepoAct"},
			{"id": "wf1", "kind": "workflow", "name": "Wf"},
			{"id": "tm1", "kind": "timer", "name": "Nightly", "schedule": "daily", "cron": "0 0 * * *", "actionId": "sa1"},
			{"id": "svc1", "kind": "exposedService", "name": "API", "protocol": "rest", "address": "/api", "auth": {"type": "bearer", "authActionId": "sa1"}, "operations": [{"id": "op1", "name": "List", "actionId": "sa1"}]},
			{"id": "ev1", "kind": "siteProperty", "name": "SECRET_TOKEN", "dataType": "text", "value": "x"},
			{"id": "sv1", "kind": "serverVariable", "name": "cfg", "dataType": "text"},
			{"id": "ca1", "kind": "clientAction", "name": "Click", "ownerId": "sc1", "inputs": [{"id": "ci1", "name": "a"}], "outputs": [{"id": "co1", "name": "b"}], "locals": [{"id": "cl1", "name": "c"}]},
			{"id": "sc1", "kind": "screen", "name": "Home", "route": "/", "inputs": [{"id": "si1", "name": "p"}], "locals": [{"id": "sl1", "name": "s"}]},
			{"id": "bl1", "kind": "block", "name": "Card", "inputs": [{"id": "bi1", "name": "t"}], "locals": [{"id": "blc1", "name": "u"}]},
			{"id": "cv1", "kind": "clientVariable", "name": "theme", "dataType": "text"},
			{"id": "uc1", "kind": "uiComponent", "name": "Btn", "widget": "button", "shadcn": "button"},
			{"id": "dt1", "kind": "designTokens", "radius": "8px", "colors": {"primary": "#000"}},
			{"id": "ssv1", "kind": "sessionVariable", "name": "userId", "dataType": "text"},
			{"id": "ts1", "kind": "testSuite", "name": "Suite", "layer": "server", "targetId": "sa1", "cases": [{"id": "tc1", "name": "Case1"}]}
		]
	}`

	got, err := ir.ParseProjectJSON("proj-fallback", raw)
	if err != nil {
		t.Fatalf("ParseProjectJSON failed: %v", err)
	}
	if got.ID != "proj-fallback" || got.Slug != "masih-awam-app" || got.FrameworkID != "express" {
		t.Fatalf("unexpected project header: %+v", got)
	}
	if got.InternalDatabaseEngine != "sqlite" || !got.RedisEnabled || got.RedisHost != "cache" || got.RedisPort != 6380 {
		t.Fatalf("unexpected db/redis defaults: %+v", got)
	}
	if len(got.FontStylesheets) != 2 || len(got.Assets) != 2 || len(got.Roles) != 1 || len(got.Entities) != 1 {
		t.Fatalf("unexpected parsed collections: fonts=%d assets=%d roles=%d entities=%d", len(got.FontStylesheets), len(got.Assets), len(got.Roles), len(got.Entities))
	}
	if got.Structures[0].Layer != "logic" || got.Structures[0].Attributes[0].Item == nil {
		t.Fatalf("unexpected structure: %+v", got.Structures[0])
	}
	if got.Handlers[0].Ops[0].Method != "GET" || len(got.ServerActions) != 1 || len(got.RepositoryActions) != 1 || len(got.Workflows) != 1 {
		t.Fatalf("unexpected handlers/flows")
	}
	if len(got.TestSuites) != 1 || len(got.Screens) != 1 || len(got.Blocks) != 1 || got.DesignTokens == nil {
		t.Fatalf("unexpected remaining elements")
	}

	// Explicit database document branch (with empty engine fallback inside doc.Database)
	rawDB := `{"id":"p2","name":"API","database":{"engine":"","host":"db","port":5432,"database":"app","username":"u","schema":"public"},"elements":[{"kind":"asset","dataUrl":"not-data"},{"kind":"asset","dataUrl":"data:image/png,no-base64"},{"kind":"asset","url":123}]}`
	gotDB, err := ir.ParseProjectJSON("ignored", rawDB)
	if err != nil {
		t.Fatalf("ParseProjectJSON rawDB failed: %v", err)
	}
	if gotDB.InternalDatabaseEngine != "postgres" || len(gotDB.Assets) != 0 {
		t.Fatalf("unexpected rawDB result: %+v", gotDB)
	}
	if ir.IsSecretEnvName("   ") {
		t.Fatal("expected blank env name not to be treated as secret")
	}
	// Explicit engine branch
	rawDB2 := `{"id":"p3","name":"MySQLApp","database":{"engine":"mysql","host":"db","port":3306,"database":"app","username":"u","schema":""}}`
	gotDB2, err := ir.ParseProjectJSON("ignored", rawDB2)
	if err != nil || !gotDB2.HasExplicitDatabase || gotDB2.DatabaseEngine != "mysql" {
		t.Fatalf("unexpected rawDB2 result: %+v %v", gotDB2, err)
	}
}
