package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/workspace"
)

func TestImportCheckpointPreservesRepositoryInstructionsByteForByte(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)
	tx, _, err := svc.StartOAuth("user-alice", "/projects")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CompleteOAuth(ctx, "user-alice", "code_alice", tx.Verifier); err != nil {
		t.Fatal(err)
	}
	instructionFiles := map[string][]byte{
		"AGENTS.md":                      []byte("# Root rules\n\nUse gofmt.\n"),
		"apps/web/AGENTS.override.md":    []byte("# Web override\n\nNever rewrite history.\n"),
		"apps/api/AGENTS.md":             []byte("# API rules\n\nKeep handlers thin.\n"),
		"skills/local/SKILL.md":          []byte("---\nname: local\ndescription: local skill\n---\nDo not execute scripts.\n"),
		".agents/skills/nested/SKILL.md": []byte("---\nname: nested\ndescription: nested skill\n---\nbody\n"),
	}
	readmeContent := []byte("# Imported\n")
	commit := map[string][]byte{"README.md": readmeContent}
	for p, b := range instructionFiles {
		commit[p] = b
	}
	f.repos["alice/instr-repo"] = &fakeRepoState{
		id: 700, owner: "alice", ownerType: "User", name: "instr-repo", defaultBranch: "main",
		branches: map[string]string{"main": "c1"},
		commits:  map[string]map[string][]byte{"c1": commit},
	}
	imp, err := svc.ImportRepository(ctx, "user-alice", ImportRepoRequest{Owner: "alice", Repo: "instr-repo", AuthoringMode: "highcode"})
	if err != nil {
		t.Fatalf("ImportRepository: %v", err)
	}
	assertInstructionsPreserved := func(label string, rev int64) {
		t.Helper()
		for p, want := range instructionFiles {
			fc, rErr := svc.sourceFiles.ReadFile(ctx, imp.Project.ID, p, rev)
			if rErr != nil {
				t.Fatalf("%s: read %s: %v", label, p, rErr)
			}
			if fc.Content != string(want) {
				t.Fatalf("%s: %s changed bytes", label, p)
			}
			sum := sha256.Sum256(want)
			if fc.SHA256 != hex.EncodeToString(sum[:]) {
				t.Fatalf("%s: %s digest mismatch", label, p)
			}
		}
		// Paginated checkout (one file per page) must preserve every instruction file digest too.
		seen := map[string]string{}
		cursor := ""
		for {
			page, cErr := svc.sourceFiles.Checkout(ctx, imp.Project.ID, sourcefiles.CheckoutRequest{Revision: rev, Cursor: cursor, MaxFiles: 1})
			if cErr != nil {
				t.Fatalf("%s: checkout: %v", label, cErr)
			}
			for _, file := range page.Files {
				seen[file.Path] = file.SHA256
			}
			if !page.HasMore {
				break
			}
			cursor = page.NextCursor
		}
		for p, want := range instructionFiles {
			sum := sha256.Sum256(want)
			if seen[p] != hex.EncodeToString(sum[:]) {
				t.Fatalf("%s: checkout digest mismatch for %s", label, p)
			}
		}
	}
	assertInstructionsPreserved("after-import", imp.LocalRev)

	// Unrelated checkpoint must not alter instruction files.
	readmeSum := sha256.Sum256(readmeContent)
	meta, err := svc.sourceFiles.ApplyCheckpoint(ctx, imp.Project.ID, sourcefiles.CheckpointRequest{
		IdempotencyKey:      "instr-preserve-1",
		ExpectedRevision:    imp.LocalRev,
		ExpectedBaseDigests: map[string]string{"README.md": hex.EncodeToString(readmeSum[:])},
		Message:             "unrelated documentation checkpoint",
		Author:              "alice",
		Source:              "mcp",
		Ops:                 []sourcefiles.ChangeOp{{Op: "upsert", Path: "README.md", Content: "# Updated\n"}},
	})
	if err != nil {
		t.Fatalf("ApplyCheckpoint: %v", err)
	}
	assertInstructionsPreserved("after-checkpoint", meta.CommittedRevision)

	// Discovery resolves scoped repo instructions for a target and keeps repo skills read-only.
	snap, err := svc.sourceFiles.DiscoverWorkspace(ctx, imp.Project.ID, sourcefiles.WorkspaceDiscoverRequest{Target: "apps/web/src/main.tsx"})
	if err != nil {
		t.Fatalf("DiscoverWorkspace: %v", err)
	}
	if snap.Revision != meta.CommittedRevision || snap.TreeDigest == "" {
		t.Fatalf("discovery not bound to current revision: %+v", snap)
	}
	if len(snap.Instructions.Agents) == 0 || snap.Instructions.Agents[0].Path != "AGENTS.md" {
		t.Fatalf("expected root AGENTS.md first, got %+v", snap.Instructions.Agents)
	}
	if len(snap.Instructions.RepoSkills) != 2 {
		t.Fatalf("expected repo-local skills discovered read-only, got %+v", snap.Instructions.RepoSkills)
	}
	if snap.Instructions.DefaultsApply {
		t.Fatalf("repo has instructions; defaults must not mask them")
	}
	_ = workspace.AuthorityBoundary
}

func TestImportWithoutAgentsDoesNotInjectInstructions(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)
	tx, _, _ := svc.StartOAuth("user-alice", "/projects")
	if _, err := svc.CompleteOAuth(ctx, "user-alice", "code_alice", tx.Verifier); err != nil {
		t.Fatal(err)
	}
	f.repos["alice/plain-repo"] = &fakeRepoState{
		id: 701, owner: "alice", ownerType: "User", name: "plain-repo", defaultBranch: "main",
		branches: map[string]string{"main": "c1"},
		commits:  map[string]map[string][]byte{"c1": {"README.md": []byte("# plain\n")}},
	}
	imp, err := svc.ImportRepository(ctx, "user-alice", ImportRepoRequest{Owner: "alice", Repo: "plain-repo", AuthoringMode: "highcode"})
	if err != nil {
		t.Fatal(err)
	}
	tree, err := svc.sourceFiles.Tree(ctx, imp.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range tree.Files {
		if f.Path == "AGENTS.md" || f.Path == "AGENTS.override.md" {
			t.Fatalf("import injected instruction file: %s", f.Path)
		}
	}
	snap, err := svc.sourceFiles.DiscoverWorkspace(ctx, imp.Project.ID, sourcefiles.WorkspaceDiscoverRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !snap.Instructions.DefaultsApply || len(snap.Instructions.Agents) != 0 {
		t.Fatalf("expected defaults apply without source mutation: %+v", snap.Instructions)
	}
}
