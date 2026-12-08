package nodejs

import (
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestValidateProtectedRoutesAcrossAllFrameworks(t *testing.T) {
	frameworks := []string{"express", "fastify", "nestjs", "hapi"}
	for _, fw := range frameworks {
		t.Run(fw, func(t *testing.T) {
			// 1. Dangling AuthActionID must fail compilation.
			dangling := ir.IRProject{
				ID:          "p-dangling",
				Name:        "DanglingAuth",
				Kind:        "backend",
				StackID:     "nodejs",
				FrameworkID: fw,
				Handlers: []ir.IRHandler{
					{
						ID:           "h1",
						Name:         "OrdersApi",
						BasePath:     "/api/orders",
						AuthType:     "action",
						AuthActionID: "missing-auth-action",
						Ops:          []ir.IRHandlerOp{{ID: "op1", Name: "List", Method: "GET", Path: "/"}},
					},
				},
			}
			if _, err := Generate(dangling); err == nil || !strings.Contains(err.Error(), "missing auth action") {
				t.Fatalf("%s: expected Generate to fail for dangling AuthActionID, got %v", fw, err)
			}

			// 2. AuthType declared (e.g. jwt/action) without AuthActionID on protected route must fail.
			missingAction := ir.IRProject{
				ID:          "p-missing-action",
				Name:        "MissingAction",
				Kind:        "backend",
				StackID:     "nodejs",
				FrameworkID: fw,
				Handlers: []ir.IRHandler{
					{
						ID:       "h1",
						Name:     "OrdersApi",
						BasePath: "/api/orders",
						AuthType: "jwt",
						Ops:      []ir.IRHandlerOp{{ID: "op1", Name: "List", Method: "GET", Path: "/"}},
					},
				},
			}
			if _, err := Generate(missingAction); err == nil {
				t.Fatalf("%s: expected Generate to fail when AuthType=%q has no AuthActionID", fw, "jwt")
			}

			// 3. Protected route with AuthRole but no AuthActionID must fail.
			roleWithoutAuth := ir.IRProject{
				ID:          "p-role-no-auth",
				Name:        "RoleNoAuth",
				Kind:        "backend",
				StackID:     "nodejs",
				FrameworkID: fw,
				Handlers: []ir.IRHandler{
					{
						ID:       "h1",
						Name:     "AdminApi",
						BasePath: "/api/admin",
						Ops:      []ir.IRHandlerOp{{ID: "op1", Name: "Reset", Method: "POST", Path: "/reset", AuthRole: "Admin"}},
					},
				},
			}
			if _, err := Generate(roleWithoutAuth); err == nil || !strings.Contains(err.Error(), "without a valid auth action") {
				t.Fatalf("%s: expected Generate to fail for AuthRole without AuthActionID, got %v", fw, err)
			}

			// 4. Explicit AllowAnonymous: true without AuthActionID succeeds, and valid AuthActionID emits auth guard.
			valid := ir.IRProject{
				ID:          "p-valid",
				Name:        "ValidAuth",
				Kind:        "backend",
				StackID:     "nodejs",
				FrameworkID: fw,
				ServerActions: []ir.IRFlow{
					{ID: "sa-auth", Name: "RequireBearer"},
					{ID: "sa-list", Name: "ListOrders"},
				},
				Handlers: []ir.IRHandler{
					{
						ID:           "h1",
						Name:         "OrdersApi",
						BasePath:     "/api/orders",
						AuthType:     "action",
						AuthActionID: "sa-auth",
						Ops: []ir.IRHandlerOp{
							{ID: "op1", Name: "List", Method: "GET", Path: "/", ActionID: "sa-list"},
							{ID: "op2", Name: "HealthPing", Method: "GET", Path: "/ping", AllowAnonymous: true},
						},
					},
				},
			}
			files, err := Generate(valid)
			if err != nil {
				t.Fatalf("%s: expected valid protected route config to compile, got %v", fw, err)
			}
			var handlerContent string
			for _, f := range files {
				if strings.HasSuffix(f.Path, ".ts") && !strings.HasSuffix(f.Path, ".test.ts") && !strings.HasSuffix(f.Path, "index.ts") {
					handlerContent += f.Content
				}
			}
			if !strings.Contains(handlerContent, "requireBearer(") {
				t.Fatalf("%s: expected compiled handler to invoke requireBearer auth action", fw)
			}
		})
	}
}
