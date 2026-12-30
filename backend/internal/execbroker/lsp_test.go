package execbroker

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/workspace"
)

func TestLSPManagerStatusAndPathTraversalRejected(t *testing.T) {
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-lsp", "LSP", "u"); err != nil {
		t.Fatal(err)
	}
	m := NewLSPManager(src, t.TempDir(), nil)
	defer m.Shutdown()

	statuses := m.Status("proj-lsp")
	if len(statuses) != 3 {
		t.Fatalf("expected 3 LSP statuses, got %d", len(statuses))
	}

	if _, err := m.Diagnostics(ctx, "actor-1", "session:actor-1", "proj-lsp", "go", "../escape.go", "package main", true); !errors.Is(err, sourcefiles.ErrPathEscape) && !errors.Is(err, sourcefiles.ErrInvalidPath) {
		t.Fatalf("expected path escape/invalid error, got %v", err)
	}
}

func TestLSPManagerGoplsDiagnosticsHoverCompletion(t *testing.T) {
	pinsJSON, err := BuildHostTrustedPinsJSON("go", "gopls")
	if err != nil {
		t.Fatalf("BuildHostTrustedPinsJSON: %v", err)
	}
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)

	caps := DiscoverCapabilities()
	if !caps.StrictReady || caps.LSPs["gopls"].Status != StatusSupported {
		t.Skip("strict OS sandbox or gopls unavailable on host")
	}

	ctx := context.Background()
	workRoot := t.TempDir()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-gopls", "Gopls", "u"); err != nil {
		t.Fatal(err)
	}
	_, err = src.ApplyChangeset(ctx, "proj-gopls", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "go module",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "go.mod", Content: "module example.com/lspproj\n\ngo 1.22\n"},
			{Op: "upsert", Path: "main.go", Content: "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"ok\")\n}\n"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	caches := NewCacheCoordinator(workRoot)
	m := NewLSPManager(src, workRoot, caches)

	// 1. Intentional undefined symbol produces sanitized diagnostic bound to relative path.
	badSrc := "package main\n\nfunc main() {\n\t_ = undefinedSymbol\n}\n"
	diags, err := m.Diagnostics(ctx, "actor-1", "session:actor-1", "proj-gopls", "go", "main.go", badSrc, true)
	if err != nil {
		t.Fatalf("Diagnostics: %v", err)
	}
	if len(diags) == 0 {
		t.Fatal("expected at least one diagnostic for undefinedSymbol")
	}
	if diags[0].Path != "main.go" || diags[0].Severity != "error" {
		t.Fatalf("unexpected diagnostic: %+v", diags[0])
	}
	if strings.Contains(diags[0].Message, workRoot) {
		t.Fatalf("diagnostic leaked host workRoot: %s", diags[0].Message)
	}

	// Active LSP session protects project cache from eviction.
	if err := caches.Evict("proj-gopls"); !errors.Is(err, ErrCacheInUse) {
		t.Fatalf("expected ErrCacheInUse while LSP active, got %v", err)
	}

	// 2. Valid source supports hover, completion, and go-to-definition.
	goodSrc := "package main\n\nimport \"fmt\"\n\nfunc helper() string { return \"ok\" }\n\nfunc main() {\n\tfmt.Println(helper())\n}\n"
	if _, err := m.Diagnostics(ctx, "actor-1", "session:actor-1", "proj-gopls", "go", "main.go", goodSrc, true); err != nil {
		t.Fatalf("Diagnostics goodSrc: %v", err)
	}
	hov, err := m.Hover(ctx, "actor-1", "session:actor-1", "proj-gopls", "go", "main.go", goodSrc, 7, 7, true)
	if err != nil || !hov.Found || !strings.Contains(hov.Contents, "Println") {
		t.Fatalf("expected hover for fmt.Println, got hov=%+v err=%v", hov, err)
	}
	items, err := m.Completion(ctx, "actor-1", "session:actor-1", "proj-gopls", "go", "main.go", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Pri\n}\n", 5, 8, true)
	if err != nil || len(items) == 0 {
		t.Fatalf("expected completion items for fmt.Pri, got items=%+v err=%v", items, err)
	}
	locs, err := m.Definition(ctx, "actor-1", "session:actor-1", "proj-gopls", "go", "main.go", goodSrc, 7, 14, true)
	if err != nil || len(locs) == 0 || locs[0].Path != "main.go" || locs[0].Line != 4 {
		t.Fatalf("expected definition at main.go line 4, got locs=%+v err=%v", locs, err)
	}

	// 3. Concurrent same-key startup is rejected cleanly with ErrConcurrencyLimit
	m.mu.Lock()
	m.startingKeys["actor-2:session:actor-2:proj-gopls:go"] = true
	m.mu.Unlock()
	if _, err := m.getOrStartSession(ctx, "actor-2", "session:actor-2", "proj-gopls", "go", "", true); !errors.Is(err, ErrConcurrencyLimit) {
		t.Fatalf("expected ErrConcurrencyLimit on concurrent same-key startup, got %v", err)
	}
	m.mu.Lock()
	delete(m.startingKeys, "actor-2:session:actor-2:proj-gopls:go")
	m.mu.Unlock()

	// 4. Shutdown cleans up disposable LSP workspace and releases cache lease.
	var workDirs []string
	m.mu.Lock()
	for _, s := range m.sessions {
		workDirs = append(workDirs, s.workDir)
	}
	m.mu.Unlock()
	m.Shutdown()
	for _, wd := range workDirs {
		if _, statErr := os.Stat(wd); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("expected LSP workDir %s cleaned up on Shutdown, got %v", wd, statErr)
		}
	}
	if err := caches.Evict("proj-gopls"); err != nil {
		t.Fatalf("expected cache eviction to succeed after LSP Shutdown: %v", err)
	}
}

func TestLSPComponentPathMismatchRejected(t *testing.T) {
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-lsp-comp", "LSP Components", "u"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.ApplyChangeset(ctx, "proj-lsp-comp", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Author:           "u",
		Message:          "multi-component workspace",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "apps/api/go.mod", Content: "module example.com/api\n\ngo 1.27\n"},
			{Op: "upsert", Path: "apps/api/main.go", Content: "package main\n\nfunc main() {}\n"},
			{Op: "upsert", Path: "apps/web/package.json", Content: `{"name":"web","private":true,"type":"module"}`},
			{Op: "upsert", Path: "apps/web/src/index.ts", Content: "export const hello = 'world';\n"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	m := NewLSPManager(src, t.TempDir(), nil)
	defer m.Shutdown()
	// Explicit component outside the file path must be rejected before any LSP process starts.
	_, err := m.DiagnosticsForComponent(ctx, "actor", "session:actor", "proj-lsp-comp", "go", "apps/web/src/index.ts", "export const hello = 1;\n", "apps/api", true)
	if !errors.Is(err, workspace.ErrInvalidTarget) {
		t.Fatalf("expected ErrInvalidTarget for component/path mismatch, got %v", err)
	}
	_, err = m.DiagnosticsForComponent(ctx, "actor", "session:actor", "proj-lsp-comp", "rust", "apps/api/main.go", "fn main() {}\n", "apps/api", true)
	if !errors.Is(err, workspace.ErrInvalidTarget) {
		t.Fatalf("expected ErrInvalidTarget for language mismatch on explicit component, got %v", err)
	}
}
