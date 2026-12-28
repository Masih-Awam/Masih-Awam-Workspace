package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/syncstate"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

type exportGeneratedSourceInput struct {
	ProjectID              string `json:"projectId" jsonschema:"Low-Code project identifier"`
	ExpectedRevision       int64  `json:"expectedRevision,omitempty" jsonschema:"Optional expected revision for pinned pagination"`
	ExpectedSnapshotDigest string `json:"expectedSnapshotDigest,omitempty" jsonschema:"Optional expected snapshotDigest for pinned pagination"`
	Cursor                 string `json:"cursor,omitempty" jsonschema:"Optional pagination cursor (last file path)"`
	MaxFiles               int    `json:"maxFiles,omitempty" jsonschema:"Optional max files per page (max 200)"`
	MaxBytes               int    `json:"maxBytes,omitempty" jsonschema:"Optional max content bytes per page (max 2 MiB)"`
}

type exportedGeneratedFile struct {
	Path     string `json:"path"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	Encoding string `json:"encoding"` // "utf-8" | "base64"
	Content  string `json:"content"`
	diskPath string
}

type exportGeneratedSourceOutput struct {
	ProjectID                  string                  `json:"projectId"`
	Kind                       string                  `json:"kind"`
	StackID                    string                  `json:"stackId"`
	Revision                   int64                   `json:"revision"`
	SnapshotDigest             string                  `json:"snapshotDigest"`
	TotalFiles                 int                     `json:"totalFiles"`
	HasMore                    bool                    `json:"hasMore"`
	NextCursor                 string                  `json:"nextCursor,omitempty"`
	SandboxInvocationsRequired int                     `json:"sandboxInvocationsRequired"`
	Files                      []exportedGeneratedFile `json:"files"`
}

type projectReportSubmitInput struct {
	ProjectID         string                               `json:"projectId" jsonschema:"Workspace project identifier (High-Code or Low-Code)"`
	Revision          int64                                `json:"revision" jsonschema:"Exact canonical revision this report was executed against"`
	TreeDigest        string                               `json:"treeDigest" jsonschema:"Exact treeDigest (High-Code) or snapshotDigest (Low-Code) for the revision"`
	SessionID         string                               `json:"sessionId,omitempty" jsonschema:"External agent session identifier"`
	Environment       string                               `json:"environment,omitempty" jsonschema:"Actual external execution environment (OS/arch/toolchain)"`
	ExecutionLocation string                               `json:"executionLocation,omitempty" jsonschema:"Where checks ran (e.g. external_cloud_agent, local_agent)"`
	ToolchainVersions map[string]string                    `json:"toolchainVersions,omitempty" jsonschema:"Measured toolchain versions (e.g. {\"go\":\"1.27\",\"node\":\"22\"})"`
	GitSHA            string                               `json:"gitSha,omitempty" jsonschema:"Full 40-hex pushed Git commit SHA bound to this report"`
	Stack             string                               `json:"stack,omitempty" jsonschema:"Language stack (go, typescript, javascript, rust, python) for polyglot disambiguation"`
	CheckKind         string                               `json:"checkKind,omitempty" jsonschema:"Check category (format, vet, lint, typecheck, unit_tests, integration, build, security_audit)"`
	TaskName          string                               `json:"taskName" jsonschema:"Task name (e.g. unit-tests, lint, typecheck, build)"`
	Command           string                               `json:"command,omitempty" jsonschema:"Exact command executed"`
	Status            string                               `json:"status" jsonschema:"passed, failed, skipped, or blocked"`
	ExitCode          int                                  `json:"exitCode,omitempty" jsonschema:"Process exit code"`
	TestsTotal        int                                  `json:"testsTotal,omitempty" jsonschema:"Total tests executed"`
	TestsPassed       int                                  `json:"testsPassed,omitempty" jsonschema:"Tests passed"`
	TestsFailed       int                                  `json:"testsFailed,omitempty" jsonschema:"Tests failed"`
	TestsSkipped      int                                  `json:"testsSkipped,omitempty" jsonschema:"Tests skipped"`
	WarningsCount     int                                  `json:"warningsCount,omitempty" jsonschema:"Linter/compiler/audit warning count"`
	ErrorsCount       int                                  `json:"errorsCount,omitempty" jsonschema:"Error count"`
	CriticalTests     []string                             `json:"criticalTests,omitempty" jsonschema:"Concise list of critical behaviors or test identifiers verified (required for passing unit_tests)"`
	CoverageMetrics   []sourcefiles.ReportCoverageMetric   `json:"coverageMetrics,omitempty" jsonschema:"Optional diagnostic coverage metrics (not required)"`
	Summary           string                               `json:"summary" jsonschema:"Concise outcome summary"`
	LogExcerpt        string                               `json:"logExcerpt,omitempty" jsonschema:"Bounded log excerpt (max 16 KiB)"`
	Artifacts         []sourcefiles.QuarantinedArtifactRef `json:"artifacts,omitempty" jsonschema:"Optional untrusted artifact metadata references (always quarantined)"`
}

type projectDevStatusInput struct {
	ProjectID string `json:"projectId" jsonschema:"Workspace project identifier (High-Code or Low-Code)"`
}

func generateLowCodeSnapshot(p *domain.Project, projectsDir string) (int64, string, []exportedGeneratedFile, map[string][]byte, int, error) {
	doc, err := studio.ParseDocument(p.Data)
	if err != nil {
		return 0, "", nil, nil, 0, err
	}
	rev := studio.VersionOf(doc)
	irProj, err := codegen.ParseProjectJSON(p.ID, p.Data)
	if err != nil {
		return 0, "", nil, nil, 0, err
	}
	var genFiles []toolchain.File
	switch {
	case p.Kind == "backend" && (p.StackID == "" || p.StackID == "nodejs"):
		genFiles, err = codegen.GenerateNodeJS(irProj)
	case p.Kind == "fullstack" && p.StackID == "nextjs":
		genFiles, err = codegen.GenerateNextJS(irProj)
	case (p.Kind == "frontend" || p.Kind == "") && (p.StackID == "" || p.StackID == "react"):
		genFiles, err = codegen.GenerateReact(irProj)
	default:
		return 0, "", nil, nil, 0, fmt.Errorf("unsupported_stack: Low-Code codegen export is not supported for kind=%q stackId=%q", p.Kind, p.StackID)
	}
	if err != nil {
		return 0, "", nil, nil, 0, err
	}

	rawMap := make(map[string][]byte, len(genFiles))
	all := make([]exportedGeneratedFile, 0, len(genFiles))
	for _, f := range genFiles {
		b := []byte(f.Content)
		rawMap[f.Path] = b
		sum := sha256.Sum256(b)
		all = append(all, exportedGeneratedFile{
			Path:     f.Path,
			SHA256:   hex.EncodeToString(sum[:]),
			Size:     int64(len(b)),
			Encoding: "utf-8",
			Content:  f.Content,
		})
	}

	// Stream stored project assets from <projectsDir>/<projectId>/assets/ so digest & export bind assets without loading all assets into memory.
	if strings.TrimSpace(projectsDir) != "" {
		assetsRoot := filepath.Join(projectsDir, p.ID, "assets")
		if info, statErr := os.Lstat(assetsRoot); statErr == nil && info.IsDir() {
			walkErr := filepath.WalkDir(assetsRoot, func(full string, d fs.DirEntry, wErr error) error {
				if wErr != nil {
					return wErr
				}
				if d.Type()&os.ModeSymlink != 0 {
					return fmt.Errorf("invalid_asset_entry: symlink not allowed (%s)", d.Name())
				}
				if d.IsDir() {
					return nil
				}
				fInfo, iErr := d.Info()
				if iErr != nil {
					return iErr
				}
				if !fInfo.Mode().IsRegular() {
					return fmt.Errorf("invalid_asset_entry: non-regular file (%s)", d.Name())
				}
				if fInfo.Size() > sourcefiles.MaxCheckoutBytes {
					return fmt.Errorf("file_exceeds_byte_budget: asset %s (%d bytes) exceeds max %d", d.Name(), fInfo.Size(), sourcefiles.MaxCheckoutBytes)
				}
				rel, rErr := filepath.Rel(assetsRoot, full)
				if rErr != nil {
					return rErr
				}
				cleanRel := filepath.ToSlash(filepath.Clean(rel))
				if cleanRel == "." || strings.HasPrefix(cleanRel, "../") || filepath.IsAbs(cleanRel) {
					return fmt.Errorf("invalid_asset_entry: invalid relative path %q", rel)
				}
				relSlash := filepath.ToSlash(filepath.Join("public", "assets", cleanRel))
				if _, exists := rawMap[relSlash]; exists {
					return nil
				}
				f, oErr := os.Open(full)
				if oErr != nil {
					return oErr
				}
				h := sha256.New()
				n, cErr := io.Copy(h, io.LimitReader(f, sourcefiles.MaxCheckoutBytes+1))
				_ = f.Close()
				if cErr != nil {
					return cErr
				}
				if n > sourcefiles.MaxCheckoutBytes {
					return fmt.Errorf("file_exceeds_byte_budget: asset %s exceeds max %d", relSlash, sourcefiles.MaxCheckoutBytes)
				}
				rawMap[relSlash] = nil
				all = append(all, exportedGeneratedFile{
					Path:     relSlash,
					SHA256:   hex.EncodeToString(h.Sum(nil)),
					Size:     n,
					Encoding: "base64",
					diskPath: full,
				})
				return nil
			})
			if walkErr != nil {
				return 0, "", nil, nil, 0, walkErr
			}
		}
	}

	sort.Slice(all, func(i, j int) bool { return all[i].Path < all[j].Path })
	h := sha256.New()
	h.Write([]byte(p.Data))
	h.Write([]byte{0})
	for _, f := range all {
		h.Write([]byte(f.Path))
		h.Write([]byte{0})
		h.Write([]byte(f.SHA256))
		h.Write([]byte{0})
	}
	semanticTargets := len(irProj.Screens) + len(irProj.ServerActions) + len(irProj.ClientActions) + len(irProj.RepositoryActions)
	return rev, hex.EncodeToString(h.Sum(nil)), all, rawMap, semanticTargets, nil
}

func lowCodeReportsDir(projectsDir, projectID string) string {
	return filepath.Join(projectsDir, projectID, ".reports")
}

func resolveTrustedGitLinkage(ctx context.Context, deps Dependencies, projectID string, expectedRev int64) *sourcefiles.TrustedGitLinkage {
	if deps.GitHub == nil {
		return &sourcefiles.TrustedGitLinkage{
			Linked:      false,
			BlockReason: "GitHub service is not configured; cannot verify linked remote commit SHA",
		}
	}
	scope, ok := AuthScopeFromContext(ctx)
	if !ok || strings.TrimSpace(scope.UserID) == "" {
		return &sourcefiles.TrustedGitLinkage{
			Linked:      false,
			BlockReason: "authenticated caller identity required to verify GitHub linkage",
		}
	}
	st, err := deps.GitHub.ProjectStatus(ctx, scope.UserID, projectID)
	if err != nil {
		return &sourcefiles.TrustedGitLinkage{
			Linked:      false,
			BlockReason: fmt.Sprintf("unable to verify GitHub linkage: %v", err),
		}
	}
	if !st.Linked || st.Binding == nil {
		return &sourcefiles.TrustedGitLinkage{
			Linked:      false,
			BlockReason: "project is not linked to a GitHub repository",
		}
	}
	if !st.Connection.Connected {
		return &sourcefiles.TrustedGitLinkage{
			Linked:      true,
			Branch:      st.Binding.Branch,
			BlockReason: "GitHub connection is disconnected; cannot verify remote head",
		}
	}
	inSync := st.SyncState == "in_sync" && sourcefiles.IsValidFullGitSHA(st.RemoteHeadSHA) && !st.HasLocalChanges && !st.HasRemoteChanges
	reason := ""
	if !inSync {
		reason = fmt.Sprintf("GitHub branch %q is %s (must be in_sync with 40-hex remoteHeadSha)", st.Binding.Branch, st.SyncState)
	} else if expectedRev > 0 && st.LocalRevision > 0 && st.LocalRevision != expectedRev {
		inSync = false
		reason = fmt.Sprintf("local canonical revision (%d) drifted from GitHub sync revision (%d)", expectedRev, st.LocalRevision)
	}
	return &sourcefiles.TrustedGitLinkage{
		Linked:        true,
		Branch:        st.Binding.Branch,
		RemoteHeadSHA: st.RemoteHeadSHA,
		LocalRevision: st.LocalRevision,
		InSync:        inSync,
		BlockReason:   reason,
	}
}

func checkoutAllHighCodeFiles(ctx context.Context, src *sourcefiles.Service, projectID string) (int64, string, map[string][]byte, error) {
	files := map[string][]byte{}
	var rev int64
	var digest, cursor string
	for {
		page, err := src.Checkout(ctx, projectID, sourcefiles.CheckoutRequest{
			Revision: rev, Cursor: cursor, MaxFiles: 200, MaxBytes: sourcefiles.MaxCheckoutBytes,
		})
		if err != nil {
			return 0, "", nil, err
		}
		if rev == 0 {
			rev = page.Revision
			digest = page.TreeDigest
		}
		for _, f := range page.Files {
			files[f.Path] = []byte(f.Content)
		}
		if !page.HasMore || page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	return rev, digest, files, nil
}

func registerDevAcceptanceTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_export_generated_source",
		Title:       "Export Low-Code Generated Source for Agent Compute",
		Description: "Deterministically generate and export revision-bound Low-Code source files and assets (with SHA-256 digests, snapshotDigest, and byte budget) so external agents can run lint/typecheck/tests/coverage in agent-owned compute without Workspace sandbox.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in exportGeneratedSourceInput) (*mcp.CallToolResult, exportGeneratedSourceOutput, error) {
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, exportGeneratedSourceOutput{}, actionableErr(err)
		}
		if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeHighCode {
			return nil, exportGeneratedSourceOutput{}, fmt.Errorf("use source_checkout for High-Code project %q", p.ID)
		}
		rev, digest, files, _, _, err := generateLowCodeSnapshot(p, deps.ProjectsDir)
		if err != nil {
			return nil, exportGeneratedSourceOutput{}, err
		}
		if strings.TrimSpace(in.Cursor) != "" {
			if in.ExpectedRevision <= 0 || strings.TrimSpace(in.ExpectedSnapshotDigest) == "" {
				return nil, exportGeneratedSourceOutput{}, errors.New("pinned_cursor_required: expectedRevision and expectedSnapshotDigest are required when cursor is provided")
			}
		}
		if in.ExpectedRevision > 0 && in.ExpectedRevision != rev {
			return nil, exportGeneratedSourceOutput{}, fmt.Errorf("stale export revision: expected %d, current %d", in.ExpectedRevision, rev)
		}
		if expDig := strings.TrimSpace(in.ExpectedSnapshotDigest); expDig != "" && expDig != digest {
			return nil, exportGeneratedSourceOutput{}, fmt.Errorf("stale export snapshotDigest: expected %s, current %s", expDig, digest)
		}
		maxFiles := in.MaxFiles
		if maxFiles <= 0 || maxFiles > 200 {
			maxFiles = 200
		}
		maxBytes := in.MaxBytes
		if maxBytes <= 0 || maxBytes > sourcefiles.MaxCheckoutBytes {
			maxBytes = sourcefiles.MaxCheckoutBytes
		}
		start := 0
		if cursor := strings.TrimSpace(in.Cursor); cursor != "" {
			start = len(files)
			for i, f := range files {
				if f.Path > cursor {
					start = i
					break
				}
			}
		}
		outFiles := make([]exportedGeneratedFile, 0, min(maxFiles, len(files)-start))
		byteCount := 0
		for i := start; i < len(files) && len(outFiles) < maxFiles; i++ {
			f := files[i]
			if f.diskPath != "" {
				raw, rErr := os.ReadFile(f.diskPath)
				if rErr != nil {
					return nil, exportGeneratedSourceOutput{}, rErr
				}
				if utf8.Valid(raw) && !strings.ContainsRune(string(raw), '\x00') {
					f.Encoding = "utf-8"
					f.Content = string(raw)
				} else {
					f.Encoding = "base64"
					f.Content = base64.StdEncoding.EncodeToString(raw)
				}
			}
			if len(f.Content) > maxBytes {
				if len(outFiles) == 0 {
					return nil, exportGeneratedSourceOutput{}, fmt.Errorf("file_exceeds_byte_budget: %s (%d bytes) exceeds maxBytes (%d)", f.Path, len(f.Content), maxBytes)
				}
				break
			}
			if len(outFiles) > 0 && byteCount+len(f.Content) > maxBytes {
				break
			}
			outFiles = append(outFiles, f)
			byteCount += len(f.Content)
		}
		hasMore := start+len(outFiles) < len(files)
		nextCursor := ""
		if hasMore && len(outFiles) > 0 {
			nextCursor = outFiles[len(outFiles)-1].Path
		}
		return nil, exportGeneratedSourceOutput{
			ProjectID:                  p.ID,
			Kind:                       p.Kind,
			StackID:                    p.StackID,
			Revision:                   rev,
			SnapshotDigest:             digest,
			TotalFiles:                 len(files),
			HasMore:                    hasMore,
			NextCursor:                 nextCursor,
			SandboxInvocationsRequired: 0,
			Files:                      outFiles,
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_report_submit",
		Title:       "Submit Revision-Bound Development Report (High-Code & Low-Code)",
		Description: "Submit an untrusted AGENT_REPORTED execution report from agent-owned compute bound to the exact canonical revision, digest, and 40-hex Git SHA. Stamped AGENT_REPORTED (trustedForPublish=false). Routine WIP checkpoints do not require full-suite runs; full verification runs only on explicit owner/user request.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectReportSubmitInput) (*mcp.CallToolResult, sourcefiles.AgentReport, error) {
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, sourcefiles.AgentReport{}, actionableErr(err)
		}
		mode := domain.NormalizeAuthoringMode(p.AuthoringMode)
		repIn := sourcefiles.AgentReportInput{
			Revision:          in.Revision,
			TreeDigest:        in.TreeDigest,
			SessionID:         in.SessionID,
			Environment:       in.Environment,
			ExecutionLocation: in.ExecutionLocation,
			ToolchainVersions: in.ToolchainVersions,
			GitSHA:            in.GitSHA,
			Stack:             in.Stack,
			CheckKind:         in.CheckKind,
			TaskName:          in.TaskName,
			Command:           in.Command,
			Status:            in.Status,
			ExitCode:          in.ExitCode,
			TestsTotal:        in.TestsTotal,
			TestsPassed:       in.TestsPassed,
			TestsFailed:       in.TestsFailed,
			TestsSkipped:      in.TestsSkipped,
			WarningsCount:     in.WarningsCount,
			ErrorsCount:       in.ErrorsCount,
			CriticalTests:     in.CriticalTests,
			CoverageMetrics:   in.CoverageMetrics,
			Summary:           in.Summary,
			LogExcerpt:        in.LogExcerpt,
			Artifacts:         in.Artifacts,
		}
		if mode == domain.AuthoringModeHighCode {
			if deps.SourceFiles == nil {
				return nil, sourcefiles.AgentReport{}, fmt.Errorf("source service not configured")
			}
			rep, rErr := deps.SourceFiles.SubmitReport(ctx, p.ID, scopeAuthor(ctx), repIn)
			if rErr != nil {
				return nil, sourcefiles.AgentReport{}, sourceToolErr(rErr)
			}
			return nil, rep, nil
		}
		if strings.TrimSpace(deps.ProjectsDir) == "" {
			return nil, sourcefiles.AgentReport{}, errors.New("projectsDir is not configured; cannot persist Low-Code report")
		}
		rev, digest, _, _, _, gErr := generateLowCodeSnapshot(p, deps.ProjectsDir)
		if gErr != nil {
			return nil, sourcefiles.AgentReport{}, gErr
		}
		if in.Revision != rev || strings.TrimSpace(in.TreeDigest) != digest {
			return nil, sourcefiles.AgentReport{}, sourceToolErr(sourcefiles.ErrStaleReport)
		}
		rep, vErr := sourcefiles.ValidateAndBuildReport(p.ID, scopeAuthor(ctx), rev, digest, repIn)
		if vErr != nil {
			return nil, sourcefiles.AgentReport{}, sourceToolErr(vErr)
		}
		if pErr := sourcefiles.PersistReportToDir(lowCodeReportsDir(deps.ProjectsDir, p.ID), rep); pErr != nil {
			return nil, sourcefiles.AgentReport{}, pErr
		}
		if deps.Events != nil {
			deps.Events.Publish(studio.ProjectEvent{
				Type:        "resource.updated",
				ProjectID:   p.ID,
				Revision:    rev,
				TreeDigest:  digest,
				Resource:    syncstate.ResourceReports,
				Fingerprint: syncstate.Fingerprint(deps.ProjectsDir, p.ID, syncstate.ResourceReports),
				Source:      "mcp",
			})
		}
		return nil, rep, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_development_status",
		Title:       "Inspect Revision-Bound Development Acceptance Status",
		Description: "Evaluate AGENT_REPORTED development acceptance against the stack-aware required-check manifest and trusted GitHub linkage, separately from explicit TRUSTED_VERIFIED publication. Routine WIP states report verificationMode=wip_pending without requiring automatic full verification or CI; explicit final acceptance requires passing critical tests, zero warnings/errors, and matching remote SHA (numerical coverage is optional diagnostic only). Requires zero Workspace sandbox invocations.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectDevStatusInput) (*mcp.CallToolResult, sourcefiles.DevelopmentAcceptanceStatus, error) {
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, sourcefiles.DevelopmentAcceptanceStatus{}, actionableErr(err)
		}
		mode := domain.NormalizeAuthoringMode(p.AuthoringMode)
		if mode == domain.AuthoringModeHighCode {
			if deps.SourceFiles == nil {
				return nil, sourcefiles.DevelopmentAcceptanceStatus{}, fmt.Errorf("source service not configured")
			}
			rev, digest, files, cErr := checkoutAllHighCodeFiles(ctx, deps.SourceFiles, p.ID)
			if cErr != nil {
				return nil, sourcefiles.DevelopmentAcceptanceStatus{}, sourceToolErr(cErr)
			}
			reports, rErr := deps.SourceFiles.ListReports(ctx, p.ID, 0, sourcefiles.MaxRetainedReports)
			if rErr != nil {
				return nil, sourcefiles.DevelopmentAcceptanceStatus{}, sourceToolErr(rErr)
			}
			linkage := resolveTrustedGitLinkage(ctx, deps, p.ID, rev)
			manifest := sourcefiles.BuildAcceptanceManifest(mode, files, 0)
			return nil, sourcefiles.EvaluateDevelopmentAcceptance(p.ID, mode, reports, rev, digest, manifest, linkage), nil
		}
		if strings.TrimSpace(deps.ProjectsDir) == "" {
			return nil, sourcefiles.DevelopmentAcceptanceStatus{}, errors.New("projectsDir is not configured; cannot read Low-Code reports")
		}
		rev, digest, _, rawMap, semanticTargets, gErr := generateLowCodeSnapshot(p, deps.ProjectsDir)
		if gErr != nil {
			return nil, sourcefiles.DevelopmentAcceptanceStatus{}, gErr
		}
		reports, rErr := sourcefiles.ReadReportsFromDir(lowCodeReportsDir(deps.ProjectsDir, p.ID), 0, sourcefiles.MaxRetainedReports)
		if rErr != nil {
			return nil, sourcefiles.DevelopmentAcceptanceStatus{}, rErr
		}
		linkage := resolveTrustedGitLinkage(ctx, deps, p.ID, rev)
		manifest := sourcefiles.BuildAcceptanceManifest(mode, rawMap, semanticTargets)
		return nil, sourcefiles.EvaluateDevelopmentAcceptance(p.ID, mode, reports, rev, digest, manifest, linkage), nil
	})
}
