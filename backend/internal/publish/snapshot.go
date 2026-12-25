package publish

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// PreparedBuild holds the immutable snapshot, parsed IR, and validation results for a publish run.
type PreparedBuild struct {
	Project       domain.Project
	IR            codegen.IRProject
	Snapshot      Snapshot
	RuntimeEnv    RuntimeEnvSnapshot
	Diagnostics   []studio.Diagnostic
	MissingAssets []string
	VerifyStack   string
	IsFrontend    bool
	IsFullstack   bool
	IsBackend     bool
}

func extractSnapshotRuntimeEnvs(proj codegen.IRProject) RuntimeEnvSnapshot {
	allEnv := make(map[string]string)
	publicEnv := make(map[string]string)
	for _, ev := range proj.Environments {
		name := strings.TrimSpace(ev.Name)
		if name == "" {
			continue
		}
		allEnv[name] = ev.Value
		if snake := strings.ToUpper(ir.ToSnake(name)); snake != "" && snake != name {
			allEnv[snake] = ev.Value
		}
		if ir.NormalizeEnvVisibility(string(ev.Visibility), name, proj.Kind) == ir.EnvVisibilityPublic {
			publicEnv[name] = ev.Value
		}
	}
	return RuntimeEnvSnapshot{AllEnv: allEnv, PublicEnv: publicEnv}
}

// sha256Hex returns the lowercase hex SHA-256 digest of b.
func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// safeAssetStorageKey validates that an asset storage key is a safe single filename.
func safeAssetStorageKey(key string) (string, bool) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" || strings.Contains(trimmed, "/") || strings.Contains(trimmed, `\`) || strings.Contains(trimmed, "..") {
		return "", false
	}
	return trimmed, true
}

// FindMissingScreenAssets returns asset IDs referenced by screen/block widgets that do not exist in elements.
func FindMissingScreenAssets(rawData string) []string {
	doc, err := studio.ParseDocument(rawData)
	if err != nil {
		return nil
	}
	rawEls, _ := doc["elements"].([]any)
	knownAssets := map[string]bool{}
	for _, raw := range rawEls {
		el, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if k, _ := el["kind"].(string); k == "asset" {
			if id, _ := el["id"].(string); id != "" {
				knownAssets[id] = true
			}
		}
	}
	var missing []string
	var walk func(ws []any)
	walk = func(ws []any) {
		for _, raw := range ws {
			w, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if props, ok := w["props"].(map[string]any); ok {
				if aid, _ := props["asset"].(string); strings.TrimSpace(aid) != "" && !knownAssets[aid] {
					missing = append(missing, aid)
				}
			}
			if kids, ok := w["children"].([]any); ok {
				walk(kids)
			}
		}
	}
	for _, raw := range rawEls {
		el, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		k, _ := el["kind"].(string)
		if k == "screen" || k == "block" {
			if ws, ok := el["widgets"].([]any); ok {
				walk(ws)
			}
		}
	}
	return missing
}

