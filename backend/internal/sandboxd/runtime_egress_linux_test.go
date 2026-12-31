//go:build linux

package sandboxd

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRuntimeEgressIsolationFailsClosedWithoutKernelNetSupport(t *testing.T) {
	legacyBwrap := SandboxCapabilities{ActiveDriver: DriverBwrap, FilesystemIsolation: true, ProcessIsolation: true, NetworkIsolation: true, RuntimeEgressIsolation: false}
	if err := validateWorkloadAdmission(legacyBwrap, SandboxOptions{RestrictEgress: true, BindPort: 41000}); err == nil {
		t.Fatal("runtime egress isolation must fail closed when bwrap cannot enforce shared-network bind-only policy")
	}
	withLandlock := legacyBwrap
	withLandlock.RuntimeEgressIsolation = true
	if err := validateWorkloadAdmission(withLandlock, SandboxOptions{RestrictEgress: true, BindPort: 41000}); err != nil {
		t.Fatalf("expected bind-only egress admission to pass: %v", err)
	}
	if err := validateWorkloadAdmission(withLandlock, SandboxOptions{RestrictEgress: true}); err != nil {
		t.Fatalf("runtime egress isolation without an allocated bind port must deny all network without failing admission: %v", err)
	}
	if err := validateWorkloadAdmission(withLandlock, SandboxOptions{RestrictEgress: true, BindPort: 70000}); err == nil {
		t.Fatal("runtime egress isolation with an out-of-range port must be rejected")
	}
}

func TestRuntimeEgressIsolationPreservesSharedNetworkBwrapArgs(t *testing.T) {
	workDir := t.TempDir()
	bwrapDir := t.TempDir()
	bwrap := filepath.Join(bwrapDir, "bwrap")
	if err := os.WriteFile(bwrap, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bwrapDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	spec, err := buildShimSpec(workDir, &exec.Cmd{Path: "/bin/true", Args: []string{"true"}}, SandboxOptions{
		RestrictEgress: true,
		BindPort:       41234,
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !spec.RestrictEgress || spec.IsolateNet {
		t.Fatalf("unexpected shared-network egress spec: %+v", spec)
	}
	cmd := &exec.Cmd{Args: []string{"true"}}
	if err := wrapCmdWithBwrap(cmd, spec); err != nil {
		t.Fatal(err)
	}
	for _, arg := range cmd.Args {
		if arg == "--unshare-net" {
			t.Fatalf("shared-network runtime bwrap arguments must not unshare the network namespace: %q", cmd.Args)
		}
	}
}

func TestRuntimeEgressIsolationEnforcedForSandboxedProcess(t *testing.T) {
	caps := DetectCapabilities()
	if !caps.RuntimeEgressIsolation {
		t.Skip("active driver cannot enforce runtime egress isolation on this host")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required for the egress isolation probe")
	}
	external, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer external.Close()
	allowedPort := freePortForTest(t)
	deniedPort := freePortForTest(t)
	externalPort := external.Addr().(*net.TCPAddr).Port
	script := `import socket, sys
allowed, denied, external = map(int, sys.argv[1:4])
s = socket.socket()
s.bind(("127.0.0.1", allowed)); print("BIND_ALLOWED")
s.close()
try:
    d = socket.socket(); d.bind(("127.0.0.1", denied)); print("BIND_DENIED_UNEXPECTED")
except PermissionError: print("BIND_DENIED")
try:
    c = socket.socket(); c.settimeout(1); c.connect(("127.0.0.1", external)); print("CONNECT_UNEXPECTED")
except PermissionError: print("CONNECT_DENIED")
except OSError as e: print("CONNECT_UNEXPECTED_" + type(e).__name__)
try:
    socket.socket(socket.AF_INET, socket.SOCK_DGRAM); print("UDP_UNEXPECTED")
except PermissionError: print("UDP_DENIED")
`
	workDir := t.TempDir()
	cmd := exec.Command(python, "-c", script, fmt.Sprint(allowedPort), fmt.Sprint(deniedPort), fmt.Sprint(externalPort))
	cmd.Dir = workDir
	cleanup, err := PrepareIsolatedWorkload("runtime-egress-test", workDir, cmd, SandboxOptions{
		RestrictEgress: true,
		BindPort:       allowedPort,
	})
	if err != nil {
		t.Fatalf("prepare isolated runtime workload: %v", err)
	}
	defer cleanup()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sandboxed egress probe failed: %v: %s", err, out)
	}
	for _, want := range []string{"BIND_ALLOWED", "BIND_DENIED", "CONNECT_DENIED", "UDP_DENIED"} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("egress probe missing %q: %s", want, out)
		}
	}
	for _, bad := range []string{"UNEXPECTED"} {
		if strings.Contains(string(out), bad) {
			t.Fatalf("egress probe showed an unexpected allow: %s", out)
		}
	}
}

func freePortForTest(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}
