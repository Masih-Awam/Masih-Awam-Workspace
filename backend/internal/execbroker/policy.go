package execbroker

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var ErrInvalidPinConfig = errors.New("invalid trusted toolchain pin configuration")

// TrustedToolchainPin defines an operator-approved toolchain binary, expected SHA-256,
// expected version prefix, canonical read-only runtime roots, and required companion tools.
type TrustedToolchainPin struct {
	BinaryPath      string   `json:"binaryPath"`
	ExpectedSHA256  string   `json:"expectedSha256"`
	ExpectedVersion string   `json:"expectedVersion"`
	ApprovedRoots   []string `json:"approvedRoots"`
	CompanionTools  []string `json:"companionTools,omitempty"`
}

func isValidSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

func forbiddenHostRoots() []string {
	var out []string
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		home = filepath.Clean(home)
		if resolved, rErr := filepath.EvalSymlinks(home); rErr == nil {
			out = append(out, resolved)
		}
		out = append(out, home)
	}
	return out
}

// validateApprovedRoot resolves symlinks and rejects "/", "/home", user $HOME,
// and host credential/config directories (.cargo, .ssh, .config, .aws, .gnupg, .npmrc).
func validateApprovedRoot(root string) (string, error) {
	clean := filepath.Clean(strings.TrimSpace(root))
	if clean == "" || !filepath.IsAbs(clean) {
		return "", fmt.Errorf("%w: approved root %q must be absolute", ErrInvalidPinConfig, root)
	}
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", fmt.Errorf("%w: approved root %q: %v", ErrInvalidPinConfig, root, err)
	}
	resolved = filepath.Clean(resolved)
	if resolved == "/" || resolved == "/home" || resolved == "/Users" || resolved == "/root" || resolved == "/etc" || resolved == "/var" {
		return "", fmt.Errorf("%w: forbidden broad root %q", ErrInvalidPinConfig, resolved)
	}
	for _, h := range forbiddenHostRoots() {
		if resolved == h {
			return "", fmt.Errorf("%w: forbidden user home root %q", ErrInvalidPinConfig, resolved)
		}
	}
	lower := strings.ToLower(filepath.ToSlash(resolved))
	if vol := filepath.VolumeName(resolved); vol != "" && filepath.Clean(resolved) == vol+string(os.PathSeparator) {
		return "", fmt.Errorf("%w: forbidden broad root %q", ErrInvalidPinConfig, resolved)
	}
	for _, seg := range []string{"/.cargo", "/.ssh", "/.config", "/.aws", "/.gnupg", "/.kube", "/.docker", "/.rustup"} {
		if strings.HasSuffix(lower, seg) || strings.Contains(lower, seg+"/") {
			return "", fmt.Errorf("%w: forbidden credential/config root %q", ErrInvalidPinConfig, resolved)
		}
	}
	return resolved, nil
}

// LoadTrustedPins loads optional operator-configured trusted toolchain descriptors
// from MAWAM_TRUSTED_TOOLCHAINS_FILE or MAWAM_TRUSTED_TOOLCHAINS_JSON.
func LoadTrustedPins() (map[string]TrustedToolchainPin, bool, error) {
	raw := strings.TrimSpace(os.Getenv("MAWAM_TRUSTED_TOOLCHAINS_JSON"))
	if raw == "" {
		if file := strings.TrimSpace(os.Getenv("MAWAM_TRUSTED_TOOLCHAINS_FILE")); file != "" {
			b, err := os.ReadFile(file)
			if err != nil {
				return nil, true, fmt.Errorf("%w: read %s: %v", ErrInvalidPinConfig, file, err)
			}
			raw = strings.TrimSpace(string(b))
		}
	}
	if raw == "" {
		if strings.EqualFold(strings.TrimSpace(os.Getenv("MAWAM_REQUIRE_TRUSTED_TOOLCHAINS")), "true") {
			return nil, true, fmt.Errorf("%w: MAWAM_REQUIRE_TRUSTED_TOOLCHAINS=true but no pins configured", ErrInvalidPinConfig)
		}
		return nil, false, nil
	}
	var pins map[string]TrustedToolchainPin
	if err := json.Unmarshal([]byte(raw), &pins); err != nil {
		return nil, true, fmt.Errorf("%w: invalid JSON: %v", ErrInvalidPinConfig, err)
	}
	for name, p := range pins {
		if !filepath.IsAbs(p.BinaryPath) {
			return nil, true, fmt.Errorf("%w: %s binaryPath must be absolute", ErrInvalidPinConfig, name)
		}
		if !isValidSHA256Hex(strings.TrimSpace(p.ExpectedSHA256)) {
			return nil, true, fmt.Errorf("%w: %s expectedSha256 must be 64 hex chars", ErrInvalidPinConfig, name)
		}
		if len(p.ApprovedRoots) == 0 {
			return nil, true, fmt.Errorf("%w: %s approvedRoots must not be empty", ErrInvalidPinConfig, name)
		}
		cleanRoots := make([]string, 0, len(p.ApprovedRoots))
		for _, r := range p.ApprovedRoots {
			valid, err := validateApprovedRoot(r)
			if err != nil {
				return nil, true, err
			}
			cleanRoots = append(cleanRoots, valid)
		}
		p.ApprovedRoots = cleanRoots
		pins[name] = p
	}
	return pins, true, nil
}

