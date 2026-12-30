package sandboxd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenameWithRetryHandlesTransientFailures(t *testing.T) {
	transient := errors.New("transient")
	permanent := errors.New("permanent")
	retryable := func(err error) bool { return errors.Is(err, transient) }

	t.Run("succeeds first attempt", func(t *testing.T) {
		calls := 0
		err := renameWithRetry("old", "new", func(string, string) error {
			calls++
			return nil
		}, retryable, 5, 0)
		if err != nil || calls != 1 {
			t.Fatalf("err=%v calls=%d", err, calls)
		}
	})

	t.Run("retries then succeeds", func(t *testing.T) {
		calls := 0
		err := renameWithRetry("old", "new", func(string, string) error {
			calls++
			if calls < 3 {
				return transient
			}
			return nil
		}, retryable, 5, 0)
		if err != nil || calls != 3 {
			t.Fatalf("err=%v calls=%d", err, calls)
		}
	})

	t.Run("stops after attempts", func(t *testing.T) {
		calls := 0
		err := renameWithRetry("old", "new", func(string, string) error {
			calls++
			return transient
		}, retryable, 3, 0)
		if !errors.Is(err, transient) || calls != 3 {
			t.Fatalf("err=%v calls=%d", err, calls)
		}
		if !strings.Contains(err.Error(), "after 3 attempts") {
			t.Fatalf("expected attempt count in error, got %v", err)
		}
	})

	t.Run("does not retry permanent failure", func(t *testing.T) {
		calls := 0
		err := renameWithRetry("old", "new", func(string, string) error {
			calls++
			return permanent
		}, retryable, 5, 0)
		if !errors.Is(err, permanent) || calls != 1 {
			t.Fatalf("err=%v calls=%d", err, calls)
		}
	})
}

func TestRenamePathWithRetryMovesDirectory(t *testing.T) {
	root := t.TempDir()
	oldPath := filepath.Join(root, "old")
	newPath := filepath.Join(root, "new")
	if err := os.MkdirAll(oldPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldPath, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := renamePathWithRetry(oldPath, newPath); err != nil {
		t.Fatalf("renamePathWithRetry: %v", err)
	}
	if _, err := os.Stat(filepath.Join(newPath, "file.txt")); err != nil {
		t.Fatalf("renamed directory missing file: %v", err)
	}
}
