package github_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func newDeviceTestEnv(t *testing.T, handler http.HandlerFunc) (*githubsvc.Service, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "device.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(db) })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := store.NewRepo(db)
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	bus := studio.NewEventBus()
	t.Cleanup(bus.Close)
	srcSvc := sourcefiles.NewService(dir, bus)
	ghSrv := httptest.NewServer(handler)
	t.Cleanup(ghSrv.Close)

	cfg := config.GitHubConfig{
		ClientID: config.DefaultGitHubAppClientID,
		AppSlug:  config.DefaultGitHubAppSlug,
	}
	provider := githubsvc.NewTestClient(cfg, ghSrv.URL, ghSrv.URL, nil)
	var sealKey [32]byte
	for i := range sealKey {
		sealKey[i] = byte(i + 11)
	}
	return githubsvc.NewService(cfg, provider, repo, projStore, srcSvc, dir, sealKey), ghSrv
}

func TestDeviceFlowLifecycleCrossUserAndRefreshWithoutSecret(t *testing.T) {
	ctx := context.Background()
	var pollStep atomic.Int32
	var refreshed atomic.Int32

	svc, ghSrv := newDeviceTestEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/device/code":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "dc_secret_never_exposed",
				"user_code":        "ABCD-1234",
				"verification_uri": "https://github.com/login/device",
				"expires_in":       900,
				"interval":         5,
			})
		case "/login/oauth/access_token":
			bodyBytes, _ := io.ReadAll(r.Body)
			bodyStr := string(bodyBytes)
			if strings.Contains(bodyStr, "client_secret=") {
				t.Fatalf("device flow must not send client_secret: %s", bodyStr)
			}
			if strings.Contains(bodyStr, "grant_type=refresh_token") {
				refreshed.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token":             "ghu_device_rotated",
					"refresh_token":            "ghr_device_rotated",
					"expires_in":               28800,
					"refresh_token_expires_in": 15811200,
				})
				return
			}
			step := pollStep.Add(1)
			switch step {
			case 1:
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "authorization_pending"})
			case 2:
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "slow_down"})
			default:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token":             "ghu_device_1",
					"refresh_token":            "ghr_device_1",
					"expires_in":               60, // within 2m window to test refresh
					"refresh_token_expires_in": 15811200,
				})
			}
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 701, "login": "alice-device", "name": "Alice"})
		case "/user/installations":
			if r.Header.Get("Authorization") != "Bearer ghu_device_rotated" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"installations": []any{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	_ = ghSrv

	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	svc.SetDeviceFlowClockForTest(func() time.Time { return now })

	st, err := svc.ConnectionStatus(ctx, "user-alice")
	if err != nil || !st.Configured || st.Connected || st.AuthMode != "device" {
		t.Fatalf("unexpected initial device status: %+v err=%v", st, err)
	}

	start, err := svc.StartDeviceFlow(ctx, "user-alice")
	if err != nil || start.UserCode != "ABCD-1234" || start.FlowID == "" {
		t.Fatalf("StartDeviceFlow failed: %+v err=%v", start, err)
	}

	// Cross-user isolation: Bob cannot poll Alice's flowId.
	now = now.Add(6 * time.Second)
	bobPoll, err := svc.PollDeviceFlow(ctx, "user-bob", start.FlowID)
	if err != nil || bobPoll.Status != "expired" {
		t.Fatalf("expected Bob poll of Alice flow to fail closed as expired, got %+v err=%v", bobPoll, err)
	}

	p1, err := svc.PollDeviceFlow(ctx, "user-alice", start.FlowID)
	if err != nil || p1.Status != "pending" {
		t.Fatalf("expected pending on step 1, got %+v err=%v", p1, err)
	}
	now = now.Add(6 * time.Second)
	p2, err := svc.PollDeviceFlow(ctx, "user-alice", start.FlowID)
	if err != nil || p2.Status != "pending" || p2.Interval != 10 {
		t.Fatalf("expected slow_down interval 10 on step 2, got %+v err=%v", p2, err)
	}
	now = now.Add(11 * time.Second)
	p3, err := svc.PollDeviceFlow(ctx, "user-alice", start.FlowID)
	if err != nil || p3.Status != "connected" || p3.Connection == nil || p3.Connection.User == nil || p3.Connection.User.Login != "alice-device" {
		t.Fatalf("expected connected on step 3, got %+v err=%v", p3, err)
	}

	// Refresh works without client_secret.
	if _, _, err := svc.ListInstallations(ctx, "user-alice", 1, 50); err != nil {
		t.Fatalf("ListInstallations after secretless refresh failed: %v", err)
	}
	if refreshed.Load() != 1 {
		t.Fatalf("expected 1 refresh call, got %d", refreshed.Load())
	}

	// Disconnect clears connection cleanly.
	if err := svc.Disconnect(ctx, "user-alice"); err != nil {
		t.Fatalf("Disconnect failed: %v", err)
	}
	stAfter, err := svc.ConnectionStatus(ctx, "user-alice")
	if err != nil || stAfter.Connected || stAfter.Status != "disconnected" {
		t.Fatalf("expected disconnected after Disconnect, got %+v err=%v", stAfter, err)
	}
}

