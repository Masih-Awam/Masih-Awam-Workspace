package codegen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func TestSyncDirectoryFallbackScanMovesAndErrors(t *testing.T) {
	tmp := t.TempDir()
	rootDir := filepath.Join(tmp, "out")
	manifestPath := filepath.Join(tmp, "manifest.json")

	// Pre-populate disk without manifest so SyncDirectory uses the WalkDir fallback scan.
	if err := os.MkdirAll(filepath.Join(rootDir, "src/old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "src/old/user.type.ts"), []byte("export interface User { id: string }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "src/old/orphan.ts"), []byte("export const orphan = true;\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Move user.type.ts to a new folder WITH updated content (unique basename detection branch 2b),
	// plus ignore invalid ".." paths and delete orphan.ts.
	rep, err := SyncDirectory(rootDir, manifestPath, []toolchain.File{
		{Path: "../escape.ts", Content: "ignored"},
		{Path: ".", Content: "ignored"},
		{Path: "src/features/users/types/user.type.ts", Content: "export interface User { id: string; email: string }\n"},
		{Path: "src/index.ts", Content: "export {};\n"},
	})
	if err != nil {
		t.Fatalf("SyncDirectory: %v", err)
	}
	if len(rep.Moved) != 1 || rep.Moved[0].From != "src/old/user.type.ts" || rep.Moved[0].To != "src/features/users/types/user.type.ts" {
		t.Fatalf("expected unique-basename move, got %+v", rep.Moved)
	}
	if len(rep.Deleted) != 1 || rep.Deleted[0] != "src/old/orphan.ts" {
		t.Fatalf("expected orphan.ts deleted, got %+v", rep.Deleted)
	}
	if len(rep.Added) != 1 || rep.Added[0] != "src/index.ts" {
		t.Fatalf("expected src/index.ts added, got %+v", rep.Added)
	}

	// Verify manifest was written and contains normalized forward-slash entries.
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if !strings.Contains(string(raw), "src/features/users/types/user.type.ts") {
		t.Fatalf("manifest missing moved path: %s", raw)
	}

	// If rootDir points to a regular file, SyncDirectory must return an error on MkdirAll.
	blocker := filepath.Join(tmp, "file-not-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SyncDirectory(blocker, manifestPath, []toolchain.File{{Path: "a.ts", Content: "a"}}); err == nil {
		t.Fatalf("expected error when rootDir is a regular file")
	}

	// If destination directory is blocked by a file, writeSyncFile / relocateSyncFile fails cleanly.
	badRoot := filepath.Join(tmp, "bad-root")
	if err := os.MkdirAll(badRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badRoot, "sub"), []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SyncDirectory(badRoot, "", []toolchain.File{{Path: "sub/file.ts", Content: "x"}}); err == nil {
		t.Fatalf("expected error writing under file blocker")
	}
}
