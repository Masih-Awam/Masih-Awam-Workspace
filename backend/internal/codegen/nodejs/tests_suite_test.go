package nodejs

import (
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestGenerateSuiteEmitsConcreteOutcomeAssertions(t *testing.T) {
	proj := ir.IRProject{
		ID:          "p-suite",
		Name:        "SuiteProj",
		Kind:        "backend",
		StackID:     "nodejs",
		FrameworkID: "express",
		RepositoryActions: []ir.IRFlow{
			{ID: "ra-1", Name: "CreateItem"},
		},
		ServerActions: []ir.IRFlow{
			{ID: "sa-auth", Name: "RequireAuth"},
			{ID: "sa-1", Name: "ProcessOrder"},
		},
		Handlers: []ir.IRHandler{
			{
				ID:           "h-1",
				Name:         "OrdersApi",
				BasePath:     "/api/orders",
				AuthType:     "action",
				AuthActionID: "sa-auth",
				Ops:          []ir.IRHandlerOp{{ID: "op-1", Name: "Create", Method: "POST", Path: "/", ActionID: "sa-1"}},
			},
		},
		TestSuites: []ir.IRTestSuite{
			{
				ID:    "ts-1",
				Name:  "OrdersSuite",
				Layer: "logic",
				Cases: []ir.IRTestCase{
					{
						ID:       "tc-repo",
						Name:     "CreatesItemWithExpectedStatus",
						TargetID: "ra-1",
						Assertions: []ir.IRTestAssertion{
							{Kind: "equals", Target: "status", Expected: "created"},
						},
					},
					{
						ID:       "tc-err",
						Name:     "RejectsInvalidOrder",
						TargetID: "sa-1",
						Assertions: []ir.IRTestAssertion{
							{Kind: "errorContains", Expected: "invalid order"},
							{Kind: "httpStatus", Expected: "400"},
						},
					},
					{
						ID:       "tc-handler",
						Name:     "HandlerMethodAndPath",
						TargetID: "h-1",
					},
					{
						ID:       "tc-missing",
						Name:     "MissingTargetFailsClosed",
						TargetID: "non-existent",
					},
				},
			},
		},
	}

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var out string
	for _, f := range files {
		if strings.HasSuffix(f.Path, ".test.ts") && strings.Contains(f.Content, "OrdersSuite") {
			out = f.Content
			break
		}
	}
	if out == "" {
		t.Fatal("generated test suite file not found")
	}

	for _, forbidden := range []string{
		"expect(db).toBeDefined()",
		`expect(typeof "CreateItem").toBe("string")`,
		".toBeTruthy()",
	} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("generated test suite must not contain superficial assertion %q:\n%s", forbidden, out)
		}
	}

	for _, want := range []string{
		`expect(String((result as unknown as Record<string, unknown>)["status"])).toBe("created")`,
		`expect(String((caught as Error)?.message ?? caught)).toContain("invalid order")`,
		`expect((caught as { status?: number })?.status ?? 500).toBe(400)`,
		`expect.fail("Unresolved test target for MissingTargetFailsClosed")`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected generated test suite to contain concrete assertion %q:\n%s", want, out)
		}
	}
}