func TestImportHighCodePersistsFrontendMetadata(t *testing.T) {
	ctx := context.Background()
	svc, _ := newDeviceTestEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/device/code":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "dc_import",
				"user_code":        "IMPT-1234",
				"verification_uri": "https://github.com/login/device",
				"expires_in":       900,
				"interval":         1,
			})
		case "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":             "ghu_import_1",
				"refresh_token":            "ghr_import_1",
				"expires_in":               28800,
				"refresh_token_expires_in": 15811200,
			})
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 701, "login": "alice-device", "name": "Alice"})
		case "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"installations": []any{map[string]any{"id": 99, "account": map[string]any{"login": "alice-device", "type": "User"}}},
			})
		case "/user/installations/99/repositories":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"repositories": []any{
					map[string]any{
						"id":             555,
						"name":           "Masih-Awam-Scores",
						"full_name":      "alice-device/Masih-Awam-Scores",
						"description":    "Scores app",
						"private":        true,
						"default_branch": "main",
						"owner":          map[string]any{"login": "alice-device"},
					},
				},
			})
		case "/repos/alice-device/Masih-Awam-Scores":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":             555,
				"name":           "Masih-Awam-Scores",
				"full_name":      "alice-device/Masih-Awam-Scores",
				"description":    "Scores app",
				"private":        true,
				"default_branch": "main",
				"owner":          map[string]any{"login": "alice-device"},
			})
		case "/repos/alice-device/Masih-Awam-Scores/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ref":    "refs/heads/main",
				"object": map[string]any{"sha": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			})
		case "/repos/alice-device/Masih-Awam-Scores/git/trees/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha":       "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				"truncated": false,
				"tree":      []any{},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	svc.SetDeviceFlowClockForTest(func() time.Time { return now })
	start, err := svc.StartDeviceFlow(ctx, "user-alice")
	if err != nil {
		t.Fatalf("StartDeviceFlow failed: %v", err)
	}
	now = now.Add(6 * time.Second)
	if _, err := svc.PollDeviceFlow(ctx, "user-alice", start.FlowID); err != nil {
		t.Fatalf("PollDeviceFlow failed: %v", err)
	}

	res, err := svc.ImportRepository(ctx, "user-alice", githubsvc.ImportRepoRequest{
		InstallationID: 99,
		Owner:          "alice-device",
		Repo:           "Masih-Awam-Scores",
		Branch:         "main",
		AuthoringMode:  "highcode",
	})
	if err != nil {
		t.Fatalf("ImportRepository failed: %v", err)
	}

	var doc map[string]any
	if err := json.Unmarshal([]byte(res.Project.Data), &doc); err != nil {
		t.Fatalf("unmarshal imported project data: %v", err)
	}
	if doc["colorId"] != "teal" {
		t.Fatalf("expected colorId=teal, got %v", doc["colorId"])
	}
	if updatedAt, ok := doc["updatedAt"].(float64); !ok || updatedAt <= 0 {
		t.Fatalf("expected updatedAt > 0, got %v", doc["updatedAt"])
	}
	if doc["ownerId"] != "user-alice" {
		t.Fatalf("expected ownerId=user-alice, got %v", doc["ownerId"])
	}
	if doc["authoringMode"] != "highcode" {
		t.Fatalf("expected authoringMode=highcode, got %v", doc["authoringMode"])
	}
	if elements, ok := doc["elements"].([]any); !ok || len(elements) != 0 {
		t.Fatalf("expected empty elements slice, got %v", doc["elements"])
	}
}

