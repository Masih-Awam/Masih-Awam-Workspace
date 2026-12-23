package toolchain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPinnedVersionsAllExactAndComplete(t *testing.T) {
	allGroups := [][]string{
		NodeToolPackages,
		NodeBackendPackages,
		NodeFrontendPackages,
		NodeFullstackPackages,
	}

	for _, group := range allGroups {
		for _, pkg := range group {
			ver, ok := PinnedVersion(pkg)
			if !ok {
				t.Errorf("package %q is missing from PinnedVersions", pkg)
				continue
			}
			if !IsExactSemver(ver) {
				t.Errorf("package %q has non-exact version %q", pkg, ver)
			}
		}
	}

	for pkg, ver := range PinnedVersions {
		if !IsExactSemver(ver) {
			t.Errorf("PinnedVersions[%q] = %q is not exact semver", pkg, ver)
		}
		if strings.ContainsAny(ver, "^~*x") || strings.EqualFold(ver, "latest") {
			t.Errorf("PinnedVersions[%q] = %q contains forbidden floating specifier", pkg, ver)
		}
	}

	nodeMajor := strings.SplitN(NodeJSVersion, ".", 2)[0]
	typesVer := NodeTypesVersion()
	if !IsExactSemver(typesVer) {
		t.Fatalf("NodeTypesVersion() = %q, want exact semver", typesVer)
	}
	if !strings.HasPrefix(typesVer, nodeMajor+".") {
		t.Fatalf("NodeTypesVersion() = %q does not match NodeJSVersion major %s", typesVer, nodeMajor)
	}
}

func TestPackageJSONDepsNoLatestAndValidJSON(t *testing.T) {
	rendered := "{\n" + PackageJSONDeps(
		true,
		NodeToolPackages,
		NodeBackendPackages,
		NodeFrontendPackages,
		NodeFullstackPackages,
	) + "\n}"

	if strings.Contains(rendered, `"latest"`) {
		t.Fatalf("PackageJSONDeps must never emit latest:\n%s", rendered)
	}
	if strings.Contains(rendered, `"^`) || strings.Contains(rendered, `"~`) {
		t.Fatalf("PackageJSONDeps must never emit range prefixes:\n%s", rendered)
	}

	var parsed map[string]string
	if err := json.Unmarshal([]byte(rendered), &parsed); err != nil {
		t.Fatalf("PackageJSONDeps produced invalid JSON: %v\n%s", err, rendered)
	}
	if parsed["@types/node"] != NodeTypesVersion() {
		t.Fatalf("parsed @types/node = %q, want %q", parsed["@types/node"], NodeTypesVersion())
	}
	for pkg, ver := range parsed {
		if !IsExactSemver(ver) {
			t.Errorf("rendered %q has non-exact version %q", pkg, ver)
		}
	}
}

func TestDependencyProfiles(t *testing.T) {
	groups, err := PackagesForProfiles(nil)
	if err != nil {
		t.Fatalf("PackagesForProfiles(nil): %v", err)
	}
	if len(groups) != 1 {
		t.Fatalf("default profile should include core tools only, got %d groups", len(groups))
	}

	groups, err = PackagesForProfiles([]string{"frontend", "backend", "frontend"})
	if err != nil {
		t.Fatalf("PackagesForProfiles(frontend, backend): %v", err)
	}
	if len(groups) != 3 {
		t.Fatalf("expected 3 groups (core + backend + frontend), got %d", len(groups))
	}

	if _, err := PackagesForProfiles([]string{"unknown-profile"}); err == nil {
		t.Fatal("expected error for unknown profile")
	}
}

func TestItemJSONAlwaysSerializesSupported(t *testing.T) {
	b, err := json.Marshal(Item{
		Stack:             "nodejs",
		Name:              "Node.js 26",
		Bundled:           NodeJSVersion,
		Tools:             []string{"node", "biome", "tsc", "vitest"},
		Supported:         false,
		CompatibilityNote: "Use WSL2 or Docker on Windows.",
	})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	s := string(b)
	if !strings.Contains(s, `"supported":false`) {
		t.Fatalf("expected explicit supported:false in JSON, got %s", s)
	}
	if !strings.Contains(s, `"compatibilityNote":"Use WSL2 or Docker on Windows."`) {
		t.Fatalf("expected compatibilityNote in JSON, got %s", s)
	}
}
