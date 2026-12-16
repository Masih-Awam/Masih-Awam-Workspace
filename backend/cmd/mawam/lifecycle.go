package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
)

func runStart(args []string) error {
	f, err := parseServeFlags(args)
	if err != nil {
		return err
	}
	paths, err := applyCLIConfigDefaults(f)
	if err != nil {
		return err
	}

	if pid, alive := readRunningPID(paths.PIDFile); alive {
		port := effectivePort(f.port)
		fmt.Printf("Workspace is already running (pid %d) at %s\n", pid, localURL(port))
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(paths.LogFile), 0o700); err != nil {
		return err
	}
	logFile, err := os.OpenFile(paths.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = logFile.Close() }()

	childArgs := append([]string{"serve"}, stripOpenFlag(args)...)
	cmd := exec.Command(exe, childArgs...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Stdin = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start background daemon: %w", err)
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()

	if err := os.WriteFile(paths.PIDFile, []byte(strconv.Itoa(pid)+"\n"), 0o600); err != nil {
		return err
	}

	port := effectivePort(f.port)
	if !waitForHealthy(port, 12*time.Second) {
		return fmt.Errorf("daemon started (pid %d) but /healthz did not answer in time; inspect %s", pid, paths.LogFile)
	}

	url := localURL(port)
	fmt.Printf("Workspace started (pid %d)\n", pid)
	fmt.Printf("  URL:      %s\n", url)
	fmt.Printf("  Logs:     %s\n", paths.LogFile)
	if _, err := os.Stat(paths.BootstrapFile); err == nil {
		fmt.Printf("  Admin:    %s (bootstrap password in %s)\n", config.DefaultAdminEmail, paths.BootstrapFile)
	}
	if f.openUI {
		openBrowser(url)
	}
	return nil
}

func runStop(_ []string) error {
	paths := config.ResolveXDGPaths()
	pid, alive := readRunningPID(paths.PIDFile)
	if !alive {
		_ = os.Remove(paths.PIDFile)
		fmt.Println("Workspace is not running.")
		return nil
	}

	_ = syscall.Kill(pid, syscall.SIGTERM)
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if !pidAlive(pid) {
			_ = os.Remove(paths.PIDFile)
			fmt.Printf("Workspace stopped (pid %d).\n", pid)
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	_ = os.Remove(paths.PIDFile)
	fmt.Printf("Workspace forcefully stopped (pid %d).\n", pid)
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
	port := effectivePort("")
	healthy := waitForHealthy(port, 300*time.Millisecond)
	if alive {
		state := "starting/unhealthy"
		if healthy {
			state = "running"
		}
		fmt.Printf("Status:   %s (pid %d)\n", state, pid)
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
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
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
	out := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--open" || a == "-open" {
			continue
		}
		out = append(out, a)
	}
	return out
}
