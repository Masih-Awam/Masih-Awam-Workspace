// Package toolchain defines the shared request/response types for on-demand language toolchains in the sandbox.
package toolchain

import (
	"encoding/base64"
	"sort"
	"strconv"
	"strings"
)

// NodeJSVersion is the pinned Node.js language runtime version.
const NodeJSVersion = "26.15.1"

// NodeTypesVersion returns the exact pinned @types/node version matching the pinned Node.js major.
func NodeTypesVersion() string {
	if v, ok := PinnedVersions["@types/node"]; ok && IsExactSemver(v) {
		return v
	}
	return strings.SplitN(NodeJSVersion, ".", 2)[0] + ".0.0"
}

// Package lists installed into the sandbox toolchain. All versions are exact pins in PinnedVersions (pins.go).
var (
	// NodeToolPackages are the core shared verification tools installed by default for the nodejs toolchain.
	NodeToolPackages    = []string{"@biomejs/biome", "typescript", "vitest", "@types/node"}
	NodeBackendPackages = []string{
		"express", "@types/express", "fastify", "@nestjs/common", "@nestjs/core", "@nestjs/platform-express", "reflect-metadata",
		"@hapi/hapi", "bullmq", "ioredis", "jose", "pg", "@types/pg", "mysql2",
	}
	NodeFrontendPackages = []string{
		"react", "react-dom", "@types/react", "@types/react-dom",
		"vite", "@vitejs/plugin-react", "tailwindcss", "@tailwindcss/vite",
		"lucide-react", "@iconify/react", "radix-ui", "class-variance-authority", "clsx", "tailwind-merge",
		"@playwright/test",
	}
	NodeFullstackPackages = []string{
		"next", "@tailwindcss/postcss", "postcss", "zod", "jose", "pg", "@types/pg", "mysql2",
		"bullmq", "ioredis",
	}
)

// PackageJSONDeps renders a JSON object body ("name": "x.y.z", ...) with exact pinned versions from PinnedVersions
// for the given packages, optionally including @types/node pinned to the Node.js major.
func PackageJSONDeps(withNodeTypes bool, groups ...[]string) string {
	var lines []string
	seen := make(map[string]bool)
	addPkg := func(name, version string) {
		if seen[name] {
			return
		}
		seen[name] = true
		lines = append(lines, `    "`+name+`": "`+version+`"`)
	}
	if withNodeTypes {
		addPkg("@types/node", NodeTypesVersion())
	}
	for _, g := range groups {
		for _, name := range g {
			if name == "@types/node" {
				addPkg(name, NodeTypesVersion())
				continue
			}
			ver, ok := PinnedVersion(name)
			if !ok {
				ver = "0.0.0-unpinned"
			}
			addPkg(name, ver)
		}
	}
	return strings.Join(lines, ",\n")
}

// FormatPackageOverrides renders an optional `"overrides": { ... }` JSON section for package.json.
func FormatPackageOverrides(overrides map[string]string) string {
	if len(overrides) == 0 {
		return ""
	}
	keys := make([]string, 0, len(overrides))
	for k, v := range overrides {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return ""
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		lines = append(lines, "    "+strconv.Quote(strings.TrimSpace(k))+": "+strconv.Quote(strings.TrimSpace(overrides[k])))
	}
	return ",\n  \"overrides\": {\n" + strings.Join(lines, ",\n") + "\n  }"
}

// Prerequisite describes another managed toolchain component required by an Item.
type Prerequisite struct {
	Stack            string `json:"stack"`
	Name             string `json:"name"`
	TargetVersion    string `json:"targetVersion,omitempty"`
	InstalledVersion string `json:"installedVersion,omitempty"`
	State            string `json:"state,omitempty"`
	Healthy          bool   `json:"healthy"`
	Ready            bool   `json:"ready"`
	BlockedReason    string `json:"blockedReason,omitempty"`
}

// Item describes one bundled language toolchain and whether it has been installed in the sandbox.
type Item struct {
	Stack             string         `json:"stack"`
	Name              string         `json:"name"`
	Group             string         `json:"group,omitempty"`
	Bundled           string         `json:"bundled"`
	Installed         string         `json:"installed,omitempty"`
	Profiles          []string       `json:"profiles,omitempty"`
	Tools             []string       `json:"tools"`
	Supported         bool           `json:"supported"`
	CompatibilityNote string         `json:"compatibilityNote,omitempty"`
	Prerequisites     []Prerequisite `json:"prerequisites,omitempty"`
	SDKStack          string         `json:"sdkStack,omitempty"`
	SDKVersion        string         `json:"sdkVersion,omitempty"`
	SDKRevision       string         `json:"sdkRevision,omitempty"`
	SDKCompatible     *bool          `json:"sdkCompatible,omitempty"`

	// Explicit backend capability/version fields consumed by Workspace Settings.
	InstalledVersion string `json:"installedVersion,omitempty"`
	TargetVersion    string `json:"targetVersion,omitempty"`
	Source           string `json:"source,omitempty"`
	ReleaseTag       string `json:"releaseTag,omitempty"`
	Healthy          bool   `json:"healthy"`
	State            string `json:"state,omitempty"`
	Installable      bool   `json:"installable"`
	Updatable        bool   `json:"updatable"`
	Repairable       bool   `json:"repairable"`
	BlockedReason    string `json:"blockedReason,omitempty"`
	ErrorCode        string `json:"errorCode,omitempty"`
	HealthCheckedAt  string `json:"healthCheckedAt,omitempty"`
	// HealthEvidence labels metadata-only inventory status ("last_verified_metadata":
	// presence/state checks over the last verified install; full hashes are verified on
	// install/repair/recheck and execution admission). Empty when no install metadata exists.
	HealthEvidence string `json:"healthEvidence,omitempty"`
	PlatformOS     string `json:"platformOs,omitempty"`
	PlatformArch   string `json:"platformArch,omitempty"`
}

