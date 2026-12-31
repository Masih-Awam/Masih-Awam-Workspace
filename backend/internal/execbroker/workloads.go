package execbroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

var ErrInvalidWorkloadDescriptor = errors.New("invalid mawam.workspace.json descriptor")

// PreviewSpec describes how an HTTP/Web/API High-Code project launches its isolated preview server.
type PreviewSpec struct {
	Supported bool     `json:"supported"`
	Tool      string   `json:"tool,omitempty"`
	Args      []string `json:"args,omitempty"`
	Reason    string   `json:"reason,omitempty"`
}

// CLISpec describes how a CLI or Worker workload runs its bounded entrypoint.
type CLISpec struct {
	Supported bool     `json:"supported"`
	Tool      string   `json:"tool,omitempty"`
	Args      []string `json:"args,omitempty"`
}

// WorkloadDescriptor summarizes the applicable Milestone 5 tabs and capabilities for a High-Code project.
type WorkloadDescriptor struct {
	ProjectID           string                `json:"projectId"`
	Revision            int64                 `json:"revision"`
	TreeDigest          string                `json:"treeDigest"`
	Profile             string                `json:"profile"`
	WorkloadKind        string                `json:"workloadKind"` // "blank" | "web" | "api" | "fullstack" | "cli" | "library" | "worker" | "sql" | "media"
	Language            string                `json:"language"`
	ApplicableTabs      []string              `json:"applicableTabs"`
	Preview             PreviewSpec           `json:"preview"`
	CLI                 CLISpec               `json:"cli"`
	OpenAPIPath         string                `json:"openapiPath,omitempty"`
	SQLDir              string                `json:"sqlDir,omitempty"`
	MediaSpecPath       string                `json:"mediaSpecPath,omitempty"`
	TimelinePath        string                `json:"timelinePath,omitempty"`
	Artifacts           *ArtifactWorkloadSpec `json:"artifacts,omitempty"`
	BlockedCapabilities map[string]string     `json:"blockedCapabilities,omitempty"`
}

type workspaceManifest struct {
	SchemaVersion         int    `json:"schemaVersion"`
	Profile               string `json:"profile"`
	WorkloadKind          string `json:"workloadKind"`
	Language              string `json:"language"`
	DependenciesInstalled *bool  `json:"dependenciesInstalled"`
	OpenAPIPath           string `json:"openapiPath"`
	SQLDir                string `json:"sqlDir"`
	MediaSpec             string `json:"mediaSpec"`
	TimelinePath          string `json:"timelinePath"`
	Artifacts             *struct {
		Targets map[string]struct {
			Title       string                   `json:"title,omitempty"`
			Description string                   `json:"description,omitempty"`
			Outputs     []DeclaredArtifactOutput `json:"outputs"`
		} `json:"targets,omitempty"`
	} `json:"artifacts,omitempty"`
	Preview *struct {
		Tool string   `json:"tool"`
		Args []string `json:"args"`
	} `json:"preview"`
	CLI *struct {
		Tool string   `json:"tool"`
		Args []string `json:"args"`
	} `json:"cli"`
}

// DescribeWorkload inspects the canonical source tree of projectID and derives applicable workload tabs and capabilities.
func DescribeWorkload(ctx context.Context, src *sourcefiles.Service, projectID string) (WorkloadDescriptor, error) {
	return DescribeWorkloadAtRevision(ctx, src, projectID, 0)
}

// DescribeWorkloadAtRevision derives workload metadata from an explicit immutable revision
// (0 means current). File reads and tree digest are bound to the same revision snapshot.
func DescribeWorkloadAtRevision(ctx context.Context, src *sourcefiles.Service, projectID string, revision int64) (WorkloadDescriptor, error) {
	tree, err := src.TreeAtRevision(ctx, projectID, revision)
	if err != nil {
		return WorkloadDescriptor{}, err
	}
	has := make(map[string]bool, len(tree.Files))
	for _, e := range tree.Files {
		has[e.Path] = true
	}
	readOpt := func(rel string) ([]byte, bool) {
		if !has[rel] {
			return nil, false
		}
		f, rErr := src.ReadFile(ctx, projectID, rel, tree.Revision)
		if rErr != nil {
			return nil, false
		}
		return []byte(f.Content), true
	}
	return buildWorkloadDescriptor(projectID, tree.Revision, tree.TreeDigest, has, readOpt)
}

