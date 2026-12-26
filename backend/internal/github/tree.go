package github

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

const lfsPointerPrefix = "version https://git-lfs.github.com/spec/v1"

// FetchSnapshot fetches a complete, bounded, path-validated snapshot at commitSHA.
func (c *Client) FetchSnapshot(ctx context.Context, accessToken, owner, repo, commitSHA string) (Snapshot, error) {
	if strings.TrimSpace(commitSHA) == "" {
		return Snapshot{}, ErrInvalidInput
	}
	var treeResp struct {
		SHA       string `json:"sha"`
		Truncated bool   `json:"truncated"`
		Tree      []struct {
			Path string `json:"path"`
			Mode string `json:"mode"`
			Type string `json:"type"`
			SHA  string `json:"sha"`
			Size int64  `json:"size"`
		} `json:"tree"`
	}
	path := fmt.Sprintf("/repos/%s/%s/git/trees/%s?recursive=1", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(commitSHA))
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, path, accessToken, nil, &treeResp); err != nil {
		return Snapshot{}, err
	}
	if treeResp.Truncated {
		return Snapshot{}, &ProviderError{
			Sentinel:   ErrTruncatedTree,
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "github_tree_truncated",
			Message:    "Repository tree is truncated by GitHub because it exceeds safe inventory limits.",
		}
	}

	snap := Snapshot{CommitSHA: commitSHA}
	var totalBytes int64
	for _, entry := range treeResp.Tree {
		if entry.Type == "tree" {
			continue
		}
		if entry.Mode == "120000" {
			return Snapshot{}, &ProviderError{
				Sentinel:   ErrUnsupportedEntry,
				StatusCode: http.StatusUnprocessableEntity,
				Code:       "github_unsupported_symlink",
				Message:    fmt.Sprintf("Repository contains an unsupported symlink entry (%s).", entry.Path),
			}
		}
		if entry.Mode == "160000" || entry.Type == "commit" {
			return Snapshot{}, &ProviderError{
				Sentinel:   ErrUnsupportedEntry,
				StatusCode: http.StatusUnprocessableEntity,
				Code:       "github_unsupported_submodule",
				Message:    fmt.Sprintf("Repository contains an unsupported submodule/gitlink entry (%s).", entry.Path),
			}
		}
		if entry.Type != "blob" {
			continue
		}
		cleanPath, reason := ValidateImportPath(entry.Path)
		if reason != "" {
			snap.Warnings = append(snap.Warnings, SnapshotWarning{Path: entry.Path, Reason: reason})
			continue
		}
		if entry.Size > MaxFileBytes {
			snap.Unsupported = append(snap.Unsupported, SnapshotWarning{Path: cleanPath, Reason: fmt.Sprintf("exceeds %d byte file limit", MaxFileBytes)})
			continue
		}
		if len(snap.Files) >= MaxFiles {
			return Snapshot{}, &ProviderError{
				Sentinel:   ErrTruncatedTree,
				StatusCode: http.StatusUnprocessableEntity,
				Code:       "github_file_count_exceeded",
				Message:    fmt.Sprintf("Repository exceeds maximum %d portable files.", MaxFiles),
			}
		}
		if totalBytes+entry.Size > MaxTotalBytes {
			return Snapshot{}, &ProviderError{
				Sentinel:   ErrTruncatedTree,
				StatusCode: http.StatusUnprocessableEntity,
				Code:       "github_total_size_exceeded",
				Message:    fmt.Sprintf("Repository exceeds maximum %d bytes total size.", MaxTotalBytes),
			}
		}

		content, err := c.fetchBlob(ctx, accessToken, owner, repo, entry.SHA)
		if err != nil {
			return Snapshot{}, err
		}
		if int64(len(content)) > MaxFileBytes {
			snap.Unsupported = append(snap.Unsupported, SnapshotWarning{Path: cleanPath, Reason: "blob exceeds file limit"})
			continue
		}
		if bytes.HasPrefix(content, []byte(lfsPointerPrefix)) {
			snap.Unsupported = append(snap.Unsupported, SnapshotWarning{Path: cleanPath, Reason: "Git LFS pointer is not supported"})
			continue
		}
		totalBytes += int64(len(content))
		if totalBytes > MaxTotalBytes {
			return Snapshot{}, ErrTruncatedTree
		}
		sum := sha256.Sum256(content)
		snap.Files = append(snap.Files, SnapshotFile{
			Path:       cleanPath,
			Content:    content,
			Size:       int64(len(content)),
			SHA256:     hex.EncodeToString(sum[:]),
			Binary:     isBinaryBytes(content),
			Executable: entry.Mode == "100755",
		})
	}
	snap.TotalBytes = totalBytes
	sort.Slice(snap.Files, func(i, j int) bool { return snap.Files[i].Path < snap.Files[j].Path })
	return snap, nil
}

