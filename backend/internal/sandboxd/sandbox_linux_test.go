//go:build linux

package sandboxd

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestWrapCmdWithBwrapBindsNodeRevisionAtStableToolchainPath(t *testing.T) {
	root := t.TempDir()
	toolchains := filepath.Join(root, "toolchains")
	revision := filepath.Join(toolchains, "nodejs-revisions", "rev-1")
	if err := os.MkdirAll(filepath.Join(revision, "node_modules", ".bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	active := filepath.Join(toolchains, "nodejs")
	if err := os.Symlink(filepath.Join("nodejs-revisions", "rev-1"), active); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(active, "node_modules", ".bin")

	bwrapDir := t.TempDir()
	bwrap := filepath.Join(bwrapDir, "bwrap")
	if err := os.WriteFile(bwrap, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bwrapDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	cmd := &exec.Cmd{Args: []string{"true"}}
	if err := wrapCmdWithBwrap(cmd, shimSpec{
		ToolchainDir:   active,
		ExtraReadPaths: []string{binPath},
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{"--ro-bind", revision, active, "--ro-bind", binPath, binPath}
	if !containsSubsequence(cmd.Args, want) {
		t.Fatalf("bwrap args do not bind the Node revision before its .bin directory; want %q in %q", want, cmd.Args)
	}
}

func TestToolchainBindSourceRejectsNodeLinkOutsideRevisionRoot(t *testing.T) {
	root := t.TempDir()
	toolchains := filepath.Join(root, "toolchains")
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	active := filepath.Join(toolchains, "nodejs")
	if err := os.MkdirAll(toolchains, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, active); err != nil {
		t.Fatal(err)
	}
	if _, err := toolchainBindSource(active); err == nil {
		t.Fatal("expected external Node.js toolchain target to be rejected")
	}
}

func TestToolchainBindSourceRejectsNodeLinkToOtherManagedDirectory(t *testing.T) {
	root := t.TempDir()
	toolchains := filepath.Join(root, "toolchains")
	revisionSibling := filepath.Join(toolchains, "other-toolchain", "rev-1")
	if err := os.MkdirAll(revisionSibling, 0o755); err != nil {
		t.Fatal(err)
	}
	active := filepath.Join(toolchains, "nodejs")
	if err := os.Symlink(filepath.Join("other-toolchain", "rev-1"), active); err != nil {
		t.Fatal(err)
	}
	if _, err := toolchainBindSource(active); err == nil {
		t.Fatal("expected Node.js toolchain target outside nodejs-revisions to be rejected")
	}
}

func containsSubsequence(got, want []string) bool {
	if len(want) == 0 {
		return true
	}
	for i := 0; i+len(want) <= len(got); i++ {
		if slices.Equal(got[i:i+len(want)], want) {
			return true
		}
	}
	return false
}
