//go:build unix

package sandboxd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestRuntimeManager_StopLockedGuardsGeneration(t *testing.T) {
	if !DetectCapabilities().RuntimeEgressIsolation {
		t.Skip("runtime egress isolation is disabled on this platform until native enforcement verification")
	}
	rm := NewRuntimeManager()
	dir1 := t.TempDir()
	dir2 := t.TempDir()

	cmd1 := exec.Command("sleep", "30")
	if _, err := rm.launchProcessWithContext(context.Background(), "proj-gen", 1, "html", dir1, 0, cmd1, WorkloadLimits{}); err != nil {
		t.Fatalf("launch gen 1 failed: %v", err)
	}
	defer func() {
		_ = rm.Stop("proj-gen")
	}()

	// Simulate gen 2 replacing gen 1 in rm.procs before gen 1 exits.
	cmd2 := exec.Command("sleep", "30")
	if _, err := rm.launchProcessWithContext(context.Background(), "proj-gen", 2, "html", dir2, 0, cmd2, WorkloadLimits{}); err != nil {
		t.Fatalf("launch gen 2 failed: %v", err)
	}

	// Kill gen 1 directly; monitor exit goroutine must not mark gen 2 as stopped.
	_ = cmd1.Process.Kill()
	time.Sleep(100 * time.Millisecond)

	rm.mu.Lock()
	cur := rm.procs["proj-gen"]
	rm.mu.Unlock()
	if cur == nil || cur.generation != 2 || !cur.running {
		t.Fatalf("expected gen 2 to remain running, got %+v", cur)
	}

	// Clean up gen 2 properly.
	st := rm.Stop("proj-gen")
	if st.Running {
		t.Fatalf("expected gen 2 to stop after Stop(), got running=true")
	}
}

func TestRuntimeManager_CancelledContextAbortsLaunchAndCleansWorkDir(t *testing.T) {
	if !DetectCapabilities().RuntimeEgressIsolation {
		t.Skip("runtime egress isolation is disabled on this platform until native enforcement verification")
	}
	rm := NewRuntimeManager()
	workDir, err := os.MkdirTemp("", "mawam-cancel-*")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	cmd := exec.Command("sleep", "5")
	_, err = rm.launchProcessWithContext(ctx, "proj-cancel", 1, "html", workDir, 0, cmd, WorkloadLimits{})
	if err == nil {
		_ = rm.Stop("proj-cancel")
		t.Fatal("expected error for cancelled context")
	}
	if _, statErr := os.Stat(workDir); !os.IsNotExist(statErr) {
		t.Fatalf("expected workDir %q to be cleaned up on cancelled launch", workDir)
	}
}

func TestRuntimeManager_PerProjectLockSerializesSameProject(t *testing.T) {
	if !DetectCapabilities().RuntimeEgressIsolation {
		t.Skip("runtime egress isolation is disabled on this platform until native enforcement verification")
	}
	rm := NewRuntimeManager()
	var wg sync.WaitGroup
	inFlight := 0
	maxConcurrent := 0
	var checkMu sync.Mutex

	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock := rm.lockProject("same-proj")
			defer unlock()

			checkMu.Lock()
			inFlight++
			if inFlight > maxConcurrent {
				maxConcurrent = inFlight
			}
			checkMu.Unlock()

			time.Sleep(10 * time.Millisecond)

			checkMu.Lock()
			inFlight--
			checkMu.Unlock()
		}()
	}
	wg.Wait()

	if maxConcurrent != 1 {
		t.Fatalf("expected per-project lock to serialize callers (maxConcurrent=1), got %d", maxConcurrent)
	}
}

func TestRuntimeManager_ReadinessCancellationTerminatesWorkload(t *testing.T) {
	if !DetectCapabilities().RuntimeEgressIsolation {
		t.Skip("runtime egress isolation is disabled on this platform until native enforcement verification")
	}
	rm := NewRuntimeManager()
	workDir, err := os.MkdirTemp("", "mawam-ready-cancel-*")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	unusedPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()

	// Process stays alive without ever listening on unusedPort.
	cmd := exec.Command("sh", "-c", "sleep 30 & wait")
	_, err = rm.launchProcessWithContext(ctx, "proj-ready-cancel", 1, "nodejs", workDir, unusedPort, cmd, WorkloadLimits{})
	if !errors.Is(err, context.DeadlineExceeded) {
		_ = rm.Stop("proj-ready-cancel")
		t.Fatalf("expected context.DeadlineExceeded during readiness polling, got %v", err)
	}
	st := rm.Status("proj-ready-cancel")
	if st.Running {
		t.Fatalf("expected Running=false after cancelled readiness, got true")
	}
	if _, statErr := os.Stat(workDir); !os.IsNotExist(statErr) {
		t.Fatalf("expected workDir %q to be removed after readiness cancellation", workDir)
	}
}

func TestRuntimeManager_StopKillsDescendantsEvenAfterLeaderExitsOnSIGTERM(t *testing.T) {
	if !DetectCapabilities().RuntimeEgressIsolation {
		t.Skip("runtime egress isolation is disabled on this platform until native enforcement verification")
	}
	if _, err := exec.LookPath("flock"); err != nil {
		t.Skip("flock utility is unavailable on this host")
	}
	rm := NewRuntimeManager()
	workDir := t.TempDir()
	lockFile := filepath.Join(workDir, "child.lock")
	readyFile := filepath.Join(workDir, "child.ready")

	// Leader traps SIGTERM and exits 0 immediately after spawning a detached background child
	// that holds an exclusive flock on lockFile (observable across PID namespaces).
	script := fmt.Sprintf(`flock -x %q sh -c 'echo ready > %q; sleep 30' & trap 'exit 0' TERM; wait`, lockFile, readyFile)
	cmd := exec.Command("sh", "-c", script)
	if _, err := rm.launchProcessWithContext(context.Background(), "proj-descendant", 1, "html", workDir, 0, cmd, WorkloadLimits{}); err != nil {
		t.Fatalf("launch failed: %v", err)
	}

	ready := false
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(readyFile); err == nil {
			ready = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !ready {
		_ = rm.Stop("proj-descendant")
		t.Fatal("background child did not acquire lock")
	}

	f, err := os.OpenFile(lockFile, os.O_RDONLY, 0)
	if err != nil {
		_ = rm.Stop("proj-descendant")
		t.Fatalf("open lock file failed: %v", err)
	}
	defer func() { _ = f.Close() }()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); !errors.Is(err, syscall.EWOULDBLOCK) {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = rm.Stop("proj-descendant")
		t.Fatalf("expected descendant to hold flock before Stop, got err=%v", err)
	}

	st := rm.Stop("proj-descendant")
	if st.Running {
		t.Fatalf("expected Running=false after Stop")
	}
	// Verify the descendant process is actually gone by acquiring the flock it held.
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("expected descendant lock to be released after Stop, got err=%v", err)
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
