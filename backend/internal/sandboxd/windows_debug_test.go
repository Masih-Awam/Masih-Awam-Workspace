//go:build windows

package sandboxd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

func TestDebugWindowsDiagnose(t *testing.T) {
	if os.Getenv("MAWAM_DEBUG_WINDOWS") != "1" {
		t.Skip("temporary diagnostic test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	stateDir := os.Getenv("SANDBOX_STATE_DIR")
	if stateDir == "" {
		t.Fatal("SANDBOX_STATE_DIR required")
	}
	if err := RunWindowsSandboxSetup(ctx, WindowsSetupOptions{Elevated: true, StateDir: stateDir}); err != nil {
		t.Fatalf("setup: %v", err)
	}
	storeDir := os.Getenv("MAWAM_SMOKE_STATE")
	if storeDir == "" {
		storeDir = filepath.Join(os.TempDir(), "mawam-debug-toolchains")
	}
	ts, err := NewToolchainStore(storeDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.InstallAction(ctx, "nodejs", nil, dependency.ActionInstall); err != nil {
		t.Fatalf("install nodejs: %v", err)
	}
	nodeBin := nodeStackBinary(ts.stackDir("nodejs"))
	work := t.TempDir()
	home, tmp, err := prepareWorkloadDirs(work)
	if err != nil {
		t.Fatal(err)
	}
	debugOut := filepath.Join(work, "debug-out.txt")
	childScript := `process.on("message", (m) => { process.send({ echo: m, pid: process.pid }); });
setTimeout(() => process.exit(0), 4500);
`
	mainScript := `import { fork } from "node:child_process";
import fs from "node:fs";
const log = (s) => fs.appendFileSync(process.env.DEBUG_OUT, s + "\n");
log("parent started pid=" + process.pid + " exec=" + process.execPath);
const child = fork(process.env.CHILD_PATH, [], { silent: true, stdio: ["pipe", "pipe", "pipe", "ipc"] });
child.on("spawn", () => log("child spawn"));
child.on("message", (m) => { log("child msg " + JSON.stringify(m)); process.exit(0); });
child.on("error", (e) => log("child error " + (e && e.stack ? e.stack : String(e))));
child.on("exit", (c, s) => log("child exit " + c + " " + s));
if (child.stderr) child.stderr.on("data", (d) => log("child stderr " + d.toString()));
if (child.stdout) child.stdout.on("data", (d) => log("child stdout " + d.toString()));
setTimeout(() => {
  log("send hello");
  try {
    const ok = child.send({ hello: "world" });
    log("send returned " + ok);
  } catch (e) {
    log("send error " + (e && e.stack ? e.stack : String(e)));
  }
}, 300);
setTimeout(() => { log("timeout parent"); try { child.kill(); } catch {} process.exit(0); }, 5000);
`
	if err := os.WriteFile(filepath.Join(work, "child.cjs"), []byte(childScript), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "main.mjs"), []byte(mainScript), 0o644); err != nil {
		t.Fatal(err)
	}
	env := append([]string{"PATH=" + sandboxPathEnv(stackRuntimeBinDir(ts.stackDir("nodejs")))}, platformRuntimeEnv(home, tmp)...)
	env = append(env, "DEBUG_OUT="+debugOut, "CHILD_PATH="+filepath.Join(work, "child.cjs"), "NODE_OPTIONS=--max-old-space-size=512")
	cmd := exec.CommandContext(ctx, nodeBin, filepath.Join(work, "main.mjs"))
	cmd.Dir = work
	cmd.Env = env
	var out limitedBuffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cleanup, err := prepareIsolatedWorkloadWithOptions("debug-fork", work, cmd, SandboxOptions{
		ToolchainDir: ts.stackDir("nodejs"),
		TmpDir:       tmp,
		IsolateNet:   true,
		Limits:       toolchainInstallLimits(),
	})
	if err != nil {
		t.Fatalf("isolate: %v", err)
	}
	runErr := cmd.Run()
	cleanup()
	debugBytes, _ := os.ReadFile(debugOut)
	t.Logf("fork runErr=%v output=%q debug=%q", runErr, out.String(), string(debugBytes))

	_, installErr := ts.InstallAction(ctx, "ts-lsp", nil, dependency.ActionInstall)
	t.Logf("ts-lsp install err=%v", installErr)
}
