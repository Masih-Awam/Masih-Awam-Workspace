package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func TestCanonicalDevBranchValidation(t *testing.T) {
	if ValidBranchName("dev:alice") {
		t.Fatal("ValidBranchName must reject dev:alice (colon forbidden)")
	}
	if !ValidBranchName("dev/alice") {
		t.Fatal("ValidBranchName must accept dev/alice")
	}
	if _, err := CanonicalDevBranch("Alice Display Name"); err == nil {
		t.Fatal("expected error for display name")
	}
	if _, err := CanonicalDevBranch("alice:dev"); err == nil {
		t.Fatal("expected error for colon in login")
	}
	if _, err := CanonicalDevBranch(""); err == nil {
		t.Fatal("expected error for empty login")
	}
	br, err := CanonicalDevBranch("alice-dev")
	if err != nil || br != "dev/alice-dev" {
		t.Fatalf("unexpected CanonicalDevBranch result: br=%q err=%v", br, err)
	}
}

func setupBoundTestProject(t *testing.T, svc *Service, f *fakeGitHubServer, userID, projectID, mode, repoName string, branches map[string]string, commits map[string]map[string][]byte) int64 {
	t.Helper()
	ctx := context.Background()
	p := &domain.Project{
		ID:            projectID,
		OwnerID:       userID,
		Name:          projectID,
		Kind:          "general",
		StackID:       "go",
		AuthoringMode: mode,
		Data:          `{"id":"` + projectID + `","name":"` + projectID + `","kind":"frontend","stackId":"react","authoringMode":"` + mode + `","version":1,"elements":[]}`,
	}
	if mode == domain.AuthoringModeLowCode {
		p.Kind = "frontend"
		p.StackID = "react"
	}
	if err := svc.projects.CreateProject(ctx, p); err != nil {
		t.Fatal(err)
	}
	if mode == domain.AuthoringModeHighCode {
		if _, err := svc.sourceFiles.InitBlank(ctx, projectID, projectID, userID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.persistConnectionTokens(ctx, userID, UserProfile{ID: 101, Login: "alice", Name: "Alice"}, OAuthTokens{
		AccessToken: "ghu_alice_1", RefreshToken: "ghr_alice_1", ExpiresIn: 3600,
	}); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.nextRepoID++
	repoID := f.nextRepoID
	f.repos["alice/"+repoName] = &fakeRepoState{
		id: repoID, owner: "alice", ownerType: "User", name: repoName,
		defaultBranch: "main", branches: branches, commits: commits, protected: map[string]bool{},
	}
	f.mu.Unlock()
	if _, err := svc.LinkProject(ctx, userID, projectID, LinkProjectRequest{
		InstallationID: 1, ExpectedRepoID: repoID, Owner: "alice", Repo: repoName, Branch: "main",
	}); err != nil {
		t.Fatal(err)
	}
	return repoID
}

func TestDevBranchCreateReuseCheckpointsAndConflicts(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)

	// 1. High-Code: create missing dev/alice from main, reuse it, push multiple milestone checkpoints, and resume.
	hcRepoID := setupBoundTestProject(t, svc, f, "user-1", "proj-hc-dev", domain.AuthoringModeHighCode, "hc-repo",
		map[string]string{"main": "sha-main-1"},
		map[string]map[string][]byte{"sha-main-1": {"README.md": []byte("# init\n")}},
	)
	res1, err := svc.EnsureUserDevBranch(ctx, "user-1", "proj-hc-dev", EnsureDevBranchRequest{BaseBranch: "main"})
	if err != nil {
		t.Fatalf("EnsureUserDevBranch create failed: %v", err)
	}
	if !res1.Created || res1.Reused || res1.Branch != "dev/alice" || res1.RemoteHeadSHA != "sha-main-1" {
		t.Fatalf("unexpected create result: %+v", res1)
	}

	// Reuse existing dev/alice idempotently.
	res2, err := svc.EnsureUserDevBranch(ctx, "user-1", "proj-hc-dev", EnsureDevBranchRequest{})
	if err != nil {
		t.Fatalf("EnsureUserDevBranch reuse failed: %v", err)
	}
	if !res2.Reused || res2.Created || res2.Branch != "dev/alice" {
		t.Fatalf("unexpected reuse result: %+v", res2)
	}

	// Multiple milestone checkpoints committed & pushed to dev/alice with remote SHA receipts.
	cs1, err := svc.sourceFiles.ApplyChangeset(ctx, "proj-hc-dev", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "m1", Author: "user-1", Source: "mcp",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cp1, err := svc.CommitAndPush(ctx, "user-1", "proj-hc-dev", CommitPushRequest{
		Message: "milestone 1", ExpectedLocalRev: cs1.Revision, ExpectedRemoteHead: "sha-main-1", ExpectedRepoID: hcRepoID, ExpectedBranch: "dev/alice", AllowNonEmptyRemote: true,
	})
	if err != nil || cp1.CommitSHA == "" || cp1.Binding.Branch != "dev/alice" {
		t.Fatalf("checkpoint 1 push failed: cp=%+v err=%v", cp1, err)
	}

	cs2, err := svc.sourceFiles.ApplyChangeset(ctx, "proj-hc-dev", sourcefiles.ChangesetRequest{
		ExpectedRevision: cs1.Revision, Message: "m2", Author: "user-1", Source: "mcp",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\nfunc main() {}\n"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cp2, err := svc.CommitAndPush(ctx, "user-1", "proj-hc-dev", CommitPushRequest{
		Message: "milestone 2", ExpectedLocalRev: cs2.Revision, ExpectedRemoteHead: cp1.CommitSHA, ExpectedRepoID: hcRepoID, ExpectedBranch: "dev/alice",
	})
	if err != nil || cp2.CommitSHA == "" || cp2.CommitSHA == cp1.CommitSHA {
		t.Fatalf("checkpoint 2 push failed: cp=%+v err=%v", cp2, err)
	}

	// Resume / refresh verifies remote head matches latest pushed SHA.
	ref, err := svc.RefreshRemoteReadOnly(ctx, "user-1", "proj-hc-dev")
	if err != nil || ref.RemoteHeadSHA != cp2.CommitSHA || ref.Branch != "dev/alice" || ref.Behind {
		t.Fatalf("resume refresh mismatch: %+v err=%v", ref, err)
	}

	// 2. Empty remote repository handled explicitly.
	setupBoundTestProject(t, svc, f, "user-1", "proj-empty", domain.AuthoringModeHighCode, "empty-repo",
		map[string]string{}, map[string]map[string][]byte{},
	)
	emptyRes, err := svc.EnsureUserDevBranch(ctx, "user-1", "proj-empty", EnsureDevBranchRequest{})
	if err != nil || !emptyRes.EmptyRemote || !emptyRes.Bound || emptyRes.Branch != "dev/alice" {
		t.Fatalf("expected empty remote bind to dev/alice, got %+v err=%v", emptyRes, err)
	}

	// 3. `refs/heads/dev` namespace collision surfaced cleanly.
	setupBoundTestProject(t, svc, f, "user-1", "proj-dev-ns", domain.AuthoringModeHighCode, "dev-ns-repo",
		map[string]string{"main": "sha-1", "dev": "sha-dev"},
		map[string]map[string][]byte{"sha-1": {"README.md": []byte("hi")}, "sha-dev": {"README.md": []byte("dev")}},
	)
	if _, err := svc.EnsureUserDevBranch(ctx, "user-1", "proj-dev-ns", EnsureDevBranchRequest{}); err == nil {
		t.Fatal("expected github_dev_branch_namespace_conflict error")
	} else {
		var pe *ProviderError
		if !errors.As(err, &pe) || pe.StatusCode != http.StatusConflict || pe.Code != "github_dev_branch_namespace_conflict" {
			t.Fatalf("unexpected error for dev namespace collision: %v", err)
		}
	}

	// 4. Low-Code project: dev/alice creation + model bundle push succeeds; asset-bearing Low-Code pull stays blocked.
	lcRepoID := setupBoundTestProject(t, svc, f, "user-1", "proj-lc-dev", domain.AuthoringModeLowCode, "lc-repo",
		map[string]string{"main": "sha-lc-1"},
		map[string]map[string][]byte{"sha-lc-1": {"README.md": []byte("# lc\n")}},
	)
	lcRes, err := svc.EnsureUserDevBranch(ctx, "user-1", "proj-lc-dev", EnsureDevBranchRequest{BaseBranch: "main"})
	if err != nil || !lcRes.Created || lcRes.Branch != "dev/alice" || lcRes.AssetSyncLimitation == "" {
		t.Fatalf("unexpected Low-Code EnsureUserDevBranch result: %+v err=%v", lcRes, err)
	}
	lcPush, err := svc.CommitAndPush(ctx, "user-1", "proj-lc-dev", CommitPushRequest{
		Message: "lowcode checkpoint", ExpectedLocalRev: 1, ExpectedRemoteHead: "sha-lc-1", ExpectedRepoID: lcRepoID, ExpectedBranch: "dev/alice", AllowNonEmptyRemote: true,
	})
	if err != nil || lcPush.CommitSHA == "" {
		t.Fatalf("Low-Code checkpoint push failed: %+v err=%v", lcPush, err)
	}

	// Simulate asset-bearing remote Low-Code snapshot on dev/alice and verify pull fails closed with github_non_atomic_assets_pull.
	lcDoc, _ := json.Marshal(map[string]any{
		"id": "proj-lc-dev", "name": "proj-lc-dev", "kind": "frontend", "stackId": "react", "authoringMode": "lowcode", "version": 2,
		"elements": []any{},
	})
	assetBundle, bErr := BuildLowCodeBundle(&domain.Project{
		ID: "proj-lc-dev", Name: "proj-lc-dev", Kind: "frontend", StackID: "react", AuthoringMode: domain.AuthoringModeLowCode, Data: string(lcDoc),
	}, "", 2, nil, nil)
	if bErr != nil {
		t.Fatal(bErr)
	}
	assetBundle["assets/Logo.png"] = []byte{0x89, 'P', 'N', 'G'}
	f.mu.Lock()
	f.repos["alice/lc-repo"].branches["dev/alice"] = "sha-lc-assets"
	f.repos["alice/lc-repo"].commits["sha-lc-assets"] = assetBundle
	f.mu.Unlock()
	if _, err := svc.Pull(ctx, "user-1", "proj-lc-dev", PullRequestParams{
		ExpectedLocalRev: 1, ExpectedRemoteHead: "sha-lc-assets", ExpectedRepoID: lcRepoID, ExpectedBranch: "dev/alice", Resolution: "overwrite_local",
	}); err == nil {
		t.Fatal("expected Low-Code asset-bearing pull to fail closed")
	} else {
		var pe *ProviderError
		if !errors.As(err, &pe) || pe.Code != "github_non_atomic_assets_pull" {
			t.Fatalf("expected github_non_atomic_assets_pull, got %v", err)
		}
	}
}

func TestDevBranchSafetyDifferentBaseDivergenceAndSaveFailure(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)

	// 1. Existing divergent branch (behind + dirty local) returns ErrDiverged instead of claiming ready.
	divRepoID := setupBoundTestProject(t, svc, f, "user-1", "proj-div", domain.AuthoringModeHighCode, "div-repo",
		map[string]string{"main": "sha-main-1", "dev/alice": "sha-dev-1"},
		map[string]map[string][]byte{
			"sha-main-1": {"README.md": []byte("# init\n")},
			"sha-dev-1":  {"README.md": []byte("# init\n")},
		},
	)
	if _, err := svc.Pull(ctx, "user-1", "proj-div", PullRequestParams{
		ExpectedLocalRev: 1, ExpectedRemoteHead: "sha-main-1", ExpectedRepoID: divRepoID, ExpectedBranch: "main", Resolution: "overwrite_local",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.EnsureUserDevBranch(ctx, "user-1", "proj-div", EnsureDevBranchRequest{}); err != nil {
		t.Fatalf("switch to existing dev/alice failed: %v", err)
	}
	// Make local dirty AND advance remote dev/alice.
	if _, err := svc.sourceFiles.ApplyChangeset(ctx, "proj-div", sourcefiles.ChangesetRequest{
		ExpectedRevision: 3, Message: "dirty", Author: "user-1", Source: "mcp",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "local.go", Content: "package main\n"}},
	}); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.repos["alice/div-repo"].branches["dev/alice"] = "sha-dev-2"
	f.repos["alice/div-repo"].commits["sha-dev-2"] = map[string][]byte{"README.md": []byte("# remote\n")}
	f.mu.Unlock()
	if _, err := svc.EnsureUserDevBranch(ctx, "user-1", "proj-div", EnsureDevBranchRequest{}); !errors.Is(err, ErrDiverged) {
		t.Fatalf("expected ErrDiverged for behind+dirty dev/alice, got %v", err)
	}

	// 2. Different base branch (clean workspace) syncs base snapshot into dev/alice; dirty workspace is blocked.
	baseRepoID := setupBoundTestProject(t, svc, f, "user-1", "proj-base", domain.AuthoringModeHighCode, "base-repo",
		map[string]string{"main": "sha-main-1", "release": "sha-rel-1"},
		map[string]map[string][]byte{
			"sha-main-1": {"README.md": []byte("# main\n")},
			"sha-rel-1":  {"README.md": []byte("# release\n"), "rel.txt": []byte("v1\n")},
		},
	)
	if _, err := svc.Pull(ctx, "user-1", "proj-base", PullRequestParams{
		ExpectedLocalRev: 1, ExpectedRemoteHead: "sha-main-1", ExpectedRepoID: baseRepoID, ExpectedBranch: "main", Resolution: "overwrite_local",
	}); err != nil {
		t.Fatal(err)
	}
	bRes, err := svc.EnsureUserDevBranch(ctx, "user-1", "proj-base", EnsureDevBranchRequest{BaseBranch: "release"})
	if err != nil || !bRes.Created || !bRes.Synced || bRes.RemoteHeadSHA != "sha-rel-1" {
		t.Fatalf("expected synced create from different base, got %+v err=%v", bRes, err)
	}

	// 3. Create succeeds + binding save fails surfaces explicit error.
	setupBoundTestProject(t, svc, f, "user-1", "proj-savefail", domain.AuthoringModeHighCode, "savefail-repo",
		map[string]string{"main": "sha-main-1"},
		map[string]map[string][]byte{"sha-main-1": {"README.md": []byte("# init\n")}},
	)
	svc.testBeforeBindingSave = func() error { return errors.New("injected db write failure") }
	if _, err := svc.EnsureUserDevBranch(ctx, "user-1", "proj-savefail", EnsureDevBranchRequest{BaseBranch: "main"}); err == nil {
		t.Fatal("expected error when binding save fails after branch creation")
	}
	svc.testBeforeBindingSave = nil
}

func TestDevBranchAtomicLowCodeAssetResume(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)

	lcDoc1, _ := json.Marshal(map[string]any{
		"id": "proj-lc-resume", "name": "proj-lc-resume", "kind": "frontend", "stackId": "react", "authoringMode": "lowcode", "version": 1,
		"elements": []any{},
	})
	lcDoc2, _ := json.Marshal(map[string]any{
		"id": "proj-lc-resume", "name": "proj-lc-resume", "kind": "frontend", "stackId": "react", "authoringMode": "lowcode", "version": 2,
		"elements": []any{},
	})
	b1, err := BuildLowCodeBundle(&domain.Project{
		ID: "proj-lc-resume", Name: "proj-lc-resume", Kind: "frontend", StackID: "react", AuthoringMode: domain.AuthoringModeLowCode, Data: string(lcDoc1),
	}, "", 1, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := BuildLowCodeBundle(&domain.Project{
		ID: "proj-lc-resume", Name: "proj-lc-resume", Kind: "frontend", StackID: "react", AuthoringMode: domain.AuthoringModeLowCode, Data: string(lcDoc2),
	}, "", 2, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	b2["assets/Logo.png"] = []byte{0x89, 'P', 'N', 'G', 1, 2, 3}

	lcResumeRepoID := setupBoundTestProject(t, svc, f, "user-1", "proj-lc-resume", domain.AuthoringModeLowCode, "lc-resume-repo",
		map[string]string{"main": "sha-lc-1", "dev/alice": "sha-lc-2"},
		map[string]map[string][]byte{
			"sha-lc-1": b1,
			"sha-lc-2": b2,
		},
	)
	if _, err := svc.Pull(ctx, "user-1", "proj-lc-resume", PullRequestParams{
		ExpectedLocalRev: 1, ExpectedRemoteHead: "sha-lc-1", ExpectedRepoID: lcResumeRepoID, ExpectedBranch: "main", Resolution: "overwrite_local",
	}); err != nil {
		t.Fatal(err)
	}
	// EnsureUserDevBranch switches/resumes dev/alice at sha-lc-2 with assets/Logo.png atomically.
	res, err := svc.EnsureUserDevBranch(ctx, "user-1", "proj-lc-resume", EnsureDevBranchRequest{})
	if err != nil || !res.Synced || res.RemoteHeadSHA != "sha-lc-2" {
		t.Fatalf("expected atomic Low-Code asset resume to succeed, got %+v err=%v", res, err)
	}
	gotAsset, rErr := os.ReadFile(filepath.Join(svc.projectsDir, "proj-lc-resume", "assets", "Logo.png"))
	if rErr != nil || string(gotAsset) != string([]byte{0x89, 'P', 'N', 'G', 1, 2, 3}) {
		t.Fatalf("expected synced asset Logo.png on disk, got %v err=%v", gotAsset, rErr)
	}
}