// enforceLanguagePolicy performs semantic manifest/config validation before running workloads.
func enforceLanguagePolicy(profile TaskProfile, workDir string) error {
	switch profile.Language {
	case "rust":
		return enforceRustPolicy(workDir)
	case "typescript":
		return enforceLSPWorkspacePolicy("typescript", workDir)
	case "node":
		return enforceNodePolicy(profile, workDir)
	default:
		return nil
	}
}

func enforceRustPolicy(workDir string) error {
	return filepath.WalkDir(workDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(workDir, path)
		relSlash := filepath.ToSlash(rel)
		base := strings.ToLower(d.Name())
		if base == "build.rs" {
			return fmt.Errorf("%w: Rust build.rs (%s) is denied without owner-approved native-build grant", ErrPolicyDenied, relSlash)
		}
		if relSlash == ".cargo/config" || relSlash == ".cargo/config.toml" || strings.HasSuffix(relSlash, "/.cargo/config") || strings.HasSuffix(relSlash, "/.cargo/config.toml") {
			return fmt.Errorf("%w: project .cargo/config (%s) is denied without owner-approved native-build grant", ErrPolicyDenied, relSlash)
		}
		if base == "cargo.toml" {
			raw, rErr := os.ReadFile(path)
			if rErr != nil {
				return rErr
			}
			if reason := validateCargoTomlSemantic(string(raw)); reason != "" {
				return fmt.Errorf("%w: %s (%s)", ErrPolicyDenied, reason, relSlash)
			}
		}
		if base == "cargo.lock" {
			raw, rErr := os.ReadFile(path)
			if rErr != nil {
				return rErr
			}
			if reason := validateCargoLockSemantic(string(raw)); reason != "" {
				return fmt.Errorf("%w: %s (%s)", ErrPolicyDenied, reason, relSlash)
			}
		}
		return nil
	})
}

func stripTOMLComment(line string) string {
	inSingle := false
	inDouble := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '\'' && !inDouble {
			inSingle = !inSingle
		} else if c == '"' && !inSingle && (i == 0 || line[i-1] != '\\') {
			inDouble = !inDouble
		} else if c == '#' && !inSingle && !inDouble {
			return line[:i]
		}
	}
	return line
}

func containsUnquoted(line string, ch1, ch2 byte) bool {
	inSingle := false
	inDouble := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '\'' && !inDouble {
			inSingle = !inSingle
		} else if c == '"' && !inSingle && (i == 0 || line[i-1] != '\\') {
			inDouble = !inDouble
		} else if !inSingle && !inDouble && (c == ch1 || c == ch2) {
			return true
		}
	}
	return false
}

var allowedCargoSections = map[string]bool{
	"package":          true,
	"lib":              true,
	"bin":              true,
	"dependencies":     true,
	"dev-dependencies": true,
	"profile.dev":      true,
	"profile.test":     true,
	"profile.release":  true,
}

