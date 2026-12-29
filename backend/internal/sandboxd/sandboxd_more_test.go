package sandboxd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkloadEnvAndLimitsHelpers(t *testing.T) {
	dir := t.TempDir()
	home, tmp, err := prepareWorkloadDirs(dir)
	if err != nil {
		t.Fatalf("prepareWorkloadDirs failed: %v", err)
	}
	if home != filepath.Join(dir, ".home") || tmp != filepath.Join(dir, ".tmp") {
		t.Fatalf("unexpected dirs: %q %q", home, tmp)
	}
	if _, _, err := prepareWorkloadDirs(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("expected error for missing workDir")
	}

	// Blocked environment keys & sanitized buildWorkloadEnv
	for _, blocked := range []string{"", "PATH", "HOME", "NODE_OPTIONS", "LD_PRELOAD", "DYLD_LIBRARY_PATH", "SANDBOX_TOKEN", "RUNNER_FOO", "PROJECT_DB_URL", "XDG_CONFIG_HOME", "WORKLOAD_CPU_SECONDS"} {
		if !isBlockedWorkloadEnvKey(blocked) {
			t.Errorf("expected %q to be blocked", blocked)
		}
	}
	if isBlockedWorkloadEnvKey("MY_APP_FLAG") {
		t.Fatal("MY_APP_FLAG should not be blocked")
	}

	env := buildWorkloadEnv(
		[]string{"PATH=/usr/bin"},
		map[string]string{
			"PATH":        "/evil",
			"GOOD_KEY":    "good-val",
			"BAD=KEY":     "x",
			"NULL\x00KEY": "x",
			"NULL_VAL":    "a\x00b",
			"SANDBOX_KEY": "secret",
		},
		256,
	)
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "NODE_OPTIONS=--max-old-space-size=256") || !strings.Contains(joined, "GOOD_KEY=good-val") {
		t.Fatalf("unexpected env: %v", env)
	}
	if strings.Contains(joined, "/evil") || strings.Contains(joined, "SANDBOX_KEY") {
		t.Fatalf("blocked keys leaked into env: %v", env)
	}

	// If NODE_OPTIONS is already present in base, don't append a duplicate
	env2 := buildWorkloadEnv([]string{"NODE_OPTIONS=--max-old-space-size=128"}, nil, 256)
	if len(env2) != 1 {
		t.Fatalf("expected single NODE_OPTIONS entry, got %v", env2)
	}

	// WorkloadLimits overrides from env
	t.Setenv("WORKLOAD_CPU_SECONDS", "45")
	t.Setenv("WORKLOAD_MEMORY_MB", "1024")
	t.Setenv("WORKLOAD_MAX_FSIZE_MB", "32")
	t.Setenv("WORKLOAD_MAX_NOFILE", "256")
	t.Setenv("WORKLOAD_MAX_PROCS", "16")
	bl := DefaultBuildLimits()
	if bl.CPUSeconds != 45 || bl.MemoryMB != 1024 || bl.MaxFSizeMB != 32 || bl.MaxNoFile != 256 || bl.MaxProcs != 16 {
		t.Fatalf("env overrides not applied: %+v", bl)
	}
	t.Setenv("WORKLOAD_CPU_SECONDS", "invalid")
	rl := DefaultRuntimeLimits()
	if rl.CPUSeconds != 0 {
		t.Fatalf("invalid WORKLOAD_CPU_SECONDS should keep default 0, got %d", rl.CPUSeconds)
	}
}

func TestSandboxShimBuildWrapAndExecuteErrors(t *testing.T) {
	// Empty cmd path
	if _, err := buildShimSpec(t.TempDir(), &exec.Cmd{}, SandboxOptions{}, false); err == nil {
		t.Fatal("expected error for empty cmd.Path")
	}

	// Unresolvable executable name
	if _, err := buildShimSpec(t.TempDir(), &exec.Cmd{Path: "definitely-missing-binary-xyz-123"}, SandboxOptions{}, false); err == nil {
		t.Fatal("expected error for missing binary")
	}

	// Valid binary with ExtraReadPaths and existing spec stripped by wrapCmdWithShim
	work := t.TempDir()
	cmd := exec.Command("sh", "-c", "true")
	cmd.Env = []string{"FOO=bar", sandboxShimEnv + "=stale"}
	spec, err := buildShimSpec(work, cmd, SandboxOptions{
		TmpDir:         work,
		ToolchainDir:   work,
		ExtraReadPaths: []string{"", work},
		IsolateNet:     true,
		BindPort:       4000,
		Limits:         DefaultBuildLimits(),
	}, false)
	if err != nil {
		t.Fatalf("buildShimSpec failed: %v", err)
	}
	if err := wrapCmdWithShim(cmd, spec); err != nil {
		t.Fatalf("wrapCmdWithShim failed: %v", err)
	}
	countSpec := 0
	for _, e := range cmd.Env {
		if strings.HasPrefix(e, sandboxShimEnv+"=") {
			countSpec++
		}
	}
	if countSpec != 1 || len(cmd.Args) != 2 || cmd.Args[1] != sandboxShimArg {
		t.Fatalf("unexpected wrapped cmd: args=%v countSpec=%d", cmd.Args, countSpec)
	}

	// executeSandboxShim error branches (in-process, non-execing cases)
	t.Setenv(sandboxShimEnv, "")
	if err := executeSandboxShim(); err == nil {
		t.Fatal("expected missing spec error")
	}
	t.Setenv(sandboxShimEnv, "{bad")
	if err := executeSandboxShim(); err == nil {
		t.Fatal("expected invalid spec error")
	}
	t.Setenv(sandboxShimEnv, `{"target":""}`)
	if err := executeSandboxShim(); err == nil {
		t.Fatal("expected empty target error")
	}
	_ = os.RemoveAll(work)
}

