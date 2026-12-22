package nextjs

import (
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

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
