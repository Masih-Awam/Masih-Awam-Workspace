//go:build linux

package sandboxd

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestLiveContainerIsolation verifies real Linux UID/GID, 0700 directory, credential-file,
// network namespace (CLONE_NEWNET), and descendant-cleanup isolation when executed as root
// inside a container (e.g. `docker run --rm --cap-add=SETUID,SETGID,CHOWN,FOWNER,SYS_ADMIN`).
func TestLiveContainerIsolation(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root (run inside container with runner capabilities)")
	}
	t.Setenv("WORKLOAD_REQUIRE_UID_ISOLATION", "true")
	t.Setenv("WORKLOAD_ISOLATE_NETWORK", "true")

	tmpRoot := t.TempDir()
	_ = os.Chmod(filepath.Dir(tmpRoot), 0o755)
	_ = os.Chmod(tmpRoot, 0o755)
	// 1. Credential exclusion: runner token file mode 0640 owned by 0:65532.
	tokenFile := filepath.Join(tmpRoot, "runner-token")
	if err := os.WriteFile(tokenFile, []byte("super-secret-runner-token"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(tokenFile, 0, 65532); err != nil {
		t.Fatal(err)
	}

	// 2. Cross-project 0700 directory owned by a different UID.
	otherDir := filepath.Join(tmpRoot, "other-project")
	if err := os.MkdirAll(otherDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otherDir, "secret.txt"), []byte("other-proj-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(otherDir, 60099, 60099); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chown(otherDir, 0, 0) }()

	// 3. Parent-namespace TCP listener that an isolated CLONE_NEWNET workload must NOT reach.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	parentPort := ln.Addr().(*net.TCPAddr).Port

	workDir := filepath.Join(tmpRoot, "proj-a")
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chown(workDir, 0, 0) }()
	pidFile := filepath.Join(workDir, "child.pid")
	script := fmt.Sprintf(`
set -e
if cat %q 2>/dev/null; then echo "FAIL: read runner token"; exit 10; fi
if cat %q 2>/dev/null; then echo "FAIL: read other project"; exit 11; fi
if nc -z -w 1 127.0.0.1 %d 2>/dev/null; then echo "FAIL: reached parent netns"; exit 12; fi
sleep 30 >/dev/null 2>&1 &
echo $! > %q
echo "ISOLATION_OK"
`, tokenFile, filepath.Join(otherDir, "secret.txt"), parentPort, pidFile)

	cmd := exec.CommandContext(context.Background(), "sh", "-c", script)
	cmd.Dir = workDir
	lim := DefaultBuildLimits()
	cg, releaseUID, err := prepareIsolatedWorkloadWithCgroup("container-iso:a", workDir, cmd, lim, true)
	if err != nil {
		t.Fatalf("prepareIsolatedWorkloadWithCgroup: %v", err)
	}
	defer releaseUID()

	out, runErr := cmd.CombinedOutput()
	if runErr != nil || !strings.Contains(string(out), "ISOLATION_OK") {
		t.Fatalf("container isolation check failed: err=%v out=%s", runErr, string(out))
	}

	// Verify descendant cleanup kills background sleep before UID release.
	rawPid, err := os.ReadFile(pidFile)
	if err == nil {
		if childPid, pErr := strconv.Atoi(strings.TrimSpace(string(rawPid))); pErr == nil && childPid > 0 {
			if !terminateAndVerifyWorkload(cmd.Process.Pid, nil, cg) {
				t.Fatalf("expected terminateAndVerifyWorkload to confirm teardown")
			}
			time.Sleep(50 * time.Millisecond)
			if kErr := syscall.Kill(childPid, 0); kErr == nil {
				_ = syscall.Kill(childPid, syscall.SIGKILL)
				t.Fatalf("expected descendant pid %d to be terminated", childPid)
			}
		}
	}
}

func TestCgroupFailClosedWhenRequiredAndUnavailable(t *testing.T) {
	if _, err := resolveWritableCgroupParent(); err == nil {
		t.Skip("writable cgroup v2 parent is available in this environment")
	}
	t.Setenv("WORKLOAD_REQUIRE_CGROUP_LIMITS", "true")
	if _, err := createWorkloadCgroup("fail-closed-test", DefaultBuildLimits()); err == nil {
		t.Fatal("expected createWorkloadCgroup to fail closed when WORKLOAD_REQUIRE_CGROUP_LIMITS=true")
	}
}

func TestTerminateUnconfirmedQuarantinesUID(t *testing.T) {
	badDir := filepath.Join(t.TempDir(), "non-empty-dir")
	if err := os.MkdirAll(filepath.Join(badDir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Fake cgroup pointing to a non-removable directory so killAndWait returns an error.
	cg := &workloadCgroup{path: badDir, fd: -1}
	if terminateAndVerifyWorkload(0, nil, cg) {
		t.Fatal("expected terminateAndVerifyWorkload to return false when cgroup removal fails")
	}
}