func (c *Client) fetchBlob(ctx context.Context, accessToken, owner, repo, sha string) ([]byte, error) {
	var raw struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	path := fmt.Sprintf("/repos/%s/%s/git/blobs/%s", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(sha))
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, path, accessToken, nil, &raw); err != nil {
		return nil, err
	}
	if raw.Encoding != "base64" {
		return nil, &ProviderError{Sentinel: ErrUnsupportedEntry, StatusCode: http.StatusUnprocessableEntity, Code: "github_unsupported_encoding", Message: "Unsupported Git blob encoding."}
	}
	cleaned := strings.ReplaceAll(raw.Content, "\n", "")
	return base64.StdEncoding.DecodeString(cleaned)
}

// CommitOnBranch commits additions and deletions atomically on branch.
// When expectedHeadOid is empty (empty repository), it bootstraps the branch using REST contents API
// and then commits any remaining files via GraphQL createCommitOnBranch with the bootstrap OID.
func (c *Client) CommitOnBranch(ctx context.Context, accessToken, owner, repo, branch, expectedHeadOid, message string, additions []CommitFileChange, deletions []string) (CommitResult, error) {
	if !ValidBranchName(branch) || strings.TrimSpace(message) == "" {
		return CommitResult{}, ErrInvalidInput
	}
	if len(additions) == 0 && len(deletions) == 0 {
		return CommitResult{}, ErrInvalidInput
	}

	sortedAdds := append([]CommitFileChange(nil), additions...)
	sort.Slice(sortedAdds, func(i, j int) bool { return sortedAdds[i].Path < sortedAdds[j].Path })
	sortedDels := append([]string(nil), deletions...)
	sort.Strings(sortedDels)

	headOID := strings.TrimSpace(expectedHeadOid)
	var lastURL string
	var bootstrapped bool
	var bootPath string
	if headOID == "" {
		if len(sortedAdds) == 0 {
			return CommitResult{}, ErrEmptyRepo
		}
		first := sortedAdds[0]
		bootSHA, bootURL, err := c.bootstrapEmptyRepoFile(ctx, accessToken, owner, repo, branch, message, first)
		if err != nil {
			return CommitResult{}, err
		}
		headOID = bootSHA
		lastURL = bootURL
		bootstrapped = true
		bootPath = first.Path
		sortedAdds = sortedAdds[1:]
		if len(sortedAdds) == 0 && len(sortedDels) == 0 {
			return CommitResult{CommitSHA: headOID, HTMLURL: lastURL}, nil
		}
	}

	res, err := c.createCommitOnBranchGraphQL(ctx, accessToken, owner, repo, branch, headOID, message, sortedAdds, sortedDels)
	if err != nil && bootstrapped {
		return CommitResult{}, &PartialBootstrapError{
			CommitSHA:        headOID,
			BootstrappedPath: bootPath,
			Err:              err,
		}
	}
	return res, err
}