// CaptureSnapshot loads the project and all referenced dependencies once, returning an immutable snapshot and IR.
func CaptureSnapshot(ctx context.Context, deps Dependencies, projectID string) (*PreparedBuild, ArtifactState, string, error) {
	if deps.Projects == nil {
		return nil, StateFailed, "Projects are not configured on this server.", errors.New("projects are not configured on this server")
	}
	proj, err := deps.Projects.ProjectByID(ctx, projectID)
	if err != nil {
		return nil, StateFailed, err.Error(), err
	}

	isNodeBackend := proj.Kind == "backend" && proj.StackID == "nodejs"
	isReactFrontend := proj.Kind == "frontend" && proj.StackID == "react"
	isNextFullstack := proj.Kind == "fullstack" && proj.StackID == "nextjs"
	if !isNodeBackend && !isReactFrontend && !isNextFullstack {
		return &PreparedBuild{Project: *proj}, StateUnsupportedStack,
			"1-Click Publish currently supports Backend Node.js, Frontend React, and Full-stack Next.js projects.", nil
	}

	ir, err := codegen.ParseProjectJSON(proj.ID, proj.Data)
	if err != nil {
		return &PreparedBuild{Project: *proj}, StateInvalidModel, err.Error(), nil
	}
	if len(ir.Workflows) > 0 && !ir.RedisEnabled {
		return &PreparedBuild{Project: *proj, IR: ir}, StateRedisRequired,
			"Workflows require Redis for durable queues and SLA timers. Enable Redis in Project Settings.", nil
	}

	diags := studio.ValidateProject(*proj)
	if diags == nil {
		diags = []studio.Diagnostic{}
	}
	missingAssets := FindMissingScreenAssets(proj.Data)
	depDigests := make(map[string]string)

	appendAppliedMigrations := func(journals []domain.MigrationJournal, sourceProj *domain.Project) {
		sorted := make([]domain.MigrationJournal, len(journals))
		copy(sorted, journals)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].Version < sorted[j].Version })
		baseOffset := 0
		for _, existing := range ir.Migrations {
			if existing.Version > baseOffset {
				baseOffset = existing.Version
			}
		}
		added := 0
		for _, m := range sorted {
			if m.Status != domain.MigrationApplied {
				continue
			}
			var stmts []projectdb.Statement
			_ = json.Unmarshal([]byte(m.StatementsJSON), &stmts)
			var ups, downs []string
			for _, st := range stmts {
				if strings.TrimSpace(st.SQL) != "" {
					ups = append(ups, strings.TrimSpace(st.SQL))
				}
			}
			for i := len(stmts) - 1; i >= 0; i-- {
				if strings.TrimSpace(stmts[i].DownSQL) != "" {
					downs = append(downs, strings.TrimSpace(stmts[i].DownSQL))
				}
			}
			ver := baseOffset + m.Version
			ir.Migrations = append(ir.Migrations, codegen.IRMigration{
				Version:   ver,
				Name:      m.Summary,
				Summary:   m.Summary,
				Status:    m.Status,
				Engine:    m.Engine,
				UpSQL:     strings.Join(ups, "\n\n"),
				DownSQL:   strings.Join(downs, "\n\n"),
				CreatedAt: m.CreatedAt.UTC().Format(time.RFC3339),
			})
			depDigests[fmt.Sprintf("migration:%s:%d", sourceProj.ID, m.Version)] = sha256Hex([]byte(m.StatementsJSON))
			added++
		}
		if added > 0 && sourceProj != nil && ir.DatabaseSourceID == "" {
			ir.DatabaseSourceID = sourceProj.ID
			ir.DatabaseSourceName = sourceProj.Name
		}
	}

	if deps.Migrations != nil {
		if journals, jErr := deps.Migrations.ListMigrations(ctx, proj.ID); jErr == nil {
			appendAppliedMigrations(journals, proj)
		}
	}

	for _, impID := range ir.ImportedProjectIDs {
		impProj, impErr := deps.Projects.ProjectByID(ctx, impID)
		if impErr != nil || impProj == nil {
			diags = append(diags, studio.Diagnostic{
				Severity: "error",
				Pointer:  "/importedProjectIds",
				Code:     "missing_imported_project",
				Detail:   fmt.Sprintf("Referenced imported project %q could not be loaded.", impID),
			})
			continue
		}
		if impProj.Kind != "database" {
			continue
		}
		depDigests["import:"+impProj.ID] = sha256Hex([]byte(impProj.Data))
		if impIR, parseErr := codegen.ParseProjectJSON(impProj.ID, impProj.Data); parseErr == nil {
			ir.MergeDatabaseProject(impIR)
		} else {
			diags = append(diags, studio.Diagnostic{
				Severity: "error",
				Pointer:  "/importedProjectIds",
				Code:     "invalid_imported_project",
				Detail:   fmt.Sprintf("Imported database project %q has invalid model: %v", impID, parseErr),
			})
		}
		if deps.Migrations != nil {
			if journals, jErr := deps.Migrations.ListMigrations(ctx, impProj.ID); jErr == nil {
				appendAppliedMigrations(journals, impProj)
			}
		}
	}

	if (isNextFullstack || isReactFrontend) && ir.DesignSystemID != "" {
		dsProj, dsErr := deps.Projects.ProjectByID(ctx, ir.DesignSystemID)
		if dsErr != nil || dsProj == nil {
			diags = append(diags, studio.Diagnostic{
				Severity: "error",
				Pointer:  "/designSystemId",
				Code:     "missing_design_system",
				Detail:   fmt.Sprintf("Referenced design system %q could not be loaded.", ir.DesignSystemID),
			})
		} else if dsProj.Kind == "design" {
			depDigests["design:"+dsProj.ID] = sha256Hex([]byte(dsProj.Data))
			if dsIR, parseErr := codegen.ParseProjectJSON(dsProj.ID, dsProj.Data); parseErr == nil {
				ir.MergeDesignSystem(dsIR)
				ir.ResolveComponentWidgets()
			}
		}
	}

	if (isNextFullstack || isReactFrontend) && deps.AssetsDir != nil {
		if assetsDir := deps.AssetsDir(proj.ID); assetsDir != "" {
			for i := range ir.Assets {
				if len(ir.Assets[i].Data) == 0 && ir.Assets[i].StorageKey != "" {
					if key, ok := safeAssetStorageKey(ir.Assets[i].StorageKey); ok {
						if data, rErr := os.ReadFile(filepath.Join(assetsDir, key)); rErr == nil {
							ir.Assets[i].Data = data
							depDigests["asset:"+ir.Assets[i].ID] = sha256Hex(data)
						} else {
							missingAssets = append(missingAssets, ir.Assets[i].ID)
						}
					}
				}
			}
		}
	}

	var projVer int64
	if deps.ProjectVersion != nil {
		projVer = deps.ProjectVersion(ctx, proj.ID)
	}
	modelDigest := sha256Hex([]byte(proj.Data))
	snap := Snapshot{
		ProjectID:         proj.ID,
		ProjectVersion:    projVer,
		ModelDigest:       modelDigest,
		DependencyDigests: depDigests,
		Kind:              proj.Kind,
		Stack:             ir.StackID,
		Framework:         ir.FrameworkID,
		CapturedAt:        time.Now().UTC(),
	}
	snap.SnapshotDigest = computeSnapshotDigest(snap)

	verifyStack := "nodejs"
	if isNextFullstack {
		verifyStack = "nextjs"
	} else if isReactFrontend {
		verifyStack = "react"
	}

	return &PreparedBuild{
		Project:       *proj,
		IR:            ir,
		Snapshot:      snap,
		RuntimeEnv:    extractSnapshotRuntimeEnvs(ir),
		Diagnostics:   diags,
		MissingAssets: missingAssets,
		VerifyStack:   verifyStack,
		IsFrontend:    isReactFrontend,
		IsFullstack:   isNextFullstack,
		IsBackend:     isNodeBackend,
	}, "", "", nil
}

