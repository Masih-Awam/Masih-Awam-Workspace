package nextjs

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func TestNextJSPackageJSONUsesPinnedDependenciesForSupportedVariants(t *testing.T) {
	for _, tc := range []struct {
		name   string
		db     string
		redis  bool
		wantDB string
	}{
		{name: "postgres", db: "postgres", wantDB: "pg"},
		{name: "mysql with redis", db: "mysql", redis: true, wantDB: "mysql2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files, err := Generate(ir.IRProject{Kind: "fullstack", StackID: "nextjs", DatabaseEngine: tc.db, RedisEnabled: tc.redis})
			if err != nil {
				t.Fatal(err)
			}
			var manifest struct {
				Dependencies    map[string]string `json:"dependencies"`
				DevDependencies map[string]string `json:"devDependencies"`
			}
			for _, f := range files {
				if f.Path == "package.json" {
					if err := json.Unmarshal([]byte(f.Content), &manifest); err != nil {
						t.Fatalf("package.json is invalid: %v", err)
					}
				}
			}
			if manifest.Dependencies[tc.wantDB] != toolchain.PinnedVersions[tc.wantDB] {
				t.Errorf("database driver %s = %q; want exact pin %q", tc.wantDB, manifest.Dependencies[tc.wantDB], toolchain.PinnedVersions[tc.wantDB])
			}
			if got, want := manifest.DevDependencies["@types/node"], toolchain.NodeTypesVersion(); got != want {
				t.Errorf("devDependency @types/node = %q; want exact Node.js-compatible pin %q", got, want)
			}
			if got, want := manifest.DevDependencies["@types/pg"], toolchain.PinnedVersions["@types/pg"]; got != want {
				t.Errorf("devDependency @types/pg = %q; want exact pin %q", got, want)
			}
			for _, name := range []string{"next", "react", "jose", "zod"} {
				if got, want := manifest.Dependencies[name], toolchain.PinnedVersions[name]; got != want {
					t.Errorf("dependency %s = %q; want exact pin %q", name, got, want)
				}
			}
			if tc.redis {
				for _, name := range []string{"bullmq", "ioredis"} {
					if got, want := manifest.Dependencies[name], toolchain.PinnedVersions[name]; got != want {
						t.Errorf("dependency %s = %q; want exact pin %q", name, got, want)
					}
				}
			}
			for section, deps := range map[string]map[string]string{"dependencies": manifest.Dependencies, "devDependencies": manifest.DevDependencies} {
				for name, got := range deps {
					want, ok := toolchain.PinnedVersions[name]
					if !ok || got != want {
						t.Errorf("%s %s = %q; want an exact pinned version (got %q)", section, name, got, want)
					}
				}
			}
		})
	}
}

func TestGenerateNextJSFullstack(t *testing.T) {
	proj := ir.IRProject{
		ID:             "fs-next-demo",
		Name:           "Acme Fullstack",
		Kind:           "fullstack",
		StackID:        "nextjs",
		DatabaseEngine: "postgres",
		Entities: []ir.IREntity{
			{
				ID:   "ent-orders",
				Name: "Orders",
				Attributes: []ir.IRAttribute{
					{ID: "a-id", Name: "Id", DataType: "text"},
					{ID: "a-title", Name: "Title", DataType: "text"},
				},
			},
		},
		ServerActions: []ir.IRFlow{
			{ID: "sa-create", Name: "CreateOrder", Kind: "serverAction"},
		},
		Handlers: []ir.IRHandler{
			{
				ID:   "svc-orders",
				Name: "OrdersApi",
				Ops: []ir.IRHandlerOp{
					{ID: "op-list", Name: "ListOrders", Method: "GET", Path: "/list", AllowAnonymous: true},
					{ID: "op-create", Name: "CreateOrder", Method: "POST", Path: "/create", AllowAnonymous: true},
				},
			},
		},
	}

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	byPath := make(map[string]string, len(files))
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	required := []string{
		"package.json",
		"next.config.ts",
		"postcss.config.mjs",
		"tsconfig.json",
		"src/app/layout.tsx",
		"src/app/globals.css",
		"src/app/[[...slug]]/page.tsx",
		"src/app/api/health/route.ts",
		"src/app/api/orders-api/list/route.ts",
		"src/app/api/orders-api/create/route.ts",
		"src/lib/server-actions.ts",
		"tests/fullstack.test.ts",
	}
	for _, path := range required {
		if _, ok := byPath[path]; !ok {
			t.Errorf("missing expected Next.js generated file %q", path)
		}
	}
	if !strings.Contains(byPath["src/lib/server-actions.ts"], `"use server"`) {
		t.Errorf("expected server-actions.ts to include \"use server\" directive")
	}
	if !strings.Contains(byPath["package.json"], `"next"`) {
		t.Errorf("expected package.json to include next dependency")
	}
	if !strings.Contains(byPath["package.json"], `"pg"`) {
		t.Errorf("expected package.json to include native pg driver")
	}
}

