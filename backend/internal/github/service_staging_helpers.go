package github

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func computeStagedCommitFilesDigest(files []StagedCommitFile) string {
	entries := make([]domain.GitHubStagedEntry, 0, len(files))
	for _, f := range files {
		entries = append(entries, domain.GitHubStagedEntry{
			Path:          f.Path,
			ChangeKind:    f.ChangeKind,
			ContentSHA256: f.ContentSHA256,
		})
	}
	return computeStagedDigest(entries)
}

func validatePendingLedgerChain(
	pending []domain.GitHubLocalCommit,
	lookupCommit func(id string) (*domain.GitHubLocalCommit, error),
) ([]StagedCommitFile, error) {
	var firstFiles []StagedCommitFile
	seenIDs := make(map[string]struct{}, len(pending))
	for idx, lc := range pending {
		seenIDs[lc.ID] = struct{}{}
		if idx > 0 && lc.ParentLocalID != "" {
			if _, ok := seenIDs[lc.ParentLocalID]; !ok {
				prev, err := lookupCommit(lc.ParentLocalID)
				if err != nil || prev.Status != "pushed" {
					return nil, &ProviderError{
						Sentinel:   ErrConflict,
						StatusCode: http.StatusConflict,
						Code:       "github_corrupt_ledger_chain",
						Message:    fmt.Sprintf("Pending commit %s has broken parent chain %q.", lc.ID, lc.ParentLocalID),
					}
				}
			}
		}
		var files []StagedCommitFile
		if err := json.Unmarshal([]byte(lc.FilesJSON), &files); err != nil {
			return nil, fmt.Errorf("corrupt local commit %s: %w", lc.ID, err)
		}
		if len(files) == 0 || (lc.FileCount > 0 && len(files) != lc.FileCount) {
			return nil, &ProviderError{
				Sentinel:   ErrInvalidInput,
				StatusCode: http.StatusUnprocessableEntity,
				Code:       "github_corrupt_ledger_entry",
				Message:    fmt.Sprintf("Pending commit %s has inconsistent file inventory.", lc.ID),
			}
		}
		for _, f := range files {
			if _, reason := ValidateExportPath(f.Path); reason != "" {
				return nil, &ProviderError{Sentinel: ErrPolicyBlocked, StatusCode: http.StatusUnprocessableEntity, Code: "github_policy_blocked", Message: fmt.Sprintf("%s: %s", f.Path, reason)}
			}
			switch f.ChangeKind {
			case "added", "modified":
				raw, decErr := base64.StdEncoding.DecodeString(f.ContentB64)
				if decErr != nil {
					return nil, fmt.Errorf("corrupt local commit %s file %s: %w", lc.ID, f.Path, decErr)
				}
				if f.SizeBytes > 0 && int64(len(raw)) != f.SizeBytes {
					return nil, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusUnprocessableEntity, Code: "github_corrupt_ledger_entry", Message: fmt.Sprintf("Size mismatch in %s (%s).", lc.ID, f.Path)}
				}
				sum := sha256.Sum256(raw)
				if f.ContentSHA256 != "" && hex.EncodeToString(sum[:]) != f.ContentSHA256 {
					return nil, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusUnprocessableEntity, Code: "github_corrupt_ledger_entry", Message: fmt.Sprintf("Content digest mismatch in %s (%s).", lc.ID, f.Path)}
				}
				for _, finding := range ScanContentFindings(f.Path, raw, "outgoing") {
					if finding.Severity == "block" {
						return nil, &ProviderError{
							Sentinel: ErrPolicyBlocked, StatusCode: http.StatusUnprocessableEntity, Code: "github_secret_blocked",
							Message: fmt.Sprintf("Blocked push: %s (%s at line %d: %s).", finding.Path, finding.Reason, finding.Line, finding.RedactedSnippet),
						}
					}
				}
			case "deleted":
			default:
				return nil, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusUnprocessableEntity, Code: "github_corrupt_ledger_entry", Message: fmt.Sprintf("Invalid change kind %q in %s.", f.ChangeKind, lc.ID)}
			}
		}
		if lc.ContentDigest != "" && computeStagedCommitFilesDigest(files) != lc.ContentDigest {
			return nil, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusUnprocessableEntity, Code: "github_corrupt_ledger_entry", Message: fmt.Sprintf("Commit content digest mismatch in %s.", lc.ID)}
		}
		if idx == 0 {
			firstFiles = files
		}
	}
	return firstFiles, nil
}

