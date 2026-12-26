package github

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestCollaborationSwitchRevertDeleteAndReviewSafety(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "collab.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(db) })
	_ = store.Migrate(db)
	repo := store.NewRepo(db)
	projStore, _ := store.NewFileProjectStore(dir)
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(dir, bus)

	failUserLookup := false
	failFeatTree := false
	deletedBranch := ""
	lastBeforeOid := ""
	commitCalls := 0
	var lastAdditions []string
	var lastDeletions []string

	lcModel, lcLayout, _ := store.SplitProjectDocument(`{"id":"lc-1","name":"LC Branch","kind":"app","stackId":"react-tailwind","authoringMode":"lowcode","version":1,"elements":[]}`)
	mHash, lHash := sha256.Sum256(lcModel), sha256.Sum256(lcLayout)
	lcManifest, _ := json.Marshal(BundleManifest{
		SchemaVersion: BundleSchemaVersion, Format: BundleFormat,
		Name: "LC Branch", Kind: "app", StackID: "react-tailwind", AuthoringMode: "lowcode",
		ModelFile: BundleModelFile, LayoutFile: BundleLayoutFile, AssetsDir: BundleAssetsDir,
		ModelDigest: hex.EncodeToString(mHash[:]), LayoutDigest: hex.EncodeToString(lHash[:]),
	})

	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_collab_secret", "expires_in": 28800, "refresh_token": "ghr_collab"})
		case r.URL.Path == "/user":
			if failUserLookup {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 505, "login": "alice", "name": "Alice"})
		case r.URL.Path == "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "installations": []map[string]any{{"id": 1, "account": map[string]any{"login": "alice", "type": "User"}}}})
		case r.URL.Path == "/user/installations/1/repositories" || r.URL.Path == "/repos/alice/app":
			repoObj := map[string]any{"id": 77, "name": "app", "full_name": "alice/app", "private": true, "default_branch": "main", "owner": map[string]string{"login": "alice", "type": "User"}, "permissions": map[string]bool{"push": true}}
			if strings.HasPrefix(r.URL.Path, "/user/installations") {
				_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "repositories": []any{repoObj}})
			} else {
				_ = json.NewEncoder(w).Encode(repoObj)
			}
		case r.URL.Path == "/repos/alice/app/branches":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"name": "main", "protected": true, "commit": map[string]string{"sha": "head-main"}},
				{"name": "feat", "protected": false, "commit": map[string]string{"sha": "head-feat"}},
				{"name": "prot", "protected": true, "commit": map[string]string{"sha": "head-prot"}},
				{"name": "lc", "protected": false, "commit": map[string]string{"sha": "head-lc"}},
			})
		case r.URL.Path == "/repos/alice/app/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "head-main"}})
		case r.URL.Path == "/repos/alice/app/git/ref/heads/feat":
			sha := "head-feat"
			if commitCalls > 0 {
				sha = "head-reverted"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": sha}})
		case r.URL.Path == "/repos/alice/app/git/ref/heads/lc":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "head-lc"}})
		case r.URL.Path == "/repos/alice/app/git/trees/head-main":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "t-main", "tree": []map[string]any{{"path": "old.txt", "mode": "100644", "type": "blob", "sha": "b-old", "size": 5}}})
		case r.URL.Path == "/repos/alice/app/git/trees/head-feat":
			if failFeatTree {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "t-feat", "tree": []map[string]any{{"path": "renamed.txt", "mode": "100644", "type": "blob", "sha": "b-new", "size": 5}}})
		case r.URL.Path == "/repos/alice/app/git/trees/head-lc":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "t-lc", "tree": []map[string]any{
				{"path": "mawam-workspace.json", "mode": "100644", "type": "blob", "sha": "b-lc-man", "size": len(lcManifest)},
				{"path": "model.yaml", "mode": "100644", "type": "blob", "sha": "b-lc-mod", "size": len(lcModel)},
				{"path": "layout.json", "mode": "100644", "type": "blob", "sha": "b-lc-lay", "size": len(lcLayout)},
			}})
		case r.URL.Path == "/repos/alice/app/git/blobs/b-old":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("old\n"))})
		case r.URL.Path == "/repos/alice/app/git/blobs/b-new":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("new\n"))})
		case r.URL.Path == "/repos/alice/app/git/blobs/b-lc-man":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString(lcManifest)})
		case r.URL.Path == "/repos/alice/app/git/blobs/b-lc-mod":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString(lcModel)})
		case r.URL.Path == "/repos/alice/app/git/blobs/b-lc-lay":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString(lcLayout)})
		case r.URL.Path == "/repos/alice/app/commits/head-feat":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha": "head-feat", "commit": map[string]any{"message": "rename old to renamed", "author": map[string]string{"name": "alice", "date": "2026-12-26T10:00:00Z"}},
				"parents": []map[string]string{{"sha": "head-main"}},
				"files":   []map[string]any{{"filename": "renamed.txt", "status": "renamed"}},
			})
		case r.URL.Path == "/repos/alice/app/commits/head-merge":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha": "head-merge", "commit": map[string]any{"message": "merge"},
				"parents": []map[string]string{{"sha": "head-main"}, {"sha": "head-feat"}},
			})
		case r.URL.Path == "/repos/alice/app/pulls/1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"number": 1, "title": "PR", "state": "open", "user": map[string]string{"login": "alice"},
				"head": map[string]string{"ref": "feat", "sha": "head-feat"}, "base": map[string]string{"ref": "main"},
			})
		case r.URL.Path == "/repos/alice/app/pulls/2":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"number": 2, "title": "Bob PR", "state": "open", "user": map[string]string{"login": "bob"},
				"head": map[string]string{"ref": "feat", "sha": "head-feat"}, "base": map[string]string{"ref": "main"},
			})
		case r.URL.Path == "/repos/alice/app/pulls/2/reviews" && r.Method == http.MethodPost:
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 99, "state": "APPROVED"})
		case r.URL.Path == "/graphql":
			raw, _ := io.ReadAll(r.Body)
			bodyStr := string(raw)
			switch {
			case strings.Contains(bodyStr, "repository(owner:"):
				_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": map[string]string{"id": "R_77"}}})
			case strings.Contains(bodyStr, "updateRefs"):
				var gReq struct {
					Variables struct {
						Input struct {
							RefUpdates []struct {
								Name      string `json:"name"`
								BeforeOid string `json:"beforeOid"`
							} `json:"refUpdates"`
						} `json:"input"`
					} `json:"variables"`
				}
				_ = json.Unmarshal(raw, &gReq)
				upd := gReq.Variables.Input.RefUpdates[0]
				lastBeforeOid = upd.BeforeOid
				if upd.BeforeOid == "stale-sha" {
					_ = json.NewEncoder(w).Encode(map[string]any{"errors": []map[string]string{{"message": "beforeOid mismatch"}}})
					return
				}
				deletedBranch = upd.Name
				_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"updateRefs": map[string]string{"clientMutationId": "ok"}}})
			case strings.Contains(bodyStr, "createCommitOnBranch"):
				commitCalls++
				var cReq struct {
					Variables struct {
						Input struct {
							FileChanges struct {
								Additions []struct{ Path string } `json:"additions"`
								Deletions []struct{ Path string } `json:"deletions"`
							} `json:"fileChanges"`
						} `json:"input"`
					} `json:"variables"`
				}
				_ = json.Unmarshal(raw, &cReq)
				lastAdditions, lastDeletions = nil, nil
				for _, a := range cReq.Variables.Input.FileChanges.Additions {
					lastAdditions = append(lastAdditions, a.Path)
				}
				for _, d := range cReq.Variables.Input.FileChanges.Deletions {
					lastDeletions = append(lastDeletions, d.Path)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"createCommitOnBranch": map[string]any{"commit": map[string]any{"oid": "head-reverted"}}}})
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	cfg := config.GitHubConfig{ClientID: "Iv1.c", ClientSecret: "c-sec", CallbackURL: "http://localhost/cb"}
	provider := NewTestClient(cfg, ghSrv.URL, ghSrv.URL, nil)
	var key [32]byte
	copy(key[:], []byte("0123456789abcdef0123456789abcdef"))
	svc := NewService(cfg, provider, repo, projStore, srcSvc, dir, key)
	if _, err := svc.CompleteOAuth(ctx, "user-1", "code", "ver"); err != nil {
		t.Fatal(err)
	}

	// Import High-Code project at main (head-main)
	imp, err := svc.ImportRepository(ctx, "user-1", ImportRepoRequest{
		InstallationID: 1, Owner: "alice", Repo: "app", Branch: "main", AuthoringMode: "highcode", ProjectName: "HC",
	})
	if err != nil {
		t.Fatal(err)
	}
	pid := imp.Project.ID

	// 1. Atomic SwitchBranchAndSync negative tests: original branch, baseline, and source MUST remain unchanged!
	assertUnchanged := func(label string) {
		t.Helper()
		b, err := repo.GetGitHubBinding(ctx, pid)
		if err != nil || b.Branch != "main" || b.LastSyncedCommitSHA != "head-main" {
			t.Fatalf("%s: expected unchanged binding main@head-main, got %+v err=%v", label, b, err)
		}
		fc, err := srcSvc.ReadFile(ctx, pid, "old.txt", 0)
		if err != nil || fc.Content != "old\n" {
			t.Fatalf("%s: expected unchanged old.txt, got %+v err=%v", label, fc, err)
		}
	}

	// 1a. Stale target head rejected
	if _, err := svc.SwitchBranchAndSync(ctx, "user-1", pid, SwitchBranchAndSyncRequest{
		TargetBranch: "feat", ExpectedLocalRev: 1, ExpectedRemoteHead: "wrong-head",
	}); err == nil {
		t.Fatal("expected stale remote head to fail")
	}
	assertUnchanged("stale_head")

	// 1b. Provider fetch error BEFORE authorize leaves everything untouched
	failFeatTree = true
	authCalled := false
	if _, err := svc.SwitchBranchAndSync(ctx, "user-1", pid, SwitchBranchAndSyncRequest{
		TargetBranch: "feat", ExpectedLocalRev: 1, ExpectedRemoteHead: "head-feat",
		Authorize: func(AuthorizedTarget) error { authCalled = true; return nil },
	}); err == nil || authCalled {
		t.Fatalf("expected fetch failure before authorize, err=%v authCalled=%v", err, authCalled)
	}
	failFeatTree = false
	assertUnchanged("fetch_error")

	// 1c. Denied/revoked grant leaves everything untouched
	if _, err := svc.SwitchBranchAndSync(ctx, "user-1", pid, SwitchBranchAndSyncRequest{
		TargetBranch: "feat", ExpectedLocalRev: 1, ExpectedRemoteHead: "head-feat",
		Authorize: func(AuthorizedTarget) error { return errors.New("grant denied") },
	}); err == nil {
		t.Fatal("expected denied grant to fail")
	}
	assertUnchanged("denied_grant")

	// 1d. Successful atomic switch to feat -> rev 2, renamed.txt present, persists on re-read!
	sw, err := svc.SwitchBranchAndSync(ctx, "user-1", pid, SwitchBranchAndSyncRequest{
		TargetBranch: "feat", ExpectedLocalRev: 1, ExpectedRemoteHead: "head-feat",
	})
	if err != nil || !sw.Synchronized || sw.Branch != "feat" || sw.LocalRevision != 2 {
		t.Fatalf("unexpected switch result: %+v err=%v", sw, err)
	}
	if fc, err := srcSvc.ReadFile(ctx, pid, "renamed.txt", 0); err != nil || fc.Content != "new\n" {
		t.Fatalf("expected renamed.txt after switch, got %+v err=%v", fc, err)
	}

	// 2. RevertCommitSafe:
	// 2a. Non-head commit rejected
	if _, err := svc.RevertCommitSafe(ctx, "user-1", pid, "head-main", "head-feat", "rev", 2, true, nil); err == nil {
		t.Fatal("expected non-head revert to fail")
	}
	// 2b. Unconfirmed deletion rejected (reverting rename deletes renamed.txt & restores old.txt)
	if _, err := svc.RevertCommitSafe(ctx, "user-1", pid, "head-feat", "head-feat", "rev", 2, false, nil); err == nil {
		t.Fatal("expected unconfirmed deletion on revert to fail")
	}
	// 2c. Confirmed revert succeeds, restores old.txt, deletes renamed.txt, and reconciles local rev -> 3!
	revRes, err := svc.RevertCommitSafe(ctx, "user-1", pid, "head-feat", "head-feat", "revert rename", 2, true, nil)
	if err != nil || revRes.CommitSHA != "head-reverted" || revRes.LocalRevision != 3 {
		t.Fatalf("expected reconciled revert rev=3, got %+v err=%v", revRes, err)
	}
	if len(lastAdditions) != 1 || lastAdditions[0] != "old.txt" || len(lastDeletions) != 1 || lastDeletions[0] != "renamed.txt" {
		t.Fatalf("expected additions=[old.txt] deletions=[renamed.txt], got add=%v del=%v", lastAdditions, lastDeletions)
	}

	// 3. DeleteBranchSafe: protected branch blocked, atomic GraphQL updateRefs with beforeOid succeeds
	if err := svc.DeleteBranchSafe(ctx, "user-1", pid, "prot", "head-prot", nil); err == nil {
		t.Fatal("expected protected branch deletion to fail")
	}
	if err := svc.DeleteBranchSafe(ctx, "user-1", pid, "lc", "head-lc", nil); err != nil {
		t.Fatalf("expected atomic GraphQL branch deletion to succeed, got %v", err)
	}
	if deletedBranch != "lc" || lastBeforeOid != "head-lc" {
		t.Fatalf("expected GraphQL delete lc@head-lc, got branch=%q oid=%q", deletedBranch, lastBeforeOid)
	}

	// 4. ReviewLinkedPullRequest: self-approval blocked, failed identity lookup fails closed, stale PR head blocked
	if _, err := svc.ReviewLinkedPullRequest(ctx, "user-1", pid, 1, "APPROVE", "lgtm", "head-feat", nil); err == nil {
		t.Fatal("expected self-approval on PR #1 to fail")
	}
	failUserLookup = true
	if _, err := svc.ReviewLinkedPullRequest(ctx, "user-1", pid, 2, "APPROVE", "lgtm", "head-feat", nil); err == nil {
		t.Fatal("expected APPROVE to fail closed when user identity lookup fails")
	}
	failUserLookup = false
	if _, err := svc.ReviewLinkedPullRequest(ctx, "user-1", pid, 2, "APPROVE", "lgtm", "wrong-head", nil); err == nil {
		t.Fatal("expected stale PR head SHA to fail")
	}
	if revOut, err := svc.ReviewLinkedPullRequest(ctx, "user-1", pid, 2, "APPROVE", "lgtm", "head-feat", nil); err != nil || revOut.State != "APPROVED" {
		t.Fatalf("expected Bob PR #2 approval to succeed, got %+v err=%v", revOut, err)
	}

	// 5. Low-Code atomic SwitchBranchAndSync test
	lcImp, err := svc.ImportRepository(ctx, "user-1", ImportRepoRequest{
		InstallationID: 1, Owner: "alice", Repo: "app", Branch: "lc", AuthoringMode: "lowcode", ProjectName: "LC Branch",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SwitchBranchAndSync(ctx, "user-1", lcImp.Project.ID, SwitchBranchAndSyncRequest{
		TargetBranch: "feat", ExpectedLocalRev: 1, ExpectedRemoteHead: "head-feat",
	}); err == nil {
		t.Fatal("expected Low-Code switch to non-bundle branch feat to fail cleanly")
	}
	if b, _ := repo.GetGitHubBinding(ctx, lcImp.Project.ID); b.Branch != "lc" {
		t.Fatalf("expected Low-Code binding to remain lc after failed switch, got %q", b.Branch)
	}
}

func TestCollaborationFaultInjectionAndRecovery(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "fault.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(db) })
	_ = store.Migrate(db)
	repo := store.NewRepo(db)
	projStore, _ := store.NewFileProjectStore(dir)
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(dir, bus)

	commitCalls := 0
	truncateMainTree := false
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_fault", "expires_in": 28800, "refresh_token": "ghr_fault"})
		case r.URL.Path == "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 505, "login": "alice", "name": "Alice"})
		case r.URL.Path == "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "installations": []map[string]any{{"id": 1, "account": map[string]any{"login": "alice", "type": "User"}}}})
		case r.URL.Path == "/user/installations/1/repositories" || r.URL.Path == "/repos/alice/app":
			repoObj := map[string]any{"id": 77, "name": "app", "full_name": "alice/app", "private": true, "default_branch": "main", "owner": map[string]string{"login": "alice", "type": "User"}, "permissions": map[string]bool{"push": true}}
			if strings.HasPrefix(r.URL.Path, "/user/installations") {
				_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "repositories": []any{repoObj}})
			} else {
				_ = json.NewEncoder(w).Encode(repoObj)
			}
		case r.URL.Path == "/repos/alice/app/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "head-main"}})
		case r.URL.Path == "/repos/alice/app/git/ref/heads/feat":
			sha := "head-feat"
			if commitCalls > 0 {
				sha = "head-reverted"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": sha}})
		case r.URL.Path == "/repos/alice/app/git/trees/head-main":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "t-main", "truncated": truncateMainTree, "tree": []map[string]any{{"path": "old.txt", "mode": "100644", "type": "blob", "sha": "b-old", "size": 4}}})
		case r.URL.Path == "/repos/alice/app/git/trees/head-feat":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "t-feat", "tree": []map[string]any{{"path": "new.txt", "mode": "100644", "type": "blob", "sha": "b-new", "size": 4}}})
		case r.URL.Path == "/repos/alice/app/git/trees/head-reverted":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "t-rev", "tree": []map[string]any{{"path": "old.txt", "mode": "100644", "type": "blob", "sha": "b-old", "size": 4}}})
		case r.URL.Path == "/repos/alice/app/git/blobs/b-old":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("old\n"))})
		case r.URL.Path == "/repos/alice/app/git/blobs/b-new":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("new\n"))})
		case r.URL.Path == "/repos/alice/app/commits/head-feat":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha": "head-feat", "commit": map[string]any{"message": "feat"}, "parents": []map[string]string{{"sha": "head-main"}},
			})
		case r.URL.Path == "/graphql":
			commitCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"createCommitOnBranch": map[string]any{"commit": map[string]any{"oid": "head-reverted"}}}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	cfg := config.GitHubConfig{ClientID: "Iv1.f", ClientSecret: "f-sec", CallbackURL: "http://localhost/cb"}
	provider := NewTestClient(cfg, ghSrv.URL, ghSrv.URL, nil)
	var key [32]byte
	copy(key[:], []byte("0123456789abcdef0123456789abcdef"))
	svc := NewService(cfg, provider, repo, projStore, srcSvc, dir, key)
	if _, err := svc.CompleteOAuth(ctx, "user-1", "code", "ver"); err != nil {
		t.Fatal(err)
	}
	imp, err := svc.ImportRepository(ctx, "user-1", ImportRepoRequest{
		InstallationID: 1, Owner: "alice", Repo: "app", Branch: "main", AuthoringMode: "highcode", ProjectName: "Fault",
	})
	if err != nil {
		t.Fatal(err)
	}
	pid := imp.Project.ID

	// 1. Binding save failure with clean rollback -> original branch, baseline, and source unchanged!
	svc.testBeforeBindingSave = func() error { return errors.New("simulated db error") }
	if _, err := svc.SwitchBranchAndSync(ctx, "user-1", pid, SwitchBranchAndSyncRequest{
		TargetBranch: "feat", ExpectedLocalRev: 1, ExpectedRemoteHead: "head-feat",
	}); err == nil {
		t.Fatal("expected binding save failure")
	}
	svc.testBeforeBindingSave = nil
	if b, _ := repo.GetGitHubBinding(ctx, pid); b.Branch != "main" || b.LastSyncedCommitSHA != "head-main" {
		t.Fatalf("expected rolled-back binding main@head-main, got %+v", b)
	}
	if fc, err := srcSvc.ReadFile(ctx, pid, "old.txt", 0); err != nil || fc.Content != "old\n" {
		t.Fatalf("expected rolled-back old.txt, got %+v err=%v", fc, err)
	}

	// 2. Binding save failure + rollback failure -> durable journal blocks across restart!
	treeBefore, _ := srcSvc.Tree(ctx, pid)
	svc.testBeforeBindingSave = func() error { return errors.New("db down") }
	svc.testBeforeRollback = func() error { return errors.New("rollback io error") }
	_, err = svc.SwitchBranchAndSync(ctx, "user-1", pid, SwitchBranchAndSyncRequest{
		TargetBranch: "feat", ExpectedLocalRev: treeBefore.Revision, ExpectedRemoteHead: "head-feat",
	})
	var pe *ProviderError
	if !errors.As(err, &pe) || pe.Code != "github_sync_recovery_required" {
		t.Fatalf("expected github_sync_recovery_required, got %v", err)
	}
	svc.testBeforeBindingSave = nil
	svc.testBeforeRollback = nil

	// Simulate restart with fresh Service instance: ProjectStatus reports recovery_required & mutations fail closed!
	svcRestart := NewService(cfg, provider, repo, projStore, srcSvc, dir, key)
	if st, sErr := svcRestart.ProjectStatus(ctx, "user-1", pid); sErr != nil || st.SyncState != "recovery_required" {
		t.Fatalf("expected recovery_required status after restart, got %+v err=%v", st, sErr)
	}
	if _, err := svcRestart.SwitchBranchAndSync(ctx, "user-1", pid, SwitchBranchAndSyncRequest{
		TargetBranch: "feat", ExpectedLocalRev: treeBefore.Revision + 1, ExpectedRemoteHead: "head-feat",
	}); !errors.As(err, &pe) || pe.Code != "github_sync_recovery_required" {
		t.Fatalf("expected fail-closed after restart, got %v", err)
	}
	_ = svcRestart.clearSyncJournal(pid)

	// 3. Interrupted apply / restart (applying_local on disk) -> fails closed!
	if err := svcRestart.writeSyncJournal(pid, syncOpJournal{Op: "switch_branch", Phase: "applying_local", OriginalBranch: "main", TargetBranch: "feat"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svcRestart.SwitchBranchAndSync(ctx, "user-1", pid, SwitchBranchAndSyncRequest{
		TargetBranch: "feat", ExpectedLocalRev: treeBefore.Revision + 1, ExpectedRemoteHead: "head-feat",
	}); !errors.As(err, &pe) || pe.Code != "github_sync_recovery_required" {
		t.Fatalf("expected interrupted apply journal to fail closed, got %v", err)
	}
	_ = svcRestart.clearSyncJournal(pid)

	// Restore workspace to main@head-main baseline and switch cleanly to feat so we can test RevertCommitSafe fault injection.
	treeNow, _ := srcSvc.Tree(ctx, pid)
	if _, err := srcSvc.Revert(ctx, pid, 1, treeNow.Revision, "user-1", "test", "restore baseline"); err != nil {
		t.Fatal(err)
	}
	treeNow, _ = srcSvc.Tree(ctx, pid)
	swOK, err := svcRestart.SwitchBranchAndSync(ctx, "user-1", pid, SwitchBranchAndSyncRequest{
		TargetBranch: "feat", ExpectedLocalRev: treeNow.Revision, ExpectedRemoteHead: "head-feat",
	})
	if err != nil {
		t.Fatalf("clean switch to feat failed: %v", err)
	}

	// 4. Incomplete snapshot rejected BEFORE remote commit!
	truncateMainTree = true
	if _, err := svcRestart.RevertCommitSafe(ctx, "user-1", pid, "head-feat", "head-feat", "rev", swOK.LocalRevision, true, nil); err == nil || commitCalls != 0 {
		t.Fatalf("expected truncated snapshot to reject before remote commit, err=%v calls=%d", err, commitCalls)
	}
	truncateMainTree = false

	// 5. Remote revert succeeds + local apply fails -> durable journal reports head-reverted -> ReconcilePendingRevert finishes with 0 duplicate remote commits!
	svcRestart.testBeforeRevertLocalApply = func() error { return errors.New("disk full") }
	_, err = svcRestart.RevertCommitSafe(ctx, "user-1", pid, "head-feat", "head-feat", "rev", swOK.LocalRevision, true, nil)
	if !errors.As(err, &pe) || pe.Code != "github_revert_recovery_required" || !strings.Contains(pe.Message, "head-reverted") {
		t.Fatalf("expected github_revert_recovery_required mentioning head-reverted, got %v", err)
	}
	svcRestart.testBeforeRevertLocalApply = nil
	if commitCalls != 1 {
		t.Fatalf("expected 1 remote commit, got %d", commitCalls)
	}

	// Subsequent mutations fail closed until reconciled.
	if _, err := svcRestart.RevertCommitSafe(ctx, "user-1", pid, "head-feat", "head-feat", "retry", swOK.LocalRevision, true, nil); !errors.As(err, &pe) || pe.Code != "github_sync_recovery_required" {
		t.Fatalf("expected fail-closed while revert recovery pending, got %v", err)
	}

	// ReconcilePendingRevert completes local & binding state with ZERO duplicate remote commits!
	recRes, err := svcRestart.ReconcilePendingRevert(ctx, "user-1", pid)
	if err != nil || recRes.CommitSHA != "head-reverted" || commitCalls != 1 {
		t.Fatalf("expected ReconcilePendingRevert with 0 duplicate commits, got res=%+v err=%v calls=%d", recRes, err, commitCalls)
	}
	if b, _ := repo.GetGitHubBinding(ctx, pid); b.LastSyncedCommitSHA != "head-reverted" {
		t.Fatalf("expected binding synced to head-reverted, got %+v", b)
	}
	if fc, err := srcSvc.ReadFile(ctx, pid, "old.txt", 0); err != nil || fc.Content != "old\n" {
		t.Fatalf("expected old.txt restored after reconcile, got %+v err=%v", fc, err)
	}
}

func TestCollaborationWriteAheadAndAlternateMutationsBlocked(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "wal.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(db) })
	_ = store.Migrate(db)
	repo := store.NewRepo(db)
	projStore, _ := store.NewFileProjectStore(dir)
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(dir, bus)

	failGraphQL := false
	remoteHead := "head-feat"
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_wal", "expires_in": 28800, "refresh_token": "ghr_wal"})
		case r.URL.Path == "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 505, "login": "alice", "name": "Alice"})
		case r.URL.Path == "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "installations": []map[string]any{{"id": 1, "account": map[string]any{"login": "alice", "type": "User"}}}})
		case r.URL.Path == "/user/installations/1/repositories" || r.URL.Path == "/repos/alice/app":
			repoObj := map[string]any{"id": 77, "name": "app", "full_name": "alice/app", "private": true, "default_branch": "main", "owner": map[string]string{"login": "alice", "type": "User"}, "permissions": map[string]bool{"push": true}}
			if strings.HasPrefix(r.URL.Path, "/user/installations") {
				_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "repositories": []any{repoObj}})
			} else {
				_ = json.NewEncoder(w).Encode(repoObj)
			}
		case r.URL.Path == "/repos/alice/app/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "head-main"}})
		case r.URL.Path == "/repos/alice/app/git/ref/heads/feat":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": remoteHead}})
		case r.URL.Path == "/repos/alice/app/git/trees/head-main":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "t-main", "tree": []map[string]any{{"path": "old.txt", "mode": "100644", "type": "blob", "sha": "b-old", "size": 4}}})
		case r.URL.Path == "/repos/alice/app/git/trees/head-feat":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "t-feat", "tree": []map[string]any{{"path": "new.txt", "mode": "100644", "type": "blob", "sha": "b-new", "size": 4}}})
		case r.URL.Path == "/repos/alice/app/git/trees/head-other":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "t-oth", "tree": []map[string]any{{"path": "other.txt", "mode": "100644", "type": "blob", "sha": "b-new", "size": 4}}})
		case r.URL.Path == "/repos/alice/app/git/blobs/b-old":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("old\n"))})
		case r.URL.Path == "/repos/alice/app/git/blobs/b-new":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("new\n"))})
		case r.URL.Path == "/repos/alice/app/commits/head-feat":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "head-feat", "commit": map[string]any{"message": "feat"}, "parents": []map[string]string{{"sha": "head-main"}}})
		case r.URL.Path == "/graphql":
			if failGraphQL {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"createCommitOnBranch": map[string]any{"commit": map[string]any{"oid": "head-main"}}}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	cfg := config.GitHubConfig{ClientID: "Iv1.w", ClientSecret: "w-sec", CallbackURL: "http://localhost/cb"}
	provider := NewTestClient(cfg, ghSrv.URL, ghSrv.URL, nil)
	var key [32]byte
	copy(key[:], []byte("0123456789abcdef0123456789abcdef"))
	svc := NewService(cfg, provider, repo, projStore, srcSvc, dir, key)
	if _, err := svc.CompleteOAuth(ctx, "user-1", "code", "ver"); err != nil {
		t.Fatal(err)
	}
	imp, err := svc.ImportRepository(ctx, "user-1", ImportRepoRequest{
		InstallationID: 1, Owner: "alice", Repo: "app", Branch: "feat", AuthoringMode: "highcode", ProjectName: "WAL",
	})
	if err != nil {
		t.Fatal(err)
	}
	pid := imp.Project.ID

	// 1. Ambiguous remote error on RevertCommitSafe persists write-ahead remote_pending journal outside project source dir!
	failGraphQL = true
	_, err = svc.RevertCommitSafe(ctx, "user-1", pid, "head-feat", "head-feat", "rev", 1, true, nil)
	var pe *ProviderError
	if !errors.As(err, &pe) || pe.Code != "github_revert_recovery_required" {
		t.Fatalf("expected github_revert_recovery_required, got %v", err)
	}
	failGraphQL = false
	if _, statErr := os.Stat(svc.syncJournalPath(pid)); statErr != nil {
		t.Fatalf("expected server-owned journal at %s: %v", svc.syncJournalPath(pid), statErr)
	}

	// 2. ALL alternate GitHub mutation paths MUST fail closed while journal is unresolved!
	if _, err := svc.Pull(ctx, "user-1", pid, PullRequestParams{ExpectedLocalRev: 1, ExpectedRemoteHead: "head-feat", ExpectedRepoID: 77}); !errors.As(err, &pe) || pe.Code != "github_sync_recovery_required" {
		t.Fatalf("expected Pull blocked, got %v", err)
	}
	if _, err := svc.StagePaths(ctx, "user-1", pid, StageRequest{Paths: []string{"new.txt"}, ExpectedLocalRev: 1, ExpectedRepoID: 77, ExpectedBranch: "feat"}); !errors.As(err, &pe) || pe.Code != "github_sync_recovery_required" {
		t.Fatalf("expected StagePaths blocked, got %v", err)
	}
	if _, err := svc.CommitAndPush(ctx, "user-1", pid, CommitPushRequest{Message: "m", ExpectedLocalRev: 1, ExpectedRemoteHead: "head-feat"}); !errors.As(err, &pe) || pe.Code != "github_sync_recovery_required" {
		t.Fatalf("expected CommitAndPush blocked, got %v", err)
	}
	if _, err := svc.SwitchBranchPinned(ctx, "user-1", pid, "main", 77, false, false); !errors.As(err, &pe) || pe.Code != "github_sync_recovery_required" {
		t.Fatalf("expected SwitchBranchPinned blocked, got %v", err)
	}
	if err := svc.UnlinkProject(ctx, "user-1", pid); !errors.As(err, &pe) || pe.Code != "github_sync_recovery_required" {
		t.Fatalf("expected UnlinkProject blocked, got %v", err)
	}

	// 3. Ambiguous remote_pending MUST stay blocked without explicit confirmResolution, and mismatched digest stays blocked!
	if _, err := svc.ReconcileSyncJournal(ctx, "user-1", pid, ReconcileSyncRequest{Confirm: true}); !errors.As(err, &pe) || pe.Code != "github_sync_recovery_ambiguous" {
		t.Fatalf("expected github_sync_recovery_ambiguous without confirmResolution, got %v", err)
	}
	remoteHead = "head-other"
	if _, err := svc.ReconcileSyncJournal(ctx, "user-1", pid, ReconcileSyncRequest{
		Confirm: true, ConfirmResolution: "confirm_remote_applied", ExpectedRemoteHead: "head-other",
	}); !errors.As(err, &pe) || pe.Code != "github_sync_recovery_ambiguous" {
		t.Fatalf("expected github_sync_recovery_ambiguous for mismatched remote snapshot, got %v", err)
	}
	remoteHead = "head-feat"

	// 4. Changed local revision / human draft repair during pending recovery MUST NOT be overwritten!
	if _, err := srcSvc.ApplyChangeset(ctx, pid, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "human draft repair", Author: "user-1", Source: "human",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "new.txt", Content: "draft\n"}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReconcileSyncJournal(ctx, "user-1", pid, ReconcileSyncRequest{
		Confirm: true, ConfirmResolution: "confirm_remote_not_applied", ExpectedRemoteHead: "head-feat",
	}); !errors.As(err, &pe) || pe.Code != "github_sync_recovery_local_diverged" {
		t.Fatalf("expected github_sync_recovery_local_diverged preserving human draft, got %v", err)
	}
	if fc, err := srcSvc.ReadFile(ctx, pid, "new.txt", 0); err != nil || fc.Content != "draft\n" {
		t.Fatalf("human draft edit was overwritten: %+v err=%v", fc, err)
	}

	// 5. Corrupt journal MUST surface recovery_required in ProjectStatus (never hidden)!
	if err := os.WriteFile(svc.syncJournalPath(pid), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if st, sErr := svc.ProjectStatus(ctx, "user-1", pid); sErr != nil || st.SyncState != "recovery_required" {
		t.Fatalf("expected corrupt journal to surface recovery_required, got %+v err=%v", st, sErr)
	}
}
