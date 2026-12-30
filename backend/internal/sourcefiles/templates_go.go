package sourcefiles

func goStdlibAPIOps(name string) []ChangeOp {
	spec := openapiSpecJSON(name)
	agents := agentsMarkdown(name, "go_stdlib_api",
		"- `cmd/api/` thin HTTP composition root.\n- `internal/app/` router composition.\n- `internal/features/<feature>/` feature handlers and unit tests.\n- `openapi.json` OpenAPI 3.1 contract.",
		"- `go test ./...`\n- `go build ./...`\n- `go vet ./...`\n- `gofmt -l .`\n- `make test` / `make build`",
		"repository root")
	readme := readmeTree(name, "go_stdlib_api",
		"cmd/api/main.go\ninternal/app/router.go\ninternal/features/health/handler.go\ninternal/features/items/handler.go\ninternal/features/problems/problem.go\ninternal/features/openapi/spec.go\nopenapi.json\nMakefile",
		"Run `go test ./...` and `go run ./cmd/api`. Preview honors `MAWAM_PREVIEW_PORT` and `MAWAM_PREVIEW_SOCKET`.")

	mainGo := `package main

import (
	"log"
	"net"
	"net/http"
	"os"

	"example.com/apiservice/internal/app"
)

func main() {
	mux := app.NewRouter()
	if port := os.Getenv("MAWAM_PREVIEW_PORT"); port != "" {
		ln, err := net.Listen("tcp", "127.0.0.1:"+port)
		if err != nil {
			log.Fatal(err)
		}
		log.Fatal(http.Serve(ln, mux))
	}
	if sock := os.Getenv("MAWAM_PREVIEW_SOCKET"); sock != "" {
		_ = os.Remove(sock)
		ln, err := net.Listen("unix", sock)
		if err != nil {
			log.Fatal(err)
		}
		log.Fatal(http.Serve(ln, mux))
	}
}
`
	routerGo := `package app

import (
	"net/http"

	"example.com/apiservice/internal/features/health"
	"example.com/apiservice/internal/features/items"
	"example.com/apiservice/internal/features/openapi"
	"example.com/apiservice/internal/features/problems"
)

// NewRouter composes feature handlers into the HTTP mux used by cmd/api.
func NewRouter() *http.ServeMux {
	mux := http.NewServeMux()
	health.Register(mux)
	items.Register(mux)
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(openapi.Spec))
	})
	mux.HandleFunc("GET /api/error-demo", func(w http.ResponseWriter, _ *http.Request) {
		problems.Write(w, http.StatusBadRequest, "Bad Request", "Example RFC 9457 error")
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html><html><body><h1>` + name + `</h1><p>Status: ok</p></body></html>"))
	})
	return mux
}
`
	healthGo := `package health

import (
	"encoding/json"
	"net/http"
)

// Register mounts the health feature routes.
func Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "service": "go_stdlib_api"})
	})
}
`
	healthTestGo := `package health

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthRoute(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "\"status\":\"ok\"") {
		t.Fatalf("unexpected health response: %d %s", rec.Code, rec.Body.String())
	}
}
`
	itemsGo := `package items

import (
	"encoding/json"
	"net/http"
)

// Register mounts the sample items feature routes.
func Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/items", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{{"id": "1", "name": "Sample"}}})
	})
}
`
	itemsTestGo := `package items

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestItemsRoute(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/items", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Sample") {
		t.Fatalf("unexpected items response: %d %s", rec.Code, rec.Body.String())
	}
}
`
	problemsGo := `package problems

import (
	"encoding/json"
	"net/http"
)

// Write emits an RFC 9457 problem details response.
func Write(w http.ResponseWriter, status int, title, detail string) {
	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":   "about:blank",
		"title":  title,
		"status": status,
		"detail": detail,
	})
}
`
	specGo := `package openapi

// Spec is the canonical OpenAPI 3.1 contract mirrored at repository root openapi.json.
const Spec = ` + "`" + spec + "`" + `
`
	routerTestGo := `package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIContract(t *testing.T) {
	mux := NewRouter()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ok") {
		t.Fatalf("unexpected /health: %d %s", rec.Code, rec.Body.String())
	}
	reqErr := httptest.NewRequest(http.MethodGet, "/api/error-demo", nil)
	recErr := httptest.NewRecorder()
	mux.ServeHTTP(recErr, reqErr)
	if recErr.Code != http.StatusBadRequest || !strings.Contains(recErr.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("expected RFC 9457 problem+json, got %d %s", recErr.Code, recErr.Header().Get("Content-Type"))
	}
}
`
	makefile := `# Portable commands for this repository.
.PHONY: test build vet fmt run clean

test:
	go test ./...

build:
	go build ./...

vet:
	go vet ./...

fmt:
	gofmt -l .

run:
	go run ./cmd/api

clean:
	go clean
`
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "Makefile", Content: makefile},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"go_stdlib_api","workloadKind":"api","language":"go","openapiPath":"openapi.json","dependenciesInstalled":true,"preview":{"tool":"go","args":["run","./cmd/api"]}}` + "\n"},
		{Op: "upsert", Path: "go.mod", Content: "module example.com/apiservice\n\ngo 1.22\n"},
		{Op: "upsert", Path: "openapi.json", Content: spec},
		{Op: "upsert", Path: "cmd/api/main.go", Content: mainGo},
		{Op: "upsert", Path: "internal/app/router.go", Content: routerGo},
		{Op: "upsert", Path: "internal/app/router_test.go", Content: routerTestGo},
		{Op: "upsert", Path: "internal/features/health/handler.go", Content: healthGo},
		{Op: "upsert", Path: "internal/features/health/handler_test.go", Content: healthTestGo},
		{Op: "upsert", Path: "internal/features/items/handler.go", Content: itemsGo},
		{Op: "upsert", Path: "internal/features/items/handler_test.go", Content: itemsTestGo},
		{Op: "upsert", Path: "internal/features/problems/problem.go", Content: problemsGo},
		{Op: "upsert", Path: "internal/features/openapi/spec.go", Content: specGo},
	}
}

func goFiberStarterOps(name string) []ChangeOp {
	agents := agentsMarkdown(name, "go_fiber",
		"- `cmd/api/` thin entrypoint.\n- `internal/app/` Fiber app composition.\n- `internal/features/<feature>/` feature modules (health, items, problems).",
		"- `go test ./...`\n- `go build ./...`\n- `go run ./cmd/api`\nDependencies (Fiber) are not installed offline; restore with an authorized dependency grant first.",
		"repository root")
	readme := readmeTree(name, "go_fiber",
		"cmd/api/main.go\ninternal/app/app.go\ninternal/features/health/health.go\ninternal/features/items/items.go\ninternal/features/problems/problem.go\nopenapi.json",
		"Restore dependencies in an authorized environment (`go mod tidy`), then run `go test ./...` and `go run ./cmd/api`.")
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"go_fiber","workloadKind":"api","language":"go","openapiPath":"openapi.json","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "go.mod", Content: "module example.com/fiberapp\n\ngo 1.22\n\nrequire github.com/gofiber/fiber/v2 v2.52.5\n"},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "cmd/api/main.go", Content: `package main

