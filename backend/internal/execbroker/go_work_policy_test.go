package execbroker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/workspace"
)

func TestScanWorkDirTreeBindsGoWorkAndSumIntoManifestDigest(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.work", "go 1.27\nuse ./apps/api\n")
	write("go.work.sum", "sum-v1\n")
	write("go.mod", "module example.com/root\n\ngo 1.27\n")
	write("apps/api/go.mod", "module example.com/api\n\ngo 1.27\n")
	dt, err := scanWorkDirTree(dir)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(dt.NestedManifestPaths, ",")
	for _, want := range []string{"go.work", "go.work.sum", "go.mod", "apps/api/go.mod"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("manifest paths %v missing %s", dt.NestedManifestPaths, want)
		}
	}
	d1 := computeManifestsDigest(dir, dt.NestedManifestPaths)
	write("go.work", "go 1.27\nuse ./apps/api\n\nreplace example.com/a => ./libs/a\n")
	dt2, err := scanWorkDirTree(dir)
	if err != nil {
		t.Fatal(err)
	}
	d2 := computeManifestsDigest(dir, dt2.NestedManifestPaths)
	if d1 == d2 {
		t.Fatal("go.work change must alter manifest digest")
	}
	write("go.work", "go 1.27\nuse ./apps/api\n")
	write("go.work.sum", "sum-v2\n")
	dt3, err := scanWorkDirTree(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d1 == computeManifestsDigest(dir, dt3.NestedManifestPaths) {
		t.Fatal("go.work.sum change must alter manifest digest")
	}
}

func TestGoWorkspacePolicyRejectsInvalidGoWorkForAllTasks(t *testing.T) {
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-bad-gowork", "Bad go.work", "u"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.ApplyChangeset(ctx, "proj-bad-gowork", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "invalid go.work plus go and make tasks",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "go.work", Content: "go 1.27\nuse ../outside\n"},
			{Op: "upsert", Path: "go.mod", Content: "module example.com/bad\n\ngo 1.27\n"},
			{Op: "upsert", Path: "main.go", Content: "package main\n\nfunc main() {}\n"},
			{Op: "upsert", Path: "Makefile", Content: ".PHONY: test\ntest: ## Test\n\t@echo test\n"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	snap, err := src.DiscoverWorkspace(ctx, "proj-bad-gowork", sourcefiles.WorkspaceDiscoverRequest{})
	if err != nil {
		t.Fatalf("DiscoverWorkspace: %v", err)
	}
	if snap.Project.GoWorkspace == nil || snap.Project.GoWorkspace.Valid {
		t.Fatalf("fixture go.work must be invalid in snapshot, got %+v", snap.Project.GoWorkspace)
	}
	if gwErr := validateGoWorkspacePolicy(snap.Project); !errors.Is(gwErr, ErrPolicyDenied) || !strings.Contains(gwErr.Error(), "go.work") {
		t.Fatalf("make/go/lsp entry policy must reject invalid go.work, got %v", gwErr)
	}
	valid := snap.Project
	valid.GoWorkspace = &workspace.GoWorkspaceInfo{Path: "go.work", Valid: true}
	if gwErr := validateGoWorkspacePolicy(valid); gwErr != nil {
		t.Fatalf("valid go.work must be accepted: %v", gwErr)
	}
}

func TestVerifyRejectsComponentScopedRequest(t *testing.T) {
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-verify-comp", "Verify", "u"); err != nil {
		t.Fatal(err)
	}
	vs := NewVerifyService(src, t.TempDir(), t.TempDir(), nil)
	_, err := vs.Verify(ctx, VerifyRequest{ProjectID: "proj-verify-comp", ActorID: "u", IsOwner: true, Component: "apps/api"})
	if !errors.Is(err, ErrPolicyDenied) || !strings.Contains(err.Error(), "component-scoped") {
		t.Fatalf("expected project-wide component denial, got %v", err)
	}
}
