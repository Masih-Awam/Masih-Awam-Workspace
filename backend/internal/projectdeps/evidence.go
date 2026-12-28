package projectdeps

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

const EvidenceSchemaVersion = "1"

type storedEvidence struct {
	Summary    EvidenceSummary    `json:"summary"`
	Submission EvidenceSubmission `json:"submission"`
}

// StoreEvidence validates a revision-bound resolution evidence envelope and stores it as metadata.
// It never mutates canonical source and never elevates assurance above AGENT_REPORTED.
func (s *Service) StoreEvidence(ctx context.Context, projectID string, sub EvidenceSubmission) (EvidenceSummary, error) {
	if s.source == nil {
		return EvidenceSummary{}, errors.New("dependency source reader is not configured")
	}
	if sub.ProjectID != "" && sub.ProjectID != projectID {
		return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Evidence projectId does not match the authorized project.", Status: 422}
	}
	if sub.Revision <= 0 {
		return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Evidence must bind to an explicit committed revision.", Status: 422}
	}
	if v := strings.TrimSpace(sub.SchemaVersion); v != "" && v != EvidenceSchemaVersion {
		return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Unsupported evidence schemaVersion.", Status: 422}
	}
	sub.SchemaVersion = EvidenceSchemaVersion
	sub.ProjectID = projectID
	eco := strings.ToLower(strings.TrimSpace(sub.Ecosystem))
	sub.Ecosystem = eco
	if eco != "go" && eco != "cargo" {
		return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Evidence supports only go and cargo resolution envelopes.", Status: 422}
	}
	manifestPath, err := sourcefiles.CleanRelativePath(sub.ManifestPath)
	if err != nil || strings.HasPrefix(manifestPath, "/") || strings.Contains(manifestPath, "..") {
		return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Evidence manifestPath must be a canonical project-relative path.", Status: 422}
	}
	sub.ManifestPath = manifestPath
	if strings.TrimSpace(sub.Collector.Name) == "" || strings.TrimSpace(sub.Command.Label) == "" {
		return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Evidence requires collector.name and command.label.", Status: 422}
	}
	if sub.CapturedAt != "" {
		if _, err := time.Parse(time.RFC3339, sub.CapturedAt); err != nil {
			return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Evidence capturedAt must be RFC 3339 UTC.", Status: 422}
		}
	}
	rawPayload, err := json.Marshal(struct {
		Go    *GoEvidence    `json:"go,omitempty"`
		Cargo *CargoEvidence `json:"cargo,omitempty"`
	}{Go: sub.Go, Cargo: sub.Cargo})
	if err != nil {
		return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Evidence payload could not be encoded.", Status: 422}
	}
	if len(rawPayload) > MaxEvidenceBytes {
		return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Evidence payload exceeds the 4 MiB limit.", Status: 413}
	}
	if eco == "go" {
		if sub.Go == nil || len(sub.Go.Modules) == 0 || len(sub.Go.Graph) == 0 {
			return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Go evidence requires selected modules (go list -m -json all) and module graph (go mod graph).", Status: 422}
		}
		if len(sub.Go.Modules)+len(sub.Go.Graph) > MaxNodes+MaxEdges {
			return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Go evidence exceeds structural limits.", Status: 413}
		}
		if sub.Cargo != nil {
			sub.Cargo = nil
		}
	}
	if eco == "cargo" {
		if sub.Cargo == nil || len(sub.Cargo.Packages) == 0 || len(sub.Cargo.ResolveNodes) == 0 {
			return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Cargo evidence requires cargo metadata packages and resolve nodes.", Status: 422}
		}
		if len(sub.Cargo.Packages) > MaxNodes || len(sub.Cargo.ResolveNodes) > MaxNodes {
			return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Cargo evidence exceeds structural limits.", Status: 413}
		}
		known := make(map[string]bool, len(sub.Cargo.Packages))
		for _, p := range sub.Cargo.Packages {
			if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Version) == "" {
				return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Cargo evidence package entries require id, name, and version.", Status: 422}
			}
			if known[p.ID] {
				return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Cargo evidence contains duplicate package id: " + p.ID, Status: 422}
			}
			known[p.ID] = true
		}
		for _, rn := range sub.Cargo.ResolveNodes {
			if !known[rn.ID] {
				return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Cargo evidence resolve node references unknown package id.", Status: 422}
			}
			for _, dep := range rn.Deps {
				if !known[dep.Pkg] {
					return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Cargo evidence dependency references unknown package id.", Status: 422}
				}
			}
		}
		for _, member := range sub.Cargo.WorkspaceMembers {
			if !known[member] {
				return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Cargo evidence workspace member is not a known package id.", Status: 422}
			}
		}
		sanitizeCargoLocalPaths(sub.Cargo)
		if sub.Go != nil {
			sub.Go = nil
		}
	}
	sub.Configuration = sanitizeEvidenceConfig(sub.Configuration)
	sub.CapturedAt = nowRFC3339(s.Now())

	// Verify the evidence is bound to the immutable committed revision and its manifest exists there.
	tree, err := s.source.TreeAtRevision(ctx, projectID, sub.Revision)
	if err != nil {
		if errors.Is(err, sourcefiles.ErrNotFound) {
			return EvidenceSummary{}, &Error{Code: "stale_evidence", Detail: "The referenced source revision no longer exists.", Status: 409}
		}
		return EvidenceSummary{}, err
	}
	if tree.Revision != sub.Revision || strings.TrimSpace(sub.TreeDigest) == "" || sub.TreeDigest != tree.TreeDigest {
		return EvidenceSummary{}, &Error{Code: "stale_evidence", Detail: "Evidence treeDigest does not match the committed revision snapshot.", Status: 409}
	}
	foundManifest := false
	for _, entry := range tree.Files {
		if entry.Path == manifestPath {
			foundManifest = true
			break
		}
	}
	if !foundManifest {
		return EvidenceSummary{}, &Error{Code: "manifest_missing", Detail: "Evidence manifestPath is not part of the referenced revision.", Status: 422}
	}
	if eco == "go" && path.Base(manifestPath) != "go.mod" {
		return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Go evidence manifestPath must point to go.mod.", Status: 422}
	}
	if eco == "cargo" && path.Base(manifestPath) != "Cargo.toml" {
		return EvidenceSummary{}, &Error{Code: "invalid_evidence", Detail: "Cargo evidence manifestPath must point to Cargo.toml.", Status: 422}
	}
	digest := strings.TrimSpace(sub.OutputDigest)
	if digest == "" {
		digest = digestHex(rawPayload)
	}
	sub.OutputDigest = digest
	id := "ev_" + digestHex(append([]byte(eco+"|"+manifestPath+"|"+formatRevision(sub.Revision)+"|"+sub.TreeDigest+"|"), rawPayload...))[:16]
	summary := EvidenceSummary{
		ID: id, Ecosystem: eco, ManifestPath: manifestPath,
		Revision: sub.Revision, TreeDigest: sub.TreeDigest,
		ReportedAt: sub.CapturedAt, Collector: sub.Collector.Name,
		CollectorVer: sub.Collector.Version, Command: sub.Command.Label,
		Configuration: sub.Configuration, OutputDigest: digest,
		Assurance: "AGENT_REPORTED", Digest: digestHex(rawPayload),
	}
	rec := storedEvidence{Summary: summary, Submission: sub}
	if err := s.persistEvidence(projectID, rec); err != nil {
		return EvidenceSummary{}, err
	}
	// Invalidate cached graphs for this revision so the new evidence is reflected.
	s.cacheMu.Lock()
	for k := range s.cache {
		if strings.HasPrefix(k, projectID+"|") && strings.Contains(k, "|"+formatRevision(sub.Revision)+"|") {
			delete(s.cache, k)
		}
	}
	s.cacheMu.Unlock()
	s.publishDependenciesUpdated(projectID, "http")
	return summary, nil
}