func computeSnapshotDigest(s Snapshot) string {
	keys := make([]string, 0, len(s.DependencyDigests))
	for k := range s.DependencyDigests {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(s.ProjectID)
	b.WriteByte('|')
	b.WriteString(s.Kind)
	b.WriteByte('|')
	b.WriteString(s.Stack)
	b.WriteByte('|')
	b.WriteString(s.Framework)
	b.WriteByte('|')
	b.WriteString(s.ModelDigest)
	for _, k := range keys {
		b.WriteByte('|')
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(s.DependencyDigests[k])
	}
	return sha256Hex([]byte(b.String()))
}

// GenerateFiles produces deterministic source files for the prepared snapshot.
func GenerateFiles(ctx context.Context, deps Dependencies, prep *PreparedBuild) ([]toolchain.File, error) {
	ir := prep.IR
	switch {
	case prep.IsFullstack:
		var fontCache string
		if deps.ProjectsDir != "" {
			fontCache = filepath.Join(deps.ProjectsDir, "_font-cache")
		}
		fontFiles := codegen.BundleReactFonts(ctx, fontCache, &ir, nil)
		files, err := codegen.GenerateNextJS(ir)
		if err == nil && len(fontFiles) > 0 {
			files = append(files, fontFiles...)
		}
		return files, err
	case prep.IsFrontend:
		var fontCache string
		if deps.ProjectsDir != "" {
			fontCache = filepath.Join(deps.ProjectsDir, "_font-cache")
		}
		fontFiles := codegen.BundleReactFonts(ctx, fontCache, &ir, nil)
		files, err := codegen.GenerateReact(ir)
		if err == nil && len(fontFiles) > 0 {
			files = append(files, fontFiles...)
		}
		return files, err
	default:
		return codegen.GenerateNodeJS(ir)
	}
}

// PreviewRoutes returns the routes to verify in headless Chromium for frontend/fullstack projects.
func PreviewRoutes(proj codegen.IRProject, includeDefaultNextRoute bool) []string {
	routes := make([]string, 0, len(proj.Screens))
	for _, sc := range proj.Screens {
		if sc.Route != "" {
			routes = append(routes, sc.Route)
		}
	}
	if includeDefaultNextRoute && len(routes) == 0 {
		return []string{"/"}
	}
	return routes
}
