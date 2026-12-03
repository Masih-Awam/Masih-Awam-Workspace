package sandboxd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAllocateFreePort(t *testing.T) {
	p1, err := allocateFreePort()
	if err != nil || p1 <= 0 {
		t.Fatalf("expected valid free port, got %d, err=%v", p1, err)
	}
	p2, err := allocateFreePort()
	if err != nil || p2 <= 0 {
		t.Fatalf("expected valid second free port, got %d, err=%v", p2, err)
	}
}

func TestRuntimeManagerStoppedProxyReturns503(t *testing.T) {
	rm := NewRuntimeManager()
	st := rm.Status("erp-hr-backend")
	if st.Running {
		t.Fatalf("expected stopped status initially")
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/runtime/erp-hr-backend/proxy/health", nil)
	rec := httptest.NewRecorder()
	rm.Proxy(rec, req, "erp-hr-backend", "/health")

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when stopped, got %d", rec.Code)
	}
	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("expected json body: %v", err)
	}
	if payload["error"] != "runtime_stopped" {
		t.Fatalf("expected error=runtime_stopped, got %q", payload["error"])
	}
}