func formatRevision(rev int64) string {
	if rev <= 0 {
		return "0"
	}
	digits := make([]byte, 0, 20)
	for rev > 0 {
		digits = append([]byte{byte('0' + rev%10)}, digits...)
		rev /= 10
	}
	return string(digits)
}

var allowedEvidenceConfigKeys = map[string]bool{
	"goos": true, "goarch": true, "goVersion": true, "gowork": true, "goflags": true,
	"toolchain": true, "target": true, "features": true, "defaultFeatures": true,
	"moduleSource": true, "publicRegistry": true, "workspaceMembers": true,
	"cargoVersion": true, "filterPlatform": true, "lockDigests": true, "workspaceMode": true,
}

func sanitizeEvidenceConfig(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	out := map[string]any{}
	for k, v := range in {
		if !allowedEvidenceConfigKeys[k] {
			continue
		}
		clean, ok := sanitizeConfigValue(v, 0)
		if ok {
			out[k] = clean
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sanitizeConfigValue(v any, depth int) (any, bool) {
	if depth > 2 {
		return nil, false
	}
	switch typed := v.(type) {
	case string, bool, float64, int, int64:
		if s, ok := typed.(string); ok {
			ls := strings.ToLower(s)
			if strings.Contains(ls, "secret") || strings.Contains(ls, "token") || strings.Contains(ls, "password") {
				return nil, false
			}
			if strings.HasPrefix(s, "/") || strings.HasPrefix(s, "~/") || strings.Contains(s, `:\`) || strings.Contains(s, "/home/") || strings.Contains(s, "/Users/") {
				return nil, false
			}
			if len(s) > 512 {
				return nil, false
			}
			return s, true
		}
		return typed, true
	case []any:
		if len(typed) > 200 {
			return nil, false
		}
		out := make([]any, 0, len(typed))
		for _, item := range typed {
			if clean, ok := sanitizeConfigValue(item, depth+1); ok {
				out = append(out, clean)
			}
		}
		return out, true
	case []string:
		if len(typed) > 200 {
			return nil, false
		}
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if clean, ok := sanitizeConfigValue(item, depth+1); ok {
				out = append(out, clean.(string))
			}
		}
		return out, true
	case map[string]any:
		out := map[string]any{}
		for k, item := range typed {
			if allowedEvidenceConfigKeys[k] || k == "packages" || k == "deps" {
				if clean, ok := sanitizeConfigValue(item, depth+1); ok {
					out[k] = clean
				}
			}
		}
		return out, true
	default:
		return nil, false
	}
}

var cargoFileURLRe = regexp.MustCompile(`file://[^\s#()]+`)

// sanitizeCargoLocalPaths removes absolute local checkout paths from Cargo metadata IDs and sources
// while preserving stable cross-references within the submitted envelope.
func sanitizeCargoLocalPaths(ev *CargoEvidence) {
	if ev == nil {
		return
	}
	mapping := map[string]string{}
	clean := func(in string) string {
		return cargoFileURLRe.ReplaceAllStringFunc(in, func(match string) string {
			if safe, ok := mapping[match]; ok {
				return safe
			}
			safe := "file://local/" + shortHash(match)
			mapping[match] = safe
			return safe
		})
	}
	for i := range ev.Packages {
		ev.Packages[i].ID = clean(ev.Packages[i].ID)
		ev.Packages[i].Source = clean(ev.Packages[i].Source)
	}
	for i := range ev.ResolveNodes {
		ev.ResolveNodes[i].ID = clean(ev.ResolveNodes[i].ID)
		for j := range ev.ResolveNodes[i].Deps {
			ev.ResolveNodes[i].Deps[j].Pkg = clean(ev.ResolveNodes[i].Deps[j].Pkg)
			for k := range ev.ResolveNodes[i].Deps[j].DepKinds {
				ev.ResolveNodes[i].Deps[j].DepKinds[k].Target = clean(ev.ResolveNodes[i].Deps[j].DepKinds[k].Target)
			}
		}
	}
	for i := range ev.WorkspaceMembers {
		ev.WorkspaceMembers[i] = clean(ev.WorkspaceMembers[i])
	}
	if ev.Toolchain != "" {
		ev.Toolchain = clean(ev.Toolchain)
	}
}