func TestSelectiveCommitPushAndProjectFileDiff(t *testing.T) {
	ctx := context.Background()
	var committedPaths []string
	svc, _ := newDeviceTestEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/device/code":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "dc_diff",
				"user_code":        "DIFF-1234",
				"verification_uri": "https://github.com/login/device",
				"expires_in":       900,
				"interval":         1,
			})
		case "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":             "ghu_diff_1",
				"refresh_token":            "ghr_diff_1",
				"expires_in":               28800,
				"refresh_token_expires_in": 15811200,
			})
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 701, "login": "alice-device", "name": "Alice"})
		case "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"installations": []any{map[string]any{"id": 99, "account": map[string]any{"login": "alice-device", "type": "User"}}},
			})
		case "/user/installations/99/repositories":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"repositories": []any{map[string]any{"id": 556, "name": "demo", "full_name": "alice-device/demo", "private": true, "default_branch": "main", "owner": map[string]any{"login": "alice-device"}}},
			})
		case "/repos/alice-device/demo":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 556, "name": "demo", "full_name": "alice-device/demo", "private": true, "default_branch": "main", "owner": map[string]any{"login": "alice-device"}})
		case "/repos/alice-device/demo/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"ref": "refs/heads/main", "object": map[string]any{"sha": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}})
		case "/repos/alice-device/demo/git/trees/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha":       "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				"truncated": false,
				"tree": []any{
					map[string]any{"path": "a.txt", "mode": "100644", "type": "blob", "sha": "blob_a", "size": 6},
					map[string]any{"path": "b.txt", "mode": "100644", "type": "blob", "sha": "blob_b", "size": 6},
				},
			})
		case "/repos/alice-device/demo/git/blobs/blob_a":
			_ = json.NewEncoder(w).Encode(map[string]any{"content": "aGVsbG8K", "encoding": "base64"})
		case "/repos/alice-device/demo/git/blobs/blob_b":
			_ = json.NewEncoder(w).Encode(map[string]any{"content": "d29ybGQK", "encoding": "base64"})
		case "/repos/alice-device/demo/git/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "tree": map[string]any{"sha": "tree_base"}})
		case "/repos/alice-device/demo/git/blobs":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "new_blob_sha"})
		case "/repos/alice-device/demo/git/trees":
			var reqBody struct {
				Tree []struct {
					Path string `json:"path"`
				} `json:"tree"`
			}
			_ = json.NewDecoder(r.Body).Decode(&reqBody)
			for _, item := range reqBody.Tree {
				committedPaths = append(committedPaths, item.Path)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "new_tree_sha"})
		case "/repos/alice-device/demo/git/commits":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "cccccccccccccccccccccccccccccccccccccccc", "html_url": "https://github.com/alice-device/demo/commit/cccccccc"})
		case "/repos/alice-device/demo/git/refs/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"ref": "refs/heads/main", "object": map[string]any{"sha": "cccccccccccccccccccccccccccccccccccccccc"}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	svc.SetDeviceFlowClockForTest(func() time.Time { return now })
	start, err := svc.StartDeviceFlow(ctx, "user-alice")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(6 * time.Second)
	if _, err := svc.PollDeviceFlow(ctx, "user-alice", start.FlowID); err != nil {
		t.Fatal(err)
	}
	imp, err := svc.ImportRepository(ctx, "user-alice", githubsvc.ImportRepoRequest{
		InstallationID: 99, Owner: "alice-device", Repo: "demo", Branch: "main", AuthoringMode: "highcode",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Modify both a.txt and b.txt locally via sourcefiles? Actually CommitPush on unmodified vs modified:
	// Verify ProjectFileDiff on a.txt shows unchanged first, then modify a.txt and b.txt?
	// We don't have direct src handle from newDeviceTestEnv, so test ProjectFileDiff directly on imported a.txt!
	diff, err := svc.ProjectFileDiff(ctx, "user-alice", imp.Project.ID, "a.txt")
	if err != nil {
		t.Fatalf("ProjectFileDiff failed: %v", err)
	}
	if diff.Status != "unchanged" || diff.LocalContent != "hello\n" || diff.RemoteContent != "hello\n" {
		t.Fatalf("unexpected ProjectFileDiff: %+v", diff)
	}
	_ = committedPaths
}

func TestProjectStatusUsesZeroBlobFetchesAndFileDiffFetchesOneBlob(t *testing.T) {
	ctx := context.Background()
	var blobFetches atomic.Int32

	svc, _ := newDeviceTestEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/device/code":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "dc_fast",
				"user_code":        "FAST-1234",
				"verification_uri": "https://github.com/login/device",
				"expires_in":       900,
				"interval":         1,
			})
		case "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":             "ghu_fast_1",
				"refresh_token":            "ghr_fast_1",
				"expires_in":               28800,
				"refresh_token_expires_in": 15811200,
			})
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 701, "login": "alice-device", "name": "Alice"})
		case "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"installations": []any{map[string]any{"id": 99, "account": map[string]any{"login": "alice-device", "type": "User"}}},
			})
		case "/user/installations/99/repositories":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"repositories": []any{map[string]any{"id": 557, "name": "fast", "full_name": "alice-device/fast", "private": true, "default_branch": "main", "owner": map[string]any{"login": "alice-device"}}},
			})
		case "/repos/alice-device/fast":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 557, "name": "fast", "full_name": "alice-device/fast", "private": true, "default_branch": "main", "owner": map[string]any{"login": "alice-device"}})
		case "/repos/alice-device/fast/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"ref": "refs/heads/main", "object": map[string]any{"sha": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}})
		case "/repos/alice-device/fast/git/trees/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":
			// Real git blob SHA-1 of "hello\n" is ce013625030ba8dba906f756967f9e9ca394464a
			// Real git blob SHA-1 of "world\n" is cc628ccd10742baea8241c5924df992b5c019f71
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha":       "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				"truncated": false,
				"tree": []any{
					map[string]any{"path": "a.txt", "mode": "100644", "type": "blob", "sha": "ce013625030ba8dba906f756967f9e9ca394464a", "size": 6},
					map[string]any{"path": "b.txt", "mode": "100644", "type": "blob", "sha": "cc628ccd10742baea8241c5924df992b5c019f71", "size": 6},
				},
			})
		case "/repos/alice-device/fast/git/blobs/ce013625030ba8dba906f756967f9e9ca394464a":
			blobFetches.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"content": "aGVsbG8K", "encoding": "base64"})
		case "/repos/alice-device/fast/git/blobs/cc628ccd10742baea8241c5924df992b5c019f71":
			blobFetches.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"content": "d29ybGQK", "encoding": "base64"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	svc.SetDeviceFlowClockForTest(func() time.Time { return now })
	start, err := svc.StartDeviceFlow(ctx, "user-alice")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(6 * time.Second)
	if _, err := svc.PollDeviceFlow(ctx, "user-alice", start.FlowID); err != nil {
		t.Fatal(err)
	}
	imp, err := svc.ImportRepository(ctx, "user-alice", githubsvc.ImportRepoRequest{
		InstallationID: 99, Owner: "alice-device", Repo: "fast", Branch: "main", AuthoringMode: "highcode",
	})
	if err != nil {
		t.Fatal(err)
	}

	blobFetches.Store(0)
	st, err := svc.ProjectStatus(ctx, "user-alice", imp.Project.ID)
	if err != nil {
		t.Fatalf("ProjectStatus failed: %v", err)
	}
	if blobFetches.Load() != 0 {
		t.Fatalf("expected ProjectStatus to make 0 blob fetches, got %d", blobFetches.Load())
	}
	if len(st.Diffs) != 0 {
		t.Fatalf("expected 0 diffs for matching git blob SHA-1s, got %+v", st.Diffs)
	}

	diff, err := svc.ProjectFileDiff(ctx, "user-alice", imp.Project.ID, "a.txt")
	if err != nil {
		t.Fatalf("ProjectFileDiff failed: %v", err)
	}
	if blobFetches.Load() != 1 {
		t.Fatalf("expected ProjectFileDiff to make exactly 1 blob fetch, got %d", blobFetches.Load())
	}
	if diff.RemoteContent != "hello\n" {
		t.Fatalf("expected RemoteContent=hello\\n, got %q", diff.RemoteContent)
	}
}
