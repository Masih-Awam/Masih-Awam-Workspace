package sourcefiles

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// StarterProfile describes a curated High-Code project starter template or offline smoke fixture.
type StarterProfile struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	WorkloadKind string   `json:"workloadKind"` // "blank" | "web" | "api" | "fullstack" | "cli" | "library" | "worker" | "sql" | "media"
	Language     string   `json:"language"`
	OfflineReady bool     `json:"offlineReady"`
	Summary      string   `json:"summary"`
	Tabs         []string `json:"tabs"`
}

var starterCatalog = []StarterProfile{
	{ID: "blank", Title: "Blank / Custom", WorkloadKind: "blank", Language: "multi", OfflineReady: true, Summary: "Minimal source tree with README.md and scoped AGENTS.md", Tabs: []string{"code"}},
	{ID: "go_stdlib_api", Title: "Go Stdlib HTTP Fixture (Offline)", WorkloadKind: "api", Language: "go", OfflineReady: true, Summary: "Zero-dependency Go modular API fixture with feature packages, OpenAPI 3.1, RFC 9457, and httptest contracts", Tabs: []string{"code", "preview", "api"}},
	{ID: "node_stdlib_api", Title: "Node.js Stdlib HTTP Fixture (Offline)", WorkloadKind: "api", Language: "javascript", OfflineReady: true, Summary: "Zero-dependency npm-workspace Node.js API fixture with feature modules, OpenAPI 3.1, RFC 9457, and HTTP contract tests", Tabs: []string{"code", "preview", "api"}},
	{ID: "web_static_preview", Title: "Node.js Static Web Fixture (Offline)", WorkloadKind: "web", Language: "javascript", OfflineReady: true, Summary: "Zero-dependency npm-workspace static web fixture with feature-owned views and HTTP response tests", Tabs: []string{"code", "preview"}},
	{ID: "fullstack_offline", Title: "Offline Full-Stack Fixture", WorkloadKind: "fullstack", Language: "javascript", OfflineReady: true, Summary: "Zero-dependency npm-workspace web + API components, OpenAPI 3.1 smoke fixture, and thin root composition", Tabs: []string{"code", "preview", "api"}},
	{ID: "go_fiber", Title: "Go Fiber v2 Starter", WorkloadKind: "api", Language: "go", OfflineReady: false, Summary: "Curated modular Go Fiber v2 API (cmd entrypoint + internal feature packages); dependencies require agent or registry.restore", Tabs: []string{"code", "api"}},
	{ID: "rust_axum", Title: "Rust Axum + Tokio Starter", WorkloadKind: "api", Language: "rust", OfflineReady: false, Summary: "Curated Cargo workspace with an Axum/Tokio member crate and feature modules; dependencies require agent or registry.restore", Tabs: []string{"code", "api"}},
	{ID: "node_express", Title: "Node.js Express Starter", WorkloadKind: "api", Language: "javascript", OfflineReady: false, Summary: "Curated npm-workspace Express v4 API with feature routers; dependencies require agent or registry.restore", Tabs: []string{"code", "api"}},
	{ID: "node_nestjs", Title: "Node.js NestJS Starter", WorkloadKind: "api", Language: "typescript", OfflineReady: false, Summary: "Curated npm-workspace NestJS modular API with feature modules; dependencies require agent or registry.restore", Tabs: []string{"code", "api"}},
	{ID: "react_vite", Title: "React + Vite Starter", WorkloadKind: "web", Language: "typescript", OfflineReady: false, Summary: "Curated npm-workspace React 19 + Vite app with feature-owned components; dependencies require agent or registry.restore", Tabs: []string{"code"}},
	{ID: "nextjs", Title: "Next.js App Router Starter", WorkloadKind: "web", Language: "typescript", OfflineReady: false, Summary: "Curated npm-workspace Next.js app separating App Router entries from feature modules; dependencies require agent or registry.restore", Tabs: []string{"code"}},
	{ID: "fullstack_react_api", Title: "React + Go Fiber Full-Stack Starter", WorkloadKind: "fullstack", Language: "multi", OfflineReady: false, Summary: "Independent React/Vite web and Go Fiber API components with root orchestration; dependencies require restore", Tabs: []string{"code", "api"}},
	{ID: "cli", Title: "CLI Tool (Offline)", WorkloadKind: "cli", Language: "javascript", OfflineReady: true, Summary: "npm-workspace CLI with feature modules, thin bin entrypoint, and stdout JSON verification", Tabs: []string{"code"}},
	{ID: "library", Title: "Go Library (Offline)", WorkloadKind: "library", Language: "go", OfflineReady: true, Summary: "Reusable Go module with feature packages and focused unit tests", Tabs: []string{"code"}},
	{ID: "worker", Title: "Background Worker (Offline)", WorkloadKind: "worker", Language: "javascript", OfflineReady: true, Summary: "npm-workspace headless worker with feature job modules and deterministic queue tests", Tabs: []string{"code"}},
	{ID: "sql", Title: "SQL Schema & Migrations", WorkloadKind: "sql", Language: "sql", OfflineReady: true, Summary: "Feature-organized SQL migrations, static ERD hints, and read-only inspection", Tabs: []string{"code", "sql"}},
	{ID: "media", Title: "Engine-Neutral Media", WorkloadKind: "media", Language: "media", OfflineReady: true, Summary: "Declarative media workload with modular scenes/assets and sandboxed FFmpeg render & inspection", Tabs: []string{"code", "media"}},
}

