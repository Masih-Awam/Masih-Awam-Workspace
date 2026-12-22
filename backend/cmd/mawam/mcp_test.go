package main

import (
	"context"
	"testing"
)

func TestParseAndResolveMCPFlags(t *testing.T) {
	f, err := parseMCPFlags([]string{"--projects-dir", "/tmp/my-projects"})
	if err != nil {
		t.Fatalf("parseMCPFlags failed: %v", err)
	}
	if f.projectsDir != "/tmp/my-projects" {
		t.Fatalf("unexpected projectsDir: %q", f.projectsDir)
	}
	if _, err := parseMCPFlags([]string{"--unknown-flag"}); err == nil {
		t.Fatal("expected error for unknown flag")
	}

	if got := resolveMCPProjectsDir("/custom/dir"); got != "/custom/dir" {
		t.Fatalf("expected /custom/dir, got %q", got)
	}
	t.Setenv("PROJECTS_DIR", "/env/projects")
	if got := resolveMCPProjectsDir(""); got != "/env/projects" {
		t.Fatalf("expected /env/projects, got %q", got)
	}
}

func TestRunMCPWithContextCancelled(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// Cancelled context exits cleanly (either nil or context.Canceled depending on stdio read race).
	if err := runMCPWithContext(ctx, []string{"--projects-dir", dir}); err != nil && err != context.Canceled {
		t.Fatalf("unexpected error from runMCPWithContext: %v", err)
	}
}
