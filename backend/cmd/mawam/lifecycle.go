package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

func runStart(args []string) error {
	f, err := parseServeFlags(args)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	res, err := launch.Start(context.Background(), launch.StartOptions{
		Executable: exe,
		Flags: launch.ServeFlags{
			Port: f.port, Bind: f.bind, Issuer: f.issuer, WebDir: f.webDir, OpenUI: f.openUI,
		},
		ServeArgs: args,
		Owner:     "cli",
		Out:       os.Stdout,
	})
	if err != nil {
		return err
	}
	if res.AlreadyRunning {
		fmt.Printf("Workspace is already running (pid %d) at %s\n", res.Instance.PID, res.URL)
		return nil
	}
	fmt.Printf("Workspace started (pid %d)\n", res.Instance.PID)
	fmt.Printf("  URL:      %s\n", res.URL)
	fmt.Printf("  Logs:     %s\n", res.LogFile)
	if _, err := os.Stat(res.BootstrapFile); err == nil {
		fmt.Printf("  Admin:    %s (bootstrap password in %s)\n", config.DefaultAdminEmail, res.BootstrapFile)
	}
	if f.openUI {
		openBrowser(res.URL)
	}
	return nil
}

func runStop(_ []string) error {
	paths := config.ResolveXDGPaths()
	res, err := launch.Stop(paths)
	if err != nil {
		return err
	}
	if !res.Stopped {
		fmt.Println("Workspace is not running.")
		return nil
	}
	if res.Forced {
		fmt.Printf("Workspace forcefully stopped (pid %d).\n", res.PID)
		return nil
	}
	fmt.Printf("Workspace stopped (pid %d).\n", res.PID)
	return nil
}

func runRestart(args []string) error {
	if err := runStop(nil); err != nil {
		return err
	}
	return runStart(args)
}

func runStatus(_ []string) error {
	paths := config.ResolveXDGPaths()
	pid, alive := readRunningPID(paths.PIDFile)
	inst, instErr := launch.ReadInstance(paths.InstanceFile)
	if !alive && instErr == nil && launch.ProcessAlive(inst.PID) {
		pid, alive = inst.PID, true
	}
	port := effectivePort("")
	healthy := waitForHealthy(port, 300*time.Millisecond)
	if alive {
		state := "starting/unhealthy"
		if healthy {
			state = "running"
		}
		if instErr == nil {
			port = inst.Port
			verify := "unverified"
			if launch.VerifyRuntime(inst, false) == nil {
				verify = "verified"
			}
			fmt.Printf("Status:   %s (pid %d, %s, %s)\n", state, pid, verify, inst.Owner)
			fmt.Printf("Version:  %s (commit %s)\n", inst.Version, inst.Revision)
		} else {
			fmt.Printf("Status:   %s (pid %d)\n", state, pid)
		}
		fmt.Printf("URL:      %s\n", localURL(port))
		fmt.Printf("Data dir: %s\n", paths.DataDir)
		fmt.Printf("Logs:     %s\n", paths.LogFile)
		return nil
	}
	if healthy {
		fmt.Printf("Status:   running (unmanaged foreground process) at %s\n", localURL(port))
		return nil
	}
	fmt.Println("Status:   stopped")
	return nil
}

func runLogs(args []string) error {
	var follow bool
	var tailLines int
	fsFlags := flag.NewFlagSet("logs", flag.ContinueOnError)
	fsFlags.BoolVar(&follow, "f", false, "Follow log output")
	fsFlags.IntVar(&tailLines, "tail", 100, "Number of lines to print")
	if err := fsFlags.Parse(args); err != nil {
		return err
	}
	paths := config.ResolveXDGPaths()
	f, err := os.Open(paths.LogFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Printf("No log file yet at %s\n", paths.LogFile)
			return nil
		}
		return err
	}
	defer func() { _ = f.Close() }()

	if err := printTailLines(f, tailLines); err != nil {
		return err
	}
	if !follow {
		return nil
	}
	buf := make([]byte, 4096)
	for {
		n, readErr := f.Read(buf)
		if n > 0 {
			_, _ = os.Stdout.Write(buf[:n])
		}
		if readErr == io.EOF {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		if readErr != nil {
			return readErr
		}
	}
}

func printTailLines(r io.Reader, maxLines int) error {
	return writeTailLines(r, os.Stdout, maxLines)
}

func writeTailLines(r io.Reader, w io.Writer, maxLines int) error {
	if maxLines <= 0 {
		maxLines = 100
	}
	ring := make([]string, 0, maxLines)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 16*1024), 1024*1024)
	for sc.Scan() {
		if len(ring) >= maxLines {
			copy(ring, ring[1:])
			ring = ring[:maxLines-1]
		}
		ring = append(ring, sc.Text())
	}
	if err := sc.Err(); err != nil {
		return err
	}
	for _, line := range ring {
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}

func readRunningPID(pidFile string) (int, bool) {
	b, err := os.ReadFile(pidFile)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	return pid, pidAlive(pid)
}

func pidAlive(pid int) bool {
	return launch.ProcessAlive(pid)
}

func waitForHealthy(port string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	client := http.Client{Timeout: 600 * time.Millisecond}
	target := "http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz"
	for {
		resp, err := client.Get(target)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return true
			}
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func effectivePort(flagPort string) string {
	if flagPort != "" {
		return flagPort
	}
	if v := os.Getenv("PORT"); v != "" {
		return v
	}
	if v := os.Getenv("DEFAULT_APP_PORT"); v != "" {
		return v
	}
	return "8787"
}

func localURL(port string) string {
	if v := strings.TrimRight(os.Getenv("ISSUER"), "/"); v != "" {
		return v
	}
	return "http://localhost:" + port
}

func stripOpenFlag(args []string) []string {
	return launch.StripOpenFlag(args)
}