func topoSortCommits(commits []RemoteCommitSummary) []RemoteCommitSummary {
	if len(commits) <= 1 {
		return commits
	}
	bySHA := make(map[string]RemoteCommitSummary, len(commits))
	inDegree := make(map[string]int, len(commits))
	childrenOf := make(map[string][]string, len(commits))
	for _, c := range commits {
		bySHA[c.SHA] = c
		inDegree[c.SHA] = 0
	}
	// A parent must come AFTER its child, so edge is child -> parent.
	for _, c := range commits {
		for _, p := range c.Parents {
			if _, ok := bySHA[p]; ok && p != c.SHA {
				inDegree[p]++
				childrenOf[c.SHA] = append(childrenOf[c.SHA], p)
			}
		}
	}
	ready := make([]RemoteCommitSummary, 0, len(commits))
	for _, c := range commits {
		if inDegree[c.SHA] == 0 {
			ready = append(ready, c)
		}
	}
	sortReady := func(list []RemoteCommitSummary) {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].Timestamp != list[j].Timestamp {
				return list[i].Timestamp > list[j].Timestamp
			}
			return list[i].SHA < list[j].SHA
		})
	}
	sortReady(ready)
	out := make([]RemoteCommitSummary, 0, len(commits))
	visited := make(map[string]struct{}, len(commits))
	for len(ready) > 0 {
		cur := ready[0]
		ready = ready[1:]
		if _, seen := visited[cur.SHA]; seen {
			continue
		}
		visited[cur.SHA] = struct{}{}
		out = append(out, cur)
		added := false
		for _, p := range childrenOf[cur.SHA] {
			inDegree[p]--
			if inDegree[p] == 0 {
				ready = append(ready, bySHA[p])
				added = true
			}
		}
		if added {
			sortReady(ready)
		}
	}
	if len(out) < len(commits) {
		var rem []RemoteCommitSummary
		for _, c := range commits {
			if _, seen := visited[c.SHA]; !seen {
				rem = append(rem, c)
			}
		}
		sortReady(rem)
		out = append(out, rem...)
	}
	return out
}

