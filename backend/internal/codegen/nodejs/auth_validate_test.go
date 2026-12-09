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

			// 3b. Unclassified non-anonymous operation (empty AuthActionID, empty AuthRole, empty or "none" AuthType) must fail closed.
			for _, emptyAuthType := range []string{"", "none"} {
				unclassified := ir.IRProject{
					ID:          "p-unclassified-" + emptyAuthType,
					Name:        "UnclassifiedAuth",
					Kind:        "backend",
					StackID:     "nodejs",
					FrameworkID: fw,
					Handlers: []ir.IRHandler{
						{
							ID:       "h1",
							Name:     "OrdersApi",
							BasePath: "/api/orders",
							AuthType: emptyAuthType,
							Ops:      []ir.IRHandlerOp{{ID: "op1", Name: "List", Method: "GET", Path: "/"}},
						},
					},
				}
				if _, err := Generate(unclassified); err == nil || !strings.Contains(err.Error(), "allowAnonymous") {
					t.Fatalf("%s (AuthType=%q): expected Generate to fail closed for unclassified non-anonymous route, got %v", fw, emptyAuthType, err)
				}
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
			// 5. Generated HTTP authorization test: verify generated route/controller enforces auth before business logic
			// on protected routes and skips auth only on explicitly opted-in AllowAnonymous routes.
			if !strings.Contains(handlerContent, "listOrders(") {
				t.Fatalf("%s: expected compiled handler to invoke listOrders action", fw)
			}
			authIdx := strings.Index(handlerContent, "requireBearer(")
			bizIdx := strings.Index(handlerContent, "listOrders(")
			if authIdx < 0 || bizIdx < 0 || authIdx > bizIdx {
				t.Fatalf("%s: expected requireBearer() auth check to execute before listOrders() business action (auth=%d biz=%d)", fw, authIdx, bizIdx)
			}
		})
	}
}
