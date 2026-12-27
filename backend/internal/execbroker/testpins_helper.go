package execbroker

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// BuildHostTrustedPinsJSON resolves the given host tool binaries, hashes their canonical
// target paths, collects validated approved roots, and returns a JSON string suitable for
// MAWAM_TRUSTED_TOOLCHAINS_JSON in tests.
func BuildHostTrustedPinsJSON(tools ...string) (string, error) {
	if len(tools) == 0 {
		tools = []string{"go", "gopls", "rustc", "cargo", "node"}
	}
	var rustSysroot string
	if out, rErr := exec.Command("rustc", "--print", "sysroot").Output(); rErr == nil {
		rustSysroot = strings.TrimSpace(string(out))
	}

	pins := make(map[string]TrustedToolchainPin)
	for _, name := range tools {
		var rawPath string
		var err error
		if (name == "cargo" || name == "rustc") && rustSysroot != "" {
			cand := filepath.Join(rustSysroot, "bin", name)
			if info, sErr := os.Stat(cand); sErr == nil && !info.IsDir() {
				rawPath = cand
			}
		}
		if rawPath == "" {
			rawPath, err = exec.LookPath(name)
			if err != nil && name == "gopls" {
				if out, gErr := exec.Command("go", "env", "GOPATH").Output(); gErr == nil {
					if gp := strings.TrimSpace(string(out)); gp != "" {
						cand := filepath.Join(gp, "bin", "gopls")
						if info, sErr := os.Stat(cand); sErr == nil && !info.IsDir() {
							rawPath = cand
						}
					}
				}
			}
		}
		if rawPath == "" {
			continue
		}
		realBin, err := filepath.EvalSymlinks(rawPath)
		if err != nil {
			continue
		}
		b, err := os.ReadFile(realBin)
		if err != nil {
			continue
		}
		sum := sha256.Sum256(b)

		candidates := []string{filepath.Dir(realBin)}
		switch name {
		case "go", "gopls":
			if out, gErr := exec.Command("go", "env", "GOROOT").Output(); gErr == nil {
				if gr := strings.TrimSpace(string(out)); gr != "" {
					candidates = append(candidates, gr)
				}
			}
		case "rustc", "cargo":
			if rustSysroot != "" {
				candidates = append(candidates, rustSysroot)
			}
		case "node":
			prefix := filepath.Dir(filepath.Dir(realBin))
			if prefix != "/" && prefix != "." {
				candidates = append(candidates, prefix)
			}
		case "ffmpeg", "ffprobe", "python3", "pdftoppm":
			candidates = append(candidates, "/usr/lib", "/usr/share")
		case "make":
			candidates = append(candidates, "/usr/bin", "/bin")
		}

		var roots []string
		seen := map[string]bool{}
		for _, c := range candidates {
			if valid, vErr := validateApprovedRoot(c); vErr == nil && !seen[valid] {
				seen[valid] = true
				roots = append(roots, valid)
			}
		}
		if len(roots) == 0 {
			continue
		}
		pin := TrustedToolchainPin{
			BinaryPath:     realBin,
			ExpectedSHA256: hex.EncodeToString(sum[:]),
			ApprovedRoots:  roots,
		}
		switch name {
		case "gopls":
			pin.CompanionTools = []string{"go"}
		case "cargo":
			pin.CompanionTools = []string{"rustc"}
		}
		pins[name] = pin
	}
	raw, err := json.Marshal(pins)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