func splitLinesNormalized(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	s := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(s, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// buildUnifiedDiff computes a bounded line-level unified diff between oldBytes and newBytes.
func buildUnifiedDiff(filePath string, oldBytes, newBytes []byte) (patch string, additions, deletions int, truncated bool) {
	oldLines := splitLinesNormalized(oldBytes)
	newLines := splitLinesNormalized(newBytes)

	var b strings.Builder
	b.WriteString(fmt.Sprintf("--- a/%s\n+++ b/%s\n", filePath, filePath))

	// Bound DP matrix for very large files while still producing an accurate diff on normal files.
	if len(oldLines)*len(newLines) > 250_000 {
		b.WriteString(fmt.Sprintf("@@ -1,%d +1,%d @@\n", len(oldLines), len(newLines)))
		for _, ln := range oldLines {
			b.WriteString("-" + ln + "\n")
			deletions++
			if b.Len() > 64*1024 {
				truncated = true
				break
			}
		}
		if !truncated {
			for _, ln := range newLines {
				b.WriteString("+" + ln + "\n")
				additions++
				if b.Len() > 64*1024 {
					truncated = true
					break
				}
			}
		}
		res := b.String()
		if len(res) > 64*1024 {
			res = res[:64*1024]
			truncated = true
		}
		return res, additions, deletions, truncated
	}

	m, n := len(oldLines), len(newLines)
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if oldLines[i] == newLines[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	b.WriteString(fmt.Sprintf("@@ -1,%d +1,%d @@\n", m, n))
	i, j := 0, 0
	for i < m || j < n {
		if i < m && j < n && oldLines[i] == newLines[j] {
			b.WriteString(" " + oldLines[i] + "\n")
			i++
			j++
		} else if j < n && (i == m || dp[i][j+1] >= dp[i+1][j]) {
			b.WriteString("+" + newLines[j] + "\n")
			additions++
			j++
		} else if i < m {
			b.WriteString("-" + oldLines[i] + "\n")
			deletions++
			i++
		}
		if b.Len() > 64*1024 {
			truncated = true
			break
		}
	}
	res := b.String()
	if len(res) > 64*1024 {
		res = res[:64*1024]
		truncated = true
	}
	return res, additions, deletions, truncated
}

// ProjectFileDiffScoped returns a file diff for scope "staged", "working", or default ("remote").
func (s *Service) ProjectFileDiffScoped(ctx context.Context, userID, projectID, targetPath, expectedRemoteHead string, expectedLocalRev int64, scope string) (FileDiffDTO, error) {
	if scope != "staged" && scope != "working" {
		return s.ProjectFileDiffPinned(ctx, userID, projectID, targetPath, expectedRemoteHead, expectedLocalRev)
	}
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()

	cleanPath, reason := ValidateExportPath(targetPath)
	if cleanPath == "" || reason != "" {
		return FileDiffDTO{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "invalid_path", Message: "Invalid or non-exportable file path."}
	}
	p, binding, tok, _, _, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return FileDiffDTO{}, err
	}
	localFiles, localRev, _, _, err := s.loadLocalPortableTree(ctx, p, binding.IncludeGenerated)
	if err != nil {
		return FileDiffDTO{}, err
	}
	if expectedLocalRev > 0 && expectedLocalRev != localRev {
		return FileDiffDTO{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_stale_diff_state", Message: "Local project revision changed since status was loaded. Refresh Source Control and try again."}
	}

	// Build HEAD bytes (remote LastSyncedCommitSHA + unresolved local commits).
	var headBytes []byte
	var hasHead bool
	if binding.LastSyncedCommitSHA == "" {
		headSHA, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
		if hErr != nil && !errors.Is(hErr, ErrEmptyRepo) {
			return FileDiffDTO{}, hErr
		}
		if hErr == nil && headSHA != "" {
			return FileDiffDTO{}, &ProviderError{
				Sentinel:   ErrConflict,
				StatusCode: http.StatusConflict,
				Code:       "github_initial_sync_required",
				Message:    "Remote branch is not empty and has not been synced yet. Pull the remote branch before inspecting staged diffs.",
			}
		}
	} else {
		if tp, ok := s.provider.(TreeMetadataProvider); ok {
			treeSnap, tErr := tp.FetchTreeEntries(ctx, tok, binding.Owner, binding.RepoName, binding.LastSyncedCommitSHA)
			if tErr != nil {
				return FileDiffDTO{}, tErr
			}
			if meta, exists := treeSnap.Entries[cleanPath]; exists {
				blob, bErr := tp.FetchBlob(ctx, tok, binding.Owner, binding.RepoName, meta.SHA)
				if bErr != nil {
					return FileDiffDTO{}, bErr
				}
				headBytes = blob
				hasHead = true
			}
		} else {
			snap, sErr := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, binding.LastSyncedCommitSHA)
			if sErr != nil {
				return FileDiffDTO{}, sErr
			}
			for _, f := range snap.Files {
				if f.Path == cleanPath {
					headBytes = f.Content
					hasHead = true
					break
				}
			}
		}
	}
	pending, err := s.repo.ListUnresolvedGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return FileDiffDTO{}, err
	}
	for _, lc := range pending {
		var files []StagedCommitFile
		if uErr := json.Unmarshal([]byte(lc.FilesJSON), &files); uErr != nil {
			return FileDiffDTO{}, uErr
		}
		for _, f := range files {
			if f.Path != cleanPath {
				continue
			}
			if f.ChangeKind == "deleted" {
				headBytes = nil
				hasHead = false
			} else {
				raw, dErr := base64.StdEncoding.DecodeString(f.ContentB64)
				if dErr != nil {
					return FileDiffDTO{}, dErr
				}
				headBytes = raw
				hasHead = true
			}
		}
	}

	stagedEntries, err := s.repo.ListGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return FileDiffDTO{}, err
	}
	var stagedBytes []byte
	var hasStaged, stagedExplicit bool
	for _, st := range stagedEntries {
		if st.Path != cleanPath {
			continue
		}
		stagedExplicit = true
		if st.ChangeKind != "deleted" {
			raw, dErr := base64.StdEncoding.DecodeString(st.ContentB64)
			if dErr != nil {
				return FileDiffDTO{}, dErr
			}
			stagedBytes = raw
			hasStaged = true
		}
		break
	}

	var origBytes, modBytes []byte
	var hasOrig, hasMod bool
	var origLabel, modLabel string
	if scope == "staged" {
		origBytes, hasOrig = headBytes, hasHead
		origLabel = "HEAD (Committed)"
		if stagedExplicit {
			modBytes, hasMod = stagedBytes, hasStaged
		} else {
			modBytes, hasMod = headBytes, hasHead
		}
		modLabel = "Staged Snapshot"
	} else {
		if stagedExplicit {
			origBytes, hasOrig = stagedBytes, hasStaged
			origLabel = "Staged Snapshot"
		} else {
			origBytes, hasOrig = headBytes, hasHead
			origLabel = "HEAD (Committed)"
		}
		modBytes, hasMod = localFiles[cleanPath]
		modLabel = fmt.Sprintf("Working Tree r%d", localRev)
	}

	status := "unchanged"
	switch {
	case hasMod && !hasOrig:
		status = "added"
	case !hasMod && hasOrig:
		status = "deleted"
	case hasMod && hasOrig && !bytes.Equal(origBytes, modBytes):
		status = "modified"
	}
	binary := isBinaryContent(origBytes) || isBinaryContent(modBytes)
	out := FileDiffDTO{
		Path: cleanPath, Status: status, Binary: binary,
		RemoteHeadSHA: binding.LastSyncedCommitSHA, LocalRevision: localRev,
		Branch: binding.Branch, RepoID: binding.RepoID,
		OriginalLabel: origLabel, ModifiedLabel: modLabel,
	}
	if !binary {
		out.RemoteContent = string(origBytes)
		out.LocalContent = string(modBytes)
	}
	return out, nil
}