func TestToolchainStoreDiskAndMergeHelpers(t *testing.T) {
	dir := t.TempDir()
	st, err := NewToolchainStore(dir)
	if err != nil {
		t.Fatalf("NewToolchainStore failed: %v", err)
	}

	// EnsureFrontendPackages returns ErrToolchainNotInstalled when npm missing
	if err := st.EnsureFrontendPackages(t.Context()); err != ErrToolchainNotInstalled {
		t.Fatalf("expected ErrToolchainNotInstalled, got %v", err)
	}

	// mergeDirNoClobber copies missing files and merges subdirs without overwriting existing files
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	_ = os.MkdirAll(filepath.Join(src, "pkg", "sub"), 0o755)
	_ = os.MkdirAll(filepath.Join(dst, "pkg"), 0o755)
	_ = os.WriteFile(filepath.Join(src, "pkg", "new.js"), []byte("new"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "pkg", "existing.js"), []byte("from-src"), 0o644)
	_ = os.WriteFile(filepath.Join(dst, "pkg", "existing.js"), []byte("keep-dst"), 0o644)
	if err := mergeDirNoClobber(src, dst); err != nil {
		t.Fatalf("mergeDirNoClobber failed: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "pkg", "existing.js")); string(b) != "keep-dst" {
		t.Fatalf("existing file clobbered: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "pkg", "new.js")); string(b) != "new" {
		t.Fatalf("new file missing: %q", b)
	}
	if err := mergeDirNoClobber(filepath.Join(dir, "missing"), dst); err == nil {
		t.Fatal("expected error for missing src dir")
	}

	// installedVersionOnDisk & isInstalledOnDisk for video + nodejs
	nodeBin := filepath.Join(st.stackDir("nodejs"), "runtime", "bin", "node")
	binDir := filepath.Join(st.stackDir("nodejs"), "node_modules", ".bin")
	_ = os.MkdirAll(filepath.Dir(nodeBin), 0o755)
	_ = os.MkdirAll(binDir, 0o755)
	_ = os.WriteFile(nodeBin, []byte("#!/bin/sh\n"), 0o755)
	for _, bin := range []string{"tsc", "biome", "vitest"} {
		_ = os.WriteFile(filepath.Join(binDir, bin), []byte("#!/bin/sh\n"), 0o755)
	}

	videoDir := st.stackDir("video")
	_ = os.MkdirAll(filepath.Join(videoDir, "node_modules", ".bin"), 0o755)
	_ = os.MkdirAll(filepath.Join(videoDir, "node_modules", "remotion"), 0o755)
	_ = os.MkdirAll(filepath.Join(videoDir, "node_modules", "playwright-core"), 0o755)
	_ = os.MkdirAll(filepath.Join(videoDir, "node_modules", "@remotion", "renderer"), 0o755)
	_ = os.MkdirAll(filepath.Join(videoDir, ".cache"), 0o755)
	_ = os.MkdirAll(filepath.Join(videoDir, "sysroot"), 0o755)
	_ = os.WriteFile(filepath.Join(videoDir, "node_modules", ".bin", "remotion"), []byte("x"), 0o755)
	_ = os.WriteFile(filepath.Join(videoDir, "node_modules", "playwright-core", "package.json"), []byte("{}"), 0o644)
	_ = os.WriteFile(filepath.Join(videoDir, "node_modules", "@remotion", "renderer", "package.json"), []byte("{}"), 0o644)
	_ = os.WriteFile(filepath.Join(videoDir, "node_modules", "remotion", "package.json"), []byte(`{"version":"4.0.99"}`), 0o644)
	_ = os.WriteFile(filepath.Join(videoDir, ".revision.json"), []byte("{}"), 0o644)
	goos, goarch := st.currentPlatform()
	videoPaths, err := videoExecutablePaths(videoDir, goos, goarch)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{videoPaths.Browser, videoPaths.FFmpeg, videoPaths.FFprobe} {
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte("x"), 0o755)
	}
	nodeState := toolchainState{Installed: "26.15.0", Verified: true, ProbeVersion: "26.15.0"}
	videoState := toolchainState{Installed: "4.0.99", Verified: true, ProbeVersion: "4.0.99"}

	if !st.isInstalledOnDisk("nodejs", nodeState) {
		t.Fatal("expected nodejs installed on disk")
	}
	if !st.isInstalledOnDisk("video", videoState) {
		t.Fatal("expected video installed on disk")
	}
	if st.installedVersionOnDisk("video", videoState) != "4.0.99" {
		t.Fatal("expected remotion package.json version")
	}
	if st.isInstalledOnDisk("unknown", toolchainState{Installed: "1", Verified: true, ProbeVersion: "1"}) {
		t.Fatal("unknown stack cannot be installed")
	}

	// List/Install with lookupFunc + latestCache hit
	st.lookupFunc = func(_ context.Context, stack string) (string, error) {
		return "99.1.0", nil
	}
	items, err := st.List()
	if err != nil || len(items) == 0 {
		t.Fatalf("List failed: %+v err=%v", items, err)
	}
	st.lookupFunc = nil
	if ver := st.resolveTargetVersion(t.Context(), "nodejs", toolchainCatalog["nodejs"]); ver != toolchainCatalog["nodejs"].Version {
		t.Fatalf("expected reviewed target version %q, got %q", toolchainCatalog["nodejs"].Version, ver)
	}
}
