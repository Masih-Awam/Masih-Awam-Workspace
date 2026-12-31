//go:build (darwin && amd64) || (windows && amd64)

package sandboxd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

const nativeEgressResultPrefix = "MAWAM_NATIVE_EGRESS_RESULT="

type nativeEgressProbeResult struct {
	AllowedBind          bool `json:"allowedBind"`
	DisallowedBindDenied bool `json:"disallowedBindDenied"`
	OutboundDenied       bool `json:"outboundDenied"`
}

// TestNativeRuntimeEgressChild is re-executed inside the OS sandbox by the
// platform gate below. It exercises the actual sandboxed process boundary:
// bind the allocated port, attempt a different port bind, attempt outbound TCP,
// and serve one loopback connection for the parent host.
func TestNativeRuntimeEgressChild(t *testing.T) {
	if os.Getenv("MAWAM_NATIVE_EGRESS_CHILD") != "1" {
		t.Skip("helper process only")
	}
	allowedPort, err := strconv.Atoi(os.Getenv("MAWAM_NATIVE_ALLOWED_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	disallowedPort, err := strconv.Atoi(os.Getenv("MAWAM_NATIVE_DISALLOWED_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	outboundPort, err := strconv.Atoi(os.Getenv("MAWAM_NATIVE_OUTBOUND_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", allowedPort))
	if err != nil {
		t.Fatalf("allowed listener bind failed: %v", err)
	}
	defer func() { _ = ln.Close() }()
	result := nativeEgressProbeResult{AllowedBind: true}
	if badLn, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", disallowedPort)); err != nil {
		result.DisallowedBindDenied = true
	} else {
		_ = badLn.Close()
	}
	if conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", outboundPort), 750*time.Millisecond); err != nil {
		result.OutboundDenied = true
	} else {
		_ = conn.Close()
	}
	raw, _ := json.Marshal(result)
	fmt.Println(nativeEgressResultPrefix + string(raw))
	if tcpLn, ok := ln.(*net.TCPListener); ok {
		_ = tcpLn.SetDeadline(time.Now().Add(15 * time.Second))
	}
	conn, err := ln.Accept()
	if err != nil {
		t.Fatalf("accept host connection failed: %v", err)
	}
	_, _ = conn.Write([]byte("native-ok\n"))
	_ = conn.Close()
}

func nativeFreeLoopbackPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port, nil
}

func runNativeRuntimeEgressGate(t *testing.T, requireBindPortIsolation bool) {
	t.Helper()
	allowedPort, err := nativeFreeLoopbackPort()
	if err != nil {
		t.Fatal(err)
	}
	disallowedPort, err := nativeFreeLoopbackPort()
	if err != nil || disallowedPort == allowedPort {
		t.Fatalf("unable to allocate probe ports: %v", err)
	}
	external, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = external.Close() }()
	go func() {
		for {
			c, acceptErr := external.Accept()
			if acceptErr != nil {
				return
			}
			_ = c.Close()
		}
	}()
	outboundPort := external.Addr().(*net.TCPAddr).Port
	workDir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestNativeRuntimeEgressChild$", "-test.count=1")
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(),
		"MAWAM_NATIVE_EGRESS_CHILD=1",
		"MAWAM_NATIVE_ALLOWED_PORT="+strconv.Itoa(allowedPort),
		"MAWAM_NATIVE_DISALLOWED_PORT="+strconv.Itoa(disallowedPort),
		"MAWAM_NATIVE_OUTBOUND_PORT="+strconv.Itoa(outboundPort),
	)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	cleanup, err := PrepareIsolatedWorkload("native-egress-gate", workDir, cmd, SandboxOptions{
		RestrictEgress: true,
		BindPort:       allowedPort,
	})
	if err != nil {
		t.Fatalf("prepare isolated workload: %v", err)
	}
	if err := cmd.Start(); err != nil {
		cleanup()
		t.Fatalf("start sandboxed gate process: %v", err)
	}
	var hostReply string
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		if err := cmd.ProcessState; err != nil {
			break
		}
		conn, dialErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", allowedPort), 250*time.Millisecond)
		if dialErr == nil {
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			buf := make([]byte, 32)
			n, _ := conn.Read(buf)
			hostReply = strings.TrimSpace(string(buf[:n]))
			_ = conn.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	waitErr := cmd.Wait()
	cleanup()
	if hostReply != "native-ok" {
		t.Fatalf("host listener check failed: reply=%q waitErr=%v output=%s", hostReply, waitErr, out.String())
	}
	if waitErr != nil {
		t.Fatalf("sandboxed child failed: %v output=%s", waitErr, out.String())
	}
	re := regexp.MustCompile(nativeEgressResultPrefix + `(\{[^\n]*\})`)
	m := re.FindStringSubmatch(out.String())
	if len(m) != 2 {
		t.Fatalf("child result line missing: %s", out.String())
	}
	var got nativeEgressProbeResult
	if err := json.Unmarshal([]byte(m[1]), &got); err != nil {
		t.Fatalf("decode child result %q: %v", m[1], err)
	}
	if !got.AllowedBind || !got.OutboundDenied {
		t.Fatalf("native egress policy did not enforce expected allow/deny/listener behavior: %+v", got)
	}
	if requireBindPortIsolation && !got.DisallowedBindDenied {
		t.Fatalf("native bind-port isolation did not deny an unallocated loopback bind: %+v", got)
	}
}
