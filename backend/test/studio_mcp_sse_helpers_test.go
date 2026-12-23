package workspace_e2e_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func connectProjectSSE(t *testing.T, ctx context.Context, client *http.Client, baseURL, projectID string) (*http.Response, *bufio.Reader) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/v1/projects/"+projectID+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("SSE connect failed: %v", err)
	}
	return resp, bufio.NewReader(resp.Body)
}

func readProjectSSEEvent(t *testing.T, reader *bufio.Reader, wantType string) studio.ProjectEvent {
	t.Helper()
	line, err := reader.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "event: "+wantType {
		t.Fatalf("expected event %q, got %q (err=%v)", wantType, line, err)
	}
	dataLine, err := reader.ReadString('\n')
	if err != nil || !strings.HasPrefix(dataLine, "data: ") {
		t.Fatalf("expected %s data payload, got %q (err=%v)", wantType, dataLine, err)
	}
	_, _ = reader.ReadString('\n')
	var event studio.ProjectEvent
	if err := json.Unmarshal([]byte(strings.TrimPrefix(strings.TrimSpace(dataLine), "data: ")), &event); err != nil {
		t.Fatalf("parse %s event: %v", wantType, err)
	}
	return event
}