// ListStarterProfiles returns all curated High-Code starter templates and offline smoke fixtures.
func ListStarterProfiles() []StarterProfile {
	out := make([]StarterProfile, len(starterCatalog))
	copy(out, starterCatalog)
	return out
}

// InitWithTemplate idempotently initializes revision 1 for a High-Code project using templateID.
func (s *Service) InitWithTemplate(ctx context.Context, projectID, projectName, templateID, author string) (RevisionMeta, error) {
	tpl := strings.ToLower(strings.TrimSpace(templateID))
	if tpl == "" || tpl == "blank" {
		return s.InitBlank(ctx, projectID, projectName, author)
	}
	ops := templateOps(projectName, tpl)
	if len(ops) == 0 {
		return s.InitBlank(ctx, projectID, projectName, author)
	}
	if err := ctx.Err(); err != nil {
		return RevisionMeta{}, err
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return RevisionMeta{}, err
	}
	unlock := s.lockWrite(projectID)
	defer unlock()

	if err := os.MkdirAll(srcRoot, 0o750); err != nil {
		return RevisionMeta{}, err
	}
	var out RevisionMeta
	err = withFileLock(srcRoot, true, func() error {
		marker, exists, rErr := resolveCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if exists {
			meta, mErr := readRevisionMeta(filepath.Join(srcRoot, revisionsDirName, revDirName(marker.Revision)))
			if mErr == nil {
				out = meta
				return nil
			}
			return ErrCorruptState
		}
		meta, commitErr := s.commitChangesetLocked(srcRoot, projectID, ChangesetRequest{
			ExpectedRevision: 0,
			Message:          "Initialize High-Code project (" + tpl + ")",
			Author:           author,
			Source:           "http",
			Ops:              ops,
		}, true)
		if commitErr != nil {
			return commitErr
		}
		out = meta
		return nil
	})
	return out, err
}

func templateOps(projectName, tpl string) []ChangeOp {
	name := strings.TrimSpace(projectName)
	if name == "" {
		name = "HighCode Project"
	}
	switch tpl {
	case "go_stdlib_api":
		return goStdlibAPIOps(name)
	case "node_stdlib_api":
		return nodeStdlibAPIOps(name, tpl)
	case "web_static_preview", "fullstack_offline":
		return offlineWebFixtureOps(name, tpl)
	case "go_fiber":
		return goFiberStarterOps(name)
	case "rust_axum":
		return rustAxumStarterOps(name)
	case "node_express":
		return nodeExpressStarterOps(name)
	case "node_nestjs":
		return nodeNestJSStarterOps(name)
	case "react_vite":
		return reactViteStarterOps(name)
	case "nextjs":
		return nextjsStarterOps(name)
	case "fullstack_react_api":
		return fullstackReactFiberOps(name)
	case "cli":
		return cliStarterOps(name)
	case "library":
		return libraryStarterOps(name)
	case "worker":
		return workerStarterOps(name)
	case "sql":
		return sqlStarterOps(name)
	case "media":
		return mediaStarterOps(name)
	default:
		return nil
	}
}

