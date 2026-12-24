// Package nextjs generates a full-stack Next.js (App Router + TypeScript + Tailwind v4 + Native SQL) project
// by composing the shared Node.js backend/database emitters with the React UI runtime and App Router glue.
package nextjs

import (
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/nodejs"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/react"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// Generate emits a complete, strict-TypeScript Next.js App Router project combining
// frontend screens/runtime, backend Server Actions, API Route Handlers, and native SQL repositories/migrations.
func Generate(proj ir.IRProject) ([]toolchain.File, error) {
	if err := nodejs.ValidateProtectedRoutes(proj); err != nil {
		return nil, err
	}
	if _, err := nodejs.ResolveProjectJWTKeyPolicies(proj); err != nil {
		return nil, err
	}

	var all []toolchain.File

	backendSuites, frontendSuites := splitTestSuites(proj)

	// 1. Reuse backend data/repository/logic/migrations/openapi files (drop Express/NestJS entrypoints & root configs).
	nodeProj := proj
	if nodeProj.FrameworkID == "" {
		nodeProj.FrameworkID = "nextjs"
	}
	nodeProj.TestSuites = backendSuites
	nodeFiles, err := nodejs.Generate(nodeProj)
	if err != nil {
		return nil, err
	}
	for _, f := range nodeFiles {
		if skipNodeFile(f.Path) {
			continue
		}
		all = append(all, f)
	}

	// 2. Reuse React UI runtime/model/features/assets (drop Vite-only root files & entrypoints).
	reactProj := proj
	reactProj.StackID = "nextjs"
	reactProj.TestSuites = frontendSuites
	reactFiles, err := react.Generate(reactProj)
	if err != nil {
		return nil, err
	}
	var reactCSS string
	for _, f := range reactFiles {
		if f.Path == "src/index.css" {
			reactCSS = f.Content
			continue
		}
		if skipReactFile(f.Path) {
			continue
		}
		all = append(all, f)
	}

	// 3. Emit Next.js App Router config, layouts, catch-all page, Server Actions, Route Handlers & tests.
	all = append(all, emitNextConfig(proj)...)
	all = append(all, emitNextAppRouter(proj, reactCSS)...)

	// Deduplicate deterministically preserving latest definition.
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

func skipNodeFile(p string) bool {
	switch p {
	case "package.json", "tsconfig.json", "biome.json", "vitest.config.ts", ".env.example",
		"src/index.ts", "src/app.ts", "src/server.ts":
		return true
	}
	return strings.HasPrefix(p, "src/handlers/") || strings.HasPrefix(p, "tests/handlers/") || strings.HasPrefix(p, "tests/infra/")
}

func skipReactFile(p string) bool {
	switch p {
	case "package.json", "tsconfig.json", "biome.json", "vitest.config.ts",
		"index.html", "src/vite-env.d.ts", "vite.config.ts", "src/main.tsx", "src/index.css",
		"src/App.tsx", "src/app.tsx", "playwright.config.ts",
		"tests/frontend.e2e.spec.ts", "tests/runtime.test.tsx":
		return true
	}
	return strings.HasPrefix(p, "e2e/")
}

func splitTestSuites(proj ir.IRProject) (backend, frontend []ir.IRTestSuite) {
	backendTargets := make(map[string]bool)
	for _, ra := range proj.RepositoryActions {
		backendTargets[ra.ID] = true
	}
	for _, sa := range proj.ServerActions {
		backendTargets[sa.ID] = true
	}
	for _, wf := range proj.Workflows {
		backendTargets[wf.ID] = true
	}
	for _, h := range proj.Handlers {
		backendTargets[h.ID] = true
	}

	frontendTargets := make(map[string]bool)
	for _, sc := range proj.Screens {
		frontendTargets[sc.ID] = true
	}
	for _, ca := range proj.ClientActions {
		frontendTargets[ca.ID] = true
	}

	for _, suite := range proj.TestSuites {
		layer := strings.ToLower(strings.TrimSpace(suite.Layer))
		if layer == "interface" || frontendTargets[suite.TargetID] {
			frontend = append(frontend, suite)
			continue
		}
		if layer == "repository" || layer == "handlers" || backendTargets[suite.TargetID] {
			backend = append(backend, suite)
			continue
		}
		// Default logic suites without a known target to backend only if not matched above.
		if layer == "logic" {
			backend = append(backend, suite)
		}
	}
	return backend, frontend
}
