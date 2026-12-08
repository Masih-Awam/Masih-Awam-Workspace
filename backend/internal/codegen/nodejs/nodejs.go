package nodejs

import (
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// Generate emits a complete, Biome-clean, strict-TypeScript project organized 1:1 with Studio tabs
// and user folders (`src/data/`, `src/repository/`, `src/logic/`, `src/handlers/`, `migrations/`).
func Generate(proj ir.IRProject) ([]toolchain.File, error) {
	if err := ValidateProtectedRoutes(proj); err != nil {
		return nil, err
	}
	if _, err := ResolveProjectJWTKeyPolicies(proj); err != nil {
		return nil, err
	}
	var all []toolchain.File
	all = append(all, emitNodeData(proj)...)
	all = append(all, emitNodeStructures(proj)...)
	all = append(all, emitNodeMigrations(proj)...)
	all = append(all, emitNodeRepositories(proj)...)
	all = append(all, emitNodeLogic(proj)...)
	if len(proj.Workflows) > 0 {
		all = append(all, emitNodeWorkflows(proj)...)
	}
	all = append(all, emitNodeHandlers(proj)...)
	all = append(all, emitNodeFeatureBarrels(proj)...)
	all = append(all, emitNodeInfraStd(proj)...)
	all = append(all, emitNodeOpenAPI(proj)...)
	all = append(all, emitNodeInfra(proj)...)

	// Deduplicate paths deterministically while preserving order.
	seen := make(map[string]int, len(all))
	out := make([]toolchain.File, 0, len(all))
	for _, f := range all {
		if idx, exists := seen[f.Path]; exists {
			out[idx] = f
			continue
		}
		seen[f.Path] = len(out)
		out = append(out, f)
	}
	return out, nil
}