func TestNextScreenRegistryDoesNotCreatePagesRouter(t *testing.T) {
	files, err := Generate(ir.IRProject{Kind: "fullstack", Screens: []ir.IRScreen{{ID: "stock", Name: "StockList", Route: "/stock"}}})
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		if strings.HasPrefix(f.Path, "src/pages/") || strings.HasPrefix(f.Path, "pages/") {
			t.Errorf("Pages Router collision: %s", f.Path)
		}
		byPath[f.Path] = f.Content
	}
	for path, snippets := range map[string][]string{
		"src/screens/index.ts":            {`route: "/stock"`, "component: StockList"},
		"src/components/WorkspaceApp.tsx": {`from "@/screens"`, "<ModelApp", "pages={SCREENS}", "initialPath=", "slug.map(encodeURIComponent)"},
		"src/app/[[...slug]]/page.tsx":    {"<WorkspaceApp"},
		"tests/frontend.test.ts":          {`from "../src/screens"`},
		"package.json":                    {`"@vitejs/plugin-react"`},
	} {
		for _, snippet := range snippets {
			if !strings.Contains(byPath[path], snippet) {
				t.Errorf("%s missing %q", path, snippet)
			}
		}
	}
}

func TestNextJSProtectedRoutesFailClosedWithVerifiedBearerAndRoles(t *testing.T) {
	proj := ir.IRProject{
		ID: "next-auth", Name: "Next Auth", Kind: "fullstack", StackID: "nextjs",
		Roles:        []string{"Admin"},
		Environments: []ir.IREnvVar{{ID: "env-jwt", Name: "JWT_SECRET", Visibility: ir.EnvVisibilitySecret}},
		ServerActions: []ir.IRFlow{{
			ID: "sa-auth", Name: "RequireAdmin",
			Nodes: []ir.IRNode{{ID: "n1", Type: "start"}, {ID: "n2", Type: "checkRole", Props: map[string]string{"roleId": "Admin"}}, {ID: "n3", Type: "end"}},
			Edges: []ir.IREdge{{ID: "e1", From: "n1", Port: "out", To: "n2"}, {ID: "e2", From: "n2", Port: "granted", To: "n3"}},
		}},
		Handlers: []ir.IRHandler{{
			ID: "svc", Name: "OrdersApi", AuthType: "action", AuthActionID: "sa-auth",
			Ops: []ir.IRHandlerOp{
				{ID: "op-get", Name: "List", Method: "GET", Path: "/list"},
				{ID: "op-pub", Name: "Ping", Method: "GET", Path: "/ping", AllowAnonymous: true},
			},
		}},
	}
	files, err := Generate(proj)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}
	prot := byPath["src/app/api/orders-api/list/route.ts"]
	if prot == "" {
		t.Fatal("missing protected Next.js route")
	}
	for _, want := range []string{"verifyBearerToken", "problemResponse(401", "problemResponse(403", `const requiredRoles = ["Admin"]`, "request.headers.get(\"authorization\")"} {
		if !strings.Contains(prot, want) {
			t.Fatalf("protected Next.js route missing %q:\n%s", want, prot)
		}
	}
	if strings.Contains(prot, "x-roles") {
		t.Fatal("Next.js route must not trust client x-roles")
	}
	pub := byPath["src/app/api/orders-api/ping/route.ts"]
	if pub == "" || strings.Contains(pub, "verifyBearerToken") {
		t.Fatalf("explicit anonymous Next.js route should not require auth:\n%s", pub)
	}
}
