package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

type fakeIssueRecord struct {
	number      int
	title       string
	body        string
	state       string
	stateReason string
	author      string
	labels      []string
	assignees   []string
	isPR        bool
	comments    []IssueComment
}

type mockIssueAPIServer struct {
	mu           sync.Mutex
	srv          *httptest.Server
	issues       map[int]*fakeIssueRecord
	nextIssueNum int
	nextComment  int64
	createCalls  int
	forceStatus  int
}

func newMockIssueAPIServer(t *testing.T) *mockIssueAPIServer {
	t.Helper()
	m := &mockIssueAPIServer{
		issues:       map[int]*fakeIssueRecord{},
		nextIssueNum: 100,
		nextComment:  500,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/user/installations/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"total_count": 1,
			"repositories": []map[string]any{{
				"id": 42, "name": "demo", "full_name": "alice/demo", "default_branch": "main",
				"owner":       map[string]any{"login": "alice", "type": "User"},
				"permissions": map[string]any{"push": true, "admin": false},
			}},
		})
	})
	mux.HandleFunc("/repos/alice/demo", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": 42, "name": "demo", "full_name": "alice/demo", "default_branch": "main",
			"owner":       map[string]any{"login": "alice", "type": "User"},
			"permissions": map[string]any{"push": true, "admin": false},
		})
	})
	mux.HandleFunc("/repos/alice/demo/branches/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"name": "main", "commit": map[string]any{"sha": "sha-main-1"}})
	})
	mux.HandleFunc("/repos/alice/demo/issues", m.handleIssuesRoot)
	mux.HandleFunc("/repos/alice/demo/issues/", m.handleIssuesSub)
	m.srv = httptest.NewServer(mux)
	t.Cleanup(m.srv.Close)
	return m
}