import (
	"log"

	"example.com/fiberapp/internal/app"
)

func main() {
	log.Fatal(app.New().Listen(":3000"))
}
`},
		{Op: "upsert", Path: "internal/app/app.go", Content: `package app

import (
	"github.com/gofiber/fiber/v2"

	"example.com/fiberapp/internal/features/health"
	"example.com/fiberapp/internal/features/items"
	"example.com/fiberapp/internal/features/problems"
)

// New assembles the Fiber application from feature modules.
func New() *fiber.App {
	app := fiber.New()
	health.Register(app)
	items.Register(app)
	app.Get("/api/error-demo", func(c *fiber.Ctx) error {
		return problems.Write(c, fiber.StatusBadRequest, "Bad Request", "Example RFC 9457 error")
	})
	return app
}
`},
		{Op: "upsert", Path: "internal/app/app_test.go", Content: `package app

import (
	"net/http/httptest"
	"testing"
)

func TestRoutes(t *testing.T) {
	app := New()
	for _, tc := range []struct {
		path string
		code int
	}{{"/health", 200}, {"/api/items", 200}, {"/api/error-demo", 400}} {
		resp, err := app.Test(httptest.NewRequest("GET", tc.path, nil))
		if err != nil || resp.StatusCode != tc.code {
			t.Fatalf("%s: got status %v err=%v, want %d", tc.path, resp, err, tc.code)
		}
	}
}
`},
		{Op: "upsert", Path: "internal/features/health/health.go", Content: `package health

