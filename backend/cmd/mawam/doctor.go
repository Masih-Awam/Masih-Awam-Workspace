package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/webui"
)

type doctorReport struct {
	OK             bool                         `json:"ok"`
	Version        string                       `json:"version"`
	Revision       string                       `json:"revision"`
	OS             string                       `json:"os"`
	Arch           string                       `json:"arch"`
	Paths          config.XDGPaths              `json:"paths"`
	EmbeddedWebUI  bool                         `json:"embeddedWebUI"`
	Sandbox        sandboxd.SandboxCapabilities `json:"sandbox"`
	StrictReady    bool                         `json:"strictReady"`
	BwrapPath      string                       `json:"bwrapPath,omitempty"`
	SystemNodePath string                       `json:"systemNodePath,omitempty"`
	ServerHealthy  bool                         `json:"serverHealthy"`
}

func buildDoctorReport() doctorReport {
	paths := config.ResolveXDGPaths()
	caps := sandboxd.DetectCapabilities()
	_, embedded := webui.DistFS()
	bwrapPath, _ := exec.LookPath("bwrap")
	nodePath, _ := exec.LookPath("node")
	healthy := waitForHealthy(effectivePort(""), 400*time.Millisecond)
	return doctorReport{
		OK:             caps.StrictReady(),
		Version:        buildinfo.DisplayVersion(),
		Revision:       buildinfo.Revision,
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		Paths:          paths,
		EmbeddedWebUI:  embedded,
		Sandbox:        caps,
		StrictReady:    caps.StrictReady(),
		BwrapPath:      bwrapPath,
		SystemNodePath: nodePath,
		ServerHealthy:  healthy,
	}
}

func runDoctor(args []string) error {
	var asJSON bool
	fsFlags := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fsFlags.BoolVar(&asJSON, "json", false, "Emit JSON report")
	if err := fsFlags.Parse(args); err != nil {
		return err
	}

	r := buildDoctorReport()
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(r); err != nil {
			return err
		}
		if !r.OK {
			if r.Sandbox.SetupRequired && r.Sandbox.SetupCommand != "" {
				return fmt.Errorf("native Windows sandbox setup is required: run `%s` and approve the UAC prompt", r.Sandbox.SetupCommand)
			}
			if r.Sandbox.BlockedReason != "" {
				return fmt.Errorf("strict OS sandbox is not ready: %s", r.Sandbox.BlockedReason)
			}
			return fmt.Errorf("strict OS sandbox required but active driver is %s", r.Sandbox.ActiveDriver)
		}
		return nil
	}

	fmt.Printf("Masih Awam Workspace Doctor (%s %s/%s, commit %s)\n", r.Version, r.OS, r.Arch, r.Revision)
	fmt.Printf("  Data dir:        %s\n", r.Paths.DataDir)
	fmt.Printf("  State dir:       %s\n", r.Paths.StateDir)
	fmt.Printf("  Config dir:      %s\n", r.Paths.ConfigDir)
	fmt.Printf("  Projects dir:    %s\n", r.Paths.ProjectsDir)
	fmt.Printf("  Embedded web UI: %t\n", r.EmbeddedWebUI)
	fmt.Printf("  Sandbox driver:  %s (bwrap=%t, landlock_abi=%d, seatbelt=%t, strict_ready=%t)\n",
		r.Sandbox.ActiveDriver, r.Sandbox.BwrapAvailable, r.Sandbox.LandlockABI, r.Sandbox.Seatbelt, r.StrictReady)
	fmt.Printf("  Sandbox policy:  filesystem=%t process=%t network=%t resources=%t storage_quota=%t\n",
		r.Sandbox.FilesystemIsolation, r.Sandbox.ProcessIsolation, r.Sandbox.NetworkIsolation, r.Sandbox.ResourceLimits, r.Sandbox.StorageQuotaIsolation)
	if r.Sandbox.BlockedReason != "" {
		fmt.Printf("  Sandbox guidance: %s\n", r.Sandbox.BlockedReason)
	}
	if r.Sandbox.SetupCommand != "" {
		fmt.Printf("  Setup command:   %s\n", r.Sandbox.SetupCommand)
	}
	if r.BwrapPath != "" {
		fmt.Printf("  bwrap path:      %s\n", r.BwrapPath)
	}
	if r.SystemNodePath != "" {
		fmt.Printf("  System node:     %s\n", r.SystemNodePath)
	}
	fmt.Printf("  Server healthy:  %t\n", r.ServerHealthy)

	if !r.OK {
		if r.Sandbox.SetupRequired {
			return fmt.Errorf("native Windows sandbox setup is required: run `%s` and approve the UAC prompt", r.Sandbox.SetupCommand)
		}
		if r.Sandbox.BlockedReason != "" {
			return fmt.Errorf("strict OS sandbox is not ready: %s", r.Sandbox.BlockedReason)
		}
		return fmt.Errorf("WORKLOAD_REQUIRE_OS_SANDBOX=true requires bwrap, Linux Landlock, macOS sandbox-exec, or the native Windows restricted driver")
	}
	return nil
}