func (m *mockIssueAPIServer) writeIssueJSON(w http.ResponseWriter, it *fakeIssueRecord, status int) {
	labels := make([]map[string]any, 0, len(it.labels))
	for _, l := range it.labels {
		labels = append(labels, map[string]any{"name": l})
	}
	assignees := make([]map[string]any, 0, len(it.assignees))
	for _, a := range it.assignees {
		assignees = append(assignees, map[string]any{"login": a})
	}
	payload := map[string]any{
		"number":       it.number,
		"title":        it.title,
		"body":         it.body,
		"state":        it.state,
		"state_reason": it.stateReason,
		"comments":     len(it.comments),
		"html_url":     fmt.Sprintf("https://github.com/alice/demo/issues/%d", it.number),
		"user":         map[string]any{"login": it.author},
		"labels":       labels,
		"assignees":    assignees,
	}
	if it.isPR {
		payload["pull_request"] = map[string]any{"url": "https://api.github.com/repos/alice/demo/pulls/1"}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (m *mockIssueAPIServer) handleIssuesRoot(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.forceStatus > 0 {
		w.WriteHeader(m.forceStatus)
		_, _ = w.Write([]byte(`{"message":"forced error"}`))
		return
	}
	if r.Method == http.MethodPost {
		m.createCalls++
		var body struct {
			Title     string   `json:"title"`
			Body      string   `json:"body"`
			Labels    []string `json:"labels"`
			Assignees []string `json:"assignees"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		m.nextIssueNum++
		it := &fakeIssueRecord{
			number: m.nextIssueNum, title: body.Title, body: body.Body, state: "open",
			author: "alice", labels: body.Labels, assignees: body.Assignees,
		}
		m.issues[it.number] = it
		m.writeIssueJSON(w, it, http.StatusCreated)
		return
	}
	w.WriteHeader(http.StatusMethodNotAllowed)
}

func (m *mockIssueAPIServer) handleIssuesSub(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.forceStatus > 0 {
		if m.forceStatus == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "60")
		}
		w.WriteHeader(m.forceStatus)
		_, _ = w.Write([]byte(`{"message":"forced provider failure"}`))
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/repos/alice/demo/issues/")
	if strings.HasPrefix(rest, "comments/") && r.Method == http.MethodPatch {
		cid, _ := strconv.ParseInt(strings.TrimPrefix(rest, "comments/"), 10, 64)
		var body struct {
			Body string `json:"body"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, it := range m.issues {
			for i := range it.comments {
				if it.comments[i].ID == cid {
					it.comments[i].Body = body.Body
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(map[string]any{
						"id": it.comments[i].ID, "body": it.comments[i].Body,
						"html_url": it.comments[i].HTMLURL, "created_at": it.comments[i].CreatedAt,
						"user": map[string]any{"login": it.comments[i].Author},
					})
					return
				}
			}
		}
		w.WriteHeader(http.StatusNotFound)
		return
	}

	parts := strings.Split(rest, "/")
	num, _ := strconv.Atoi(parts[0])
	it, ok := m.issues[num]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
		return
	}

	if len(parts) == 2 && parts[1] == "comments" {
		if r.Method == http.MethodPost {
			var body struct {
				Body string `json:"body"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			m.nextComment++
			cm := IssueComment{
				ID: m.nextComment, Author: "alice", Body: body.Body,
				HTMLURL:   fmt.Sprintf("https://github.com/alice/demo/issues/%d#issuecomment-%d", num, m.nextComment),
				CreatedAt: "2026-12-27T00:00:00Z",
			}
			it.comments = append(it.comments, cm)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": cm.ID, "body": cm.Body, "html_url": cm.HTMLURL, "created_at": cm.CreatedAt,
				"user": map[string]any{"login": cm.Author},
			})
			return
		}
		if r.Method == http.MethodGet {
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			perPage, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
			if page <= 0 {
				page = 1
			}
			if perPage <= 0 {
				perPage = 25
			}
			start := (page - 1) * perPage
			if start > len(it.comments) {
				start = len(it.comments)
			}
			end := min(len(it.comments), start+perPage)
			out := make([]map[string]any, 0, end-start)
			for _, cm := range it.comments[start:end] {
				out = append(out, map[string]any{
					"id": cm.ID, "body": cm.Body, "html_url": cm.HTMLURL, "created_at": cm.CreatedAt,
					"user": map[string]any{"login": cm.Author},
				})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(out)
			return
		}
	}

	if len(parts) == 1 && r.Method == http.MethodGet {
		m.writeIssueJSON(w, it, http.StatusOK)
		return
	}
	if len(parts) == 1 && r.Method == http.MethodPatch {
		var body struct {
			Title       *string   `json:"title"`
			Body        *string   `json:"body"`
			Labels      *[]string `json:"labels"`
			Assignees   *[]string `json:"assignees"`
			State       string    `json:"state"`
			StateReason string    `json:"state_reason"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Title != nil {
			it.title = *body.Title
		}
		if body.Body != nil {
			it.body = *body.Body
		}
		if body.Labels != nil {
			it.labels = *body.Labels
		}
		if body.Assignees != nil {
			it.assignees = *body.Assignees
		}
		if body.State != "" {
			it.state = body.State
		}
		if body.StateReason != "" {
			it.stateReason = body.StateReason
		}
		m.writeIssueJSON(w, it, http.StatusOK)
		return
	}
	w.WriteHeader(http.StatusMethodNotAllowed)
}

func setupIssueServiceTest(t *testing.T, m *mockIssueAPIServer) *Service {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "test.db"))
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
	cfg := config.GitHubConfig{ClientID: "Iv1.test", ClientSecret: "sec", AppSlug: "mawam", CallbackURL: "http://localhost/cb"}
	client := NewTestClient(cfg, m.srv.URL, m.srv.URL, nil)
	var key [32]byte
	copy(key[:], []byte("0123456789abcdef0123456789abcdef"))
	svc := NewService(cfg, client, repo, projStore, srcSvc, dir, key)

	ctx := context.Background()
	_ = projStore.CreateProject(ctx, &domain.Project{
		ID: "proj-iss", OwnerID: "user-1", Name: "proj-iss", Kind: "general", StackID: "go", AuthoringMode: "highcode",
		Data: `{"id":"proj-iss","name":"proj-iss","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
	})
	_, _ = svc.persistConnectionTokens(ctx, "user-1", UserProfile{ID: 101, Login: "alice"}, OAuthTokens{AccessToken: "ghu_1", RefreshToken: "ghr_1", ExpiresIn: 3600})
	_, err = svc.LinkProject(ctx, "user-1", "proj-iss", LinkProjectRequest{
		InstallationID: 1, ExpectedRepoID: 42, Owner: "alice", Repo: "demo", Branch: "main",
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestIssueLifecycleRoundTripPaginationAndErrors(t *testing.T) {
	ctx := context.Background()
	m := newMockIssueAPIServer(t)
	svc := setupIssueServiceTest(t, m)

	// 1. Create -> Read -> Comment -> Edit own comment -> Update -> Close(completed) -> Reopen -> Close(not_planned).
	created, err := svc.CreateLinkedIssue(ctx, "user-1", "proj-iss", CreateIssueRequest{
		Title: "Issue Lifecycle", Body: "Initial body", Labels: []string{"enhancement"}, Assignees: []string{"alice"},
	}, "user-1", "mcp:c1", nil)
	if err != nil || created.Number != 101 || created.State != "open" {
		t.Fatalf("CreateLinkedIssue failed: %+v err=%v", created, err)
	}
	cm, err := svc.CommentLinkedIssue(ctx, "user-1", "proj-iss", 101, "first comment", nil)
	if err != nil {
		t.Fatal(err)
	}
	edited, err := svc.EditLinkedIssueComment(ctx, "user-1", "proj-iss", 101, cm.ID, "edited comment", "user-1", "mcp:c1", nil)
	if err != nil || edited.Body != "edited comment" {
		t.Fatalf("EditLinkedIssueComment failed: %+v err=%v", edited, err)
	}
	newTitle := "Issue Lifecycle Updated"
	updated, err := svc.UpdateLinkedIssue(ctx, "user-1", "proj-iss", 101, UpdateIssueRequest{
		Title: &newTitle, Labels: []string{"governance"}, HasLabels: true,
	}, "user-1", "mcp:c1", nil)
	if err != nil || updated.Title != newTitle || len(updated.Labels) != 1 || updated.Labels[0] != "governance" {
		t.Fatalf("UpdateLinkedIssue failed: %+v err=%v", updated, err)
	}
	closed, err := svc.CloseLinkedIssue(ctx, "user-1", "proj-iss", 101, "completed", "user-1", "mcp:c1", nil)
	if err != nil || closed.State != "closed" || closed.StateReason != "completed" {
		t.Fatalf("CloseLinkedIssue failed: %+v err=%v", closed, err)
	}
	reopened, err := svc.ReopenLinkedIssue(ctx, "user-1", "proj-iss", 101, "user-1", "mcp:c1", nil)
	if err != nil || reopened.State != "open" || reopened.StateReason != "reopened" {
		t.Fatalf("ReopenLinkedIssue failed: %+v err=%v", reopened, err)
	}
	closedNP, err := svc.CloseLinkedIssue(ctx, "user-1", "proj-iss", 101, "not_planned", "user-1", "mcp:c1", nil)
	if err != nil || closedNP.StateReason != "not_planned" {
		t.Fatalf("CloseLinkedIssue(not_planned) failed: %+v err=%v", closedNP, err)
	}

	// 2. Latest comments pagination fetches the last page cleanly on long threads.
	m.mu.Lock()
	for i := 1; i <= 30; i++ {
		m.nextComment++
		m.issues[101].comments = append(m.issues[101].comments, IssueComment{
			ID: m.nextComment, Author: "bob", Body: fmt.Sprintf("msg-%02d", i), CreatedAt: "2026-12-27T00:00:00Z",
		})
	}
	m.mu.Unlock()
	detLatest, err := svc.GetLinkedIssuePaged(ctx, "user-1", "proj-iss", 101, GetIssueCommentsOptions{PerPage: 10, Order: "latest"})
	if err != nil || detLatest.CommentsPage != 4 || !detLatest.CommentsHasMore || len(detLatest.Comments) != 1 || detLatest.Comments[0].Body != "msg-30" {
		t.Fatalf("expected latest page 4 with msg-30, got %+v err=%v", detLatest, err)
	}

	// 3. Cannot edit another user's comment (bob != alice).
	bobCommentID := detLatest.Comments[0].ID
	if _, err := svc.EditLinkedIssueComment(ctx, "user-1", "proj-iss", 101, bobCommentID, "hijack", "user-1", "mcp:c1", nil); err == nil {
		t.Fatal("expected forbidden when editing another user's comment")
	}

	// 4. Rejects PR target masquerading as issue (#200 is PR).
	m.mu.Lock()
	m.issues[200] = &fakeIssueRecord{number: 200, title: "PR", state: "open", author: "alice", isPR: true}
	m.mu.Unlock()
	if _, err := svc.GetLinkedIssuePaged(ctx, "user-1", "proj-iss", 200, GetIssueCommentsOptions{}); err == nil {
		t.Fatal("expected PR target rejection")
	} else {
		var pe *ProviderError
		if !errors.As(err, &pe) || pe.Code != "github_not_an_issue" {
			t.Fatalf("expected github_not_an_issue, got %v", err)
		}
	}

	// 5. Payload validation & no silent retry on 429/422/403.
	if _, err := svc.CreateLinkedIssue(ctx, "user-1", "proj-iss", CreateIssueRequest{Title: "   "}, "user-1", "mcp:c1", nil); err == nil {
		t.Fatal("expected validation error for blank title")
	}
	if _, err := svc.CloseLinkedIssue(ctx, "user-1", "proj-iss", 101, "invalid_reason", "user-1", "mcp:c1", nil); err == nil {
		t.Fatal("expected validation error for invalid stateReason")
	}
	beforeCalls := m.createCalls
	m.mu.Lock()
	m.forceStatus = http.StatusTooManyRequests
	m.mu.Unlock()
	if _, err := svc.CreateLinkedIssue(ctx, "user-1", "proj-iss", CreateIssueRequest{Title: "Rate limited"}, "user-1", "mcp:c1", nil); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("expected ErrRateLimited, got %v", err)
	}
	if m.createCalls != beforeCalls {
		t.Fatalf("expected single attempt without silent retry, calls=%d before=%d", m.createCalls, beforeCalls)
	}

	// 6. Audit records persisted.
	audits, aErr := svc.repo.ListGitHubAudits(ctx, "proj-iss", 20)
	if aErr != nil || len(audits) < 5 {
		t.Fatalf("expected >=5 persisted audit entries, got len=%d err=%v", len(audits), aErr)
	}

	// 7. Additional edge cases: Body/Assignees/empty-labels update, empty payload, invalid numbers, blank comment, 403/404/422.
	m.mu.Lock()
	m.forceStatus = 0
	m.mu.Unlock()
	newBody := "Updated body"
	updated2, err := svc.UpdateLinkedIssue(ctx, "user-1", "proj-iss", 101, UpdateIssueRequest{
		Body: &newBody, HasLabels: true, Labels: []string{}, HasAssignee: true, Assignees: []string{"alice"},
	}, "user-1", "mcp:c1", nil)
	if err != nil || updated2.Body != newBody {
		t.Fatalf("UpdateLinkedIssue body/assignees failed: %+v err=%v", updated2, err)
	}
	if _, err := svc.UpdateLinkedIssue(ctx, "user-1", "proj-iss", 101, UpdateIssueRequest{}, "user-1", "mcp:c1", nil); err == nil {
		t.Fatal("expected validation error for empty UpdateIssueRequest")
	}
	if _, err := svc.GetLinkedIssuePaged(ctx, "user-1", "proj-iss", 0, GetIssueCommentsOptions{}); err == nil {
		t.Fatal("expected error for invalid issue number 0")
	}
	if _, err := svc.EditLinkedIssueComment(ctx, "user-1", "proj-iss", 101, cm.ID, "   ", "user-1", "mcp:c1", nil); err == nil {
		t.Fatal("expected error for blank comment body")
	}
	if _, err := svc.EditLinkedIssueComment(ctx, "user-1", "proj-iss", 101, 0, "ok", "user-1", "mcp:c1", nil); err == nil {
		t.Fatal("expected error for invalid comment id 0")
	}

	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity} {
		m.mu.Lock()
		m.forceStatus = status
		m.mu.Unlock()
		if _, err := svc.GetLinkedIssuePaged(ctx, "user-1", "proj-iss", 101, GetIssueCommentsOptions{Order: "oldest", Page: 1, PerPage: 5}); err == nil {
			t.Fatalf("expected error for HTTP status %d", status)
		}
	}
}
