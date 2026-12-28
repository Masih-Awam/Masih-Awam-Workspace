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
	var eventName, dataLine string
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read SSE frame for %q: %v", wantType, err)
		}
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed == "" {
			if eventName != "" {
				break
			}
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "id:"), strings.HasPrefix(trimmed, ":"), strings.HasPrefix(trimmed, "retry:"):
			continue
		case strings.HasPrefix(trimmed, "event:"):
			eventName = strings.TrimSpace(strings.TrimPrefix(trimmed, "event:"))
		case strings.HasPrefix(trimmed, "data:"):
			dataLine = strings.TrimPrefix(strings.TrimPrefix(trimmed, "data:"), " ")
		}
	}
	if eventName != wantType {
		t.Fatalf("expected event %q, got %q", wantType, eventName)
	}
	if dataLine == "" {
		t.Fatalf("expected %s data payload", wantType)
	}
	var event studio.ProjectEvent
	if err := json.Unmarshal([]byte(dataLine), &event); err != nil {
		t.Fatalf("parse %s event: %v", wantType, err)
	}
	return event
}