// InstallToolchainRequest carries optional dependency profiles for POST /toolchains/:stack/install.
type InstallToolchainRequest struct {
	Profiles []string `json:"profiles,omitempty"`
}

// File represents one generated source or config file to verify/format or return.
type File struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	// Encoding is "base64" for a binary file (an image, a font), whose Content is then its bytes written in base64.
	Encoding string `json:"encoding,omitempty"`
}

// Bytes is what the file holds on disk.
func (f File) Bytes() []byte {
	if f.Encoding == "base64" {
		if b, err := base64.StdEncoding.DecodeString(f.Content); err == nil {
			return b
		}
	}
	return []byte(f.Content)
}

// IsBinary reports whether the file is not text, so tools that read and rewrite text leave it as it is.
func (f File) IsBinary() bool { return f.Encoding == "base64" }

// VerifyRequest asks the sandbox to format, lint, typecheck, and unit-test a generated project bundle.
type VerifyRequest struct {
	Stack string `json:"stack"`
	Files []File `json:"files"`
	// Routes are the app's screen routes; when set and the Chromium (video) toolchain is installed,
	// verification also builds the app and renders every route in a headless browser.
	Routes []string `json:"routes,omitempty"`
}

// VerifyStep records the outcome of one pipeline stage (format/lint, typecheck, unit tests).
type VerifyStep struct {
	ID         string `json:"id,omitempty"`
	Name       string `json:"name"`
	OK         bool   `json:"ok"`
	Warning    bool   `json:"warning,omitempty"`
	DurationMs int64  `json:"durationMs"`
	Output     string `json:"output,omitempty"`
}

// VerifyResult is returned by the sandbox after verifying a generated project bundle.
type VerifyResult struct {
	OK      bool         `json:"ok"`
	Steps   []VerifyStep `json:"steps"`
	Files   []File       `json:"files"`
	Message string       `json:"message,omitempty"`
	// Cases are the per-test outcomes of the unit test run (from Vitest's JSON report).
	Cases []TestCaseOutcome `json:"cases,omitempty"`
	// Coverage is the flow coverage the generated tests measured while running (nodes and branch edges
	// executed per client action, and meaningful assertions that passed).
	Coverage *FlowCoverageRun `json:"coverage,omitempty"`
	// Browser is the headless-browser render check of every route, when it ran.
	Browser *BrowserCheck `json:"browser,omitempty"`
	// Audit is the dependency graph and vulnerability audit report for the generated project.
	Audit *DependencyAuditReport `json:"audit,omitempty"`
}

// FlowCoverageRun is what one generated test run executed, keyed by client action id.
type FlowCoverageRun struct {
	Nodes          map[string][]string `json:"nodes"`
	Edges          map[string][]string `json:"edges"`
	Assertions     int                 `json:"assertions"`
	CaseAssertions map[string]int      `json:"caseAssertions,omitempty"`
}

// BrowserCheck is the outcome of rendering each route at each viewport in headless Chromium.
type BrowserCheck struct {
	OK        bool     `json:"ok"`
	Viewports []string `json:"viewports"`
	Routes    []string `json:"routes"`
	Errors    []string `json:"errors,omitempty"`
}

// TestRunRequest asks the sandbox to execute Vitest on generated source files with an optional -t filter.
type TestRunRequest struct {
	Stack     string `json:"stack"`
	Files     []File `json:"files"`
	NameRegex string `json:"nameRegex,omitempty"`
}

// TestCaseOutcome represents one parsed Vitest assertionResult mapped back to its Studio suite/case IDs.
type TestCaseOutcome struct {
	SuiteID         string   `json:"suiteId,omitempty"`
	CaseID          string   `json:"caseId,omitempty"`
	Title           string   `json:"title"`
	FullName        string   `json:"fullName"`
	Status          string   `json:"status"`
	DurationMs      float64  `json:"durationMs"`
	FailureMessages []string `json:"failureMessages,omitempty"`
}

// TestRunResult is returned by the sandbox after executing generated Vitest unit tests.
type TestRunResult struct {
	OK         bool              `json:"ok"`
	Total      int               `json:"total"`
	Passed     int               `json:"passed"`
	Failed     int               `json:"failed"`
	DurationMs int64             `json:"durationMs"`
	Cases      []TestCaseOutcome `json:"cases"`
	Output     string            `json:"output,omitempty"`
}

// ReadinessStatus distinguishes sandbox liveness, token authentication, OS sandbox driver, and installed toolchains.
type ReadinessStatus struct {
	Live             bool   `json:"live"`
	Authenticated    bool   `json:"authenticated"`
	SandboxDriver    string `json:"sandboxDriver,omitempty"`
	RunnerConfigured bool   `json:"runnerConfigured"`
	RunnerReady      bool   `json:"runnerReady"`
	Ready            bool   `json:"ready"`
	ExecutionReady   bool   `json:"executionReady"`
	ToolchainsError  string `json:"toolchainsError,omitempty"`
	Toolchains       []Item `json:"toolchains"`
}

// MaxBuildPayload is the largest request or response that carries a project's files between the app and the sandbox. A file
// travels base64-encoded (a third larger), and a video or a 3D model may be 64 MiB, so a project with a few of them needs room.
const MaxBuildPayload = 256 << 20
