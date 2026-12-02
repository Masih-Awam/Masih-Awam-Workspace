package codegen

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func TestSyncDirectoryLifecycle(t *testing.T) {
	tmp := t.TempDir()
	rootDir := filepath.Join(tmp, "source")
	manifestPath := filepath.Join(tmp, "manifest.json")

	// 1. Initial sync -> Added.
	rep1, err := SyncDirectory(rootDir, manifestPath, []toolchain.File{
		{Path: "src/dto/auth/login.dto.ts", Content: "export interface Login { email: string; }\n"},
		{Path: "src/dto/old/obsolete.dto.ts", Content: "export interface Obsolete {}\n"},
		{Path: "src/logic/errors.ts", Content: "export class DomainError extends Error {}\n"},
	})
	if err != nil {
		t.Fatalf("SyncDirectory 1: %v", err)
	}
	if len(rep1.Added) != 3 || len(rep1.Modified) != 0 || len(rep1.Moved) != 0 || len(rep1.Deleted) != 0 || rep1.Unchanged != 0 {
		t.Fatalf("unexpected rep1: %+v", rep1)
	}

	// Set a distinct past mtime on errors.ts to verify unchanged files are NOT rewritten.
	errorsDisk := filepath.Join(rootDir, "src/logic/errors.ts")
	past := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(errorsDisk, past, past); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	// 2. Second sync:
	//    - errors.ts unchanged
	//    - login.dto.ts moved from src/dto/auth/login.dto.ts -> src/dto/users/login.dto.ts
	//    - obsolete.dto.ts deleted (and src/dto/old should be pruned!)
	//    - profile.dto.ts added
	//    - plus a modified file in step 3
	rep2, err := SyncDirectory(rootDir, manifestPath, []toolchain.File{
		{Path: "src/dto/users/login.dto.ts", Content: "export interface Login { email: string; }\n"},
		{Path: "src/dto/users/profile.dto.ts", Content: "export interface Profile {}\n"},
		{Path: "src/logic/errors.ts", Content: "export class DomainError extends Error {}\n"},
	})
	if err != nil {
		t.Fatalf("SyncDirectory 2: %v", err)
	}
	if rep2.Unchanged != 1 {
		t.Fatalf("expected 1 unchanged, got %+v", rep2)
	}
	if len(rep2.Moved) != 1 || rep2.Moved[0].From != "src/dto/auth/login.dto.ts" || rep2.Moved[0].To != "src/dto/users/login.dto.ts" {
		t.Fatalf("expected login.dto.ts move, got %+v", rep2.Moved)
	}
	if len(rep2.Added) != 1 || rep2.Added[0] != "src/dto/users/profile.dto.ts" {
		t.Fatalf("expected profile.dto.ts added, got %+v", rep2.Added)
	}
	if len(rep2.Deleted) != 1 || rep2.Deleted[0] != "src/dto/old/obsolete.dto.ts" {
		t.Fatalf("expected obsolete.dto.ts deleted, got %+v", rep2.Deleted)
	}

	// Verify unchanged mtime was preserved.
	st, err := os.Stat(errorsDisk)
	if err != nil {
		t.Fatalf("Stat errors.ts: %v", err)
	}
	if !st.ModTime().Equal(past) {
		t.Fatalf("expected errors.ts mtime %v to be preserved, got %v", past, st.ModTime())
	}

	// Verify empty old directories were pruned.
	if _, err := os.Stat(filepath.Join(rootDir, "src/dto/auth")); !os.IsNotExist(err) {
		t.Fatalf("expected empty src/dto/auth dir to be pruned")
	}
	if _, err := os.Stat(filepath.Join(rootDir, "src/dto/old")); !os.IsNotExist(err) {
		t.Fatalf("expected empty src/dto/old dir to be pruned")
	}

	// 3. Third sync: modify profile.dto.ts.
	rep3, err := SyncDirectory(rootDir, manifestPath, []toolchain.File{
		{Path: "src/dto/users/login.dto.ts", Content: "export interface Login { email: string; }\n"},
		{Path: "src/dto/users/profile.dto.ts", Content: "export interface Profile { bio: string; }\n"},
		{Path: "src/logic/errors.ts", Content: "export class DomainError extends Error {}\n"},
	})
	if err != nil {
		t.Fatalf("SyncDirectory 3: %v", err)
	}
	if rep3.Unchanged != 2 || len(rep3.Modified) != 1 || rep3.Modified[0] != "src/dto/users/profile.dto.ts" {
		t.Fatalf("expected 2 unchanged and profile.dto.ts modified, got %+v", rep3)
	}
}