func (c *Client) bootstrapEmptyRepoFile(ctx context.Context, accessToken, owner, repo, branch, message string, file CommitFileChange) (string, string, error) {
	payload := map[string]any{
		"message": message,
		"content": base64.StdEncoding.EncodeToString(file.Content),
		"branch":  branch,
	}
	var resp struct {
		Commit struct {
			SHA     string `json:"sha"`
			HTMLURL string `json:"html_url"`
		} `json:"commit"`
	}
	path := fmt.Sprintf("/repos/%s/%s/contents/%s", url.PathEscape(owner), url.PathEscape(repo), escapeRef(file.Path))
	if _, _, err := c.doAPIJSON(ctx, http.MethodPut, path, accessToken, payload, &resp); err != nil {
		return "", "", err
	}
	return resp.Commit.SHA, resp.Commit.HTMLURL, nil
}

func (c *Client) createCommitOnBranchGraphQL(ctx context.Context, accessToken, owner, repo, branch, expectedHeadOid, message string, additions []CommitFileChange, deletions []string) (CommitResult, error) {
	const mutation = `mutation($input: CreateCommitOnBranchInput!) {
  createCommitOnBranch(input: $input) {
    commit {
      oid
      url
    }
  }
}`
	gqlAdds := make([]map[string]string, 0, len(additions))
	for _, a := range additions {
		gqlAdds = append(gqlAdds, map[string]string{
			"path":     a.Path,
			"contents": base64.StdEncoding.EncodeToString(a.Content),
		})
	}
	gqlDels := make([]map[string]string, 0, len(deletions))
	for _, d := range deletions {
		gqlDels = append(gqlDels, map[string]string{"path": d})
	}
	fileChanges := map[string]any{}
	if len(gqlAdds) > 0 {
		fileChanges["additions"] = gqlAdds
	}
	if len(gqlDels) > 0 {
		fileChanges["deletions"] = gqlDels
	}

	reqBody := map[string]any{
		"query": mutation,
		"variables": map[string]any{
			"input": map[string]any{
				"branch": map[string]string{
					"repositoryNameWithOwner": owner + "/" + repo,
					"branchName":              branch,
				},
				"expectedHeadOid": expectedHeadOid,
				"message":         map[string]string{"headline": message},
				"fileChanges":     fileChanges,
			},
		},
	}

	var resp struct {
		Data struct {
			CreateCommitOnBranch struct {
				Commit struct {
					OID string `json:"oid"`
					URL string `json:"url"`
				} `json:"commit"`
			} `json:"createCommitOnBranch"`
		} `json:"data"`
		Errors []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if _, _, err := c.doAPIJSON(ctx, http.MethodPost, "/graphql", accessToken, reqBody, &resp); err != nil {
		return CommitResult{}, err
	}
	if len(resp.Errors) > 0 {
		first := resp.Errors[0]
		lower := strings.ToLower(first.Message)
		switch {
		case strings.Contains(lower, "protected branch") || strings.Contains(lower, "rule"):
			return CommitResult{}, &ProviderError{Sentinel: ErrProtectedBranch, StatusCode: http.StatusForbidden, Code: "github_protected_branch", Message: sanitizeMessage(first.Message, "Branch is protected by repository rules.")}
		case strings.Contains(lower, "expected") || strings.Contains(lower, "head") || strings.Contains(lower, "stale") || strings.Contains(lower, "not found"):
			return CommitResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_head_conflict", Message: sanitizeMessage(first.Message, "Remote branch head changed concurrently.")}
		default:
			return CommitResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusUnprocessableEntity, Code: "github_graphql_error", Message: sanitizeMessage(first.Message, "GitHub commit failed.")}
		}
	}
	if resp.Data.CreateCommitOnBranch.Commit.OID == "" {
		return CommitResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusBadGateway, Code: "github_missing_commit_oid", Message: "GitHub did not return a commit SHA."}
	}
	return CommitResult{
		CommitSHA: resp.Data.CreateCommitOnBranch.Commit.OID,
		HTMLURL:   resp.Data.CreateCommitOnBranch.Commit.URL,
	}, nil
}

func isBinaryBytes(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	check := b
	if len(check) > 8192 {
		check = check[:8192]
	}
	return bytes.IndexByte(check, 0) >= 0
}
