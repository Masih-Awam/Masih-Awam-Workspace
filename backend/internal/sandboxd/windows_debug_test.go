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
	var nodeBin, toolchainDir string
	if os.Getenv("MAWAM_DEBUG_HOST_NODE") == "1" {
		found, lookErr := exec.LookPath("node")
		if lookErr != nil {
			t.Fatalf("lookpath node: %v", lookErr)
		}
		nodeBin = found
		toolchainDir = filepath.Dir(found)
	} else {
		if _, err := ts.InstallAction(ctx, "nodejs", nil, dependency.ActionInstall); err != nil {
			t.Fatalf("install nodejs: %v", err)
		}
		nodeBin = nodeStackBinary(ts.stackDir("nodejs"))
		toolchainDir = ts.stackDir("nodejs")
	}
	work := t.TempDir()
	home, tmp, err := prepareWorkloadDirs(work)
	if err != nil {
		t.Fatal(err)
	}
	debugOut := filepath.Join(work, "debug-out.txt")
	childScript := `process.on("message", (m) => { process.send({ echo: m, pid: process.pid }); });
setTimeout(() => process.exit(0), 4500);
`
	mainScript := `import { fork, spawn } from "node:child_process";
import fs from "node:fs";
import net from "node:net";
const log = (s) => fs.appendFileSync(process.env.DEBUG_OUT, s + "\n");
log("parent started pid=" + process.pid + " exec=" + process.execPath + " cwd=" + process.cwd());
function tryOp(name, fn) {
  try {
    const r = fn();
    log(name + " ok pid=" + (r && r.pid));
    return r;
  } catch (e) {
    log(name + " err=" + (e && e.code) + " " + (e && e.message));
    return null;
  }
}
tryOp("spawn-ignore", () => spawn(process.execPath, ["-e", "process.exit(0)"], { stdio: "ignore" }));
tryOp("spawn-pipe", () => spawn(process.execPath, ["-e", "process.exit(0)"], { stdio: ["pipe", "pipe", "pipe"] }));
tryOp("spawn-inherit", () => spawn(process.execPath, ["-e", "process.exit(0)"], { stdio: "inherit" }));
tryOp("spawn-fork", () => fork(process.env.CHILD_PATH, [], { silent: true, stdio: ["pipe", "pipe", "pipe", "ipc"] }));
const pipeName = "\\\\.\\pipe\\mawam-debug-" + process.pid;
const srv = net.createServer((sock) => { log("pipe server connected"); sock.end("ok"); });
srv.on("error", (e) => log("pipe server err=" + (e && e.code) + " " + (e && e.message)));
try {
  srv.listen(pipeName, () => {
    log("pipe listen ok " + pipeName);
    const c = net.connect(pipeName, () => log("pipe connect ok"));
    c.on("data", (d) => { log("pipe data " + d.toString()); c.end(); srv.close(); });
    c.on("error", (e) => log("pipe client err=" + (e && e.code) + " " + (e && e.message)));
  });
} catch (e) {
  log("pipe listen throw=" + (e && e.code) + " " + (e && e.message));
}
setTimeout(() => { log("timeout parent"); process.exit(0); }, 5000);
`
	if err := os.WriteFile(filepath.Join(work, "child.cjs"), []byte(childScript), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "main.mjs"), []byte(mainScript), 0o644); err != nil {
		t.Fatal(err)
	}
	env := append([]string{"PATH=" + sandboxPathEnv(filepath.Dir(nodeBin))}, platformRuntimeEnv(home, tmp)...)
	env = append(env, "DEBUG_OUT="+debugOut, "CHILD_PATH="+filepath.Join(work, "child.cjs"), "NODE_OPTIONS=--max-old-space-size=512")
	cmd := exec.CommandContext(ctx, nodeBin, filepath.Join(work, "main.mjs"))
	cmd.Dir = work
	cmd.Env = env
	var out limitedBuffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cleanup, err := prepareIsolatedWorkloadWithOptions("debug-fork", work, cmd, SandboxOptions{
		ToolchainDir: toolchainDir,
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
}