func isDeterministicPreWriteError(err error) bool {
	return errors.Is(err, ErrConflict) || errors.Is(err, ErrForbidden) || errors.Is(err, ErrUnauthorized) ||
		errors.Is(err, ErrNotFound) || errors.Is(err, ErrPolicyBlocked) || errors.Is(err, ErrInvalidInput)
}

func (s *Service) advanceBindingFromTree(
	binding *domain.GitHubProjectBinding,
	mode string,
	committedTree map[string][]byte,
	committedManaged map[string]struct{},
	commitSHA string,
	sourceRev int64,
	now time.Time,
) {
	managedList := make([]string, 0, len(committedManaged))
	for mp := range committedManaged {
		if _, reason := ValidateExportPath(mp); reason == "" {
			managedList = append(managedList, mp)
		}
	}
	sort.Strings(managedList)
	managedFiles := make(map[string][]byte, len(managedList))
	for _, mp := range managedList {
		if content, ok := committedTree[mp]; ok {
			managedFiles[mp] = content
		}
	}
	var digest string
	if mode == domain.AuthoringModeLowCode {
		digest = ComputeLowCodeCanonicalDigest(managedFiles)
	} else {
		digest = ComputeTreeDigest(managedFiles)
	}
	binding.LastSyncedCommitSHA = commitSHA
	binding.LastSyncedLocalRev = sourceRev
	binding.LastSyncedDigest = digest
	binding.ManagedPaths = managedList
	binding.LastSyncedAt = &now
	binding.Status = "in_sync"
	binding.UpdatedAt = now
}