import "github.com/gofiber/fiber/v2"

// Register mounts the health feature route.
func Register(app *fiber.App) {
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok", "framework": "fiber"})
	})
}
`},
		{Op: "upsert", Path: "internal/features/items/items.go", Content: `package items

import "github.com/gofiber/fiber/v2"

// Register mounts the sample items feature routes.
func Register(app *fiber.App) {
	app.Get("/api/items", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"items": []fiber.Map{{"id": "1", "name": "Sample"}}})
	})
}
`},
		{Op: "upsert", Path: "internal/features/problems/problem.go", Content: `package problems

import "github.com/gofiber/fiber/v2"

// Write emits an RFC 9457 problem details response.
func Write(c *fiber.Ctx, status int, title, detail string) error {
	c.Set("Content-Type", "application/problem+json")
	return c.Status(status).JSON(fiber.Map{"type": "about:blank", "title": title, "status": status, "detail": detail})
}
`},
	}
}

func libraryStarterOps(name string) []ChangeOp {
	agents := agentsMarkdown(name, "library",
		"- `features/arithmetic/` exported feature package and unit tests.\n- `library.go` thin facade re-exporting stable package API.\n- `go.mod` module boundary; add new features under `features/<feature>/`.",
		"- `go test ./...`\n- `go build ./...`\n- `go vet ./...`\n- `gofmt -l .`",
		"repository root")
	readme := readmeTree(name, "library",
		"go.mod\nlibrary.go\nlibrary_test.go\nfeatures/arithmetic/arithmetic.go\nfeatures/arithmetic/arithmetic_test.go",
		"Run `go test ./...`. Import the module as a library; add new capability packages under `features/`.")
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"library","workloadKind":"library","language":"go","dependenciesInstalled":true}` + "\n"},
		{Op: "upsert", Path: "go.mod", Content: "module example.com/library\n\ngo 1.22\n"},
		{Op: "upsert", Path: "features/arithmetic/arithmetic.go", Content: `// Package arithmetic provides basic integer operations.
package arithmetic

// Add returns the sum of a and b.
func Add(a, b int) int { return a + b }

// Subtract returns a minus b.
func Subtract(a, b int) int { return a - b }
`},
		{Op: "upsert", Path: "features/arithmetic/arithmetic_test.go", Content: `package arithmetic

import "testing"

func TestAddAndSubtract(t *testing.T) {
	if Add(2, 3) != 5 {
		t.Fatal("bad sum")
	}
	if Subtract(7, 4) != 3 {
		t.Fatal("bad difference")
	}
}
`},
		{Op: "upsert", Path: "library.go", Content: `// Package library exposes the module's stable public facade.
package library

import "example.com/library/features/arithmetic"

// Add returns the sum of a and b.
func Add(a, b int) int { return arithmetic.Add(a, b) }

// Subtract returns a minus b.
func Subtract(a, b int) int { return arithmetic.Subtract(a, b) }
`},
		{Op: "upsert", Path: "library_test.go", Content: `package library

import "testing"

func TestFacade(t *testing.T) {
	if Add(1, 2) != 3 || Subtract(5, 2) != 3 {
		t.Fatal("facade mismatch")
	}
}
`},
	}
}
