package github

import (
	"bytes"
	"fmt"
	"net/http"
	"slices"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// resolveSelectedPaths validates and normalizes req.Paths.
// When rawPaths is nil (omitted), it returns (nil, false, nil) to commit all changes.
// An explicit empty slice [] returns ErrInvalidInput so callers cannot silently commit everything.
func resolveSelectedPaths(rawPaths []string, localFiles, remoteFiles map[string][]byte, managedPaths []string) (map[string]struct{}, bool, error) {
	if rawPaths == nil {
		return nil, false, nil
	}
	if len(rawPaths) == 0 {
		return nil, true, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_empty_path_selection",
			Message:    "Select at least one file path to commit, or omit paths to commit all changes.",
		}
	}

	selected := make(map[string]struct{}, len(rawPaths))
	for _, rawPath := range rawPaths {
		clean, reason := ValidateExportPath(rawPath)
		if clean == "" || reason != "" {
			return nil, true, &ProviderError{
				Sentinel:   ErrInvalidInput,
				StatusCode: http.StatusBadRequest,
				Code:       "github_invalid_selected_path",
				Message:    fmt.Sprintf("Selected path %q is invalid or blocked by export policy.", rawPath),
			}
		}
		_, inLocal := localFiles[clean]
		_, inRemote := remoteFiles[clean]
		inManaged := slices.Contains(managedPaths, clean)
		if !inLocal && (!inRemote || !inManaged) {
			return nil, true, &ProviderError{
				Sentinel:   ErrInvalidInput,
				StatusCode: http.StatusBadRequest,
				Code:       "github_unknown_selected_path",
				Message:    fmt.Sprintf("Selected path %q does not exist in local changes or managed remote files.", clean),
			}
		}
		selected[clean] = struct{}{}
	}
	return selected, true, nil
}

// ensureLowCodeBundleComplete rejects subset commits that would split a Low-Code bundle
// (mawam-workspace.json, model.yaml, layout.json, assets) across partial remote commits.
func ensureLowCodeBundleComplete(mode string, isSubset bool, selected map[string]struct{}, localFiles, remoteFiles map[string][]byte, managedPaths []string) error {
	if mode != domain.AuthoringModeLowCode || !isSubset {
		return nil
	}
	for pathKey, content := range localFiles {
		prev, exists := remoteFiles[pathKey]
		if !exists || !bytes.Equal(prev, content) {
			if _, ok := selected[pathKey]; !ok {
				return &ProviderError{
					Sentinel:   ErrPolicyBlocked,
					StatusCode: http.StatusUnprocessableEntity,
					Code:       "github_partial_lowcode_bundle_denied",
					Message:    "Low-Code bundles (mawam-workspace.json, model.yaml, layout.json, assets) must be committed together to preserve bundle integrity.",
				}
			}
		}
	}
	for _, managedPath := range managedPaths {
		if _, reason := ValidateExportPath(managedPath); reason != "" {
			continue
		}
		if _, existsLocally := localFiles[managedPath]; !existsLocally {
			if _, existsRemotely := remoteFiles[managedPath]; existsRemotely {
				if _, ok := selected[managedPath]; !ok {
					return &ProviderError{
						Sentinel:   ErrPolicyBlocked,
						StatusCode: http.StatusUnprocessableEntity,
						Code:       "github_partial_lowcode_bundle_denied",
						Message:    "Low-Code bundles (mawam-workspace.json, model.yaml, layout.json, assets) must be committed together to preserve bundle integrity.",
					}
				}
			}
		}
	}
	return nil
}

// buildCommittedManagedTree computes the exact remote-committed managed file map after a
// full or selective CommitOnBranch, preserving unstaged local modifications, deletions, and untracked files.
func buildCommittedManagedTree(localFiles, remoteFiles map[string][]byte, managedPaths []string, additions []CommitFileChange, deletions []string) map[string][]byte {
	committed := make(map[string][]byte, len(managedPaths)+len(additions))
	for _, p := range managedPaths {
		if rv, ok := remoteFiles[p]; ok {
			committed[p] = rv
		}
	}
	for pathKey, lv := range localFiles {
		if rv, ok := remoteFiles[pathKey]; ok && bytes.Equal(lv, rv) {
			committed[pathKey] = rv
		}
	}
	for _, add := range additions {
		committed[add.Path] = add.Content
	}
	for _, del := range deletions {
		delete(committed, del)
	}
	return committed
}