// DescribeWorkloadFromDir derives and validates WorkloadDescriptor from an immutable checked-out workDir.
func DescribeWorkloadFromDir(workDir, projectID string, rev int64, digest string) (WorkloadDescriptor, error) {
	has := map[string]bool{}
	_ = filepath.WalkDir(workDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if rel, rErr := filepath.Rel(workDir, path); rErr == nil {
			has[filepath.ToSlash(rel)] = true
		}
		return nil
	})
	readOpt := func(rel string) ([]byte, bool) {
		b, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, false
		}
		return b, true
	}
	return buildWorkloadDescriptor(projectID, rev, digest, has, readOpt)
}

func buildWorkloadDescriptor(projectID string, rev int64, digest string, has map[string]bool, readFile func(string) ([]byte, bool)) (WorkloadDescriptor, error) {
	var hasSQL bool
	for p := range has {
		if strings.HasSuffix(strings.ToLower(p), ".sql") {
			hasSQL = true
			break
		}
	}

	desc := WorkloadDescriptor{
		ProjectID:           projectID,
		Revision:            rev,
		TreeDigest:          digest,
		Profile:             "blank",
		WorkloadKind:        "blank",
		Language:            "multi",
		ApplicableTabs:      []string{"code"},
		BlockedCapabilities: map[string]string{},
	}

	var depsUninstalled bool
	if raw, ok := readFile("mawam.workspace.json"); ok {
		var mf workspaceManifest
		if err := json.Unmarshal(raw, &mf); err != nil {
			return WorkloadDescriptor{}, fmt.Errorf("%w: %v", ErrInvalidWorkloadDescriptor, err)
		}
		if mf.SchemaVersion != 0 && mf.SchemaVersion != 1 {
			return WorkloadDescriptor{}, fmt.Errorf("%w: unsupported schemaVersion %d", ErrInvalidWorkloadDescriptor, mf.SchemaVersion)
		}
		if mf.Profile != "" {
			desc.Profile = mf.Profile
		}
		if mf.WorkloadKind != "" {
			desc.WorkloadKind = mf.WorkloadKind
		}
		if mf.Language != "" {
			desc.Language = mf.Language
		}
		desc.OpenAPIPath = mf.OpenAPIPath
		desc.SQLDir = mf.SQLDir
		desc.MediaSpecPath = mf.MediaSpec
		desc.TimelinePath = mf.TimelinePath
		if mf.Artifacts != nil && len(mf.Artifacts.Targets) > 0 {
			policy := DefaultArtifactPolicy()
			names := make([]string, 0, len(mf.Artifacts.Targets))
			for name := range mf.Artifacts.Targets {
				names = append(names, name)
			}
			sort.Strings(names)
			targets := make([]DeclaredArtifactTarget, 0, len(names))
			for _, name := range names {
				if !ValidMakeTarget(name) {
					return WorkloadDescriptor{}, fmt.Errorf("%w: invalid artifact target name %q", ErrInvalidWorkloadDescriptor, name)
				}
				rawTarget := mf.Artifacts.Targets[name]
				if len(rawTarget.Outputs) == 0 || len(rawTarget.Outputs) > policy.MaxOutputsPerTarget {
					return WorkloadDescriptor{}, fmt.Errorf("%w: target %q must declare 1..%d outputs", ErrInvalidWorkloadDescriptor, name, policy.MaxOutputsPerTarget)
				}
				outputs := make([]DeclaredArtifactOutput, 0, len(rawTarget.Outputs))
				for _, out := range rawTarget.Outputs {
					cleanOut, pErr := ValidateDeclaredOutputPath(out.Path)
					if pErr != nil {
						return WorkloadDescriptor{}, fmt.Errorf("%w: target %q output %q: %v", ErrInvalidWorkloadDescriptor, name, out.Path, pErr)
					}
					outputs = append(outputs, DeclaredArtifactOutput{
						Path:     cleanOut,
						Label:    strings.TrimSpace(out.Label),
						Optional: out.Optional,
					})
				}
				targets = append(targets, DeclaredArtifactTarget{
					Name:        name,
					Title:       strings.TrimSpace(rawTarget.Title),
					Description: strings.TrimSpace(rawTarget.Description),
					Outputs:     outputs,
				})
			}
			desc.Artifacts = &ArtifactWorkloadSpec{Targets: targets, Policy: policy}
		}
		if mf.DependenciesInstalled != nil && !*mf.DependenciesInstalled {
			depsUninstalled = true
		}
		if mf.Preview != nil && mf.Preview.Tool != "" {
			if err := validateAllowlistedPreviewLaunch(mf.Preview.Tool, mf.Preview.Args); err != nil {
				return WorkloadDescriptor{}, err
			}
			desc.Preview = PreviewSpec{Supported: true, Tool: mf.Preview.Tool, Args: mf.Preview.Args}
		}
		if mf.CLI != nil && mf.CLI.Tool != "" {
			if err := validateAllowlistedPreviewLaunch(mf.CLI.Tool, mf.CLI.Args); err != nil {
				return WorkloadDescriptor{}, err
			}
			desc.CLI = CLISpec{Supported: true, Tool: mf.CLI.Tool, Args: mf.CLI.Args}
		}
	}

	if desc.OpenAPIPath == "" && has["openapi.json"] {
		desc.OpenAPIPath = "openapi.json"
	}
	if desc.MediaSpecPath == "" && has["media.spec.json"] {
		desc.MediaSpecPath = "media.spec.json"
		if desc.WorkloadKind == "blank" {
			desc.WorkloadKind = "media"
		}
	}
	if desc.TimelinePath == "" && has["media.timeline.json"] {
		desc.TimelinePath = "media.timeline.json"
		if desc.WorkloadKind == "blank" {
			desc.WorkloadKind = "media"
		}
	}
	if desc.SQLDir == "" && hasSQL {
		desc.SQLDir = "migrations"
		if desc.WorkloadKind == "blank" {
			desc.WorkloadKind = "sql"
		}
	}

	if depsUninstalled {
		reason := fmt.Sprintf("curated starter %q dependencies are not installed; use agent-side compute or BLOCKED registry.restore", desc.Profile)
		desc.Preview = PreviewSpec{Supported: false, Reason: reason}
		desc.BlockedCapabilities["preview"] = reason
	} else if !desc.Preview.Supported {
		switch {
		case has["server.mjs"]:
			desc.Preview = PreviewSpec{Supported: true, Tool: "node", Args: []string{"server.mjs"}}
			if desc.WorkloadKind == "blank" {
				desc.WorkloadKind = "web"
			}
		case has["go.mod"]:
			entry := findGoPreviewMain(has, readFile)
			if entry != "" {
				if has["main.go"] && entry == "main.go" {
					desc.Preview = PreviewSpec{Supported: true, Tool: "go", Args: []string{"run", "."}}
				} else {
					arg := "./" + strings.TrimSuffix(entry, "/main.go")
					desc.Preview = PreviewSpec{Supported: true, Tool: "go", Args: []string{"run", arg}}
				}
				if desc.WorkloadKind == "blank" {
					desc.WorkloadKind = "api"
				}
			}
		case has["package.json"] && has["index.html"] && (has["vite.config.ts"] || has["vite.config.js"] || has["vite.config.mjs"]):
			desc.Preview = PreviewSpec{Supported: false, Tool: "vite", Reason: "BLOCKED: Vite preview requires unverified shared dependency-backed build environment"}
			desc.BlockedCapabilities["preview"] = desc.Preview.Reason
			if desc.WorkloadKind == "blank" {
				desc.WorkloadKind = "web"
			}
		case has["index.html"]:
			desc.Preview = PreviewSpec{Supported: true, Tool: "static", Args: []string{"."}}
			if desc.WorkloadKind == "blank" {
				desc.WorkloadKind = "web"
			}
		case desc.Profile == "rust_axum" || has["Cargo.toml"]:
			desc.Preview = PreviewSpec{Supported: false, Reason: "Rust Axum/Tokio crate preview is BLOCKED pending registry egress proxy"}
			desc.BlockedCapabilities["preview"] = desc.Preview.Reason
		}
	}

	tabs := []string{"code"}
	if desc.Preview.Supported {
		tabs = append(tabs, "preview")
	}
	if desc.OpenAPIPath != "" && (desc.WorkloadKind == "api" || desc.WorkloadKind == "fullstack") {
		tabs = append(tabs, "api")
	}
	if desc.SQLDir != "" || hasSQL {
		tabs = append(tabs, "sql")
		desc.BlockedCapabilities["sql.migrate"] = "raw SQL migration execution is BLOCKED by AGENTS.md §6"
	}
	if desc.MediaSpecPath != "" || desc.TimelinePath != "" || desc.WorkloadKind == "media" || desc.WorkloadKind == "artifacts" || (desc.Artifacts != nil && len(desc.Artifacts.Targets) > 0) {
		tabs = append(tabs, "media")
		desc.BlockedCapabilities["media.native_cpp"] = "optional native C/C++ media SDK rendering is BLOCKED pending host SDK provisioning"
	}
	desc.BlockedCapabilities["registry.restore"] = "controlled dependency egress is BLOCKED pending isolated egress proxy"
	desc.ApplicableTabs = tabs
	return desc, nil
}

