package execbroker

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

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
	ProjectID           string            `json:"projectId"`
	Revision            int64             `json:"revision"`
	TreeDigest          string            `json:"treeDigest"`
	Profile             string            `json:"profile"`
	WorkloadKind        string            `json:"workloadKind"` // "blank" | "web" | "api" | "fullstack" | "cli" | "library" | "worker" | "sql" | "media"
	Language            string            `json:"language"`
	ApplicableTabs      []string          `json:"applicableTabs"`
	Preview             PreviewSpec       `json:"preview"`
	CLI                 CLISpec           `json:"cli"`
	OpenAPIPath         string            `json:"openapiPath,omitempty"`
	SQLDir              string            `json:"sqlDir,omitempty"`
	MediaSpecPath       string            `json:"mediaSpecPath,omitempty"`
	BlockedCapabilities map[string]string `json:"blockedCapabilities,omitempty"`
}

type workspaceManifest struct {
	Profile      string   `json:"profile"`
	WorkloadKind string   `json:"workloadKind"`
	Language     string   `json:"language"`
	OpenAPIPath  string   `json:"openapiPath"`
	SQLDir       string   `json:"sqlDir"`
	MediaSpec    string   `json:"mediaSpec"`
	Preview      *struct {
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
	tree, err := src.Tree(ctx, projectID)
	if err != nil {
		return WorkloadDescriptor{}, err
	}
	has := make(map[string]bool, len(tree.Files))
	var hasSQL bool
	for _, e := range tree.Files {
		has[e.Path] = true
		if strings.HasSuffix(strings.ToLower(e.Path), ".sql") {
			hasSQL = true
		}
	}

	desc := WorkloadDescriptor{
		ProjectID:           projectID,
		Revision:            tree.Revision,
		TreeDigest:          tree.TreeDigest,
		Profile:             "blank",
		WorkloadKind:        "blank",
		Language:            "multi",
		ApplicableTabs:      []string{"code"},
		BlockedCapabilities: map[string]string{},
	}

	if has["mawam.workspace.json"] {
		if f, rErr := src.ReadFile(ctx, projectID, "mawam.workspace.json", 0); rErr == nil {
			var mf workspaceManifest
			if json.Unmarshal([]byte(f.Content), &mf) == nil {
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
				if mf.Preview != nil && mf.Preview.Tool != "" {
					desc.Preview = PreviewSpec{Supported: true, Tool: mf.Preview.Tool, Args: mf.Preview.Args}
				}
				if mf.CLI != nil && mf.CLI.Tool != "" {
					desc.CLI = CLISpec{Supported: true, Tool: mf.CLI.Tool, Args: mf.CLI.Args}
				}
			}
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
	if desc.SQLDir == "" && hasSQL {
		desc.SQLDir = "migrations"
		if desc.WorkloadKind == "blank" {
			desc.WorkloadKind = "sql"
		}
	}
	if !desc.Preview.Supported {
		switch {
		case has["server.mjs"]:
			desc.Preview = PreviewSpec{Supported: true, Tool: "node", Args: []string{"server.mjs"}}
			if desc.WorkloadKind == "blank" {
				desc.WorkloadKind = "web"
			}
		case has["go.mod"] && has["main.go"]:
			if f, rErr := src.ReadFile(ctx, projectID, "main.go", 0); rErr == nil && strings.Contains(f.Content, "MAWAM_PREVIEW_SOCKET") {
				desc.Preview = PreviewSpec{Supported: true, Tool: "go", Args: []string{"run", "."}}
				if desc.WorkloadKind == "blank" {
					desc.WorkloadKind = "api"
				}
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
	if desc.MediaSpecPath != "" || desc.WorkloadKind == "media" {
		tabs = append(tabs, "media")
		desc.BlockedCapabilities["media.native_cpp"] = "optional native C/C++ media SDK rendering is BLOCKED pending host SDK provisioning"
	}
	desc.BlockedCapabilities["registry.restore"] = "controlled dependency egress is BLOCKED pending isolated egress proxy"
	desc.ApplicableTabs = tabs
	return desc, nil
}

func sanitizeWorkDirText(raw, workDir string) string {
	out := raw
	if workDir != "" {
		out = strings.ReplaceAll(out, workDir, "/workspace")
	}
	return out
}
