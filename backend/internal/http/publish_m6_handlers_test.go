package httpapi_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestM6VerifyPublishExportAndSandboxedSQL(t *testing.T) {
	if pinsJSON, err := execbroker.BuildHostTrustedPinsJSON("go", "node"); err == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Mock sandboxed connector enforcing AGENTS.md §§5-6 project isolation & read-only check
	var seenProjects []string
	mockSbx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/projects/hc-sql/data" && r.Method == http.MethodPost {
			var req projectdb.DataRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			seenProjects = append(seenProjects, "hc-sql")
			if !req.ReadOnly {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"ok":false,"message":"readOnly=true required"}`))
				return
			}
			if strings.Contains(strings.ToUpper(req.SQL), "INSERT") {
				_ = json.NewEncoder(w).Encode(projectdb.DataResult{OK: false, Message: "AGENTS.md §6: read-only connector rejected mutation"})
				return
			}
			val := "sandbox-row-a"
			_ = json.NewEncoder(w).Encode(projectdb.DataResult{
				OK:      true,
				Columns: []projectdb.ColumnInfo{{Name: "body"}},
				Rows:    [][]*string{{&val}},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockSbx.Close()

	sbxClient := sandbox.New(mockSbx.URL, "", "test-sandbox-token-32bytes-minimum-len")
	e := newEnv(t, httpapi.Options{Projects: projStore, ProjectsDir: dir, Sandbox: sbxClient})
	e.signedIn()
	sameOrigin := map[string]string{"Origin": issuer}

	for _, p := range []struct{ id, kind, mode, stack string }{
		{"lc-m6", "frontend", "lowcode", "react"},
		{"hc-sql", "general", "highcode", "sql"},
		{"hc-m6", "general", "highcode", "fullstack_offline"},
		{"hc-m6-cli", "general", "highcode", "cli"},
	} {
		body, _ := json.Marshal(map[string]any{
			"id": p.id, "name": p.id, "kind": p.kind, "stackId": p.stack,
			"authoringMode": p.mode, "colorId": "blue", "elements": []any{},
		})
		if r := e.apiCall(http.MethodPost, "/api/v1/projects", string(body), sameOrigin); r.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: %d", p.id, r.StatusCode)
		}
	}

	// 1. Low-Code denied on M6 endpoints
	for _, ep := range []string{"/ide/verify/receipts", "/ide/publish/current", "/ide/export.zip"} {
		if r := e.apiCall(http.MethodGet, "/api/v1/projects/lc-m6"+ep, "", nil); r.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 for lowcode %s, got %d", ep, r.StatusCode)
		}
	}

	// 2. Sandboxed SQL inspection routes through s.opt.Sandbox.Data with ReadOnly=true
	qRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-sql/ide/sql/query", `{"sql":"SELECT body FROM notes"}`, sameOrigin)
	if qRes.StatusCode != http.StatusOK || !strings.Contains(readBody(qRes), "sandbox-row-a") {
		t.Fatalf("expected sandboxed SQL response, got %d body=%s", qRes.StatusCode, readBody(qRes))
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-sql/ide/sql/query", `{"sql":"INSERT INTO notes VALUES (1,'x')"}`, sameOrigin); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on rejected SQL mutation, got %d", r.StatusCode)
	}
	if len(seenProjects) != 2 {
		t.Fatalf("expected 2 sandbox connector calls, got %d", len(seenProjects))
	}

	// 3. Trusted Verify + Publish + Export ZIP
	caps := execbroker.DiscoverCapabilities()
	if caps.StrictReady && caps.Toolchains["node"].Status == execbroker.StatusSupported {
		// fullstack_offline starter has ~48.5% coverage -> must fail 90% gate & refuse publish
		vLow := e.apiCall(http.MethodPost, "/api/v1/projects/hc-m6/ide/verify", `{"expectedRevision":1}`, sameOrigin)
		if vLow.StatusCode != http.StatusOK {
			t.Fatalf("verify fullstack_offline failed: %d body=%s", vLow.StatusCode, readBody(vLow))
		}
		var lowRec execbroker.SourceVerificationReceipt
		_ = json.Unmarshal([]byte(readBody(vLow)), &lowRec)
		if lowRec.Status != "failed" || lowRec.PublishReady {
			t.Fatalf("expected failed receipt for <90%% coverage starter, got %+v", lowRec)
		}
		lowPubBody, _ := json.Marshal(map[string]string{"receiptId": lowRec.ID})
		if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-m6/ide/publish", string(lowPubBody), sameOrigin); r.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422 verification_untrusted on <90%% receipt, got %d", r.StatusCode)
		}

		// cli starter has 100% coverage -> passes TRUSTED_VERIFIED and publishes atomically
		vRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-m6-cli/ide/verify", `{"expectedRevision":1}`, sameOrigin)
		vBody := readBody(vRes)
		if vRes.StatusCode != http.StatusOK {
			t.Fatalf("verify failed: %d body=%s", vRes.StatusCode, vBody)
		}
		var receipt execbroker.SourceVerificationReceipt
		_ = json.Unmarshal([]byte(vBody), &receipt)
		if receipt.Status != "passed" || !receipt.PublishReady || receipt.Provenance != execbroker.ProvenanceTrustedVerified {
			t.Fatalf("expected passed TRUSTED_VERIFIED receipt, got %+v", receipt)
		}

		// Publish succeeds with valid receipt
		pubBody, _ := json.Marshal(map[string]string{"receiptId": receipt.ID})
		pRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-m6-cli/ide/publish", string(pubBody), sameOrigin)
		if pRes.StatusCode != http.StatusOK {
			t.Fatalf("publish failed: %d body=%s", pRes.StatusCode, readBody(pRes))
		}

		// AGENT_REPORTED or bogus receipt cannot be promoted
		if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-m6-cli/ide/publish", `{"receiptId":"agent-reported-fake"}`, sameOrigin); r.StatusCode != http.StatusUnprocessableEntity && r.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 422/404 on unknown/untrusted receipt, got %d", r.StatusCode)
		}
	}

	// 4. Safe export.zip
	zRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-m6/ide/export.zip", "", nil)
	if zRes.StatusCode != http.StatusOK || zRes.Header.Get("X-Export-SHA256") == "" {
		t.Fatalf("export.zip failed: %d", zRes.StatusCode)
	}
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(zRes.Body)
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil || len(zr.File) == 0 {
		t.Fatalf("invalid export zip: err=%v files=%d", err, len(zr.File))
	}

	// 5. Cross-user authorization enforced
	ctx := context.Background()
	userB := &domain.User{ID: "other-user", Email: "other@example.com", Name: "Other", PasswordHash: "hash"}
	if err := e.repo.CreateUser(ctx, userB); err != nil {
		t.Fatal(err)
	}
	tokB, _, err := e.svc.CreateSession(ctx, userB.ID)
	if err != nil {
		t.Fatal(err)
	}
	e.jar["mawam_session"] = tokB
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/hc-m6/ide/verify/receipts", "", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 cross-user on verify receipts, got %d", r.StatusCode)
	}
}