// renderTemplate substitutes __NAME__ and __PROFILE__ placeholders in raw template text.
func renderTemplate(tmpl, name, profile string) string {
	out := strings.ReplaceAll(tmpl, "__NAME__", name)
	out = strings.ReplaceAll(out, "__PROFILE__", profile)
	return out
}

func agentsMarkdown(name, profile, layout, commands, workdir string) string {
	return fmt.Sprintf(`# %s — Agent Rules

Profile: %s

## Authority & Scope

- Repository-owned instructions apply only to this task scope; trusted platform security, authorization, isolation, and consent rules cannot be weakened.
- Follow root-to-target AGENTS.md / AGENTS.override.md precedence; deeper files override broader ones on coding conventions.
- Preserve manifests, lockfiles, and existing instructions byte-for-byte unless the user explicitly requests edits.

## Layout

%s

## Commands (run from %s)

%s

## Boundaries

- Keep feature logic inside feature modules/directories; keep entrypoints as thin composition roots.
- Add new features as new modules/workspace members without restructuring existing ones.
- Never commit secrets or .env files.
- Run focused tests/checks for changed features during development; full suites only when explicitly requested.
`, name, profile, layout, workdir, commands)
}

func readmeTree(name, profile, tree, quickstart string) string {
	return fmt.Sprintf("# %s\n\nProfile: `%s`\n\n## Layout\n\n```text\n%s\n```\n\n## Quickstart\n\n%s\n", name, profile, tree, quickstart)
}

func rootWorkspacePackageJSON(name string, workspaces []string, scripts map[string]string) string {
	ws := make([]string, 0, len(workspaces))
	for _, w := range workspaces {
		ws = append(ws, fmt.Sprintf("%q", w))
	}
	scriptParts := make([]string, 0, len(scripts))
	for _, k := range []string{"build", "test", "lint", "dev"} {
		if v, ok := scripts[k]; ok {
			scriptParts = append(scriptParts, fmt.Sprintf("%q: %q", k, v))
		}
	}
	return fmt.Sprintf(`{
  "name": %q,
  "private": true,
  "version": "0.1.0",
  "workspaces": [%s],
  "scripts": {%s}
}
`, slugify(name), strings.Join(ws, ", "), strings.Join(scriptParts, ", "))
}

func slugify(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "workspace-app"
	}
	return out
}

func workspaceLockJSON(rootName string, members []struct{ Dir, Name string }) string {
	var entries []string
	entries = append(entries, fmt.Sprintf(`    "": {
      "name": %q,
      "version": "0.1.0",
      "workspaces": ["apps/*"]
    }`, rootName))
	memberName := map[string]string{}
	for _, m := range members {
		entries = append(entries, fmt.Sprintf(`    %q: {
      "name": %q,
      "version": "0.1.0"
    }`, m.Dir, m.Name))
		memberName[m.Name] = m.Dir
	}
	for _, m := range members {
		entries = append(entries, fmt.Sprintf(`    "node_modules/%s": {
      "resolved": %q,
      "link": true
    }`, m.Name, m.Dir))
	}
	return "{\n  \"name\": " + fmt.Sprintf("%q", slugify(rootName)) + ",\n  \"version\": \"0.1.0\",\n  \"lockfileVersion\": 3,\n  \"requires\": true,\n  \"packages\": {\n" + strings.Join(entries, ",\n") + "\n  }\n}\n"
}

func openapiSpecJSON(name string) string {
	return fmt.Sprintf(`{
  "openapi": "3.1.0",
  "info": {
    "title": %q,
    "version": "1.0.0"
  },
  "paths": {
    "/health": {
      "get": {
        "summary": "Health check",
        "responses": {
          "200": { "description": "Service is healthy" }
        }
      }
    },
    "/api/items": {
      "get": {
        "summary": "List sample items",
        "responses": {
          "200": { "description": "Items returned" }
        }
      }
    },
    "/api/error-demo": {
      "get": {
        "summary": "RFC 9457 problem details demo",
        "responses": {
          "400": {
            "description": "Problem details error",
            "content": {
              "application/problem+json": {
                "schema": { "type": "object" }
              }
            }
          }
        }
      }
    }
  }
}
`, name)
}
