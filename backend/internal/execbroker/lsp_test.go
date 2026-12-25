package execbroker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func TestLSPManagerStatusAndPathTraversalRejected(t *testing.T) {
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-lsp", "LSP", "u"); err != nil {
		t.Fatal(err)
	}
	m := NewLSPManager(src, t.TempDir())
	defer m.Shutdown()

	statuses := m.Status("proj-lsp")
	if len(statuses) != 3 {
		t.Fatalf("expected 3 LSP statuses, got %d", len(statuses))
	}

	if _, err := m.Diagnostics(ctx, "proj-lsp", "go", "../escape.go", "package main"); !errors.Is(err, sourcefiles.ErrPathEscape) && !errors.Is(err, sourcefiles.ErrInvalidPath) {
		t.Fatalf("expected path escape/invalid error, got %v", err)
	}
}

func TestLSPManagerGoplsDiagnosticsHoverCompletion(t *testing.T) {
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
	_, err := src.ApplyChangeset(ctx, "proj-gopls", sourcefiles.ChangesetRequest{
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

	m := NewLSPManager(src, workRoot)

	// 1. Intentional undefined symbol produces sanitized diagnostic bound to relative path.
	badSrc := "package main\n\nfunc main() {\n\t_ = undefinedSymbol\n}\n"
	diags, err := m.Diagnostics(ctx, "proj-gopls", "go", "main.go", badSrc)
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

	// 2. Valid source supports hover and completion.
	goodSrc := "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"ok\")\n}\n"
	if _, err := m.Diagnostics(ctx, "proj-gopls", "go", "main.go", goodSrc); err != nil {
		t.Fatalf("Diagnostics goodSrc: %v", err)
	}
	hov, err := m.Hover(ctx, "proj-gopls", "go", "main.go", goodSrc, 5, 7)
	if err != nil || !hov.Found || !strings.Contains(hov.Contents, "Println") {
		t.Fatalf("expected hover for fmt.Println, got hov=%+v err=%v", hov, err)
	}
	items, err := m.Completion(ctx, "proj-gopls", "go", "main.go", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Pri\n}\n", 5, 8)
	if err != nil || len(items) == 0 {
		t.Fatalf("expected completion items for fmt.Pri, got items=%+v err=%v", items, err)
	}

	// 3. Shutdown cleans up disposable LSP workspace.
	m.Shutdown()
	if _, statErr := os.Stat(filepath.Join(workRoot, "lsp", "proj-gopls-go")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected LSP workDir cleaned up on Shutdown, got %v", statErr)
	}
}
