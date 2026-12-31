package sandboxd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func writeSeatbeltProfile(spec shimSpec) (string, error) {
	var b strings.Builder
	allowSubpath := func(ops, p string) {
		p = filepath.Clean(p)
		if p == "" || p == "." || p == "/" {
			return
		}
		fmt.Fprintf(&b, "(allow %s (subpath %q))\n", ops, p)
		if resolved, rerr := filepath.EvalSymlinks(p); rerr == nil && resolved != p && resolved != "/" {
			fmt.Fprintf(&b, "(allow %s (subpath %q))\n", ops, resolved)
		}
	}
	b.WriteString("(version 1)\n")
	b.WriteString("(deny default)\n")
	b.WriteString("(allow process* signal sysctl-read mach-lookup ipc-posix-shm* ipc-posix-sem user-preference-read)\n")
	b.WriteString("(allow mach-register (global-name-prefix \"org.chromium.Chromium.MachPortRendezvousServer.\"))\n")
	b.WriteString("(allow iokit-open (iokit-user-client-class \"IOSurfaceRootUserClient\"))\n")
	b.WriteString("(allow file-read-metadata)\n")
	b.WriteString("(allow file-read* (literal \"/\"))\n")
	for _, ro := range []string{"/usr", "/bin", "/sbin", "/System", "/Library", "/private/etc", "/private/var/db", "/private/var/run", "/dev"} {
		fmt.Fprintf(&b, "(allow file-read* (subpath %q))\n", ro)
	}
	for _, exeDir := range []string{"/usr", "/bin", "/sbin", "/System", "/Library"} {
		fmt.Fprintf(&b, "(allow file-map-executable (subpath %q))\n", exeDir)
	}
	allowSubpath("file-read* file-map-executable", spec.ToolchainDir)
	for _, extra := range spec.ExtraReadPaths {
		allowSubpath("file-read* file-map-executable", extra)
	}
	if spec.Target != "" {
		allowSubpath("file-read* file-map-executable", filepath.Dir(spec.Target))
	}
	if selfExe, selfErr := os.Executable(); selfErr == nil {
		allowSubpath("file-read* file-map-executable", filepath.Dir(selfExe))
	}
	b.WriteString("(allow file-read* file-write* (literal \"/dev/null\") (literal \"/dev/zero\") (literal \"/dev/dtracehelper\"))\n")
	b.WriteString("(allow file-ioctl (literal \"/dev/null\") (literal \"/dev/zero\") (literal \"/dev/dtracehelper\"))\n")
	allowSubpath("file-read* file-write*", spec.WorkDir)
	allowSubpath("file-read* file-write*", spec.TmpDir)
	if spec.IsolateNet {
		b.WriteString("(deny network*)\n")
	} else if spec.AllowProvisioningEgress {
		b.WriteString("(allow network-bind (local ip \"localhost:*\"))\n")
		b.WriteString("(allow network-inbound (local ip \"localhost:*\"))\n")
		b.WriteString("(allow network-outbound)\n")
	} else if spec.RestrictEgress {
		// Runtime-specific egress boundary: only the allocated loopback listener port
		// may bind/receive inbound connections; outbound TCP/UDP/Unix network is denied.
		if spec.BindPort > 0 && spec.BindPort <= 65535 {
			fmt.Fprintf(&b, "(allow network-bind (local ip \"localhost:%d\"))\n", spec.BindPort)
			fmt.Fprintf(&b, "(allow network-inbound (local ip \"localhost:%d\"))\n", spec.BindPort)
		}
		b.WriteString("(deny network-outbound)\n")
	} else {
		b.WriteString("(allow network-bind (local ip \"localhost:*\"))\n")
		b.WriteString("(allow network-inbound (local ip \"localhost:*\"))\n")
		b.WriteString("(allow network-outbound (remote ip \"localhost:*\"))\n")
	}

	tmpParent := spec.TmpDir
	if tmpParent == "" {
		tmpParent = os.TempDir()
	}
	f, err := os.CreateTemp(tmpParent, "mawam-seatbelt-*.sb")
	if err != nil {
		return "", err
	}
	path := f.Name()
	if _, err := f.WriteString(b.String()); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}
