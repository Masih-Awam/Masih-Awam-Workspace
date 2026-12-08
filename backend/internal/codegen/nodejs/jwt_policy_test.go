package nodejs

import (
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestGenerate_RejectsConflictingJWTAlgorithmForSameKey(t *testing.T) {
	proj := ir.IRProject{
		ID:          "p-jwt-conflict",
		Name:        "JWTConflict",
		Kind:        "backend",
		StackID:     "nodejs",
		FrameworkID: "express",
		Environments: []ir.IREnvVar{
			{ID: "env-jwt", Name: "JWT_SECRET", Visibility: ir.EnvVisibilitySecret},
		},
		ServerActions: []ir.IRFlow{
			{
				ID:   "act-sign",
				Name: "SignToken",
				Nodes: []ir.IRNode{
					{
						ID:   "n1",
						Type: "crypto",
						Name: "Sign",
						Props: map[string]string{
							"operation":   "signjwt",
							"algorithm":   "HS256",
							"secretEnvId": "env-jwt",
							"input":       "inputs.sub",
						},
					},
				},
			},
			{
				ID:   "act-verify",
				Name: "VerifyToken",
				Nodes: []ir.IRNode{
					{
						ID:   "n2",
						Type: "crypto",
						Name: "Verify",
						Props: map[string]string{
							"operation":   "verifyjwt",
							"algorithm":   "HS512",
							"secretEnvId": "env-jwt",
							"input":       "inputs.token",
						},
					},
				},
			},
		},
	}

	_, err := Generate(proj)
	if err == nil {
		t.Fatal("expected Generate to reject conflicting JWT algorithms on the same secretEnvId")
	}
	if !strings.Contains(err.Error(), "RFC 8725") || !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("unexpected error message: %v", err)
	}
}

func TestGenerate_PinsMatchingJWTKeyPolicyAcrossSigningAndVerification(t *testing.T) {
	proj := ir.IRProject{
		ID:          "p-jwt-ok",
		Name:        "JWTOk",
		Kind:        "backend",
		StackID:     "nodejs",
		FrameworkID: "express",
		Environments: []ir.IREnvVar{
			{ID: "env-jwt", Name: "JWT_SECRET", Visibility: ir.EnvVisibilitySecret},
		},
		ServerActions: []ir.IRFlow{
			{
				ID:   "act-sign",
				Name: "SignToken",
				Nodes: []ir.IRNode{
					{ID: "s1", Type: "start", Name: "Start"},
					{
						ID:   "n1",
						Type: "crypto",
						Name: "Sign",
						Props: map[string]string{
							"operation":   "signjwt",
							"algorithm":   "HS384",
							"secretEnvId": "env-jwt",
							"input":       "inputs.sub",
						},
					},
				},
				Edges: []ir.IREdge{{From: "s1", To: "n1"}},
			},
			{
				ID:   "act-verify",
				Name: "VerifyToken",
				Nodes: []ir.IRNode{
					{ID: "s2", Type: "start", Name: "Start"},
					{
						ID:   "n2",
						Type: "crypto",
						Name: "Verify",
						Props: map[string]string{
							"operation":      "verifyjwt",
							"algorithm":      "HS384",
							"secretEnvId":    "env-jwt",
							"input":          "inputs.token",
							"requiredClaims": "sub,role",
						},
					},
				},
				Edges: []ir.IREdge{{From: "s2", To: "n2"}},
			},
		},
	}

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("expected Generate to succeed for consistent key policy, got: %v", err)
	}

	var exprContent, signContent, verifyContent string
	for _, f := range files {
		switch f.Path {
		case "src/infra/expr.ts":
			exprContent = f.Content
		default:
			if strings.Contains(f.Content, "signjwt") {
				signContent = f.Content
			}
			if strings.Contains(f.Content, "verifyjwt") {
				verifyContent = f.Content
			}
		}
	}

	if !strings.Contains(exprContent, `JWT_KEY_POLICIES: Record<string, string> = {"JWT_SECRET":"HS384"}`) {
		t.Fatalf("src/infra/expr.ts missing pinned JWT_KEY_POLICIES for JWT_SECRET")
	}
	if !strings.Contains(signContent, `keyId: "JWT_SECRET"`) {
		t.Fatalf("sign flow missing keyId binding: %s", signContent)
	}
	if !strings.Contains(verifyContent, `keyId: "JWT_SECRET"`) || !strings.Contains(verifyContent, `requiredClaims: ["sub","role"]`) {
		t.Fatalf("verify flow missing keyId or requiredClaims: %s", verifyContent)
	}
}