// validateCargoTomlSemantic implements a strict conservative supported-subset TOML validator.
// Any unknown section, multi-line string, inline table, dotted key, malformed line, or native/build directive fails closed.
func validateCargoTomlSemantic(src string) string {
	if strings.Contains(src, `"""`) || strings.Contains(src, `'''`) {
		return "multi-line TOML strings are rejected by conservative Cargo.toml policy"
	}
	section := ""
	for _, rawLine := range strings.Split(src, "\n") {
		line := strings.TrimSpace(stripTOMLComment(rawLine))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if !strings.HasSuffix(line, "]") {
				return "malformed TOML section header rejected by conservative Cargo.toml policy"
			}
			isArray := strings.HasPrefix(line, "[[") && strings.HasSuffix(line, "]]")
			sec := strings.ToLower(strings.TrimSpace(strings.Trim(line, "[]")))
			if sec == "build-dependencies" || strings.HasSuffix(sec, ".build-dependencies") {
				return "Cargo [build-dependencies] is denied without owner-approved native-build grant"
			}
			if strings.HasPrefix(sec, "patch.") || sec == "patch" || sec == "replace" || strings.HasPrefix(sec, "replace.") {
				return "Cargo [patch]/[replace] overrides are denied without owner-approved dependency grant"
			}
			if !allowedCargoSections[sec] || (isArray && sec != "bin") {
				return fmt.Sprintf("unsupported Cargo.toml section [%s] rejected by conservative policy", sec)
			}
			section = sec
			continue
		}
		if section == "" {
			return "top-level Cargo.toml key outside allowed section rejected by conservative policy"
		}
		if containsUnquoted(line, '{', '}') {
			return "inline TOML tables are rejected by conservative Cargo.toml policy"
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			return "unrecognized/multi-line Cargo.toml statement rejected by conservative policy"
		}
		rawKey := strings.TrimSpace(line[:eq])
		if strings.Contains(rawKey, `\`) {
			return "escaped TOML keys are rejected by conservative Cargo.toml policy"
		}
		if strings.Contains(rawKey, ".") {
			return "dotted TOML keys are rejected by conservative Cargo.toml policy"
		}
		key := strings.ToLower(strings.Trim(rawKey, `"'`))
		val := strings.ToLower(strings.TrimSpace(line[eq+1:]))
		if section == "package" && key == "build" && val != "false" {
			return "Cargo package.build script is denied without owner-approved native-build grant"
		}
		if key == "proc-macro" && val != "false" {
			return "Cargo proc-macro=true is denied without owner-approved native-build grant"
		}
	}
	return ""
}

func validateCargoLockSemantic(src string) string {
	for _, rawLine := range strings.Split(src, "\n") {
		line := strings.TrimSpace(stripTOMLComment(rawLine))
		if line == "" {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		if key == "source" {
			return "external/registry crates in Cargo.lock may run transitive build.rs/proc-macros and are denied without owner-approved grant"
		}
	}
	return ""
}

func enforceNodePolicy(profile TaskProfile, workDir string) error {
	if profile.ID != "npm_ci" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(workDir, "package.json"))
	if err != nil {
		return nil
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(raw, &pkg) == nil {
		for _, hook := range []string{"preinstall", "install", "postinstall", "prepare"} {
			if strings.TrimSpace(pkg.Scripts[hook]) != "" {
				return fmt.Errorf("%w: package.json lifecycle script %q is denied without owner-approved grant", ErrPolicyDenied, hook)
			}
		}
	}
	return nil
}

func stripJSONCComments(in string) string {
	var b strings.Builder
	inStr := false
	esc := false
	for i := 0; i < len(in); i++ {
		c := in[i]
		if inStr {
			b.WriteByte(c)
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			b.WriteByte(c)
			continue
		}
		if c == '/' && i+1 < len(in) && in[i+1] == '/' {
			for i < len(in) && in[i] != '\n' {
				i++
			}
			b.WriteByte('\n')
			continue
		}
		if c == '/' && i+1 < len(in) && in[i+1] == '*' {
			i += 2
			for i+1 < len(in) && (in[i] != '*' || in[i+1] != '/') {
				i++
			}
			i++
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}
