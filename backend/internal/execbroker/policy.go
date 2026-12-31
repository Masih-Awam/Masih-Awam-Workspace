package execbroker

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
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
	for _, seg := range []string{"/.cargo", "/.ssh", "/.config", "/.aws", "/.gnupg", "/.kube", "/.docker"} {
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

// validateCargoTomlSemantic accepts a conservative, safe subset of Cargo manifests:
// single-package crates and local Cargo workspaces with validated member paths and
// dependency specs. Native build scripts, proc-macros, remote git/registry overrides,
// path traversal, and unknown tables remain denied.
func validateCargoTomlSemantic(src string) string {
	if strings.Contains(src, "\"\"\"") || strings.Contains(src, "'''") {
		return "multi-line TOML strings are rejected by conservative Cargo.toml policy"
	}
	var root map[string]any
	if _, err := toml.Decode(src, &root); err != nil {
		return "malformed Cargo.toml rejected by conservative policy: " + err.Error()
	}
	allowedTop := map[string]bool{
		"package": true, "lib": true, "bin": true, "dependencies": true,
		"dev-dependencies": true, "profile": true, "workspace": true,
	}
	for key, val := range root {
		if !allowedTop[key] {
			return fmt.Sprintf("unsupported Cargo.toml section [%s] rejected by conservative policy", key)
		}
		switch key {
		case "package":
			if reason := validateCargoPackageTable(val); reason != "" {
				return reason
			}
		case "lib":
			if reason := validateCargoLibTable(val); reason != "" {
				return reason
			}
		case "bin":
			if reason := validateCargoBinTable(val); reason != "" {
				return reason
			}
		case "dependencies", "dev-dependencies":
			if reason := validateCargoDependencyTable(val); reason != "" {
				return reason
			}
		case "workspace":
			if reason := validateCargoWorkspaceTable(val); reason != "" {
				return reason
			}
		case "profile":
			if reason := validateCargoProfileTable(val); reason != "" {
				return reason
			}
		}
	}
	return ""
}

func cargoTable(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

func validateCargoPackageTable(v any) string {
	tbl, ok := cargoTable(v)
	if !ok {
		return "Cargo [package] must be a table"
	}
	allowed := map[string]bool{
		"name": true, "version": true, "edition": true, "description": true, "license": true,
		"authors": true, "repository": true, "rust-version": true, "publish": true,
		"default-run": true, "readme": true, "keywords": true, "categories": true,
		"homepage": true, "documentation": true, "build": true, "links": true,
		"include": true, "exclude": true, "autobins": true, "autoexamples": true,
		"autotests": true, "autobenches": true, "resolver": true, "workspace": true,
	}
	for k, val := range tbl {
		if !allowed[k] {
			return fmt.Sprintf("unsupported Cargo [package] key %q rejected by conservative policy", k)
		}
		if k == "build" {
			if b, isBool := val.(bool); !isBool || b {
				return "Cargo package.build script is denied without owner-approved native-build grant"
			}
		}
		if k == "links" {
			return "Cargo package.links native build directive is denied without owner-approved native-build grant"
		}
	}
	return ""
}

func validateCargoPathValue(v any) string {
	p, ok := v.(string)
	if !ok {
		return "Cargo path must be a string"
	}
	norm := strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	if norm == "" || strings.HasPrefix(norm, "/") || strings.Contains(norm, ":") || strings.HasPrefix(norm, "../") || norm == ".." || strings.Contains(norm, "/../") {
		return "Cargo path escapes the repository: " + p
	}
	for _, seg := range strings.Split(norm, "/") {
		if seg == ".." {
			return "Cargo path escapes the repository: " + p
		}
	}
	return ""
}

func validateCargoPathList(v any, label string) string {
	list, ok := v.([]any)
	if !ok {
		if strList, isStr := v.([]string); isStr {
			list = make([]any, 0, len(strList))
			for _, s := range strList {
				list = append(list, s)
			}
		} else {
			return "Cargo " + label + " must be an array"
		}
	}
	for _, item := range list {
		s, ok := item.(string)
		if !ok {
			return "Cargo " + label + " entries must be strings"
		}
		s = strings.TrimSpace(s)
		if s == "" || strings.HasPrefix(s, "/") || strings.Contains(s, ":") || strings.Contains(s, "\\") {
			return "Cargo " + label + " entry escapes the repository: " + s
		}
		for _, seg := range strings.Split(s, "/") {
			if seg == ".." {
				return "Cargo " + label + " entry escapes the repository: " + s
			}
		}
	}
	return ""
}

func validateCargoLibTable(v any) string {
	tbl, ok := cargoTable(v)
	if !ok {
		return "Cargo [lib] must be a table"
	}
	allowed := map[string]bool{"name": true, "path": true, "crate-type": true, "proc-macro": true, "required-features": true, "bench": true, "test": true, "doc": true, "doctest": true, "harness": true}
	for k, val := range tbl {
		if !allowed[k] {
			return fmt.Sprintf("unsupported Cargo [lib] key %q rejected", k)
		}
		if k == "path" {
			if reason := validateCargoPathValue(val); reason != "" {
				return reason
			}
		}
		if k == "proc-macro" {
			if b, isBool := val.(bool); !isBool || b {
				return "Cargo proc-macro=true is denied without owner-approved native-build grant"
			}
		}
	}
	return ""
}

func validateCargoBinTable(v any) string {
	validateEntry := func(tbl map[string]any) string {
		allowed := map[string]bool{"name": true, "path": true, "required-features": true, "test": true, "bench": true, "doc": true, "doctest": true, "harness": true, "edition": true}
		for k, val := range tbl {
			if !allowed[k] {
				return fmt.Sprintf("unsupported Cargo [[bin]] key %q rejected", k)
			}
			if k == "path" {
				if reason := validateCargoPathValue(val); reason != "" {
					return reason
				}
			}
		}
		return ""
	}
	switch typed := v.(type) {
	case []any:
		for _, item := range typed {
			tbl, ok := cargoTable(item)
			if !ok {
				return "Cargo [[bin]] entries must be tables"
			}
			if reason := validateEntry(tbl); reason != "" {
				return reason
			}
		}
	case []map[string]any:
		for _, tbl := range typed {
			if reason := validateEntry(tbl); reason != "" {
				return reason
			}
		}
	case map[string]any:
		for _, item := range typed {
			if s, ok := item.(string); ok {
				if reason := validateCargoPathValue(s); reason != "" {
					return reason
				}
				continue
			}
			tbl, ok := cargoTable(item)
			if !ok {
				return "Cargo [bin] values must be paths or tables"
			}
			if reason := validateEntry(tbl); reason != "" {
				return reason
			}
		}
	default:
		return "Cargo bin section must be an array or table"
	}
	return ""
}

func validateCargoDependencySpec(spec any) string {
	switch typed := spec.(type) {
	case string:
		return ""
	case map[string]any:
		allowed := map[string]bool{"version": true, "features": true, "default-features": true, "optional": true, "package": true, "workspace": true, "path": true}
		for k, val := range typed {
			if !allowed[k] {
				return fmt.Sprintf("unsupported Cargo dependency key %q rejected by conservative policy", k)
			}
			if k == "path" {
				if reason := validateCargoPathValue(val); reason != "" {
					return reason
				}
			}
			if k == "workspace" {
				if b, isBool := val.(bool); !isBool || !b {
					return "Cargo dependency workspace key must be true"
				}
			}
		}
		return ""
	default:
		return "Cargo dependency spec must be a string or inline table"
	}
}

func validateCargoDependencyTable(v any) string {
	tbl, ok := cargoTable(v)
	if !ok {
		return "Cargo dependency section must be a table"
	}
	for name, spec := range tbl {
		if strings.TrimSpace(name) == "" {
			return "Cargo dependency name must not be empty"
		}
		if reason := validateCargoDependencySpec(spec); reason != "" {
			return reason
		}
	}
	return ""
}

func validateCargoWorkspaceTable(v any) string {
	tbl, ok := cargoTable(v)
	if !ok {
		return "Cargo [workspace] must be a table"
	}
	allowed := map[string]bool{"resolver": true, "members": true, "exclude": true, "default-members": true, "dependencies": true, "package": true}
	for k, val := range tbl {
		if !allowed[k] {
			return fmt.Sprintf("unsupported Cargo [workspace] key %q rejected by conservative policy", k)
		}
		switch k {
		case "resolver":
			if _, ok := val.(string); !ok {
				return "Cargo workspace.resolver must be a string"
			}
		case "members", "exclude", "default-members":
			if reason := validateCargoPathList(val, "workspace."+k); reason != "" {
				return reason
			}
		case "dependencies":
			if reason := validateCargoDependencyTable(val); reason != "" {
				return reason
			}
		case "package":
			pkg, ok := cargoTable(val)
			if !ok {
				return "Cargo workspace.package must be a table"
			}
			for pk := range pkg {
				if pk == "build" || pk == "links" {
					return "Cargo workspace.package native build directives are denied"
				}
			}
		}
	}
	return ""
}

func validateCargoProfileTable(v any) string {
	tbl, ok := cargoTable(v)
	if !ok {
		return "Cargo [profile] must be a table"
	}
	allowed := map[string]bool{
		"opt-level": true, "debug": true, "strip": true, "lto": true, "codegen-units": true,
		"panic": true, "incremental": true, "overflow-checks": true, "rpath": true, "inherits": true,
	}
	for _, prof := range tbl {
		pt, ok := cargoTable(prof)
		if !ok {
			return "Cargo profile entry must be a table"
		}
		for k, val := range pt {
			if !allowed[k] {
				return fmt.Sprintf("unsupported Cargo profile key %q rejected by conservative policy", k)
			}
			switch val.(type) {
			case string, bool, int64, float64:
			default:
				return "Cargo profile values must be scalars"
			}
		}
	}
	return ""
}

func cargoLockHasSource(value any) bool {
	switch v := value.(type) {
	case map[string]any:
		for k, child := range v {
			if strings.EqualFold(strings.TrimSpace(k), "source") {
				return true
			}
			if cargoLockHasSource(child) {
				return true
			}
		}
	case []any:
		for _, child := range v {
			if cargoLockHasSource(child) {
				return true
			}
		}
	case []map[string]any:
		for _, child := range v {
			if cargoLockHasSource(child) {
				return true
			}
		}
	}
	return false
}

func validateCargoLockSemantic(src string) string {
	var doc map[string]any
	if _, err := toml.Decode(src, &doc); err != nil {
		return "Cargo.lock must be valid TOML and is denied without owner-approved grant"
	}
	if cargoLockHasSource(doc) {
		return "external/registry crates in Cargo.lock may run transitive build.rs/proc-macros and are denied without owner-approved grant"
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
