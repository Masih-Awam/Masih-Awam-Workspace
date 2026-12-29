package workspace_e2e_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchitectureDocsMapAllIssueCapabilities(t *testing.T) {
	const docRef = "docs/agent-references/mcp-contracts-and-inventory.md"
	doc, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(docRef)))
	if err != nil {
		t.Fatalf("read MCP architecture matrix %s: %v", docRef, err)
	}
	rows := make(map[string]int)
	for _, line := range strings.Split(string(doc), "\n") {
		fields := strings.Split(line, "|")
		if len(fields) < 3 {
			continue
		}
		id := strings.TrimSpace(fields[1])
		if strings.HasPrefix(id, "LC-") {
			rows[id]++
		}
	}
	for i := 1; i <= 47; i++ {
		id := fmt.Sprintf("LC-%02d", i)
		if rows[id] != 1 {
			t.Errorf("architecture matrix must contain exactly one %s row, got %d", id, rows[id])
		}
	}
	for i := 1; i <= 12; i++ {
		id := fmt.Sprintf("LC-B%02d", i)
		if rows[id] != 1 {
			t.Errorf("architecture matrix must contain exactly one %s row, got %d", id, rows[id])
		}
	}
	if len(rows) != 59 {
		t.Errorf("architecture matrix should contain exactly 59 LC rows, got %d", len(rows))
	}
}
