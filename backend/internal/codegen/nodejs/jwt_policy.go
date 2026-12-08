package nodejs

import (
	"fmt"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

// ResolveProjectJWTKeyPolicies enforces RFC 8725 §3.1 ("Each key MUST be used with
// only one algorithm") across all backend flows in proj. Each configured JWT secretEnvId
// is pinned to a single canonical HMAC algorithm; conflicting usage across any signing or
// verification nodes fails code generation.
// Ref: https://www.rfc-editor.org/rfc/rfc8725.html#section-3.1
func ResolveProjectJWTKeyPolicies(proj ir.IRProject) (map[string]string, error) {
	policies := make(map[string]string)

	checkFlows := func(flows []ir.IRFlow) error {
		for _, flow := range flows {
			for _, n := range flow.Nodes {
				if n.Type != "crypto" {
					continue
				}
				op := strings.ToLower(strings.TrimSpace(n.Props["operation"]))
				if op != "signjwt" && op != "verifyjwt" {
					continue
				}
				alg, ok := canonicalJWTAlgorithm(n.Props["algorithm"])
				if !ok {
					return fmt.Errorf("unsupported JWT algorithm %q in flow %q node %q", n.Props["algorithm"], flow.Name, n.Name)
				}
				keyID := resolveJWTKeyID(proj, n.Props["secretEnvId"])
				if keyID == "" {
					continue
				}
				if existing, exists := policies[keyID]; exists && existing != alg {
					return fmt.Errorf(
						"RFC 8725 §3.1 key-to-algorithm policy conflict for JWT key %q: bound to %s, but flow %q node %q (%s) requests %s",
						keyID, existing, flow.Name, n.Name, op, alg,
					)
				}
				policies[keyID] = alg
			}
		}
		return nil
	}

	for _, group := range [][]ir.IRFlow{proj.RepositoryActions, proj.ServerActions, proj.Workflows} {
		if err := checkFlows(group); err != nil {
			return nil, err
		}
	}
	return policies, nil
}

func canonicalJWTAlgorithm(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "HS256", true
	}
	upper := strings.ToUpper(trimmed)
	switch upper {
	case "HS256", "HS384", "HS512":
		return upper, true
	default:
		return "", false
	}
}

func resolveJWTKeyID(proj ir.IRProject, secretEnvID string) string {
	id := strings.TrimSpace(secretEnvID)
	if id == "" {
		return ""
	}
	if env, ok := proj.FindEnvVar(id); ok {
		return strings.ToUpper(ir.ToSnake(env.Name))
	}
	return id
}
