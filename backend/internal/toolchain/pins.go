package toolchain

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ErrUnknownProfile is returned when a requested optional nodejs dependency profile is not recognized.
var ErrUnknownProfile = errors.New("unknown nodejs dependency profile")

// PinnedVersions is the single source of truth for exact npm package versions used by
// the sandbox toolchain and generated project manifests.
//
// Controlled update process (MA-11):
//  1. Never use floating tags ("latest") or semver ranges ("^", "~", "*", "x").
//  2. Review upstream release notes, security advisories, and Node.js major compatibility.
//  3. Update the exact X.Y.Z version in PinnedVersions (and NodeJSVersion if upgrading Node).
//  4. Keep "@types/node" pinned to an exact version whose major matches NodeJSVersion.
//  5. Run `go test ./internal/toolchain/... ./internal/sandboxd/... ./internal/codegen/...`.
//  6. Re-bootstrap and verify the toolchain package-lock.json in staging before activation.
var PinnedVersions = map[string]string{
	// Core runtime types & shared verification tools (NodeToolPackages)
	"@types/node":    "26.0.0",
	"@biomejs/biome": "1.9.4",
	"typescript":     "5.8.3",
	"vitest":         "3.1.4",

	// Backend dependency profile (NodeBackendPackages)
	"express":                  "5.1.0",
	"@types/express":           "5.0.2",
	"fastify":                  "5.3.3",
	"@nestjs/common":           "11.1.2",
	"@nestjs/core":             "11.1.2",
	"@nestjs/platform-express": "11.1.2",
	"reflect-metadata":         "0.2.2",
	"@hapi/hapi":               "21.4.0",
	"bullmq":                   "5.52.2",
	"ioredis":                  "5.6.1",
	"jose":                     "6.0.11",
	"pg":                       "8.16.0",
	"@types/pg":                "8.15.1",
	"mysql2":                   "3.14.1",

	// Frontend dependency profile (NodeFrontendPackages)
	"react":                    "19.1.0",
	"react-dom":                "19.1.0",
	"@types/react":             "19.1.6",
	"@types/react-dom":         "19.1.5",
	"vite":                     "6.3.5",
	"@vitejs/plugin-react":     "4.5.2",
	"tailwindcss":              "4.1.8",
	"@tailwindcss/vite":        "4.1.8",
	"lucide-react":             "0.511.0",
	"@iconify/react":           "6.0.0",
	"radix-ui":                 "1.4.2",
	"class-variance-authority": "0.7.1",
	"clsx":                     "2.1.1",
	"tailwind-merge":           "3.3.0",
	"@playwright/test":         "1.52.0",

	// Fullstack dependency profile (NodeFullstackPackages)
	"next":                 "15.3.3",
	"@tailwindcss/postcss": "4.1.8",
	"postcss":              "8.5.4",
	"zod":                  "3.25.46",
}

// PinnedVersion returns the reviewed exact version for pkg, if present in PinnedVersions.
func PinnedVersion(pkg string) (string, bool) {
	v, ok := PinnedVersions[pkg]
	return v, ok
}

// IsExactSemver reports whether v is a strict exact "major.minor.patch" version
// with no range operators (^, ~, *, x), tags (latest), or whitespace.
func IsExactSemver(v string) bool {
	if v == "" || strings.TrimSpace(v) != v {
		return false
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		if _, err := strconv.Atoi(p); err != nil {
			return false
		}
		for i := 0; i < len(p); i++ {
			if p[i] < '0' || p[i] > '9' {
				return false
			}
		}
	}
	return true
}

// Optional Node.js toolchain dependency profiles (MA-18).
const (
	ProfileBackend   = "backend"
	ProfileFrontend  = "frontend"
	ProfileFullstack = "fullstack"
)

// ProfilePackages returns the optional package slice for a named dependency profile.
func ProfilePackages(profile string) ([]string, bool) {
	switch strings.ToLower(strings.TrimSpace(profile)) {
	case ProfileBackend:
		return NodeBackendPackages, true
	case ProfileFrontend:
		return NodeFrontendPackages, true
	case ProfileFullstack:
		return NodeFullstackPackages, true
	default:
		return nil, false
	}
}

// NormalizeProfiles validates, deduplicates, and sorts optional dependency profile names.
func NormalizeProfiles(profiles []string) ([]string, error) {
	if len(profiles) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool, len(profiles))
	out := make([]string, 0, len(profiles))
	for _, raw := range profiles {
		p := strings.ToLower(strings.TrimSpace(raw))
		if p == "" {
			continue
		}
		if _, ok := ProfilePackages(p); !ok {
			return nil, fmt.Errorf("%w: %q", ErrUnknownProfile, raw)
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

// MergeProfiles returns the normalized, deduplicated, sorted union of existing and requested profiles.
func MergeProfiles(existing, requested []string) ([]string, error) {
	combined := make([]string, 0, len(existing)+len(requested))
	combined = append(combined, existing...)
	combined = append(combined, requested...)
	return NormalizeProfiles(combined)
}

// PackagesForProfiles returns the core NodeToolPackages followed by any requested optional profiles.
func PackagesForProfiles(profiles []string) ([][]string, error) {
	norm, err := NormalizeProfiles(profiles)
	if err != nil {
		return nil, err
	}
	groups := make([][]string, 0, 1+len(norm))
	groups = append(groups, NodeToolPackages)
	for _, p := range norm {
		pkgs, _ := ProfilePackages(p)
		groups = append(groups, pkgs)
	}
	return groups, nil
}