func (s *Service) reconcileInterruptedPush(
	ctx context.Context,
	tok string,
	binding *domain.GitHubProjectBinding,
	lc domain.GitHubLocalCommit,
	headSHA string,
	files []StagedCommitFile,
	_ map[string][]byte,
) (string, error) {
	recoveryErr := func(msg string) error {
		// Never overwrite a known candidate SHA with an unrelated observed head on failed reconciliation.
		_ = s.repo.MarkGitHubLocalCommitRecoveryRequired(ctx, lc.ID, lc.PushCandidateRemoteSHA, msg)
		return &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_push_recovery_required",
			Message: msg,
		}
	}
	if lc.PushCandidateRemoteSHA == "" {
		return "", recoveryErr("Automatic recovery requires a verified candidate remote commit SHA; lost-response commits stay in recovery_required for manual reconciliation.")
	}
	if headSHA == "" || headSHA == lc.PushBaseRemoteSHA {
		return "", recoveryErr("Interrupted push requires explicit recovery; remote head has not advanced to a verified commit. Local snapshots are retained.")
	}
	if lc.PushCandidateRemoteSHA != headSHA {
		return "", recoveryErr("Remote branch head changed beyond the candidate push commit; reconcile manually.")
	}
	hp, ok := s.provider.(HistoryProvider)
	if !ok {
		return "", recoveryErr("Cannot verify interrupted push remotely without history provider.")
	}
	detail, err := hp.GetCommitDetail(ctx, tok, binding.Owner, binding.RepoName, headSHA)
	if err != nil {
		return "", recoveryErr(fmt.Sprintf("Failed to inspect remote head %s during recovery: %v", headSHA, err))
	}
	if detail.Message != lc.Message {
		return "", recoveryErr("Remote head commit message does not match interrupted local commit.")
	}
	if lc.AuthorLogin != "" && detail.AuthorLogin != "" && detail.AuthorLogin != lc.AuthorLogin {
		return "", recoveryErr("Remote head commit author does not match interrupted local commit.")
	}
	if lc.PushBaseRemoteSHA == "" && len(detail.Parents) != 0 {
		return "", recoveryErr("Remote head commit parent list does not match empty base.")
	}
	if lc.PushBaseRemoteSHA != "" && (len(detail.Parents) != 1 || detail.Parents[0] != lc.PushBaseRemoteSHA) {
		return "", recoveryErr("Remote head commit parent list does not match expected single base commit.")
	}

	tp, ok := s.provider.(TreeMetadataProvider)
	if !ok {
		return "", recoveryErr("Cannot prove complete tree and file modes without tree metadata provider.")
	}
	expectedMeta := make(map[string]TreeEntryMeta)
	if lc.PushBaseRemoteSHA != "" {
		baseSnap, bErr := tp.FetchTreeEntries(ctx, tok, binding.Owner, binding.RepoName, lc.PushBaseRemoteSHA)
		if bErr != nil {
			return "", recoveryErr(fmt.Sprintf("Failed to inspect base tree at %s during recovery: %v", lc.PushBaseRemoteSHA, bErr))
		}
		if len(baseSnap.Unsupported) > 0 {
			return "", recoveryErr("Base tree contains unsupported Git entries; cannot prove complete tree during recovery.")
		}
		for p, m := range baseSnap.Entries {
			expectedMeta[p] = m
		}
	}
	for _, f := range files {
		if f.ChangeKind == "deleted" {
			delete(expectedMeta, f.Path)
			continue
		}
		raw, dErr := base64.StdEncoding.DecodeString(f.ContentB64)
		if dErr != nil {
			return "", recoveryErr(fmt.Sprintf("Corrupt local commit %s file %s: %v", lc.ID, f.Path, dErr))
		}
		expectedMeta[f.Path] = TreeEntryMeta{
			Path:       f.Path,
			SHA:        gitBlobSHA1(raw),
			Size:       int64(len(raw)),
			Executable: false,
		}
	}

	remoteSnap, tErr := tp.FetchTreeEntries(ctx, tok, binding.Owner, binding.RepoName, headSHA)
	if tErr != nil {
		return "", recoveryErr(fmt.Sprintf("Failed to verify remote tree at %s: %v", headSHA, tErr))
	}
	if len(remoteSnap.Unsupported) > 0 {
		return "", recoveryErr("Remote tree contains unsupported Git entries; cannot prove complete tree during recovery.")
	}
	if len(remoteSnap.Entries) != len(expectedMeta) {
		return "", recoveryErr(fmt.Sprintf("Remote tree path count (%d) does not match expected complete tree (%d) at %s.", len(remoteSnap.Entries), len(expectedMeta), headSHA))
	}
	for p, exp := range expectedMeta {
		got, exists := remoteSnap.Entries[p]
		if !exists || got.SHA != exp.SHA || got.Executable != exp.Executable {
			return "", recoveryErr(fmt.Sprintf("Remote tree entry or mode mismatch for %s at %s.", p, headSHA))
		}
	}
	return detail.HTMLURL, nil
}
