package sandbox_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
)

func TestRemoteSandboxForwardsDependencyActorHeader(t *testing.T) {
	token := "0123456789abcdef0123456789abcdef"
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path+"|"+r.Header.Get("X-Mawam-Dependency-Actor"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/operations":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(dependency.Operation{ID: "op-a", Kind: dependency.KindToolchain, TargetID: "nodejs", Action: dependency.ActionInstall, Status: dependency.StatusQueued, ActorID: "user-a"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/operations":
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/operations/"):
			_ = json.NewEncoder(w).Encode(dependency.Operation{ID: "op-a", Kind: dependency.KindToolchain, TargetID: "nodejs", Action: dependency.ActionInstall, Status: dependency.StatusSucceeded, ActorID: "user-a"})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/retry"):
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(dependency.Operation{ID: "op-b", Kind: dependency.KindToolchain, TargetID: "nodejs", Action: dependency.ActionInstall, Status: dependency.StatusQueued, ActorID: "user-a"})
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v1/toolchains/"):
			_, _ = w.Write([]byte(`{"stack":"nodejs"}`))
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v1/connectors/"):
			_, _ = w.Write([]byte(`{"engine":"sqlite"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := sandbox.New(srv.URL, "", token)
	ctx := dependency.WithActor(context.Background(), "user-a")
	req := dependency.Request{Kind: dependency.KindToolchain, TargetID: "nodejs", Action: dependency.ActionInstall}
	if _, err := c.StartDependencyOperation(ctx, req); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListDependencyOperations(ctx, dependency.KindToolchain, "", 20); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetDependencyOperation(ctx, "op-a", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RetryDependencyOperation(ctx, "op-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.InstallToolchain(ctx, "nodejs"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Install(ctx, "sqlite"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListDependencyOperations(context.Background(), dependency.KindToolchain, "", 20); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 7 {
		t.Fatalf("expected 7 requests, got %v", seen)
	}
	for i, entry := range seen[:6] {
		if !strings.HasSuffix(entry, "|user-a") {
			t.Fatalf("request %d did not forward actor header: %q", i, entry)
		}
	}
	if !strings.HasSuffix(seen[6], "|") {
		t.Fatalf("internal request without actor must not send an actor header: %q", seen[6])
	}
}
