package codegen

import (
	"context"
	"net/http"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/nodejs"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/react"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/uiux"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// IRProject and IRMigration re-export the intermediate representation project models.
type (
	IRProject    = ir.IRProject
	IRMigration  = ir.IRMigration
	IRUIUXImport = ir.IRUIUXImport
)

// ParseProjectJSON parses raw Studio project JSON into an IRProject.
func ParseProjectJSON(projectID, rawJSON string) (IRProject, error) {
	return ir.ParseProjectJSON(projectID, rawJSON)
}

// GenerateNodeJS emits a feature-based Node.js (Express or NestJS) backend project.
func GenerateNodeJS(p IRProject) ([]toolchain.File, error) {
	return nodejs.Generate(p)
}

// GenerateReact emits a feature-based React + Vite + Tailwind frontend project.
func GenerateReact(p IRProject) ([]toolchain.File, error) {
	return react.Generate(p)
}

// BundleReactFonts downloads external font stylesheets/woff2 files into public/assets/fonts/ and builds fonts.css.
func BundleReactFonts(ctx context.Context, cacheDir string, p *IRProject, client *http.Client) []toolchain.File {
	return react.BundleFonts(ctx, cacheDir, p, client)
}

// GenerateUIUX emits standalone HTML5 prototype files (1 screen = 1 HTML).
func GenerateUIUX(p IRProject) ([]toolchain.File, error) {
	return uiux.Generate(p)
}