func findGoPreviewMain(has map[string]bool, readFile func(string) ([]byte, bool)) string {
	var candidates []string
	for p := range has {
		if p == "main.go" || strings.HasSuffix(p, "/main.go") {
			candidates = append(candidates, p)
		}
	}
	sort.Strings(candidates)
	for _, p := range candidates {
		if raw, ok := readFile(p); ok && strings.Contains(string(raw), "MAWAM_PREVIEW_SOCKET") {
			return p
		}
	}
	return ""
}

func safeRelativeEntrypoint(raw string) bool {
	if raw == "" || strings.HasPrefix(raw, "-") || strings.HasPrefix(raw, "/") || strings.ContainsAny(raw, "\\:\x00;|&$`><") || strings.Contains(raw, "..") {
		return false
	}
	clean := path.Clean(raw)
	if clean != raw || clean == "." || strings.HasPrefix(clean, "../") {
		return false
	}
	for _, seg := range strings.Split(clean, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func validateAllowlistedPreviewLaunch(tool string, args []string) error {
	if len(args) > 4 {
		return fmt.Errorf("%w: too many launch args", ErrInvalidWorkloadDescriptor)
	}
	for _, a := range args {
		if strings.ContainsAny(a, ";|&$`><") || strings.Contains(a, "..") {
			return fmt.Errorf("%w: unsafe launch arg %q", ErrInvalidWorkloadDescriptor, a)
		}
	}
	switch tool {
	case "node":
		if len(args) >= 1 {
			entry := args[0]
			if entry == "server.mjs" || entry == "index.mjs" {
				return nil
			}
			if (strings.HasPrefix(entry, "apps/") || strings.HasPrefix(entry, "packages/")) &&
				(strings.HasSuffix(entry, ".mjs") || strings.HasSuffix(entry, ".js") || strings.HasSuffix(entry, ".cjs")) &&
				safeRelativeEntrypoint(entry) {
				return nil
			}
		}
	case "go":
		if len(args) == 2 && args[0] == "run" {
			if args[1] == "." {
				return nil
			}
			if strings.HasPrefix(args[1], "./") && safeRelativeEntrypoint(strings.TrimPrefix(args[1], "./")) {
				return nil
			}
		}
	}
	return fmt.Errorf("%w: launch profile %s %v is not allowlisted", ErrInvalidWorkloadDescriptor, tool, args)
}

func sanitizeWorkDirText(raw, workDir string) string {
	out := raw
	if workDir != "" {
		out = strings.ReplaceAll(out, workDir, "/workspace")
	}
	return dependency.SanitizeText(out)
}

// LookupDeclaredArtifactTarget parses mawam.workspace.json in workDir and returns
// the declared artifact outputs for targetName if configured.
func LookupDeclaredArtifactTarget(workDir, targetName string) (*DeclaredArtifactTarget, error) {
	raw, err := os.ReadFile(filepath.Join(workDir, "mawam.workspace.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var mf workspaceManifest
	if err := json.Unmarshal(raw, &mf); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidWorkloadDescriptor, err)
	}
	if mf.Artifacts == nil || len(mf.Artifacts.Targets) == 0 {
		return nil, nil
	}
	rawTarget, ok := mf.Artifacts.Targets[targetName]
	if !ok {
		return nil, nil
	}
	policy := DefaultArtifactPolicy()
	if len(rawTarget.Outputs) == 0 || len(rawTarget.Outputs) > policy.MaxOutputsPerTarget {
		return nil, fmt.Errorf("%w: target %q must declare 1..%d outputs", ErrInvalidWorkloadDescriptor, targetName, policy.MaxOutputsPerTarget)
	}
	outputs := make([]DeclaredArtifactOutput, 0, len(rawTarget.Outputs))
	for _, out := range rawTarget.Outputs {
		cleanOut, pErr := ValidateDeclaredOutputPath(out.Path)
		if pErr != nil {
			return nil, fmt.Errorf("%w: target %q output %q: %v", ErrInvalidWorkloadDescriptor, targetName, out.Path, pErr)
		}
		outputs = append(outputs, DeclaredArtifactOutput{
			Path:     cleanOut,
			Label:    strings.TrimSpace(out.Label),
			Optional: out.Optional,
		})
	}
	return &DeclaredArtifactTarget{
		Name:        targetName,
		Title:       strings.TrimSpace(rawTarget.Title),
		Description: strings.TrimSpace(rawTarget.Description),
		Outputs:     outputs,
	}, nil
}
