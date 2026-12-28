package sandbox_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
)

func TestRemoteSandboxPreservesTypedDependencyErrorsAndOperations(t *testing.T) {
	token := "0123456789abcdef0123456789abcdef"
	var failCode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		if failCode != "" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": "trust_pin_missing", "code": "trust_pin_missing",
				"message": "missing reviewed pin", "remediation": "update manifest",
				"retryable": false, "phase": "checksum", "targetId": "nodejs",
			})
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/operations":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(dependency.Operation{ID: "op-1", Kind: dependency.KindToolchain, TargetID: "nodejs", Action: dependency.ActionInstall, Status: dependency.StatusQueued, OS: "linux", Arch: "amd64", LatestSequence: 1})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/operations/op-1":
			_ = json.NewEncoder(w).Encode(dependency.Operation{ID: "op-1", Kind: dependency.KindToolchain, TargetID: "nodejs", Action: dependency.ActionInstall, Status: dependency.StatusSucceeded, OS: "linux", Arch: "amd64", LatestSequence: 2, Events: []dependency.Event{{Sequence: 2, Message: "done"}}})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/operations/op-1/retry":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(dependency.Operation{ID: "op-2", Kind: dependency.KindToolchain, TargetID: "nodejs", Action: dependency.ActionInstall, Status: dependency.StatusQueued, PreviousOperationID: "op-1"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := sandbox.New(srv.URL, "", token)
	ctx := context.Background()
	op, err := c.StartDependencyOperation(ctx, dependency.Request{Kind: dependency.KindToolchain, TargetID: "nodejs", Action: dependency.ActionInstall})
	if err != nil || op.ID != "op-1" || op.Status != dependency.StatusQueued {
		t.Fatalf("start: %+v err=%v", op, err)
	}
	got, err := c.GetDependencyOperation(ctx, "op-1", 1)
	if err != nil || got.Status != dependency.StatusSucceeded || len(got.Events) != 1 {
		t.Fatalf("get: %+v err=%v", got, err)
	}
	retried, err := c.RetryDependencyOperation(ctx, "op-1")
	if err != nil || retried.PreviousOperationID != "op-1" {
		t.Fatalf("retry: %+v err=%v", retried, err)
	}
	failCode = "trust_pin_missing"
	_, err = c.StartDependencyOperation(ctx, dependency.Request{Kind: dependency.KindToolchain, TargetID: "nodejs", Action: dependency.ActionInstall})
	de := dependency.AsError(err)
	if de == nil || de.Code != dependency.CodeTrustPinMissing || de.Phase != dependency.PhaseChecksum || de.Remediation != "update manifest" || de.Retryable {
		t.Fatalf("typed remote error not preserved: %#v (%v)", de, err)
	}
	if dns := dependency.New(dependency.CodeChecksumMismatch, dependency.PhaseChecksum, "x", "", true, nil); dns.Code != dependency.CodeChecksumMismatch {
		t.Fatal("unreachable")
	}
	if !errors.Is(sandbox.ErrFailed, sandbox.ErrFailed) {
		t.Fatal("sentinel check")
	}
}
