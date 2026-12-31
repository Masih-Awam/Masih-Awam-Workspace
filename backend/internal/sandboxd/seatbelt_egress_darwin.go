//go:build darwin

package sandboxd

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

const seatbeltEgressProbeArg = "__mawam_seatbelt_egress_probe__"

func init() {
	if len(os.Args) >= 2 && os.Args[1] == seatbeltEgressProbeArg {
		os.Exit(runSeatbeltEgressProbeChild(os.Args[2:]))
	}
}

type seatbeltEgressProbeResult struct {
	AllowedBind          bool `json:"allowedBind"`
	DisallowedBindDenied bool `json:"disallowedBindDenied"`
	OutboundDenied       bool `json:"outboundDenied"`
}

func runSeatbeltEgressProbeChild(args []string) int {
	if len(args) != 3 {
		return 2
	}
	allowedPort, err1 := strconv.Atoi(args[0])
	disallowedPort, err2 := strconv.Atoi(args[1])
	outboundPort, err3 := strconv.Atoi(args[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return 2
	}
	result := seatbeltEgressProbeResult{}
	if ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(allowedPort))); err == nil {
		result.AllowedBind = true
		_ = ln.Close()
	}
	if ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(disallowedPort))); err != nil {
		result.DisallowedBindDenied = true
	} else {
		_ = ln.Close()
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(outboundPort)), 500*time.Millisecond)
	if err != nil {
		result.OutboundDenied = true
	} else {
		_ = conn.Close()
	}
	enc := json.NewEncoder(os.Stdout)
	if err := enc.Encode(result); err != nil {
		return 1
	}
	return 0
}

func freeLoopbackProbePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port, nil
}

func runSeatbeltRuntimeEgressProbe() bool {
	allowedPort, err := freeLoopbackProbePort()
	if err != nil {
		return false
	}
	disallowedPort, err := freeLoopbackProbePort()
	if err != nil || disallowedPort == allowedPort {
		return false
	}
	external, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return false
	}
	defer func() { _ = external.Close() }()
	outboundPort := external.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			c, acceptErr := external.Accept()
			if acceptErr != nil {
				return
			}
			_ = c.Close()
		}
	}()
	tmpDir, err := os.MkdirTemp("", "mawam-seatbelt-probe-*")
	if err != nil {
		return false
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	profilePath, err := writeSeatbeltProfile(shimSpec{
		WorkDir:        tmpDir,
		TmpDir:         tmpDir,
		RestrictEgress: true,
		BindPort:       allowedPort,
	})
	if err != nil {
		return false
	}
	defer func() { _ = os.Remove(profilePath) }()
	selfExe, err := os.Executable()
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, seatbeltBin, "-f", profilePath, selfExe, seatbeltEgressProbeArg,
		strconv.Itoa(allowedPort), strconv.Itoa(disallowedPort), strconv.Itoa(outboundPort))
	cmd.Env = append(os.Environ(), "MAWAM_SEATBELT_EGRESS_PROBE=1")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	var got seatbeltEgressProbeResult
	if err := json.Unmarshal(out, &got); err != nil {
		return false
	}
	return got.AllowedBind && got.DisallowedBindDenied && got.OutboundDenied
}

var (
	seatbeltRuntimeProbeOnce sync.Once
	seatbeltRuntimeProbeOK   bool
)

// probeSeatbeltRuntimeEgress verifies the native Seatbelt bind-port-only
// profile behavior by executing a disposable probe under sandbox-exec. The
// capability is advertised only when seatbelt actually allows the allocated
// loopback bind, denies another loopback bind, and denies outbound TCP.
func probeSeatbeltRuntimeEgress() bool {
	seatbeltRuntimeProbeOnce.Do(func() {
		seatbeltRuntimeProbeOK = runSeatbeltRuntimeEgressProbe()
	})
	return seatbeltRuntimeProbeOK
}
