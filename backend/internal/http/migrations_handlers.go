package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/publish"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func (s *server) withProjectCommitLock(ctx context.Context, projectID string, fn func() error) error {
	if coord, ok := s.opt.Projects.(publish.ProjectLockCoordinator); ok {
		return coord.WithProjectsCommitLock(ctx, []string{projectID}, func(_ map[string]*domain.Project) error {
			return fn()
		})
	}
	return fn()
}

// MigrationStore persists per-project 1-Click Publish migration journals.
type MigrationStore interface {
	ListMigrations(ctx context.Context, projectID string) ([]domain.MigrationJournal, error)
	MigrationByID(ctx context.Context, projectID, id string) (*domain.MigrationJournal, error)
	LatestAppliedMigration(ctx context.Context, projectID string) (*domain.MigrationJournal, error)
	LatestPendingMigration(ctx context.Context, projectID string) (*domain.MigrationJournal, error)
	NextMigrationVersion(ctx context.Context, projectID string) (int, error)
	CreateMigration(ctx context.Context, m *domain.MigrationJournal) error
	CreatePendingMigration(ctx context.Context, m *domain.MigrationJournal) error
	FinalizeMigration(ctx context.Context, projectID, id, status, summary, stmtsJSON, errMsg string) error
	MarkMigrationRolledBack(ctx context.Context, projectID, id, by string, at time.Time) error
	DeleteProjectMigrations(ctx context.Context, projectID string) error
}

type migrationDTO struct {
	ID              string                `json:"id"`
	ProjectID       string                `json:"projectId"`
	Version         int                   `json:"version"`
	Status          string                `json:"status"`
	PlanFingerprint string                `json:"planFingerprint,omitempty"`
	Summary         string                `json:"summary"`
	PublishedBy     string                `json:"publishedBy"`
	Engine          string                `json:"engine"`
	Statements      []projectdb.Statement `json:"statements"`
	ErrorMessage    string                `json:"errorMessage,omitempty"`
	RolledBackBy    string                `json:"rolledBackBy,omitempty"`
	RolledBackAt    *time.Time            `json:"rolledBackAt,omitempty"`
	CreatedAt       time.Time             `json:"createdAt"`
}

func toMigrationDTO(m domain.MigrationJournal) migrationDTO {
	var stmts []projectdb.Statement
	_ = json.Unmarshal([]byte(m.StatementsJSON), &stmts)
	if stmts == nil {
		stmts = []projectdb.Statement{}
	}
	return migrationDTO{
		ID:              m.ID,
		ProjectID:       m.ProjectID,
		Version:         m.Version,
		Status:          m.Status,
		PlanFingerprint: m.PlanFingerprint,
		Summary:         m.Summary,
		PublishedBy:     m.PublishedBy,
		Engine:          m.Engine,
		Statements:      stmts,
		ErrorMessage:    m.ErrorMessage,
		RolledBackBy:    m.RolledBackBy,
		RolledBackAt:    m.RolledBackAt,
		CreatedAt:       m.CreatedAt,
	}
}

type projectModelDoc struct {
	Database *struct {
		Engine string `json:"engine"`
		Schema string `json:"schema"`
	} `json:"database"`
	Schemas  []string          `json:"schemas"`
	Elements []json.RawMessage `json:"elements"`
}

type entityDoc struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Schema     string `json:"schema"`
	Attributes []struct {
		Name         string `json:"name"`
		DataType     string `json:"dataType"`
		Length       int    `json:"length"`
		Mandatory    bool   `json:"mandatory"`
		DefaultValue string `json:"defaultValue"`
		AutoNumber   bool   `json:"autoNumber"`
		Unique       bool   `json:"unique"`
		RefEntityID  string `json:"refEntityId"`
		DeleteRule   string `json:"deleteRule"`
		System       string `json:"system"`
	} `json:"attributes"`
}

type migrationSnapshot struct {
	Schemas          []string          `json:"schemas"`
	Tables           []projectdb.Table `json:"tables"`
	Elements         []json.RawMessage `json:"elements"`
	PreviousSchemas  []string          `json:"previousSchemas,omitempty"`
	PreviousElements []json.RawMessage `json:"previousElements,omitempty"`
}

func extractModelFromProjectData(raw string) (engine string, schemas []string, tables []projectdb.Table, elements []json.RawMessage, err error) {
	var doc projectModelDoc
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return "", nil, nil, nil, domain.ErrInvalidProject
	}
	if doc.Database != nil {
		engine = doc.Database.Engine
	}
	defaultSchema := ""
	if engine == "postgres" {
		defaultSchema = "public"
		if doc.Database != nil && strings.TrimSpace(doc.Database.Schema) != "" {
			defaultSchema = strings.TrimSpace(doc.Database.Schema)
		}
	}

	var entities []entityDoc
	entityByID := map[string]entityDoc{}
	for _, elRaw := range doc.Elements {
		var hdr struct {
			Kind string `json:"kind"`
		}
		if json.Unmarshal(elRaw, &hdr) == nil && hdr.Kind == "entity" {
			var e entityDoc
			if json.Unmarshal(elRaw, &e) == nil {
				if engine == "postgres" && strings.TrimSpace(e.Schema) == "" {
					e.Schema = defaultSchema
				}
				entities = append(entities, e)
				entityByID[e.ID] = e
			}
		}
	}

	seenSchemas := map[string]bool{}
	addSchema := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seenSchemas[s] {
			return
		}
		seenSchemas[s] = true
		schemas = append(schemas, s)
	}
	if engine == "postgres" {
		for _, s := range doc.Schemas {
			addSchema(s)
		}
		for _, e := range entities {
			addSchema(e.Schema)
		}
		if len(schemas) == 0 {
			addSchema(defaultSchema)
		}
	}

	for _, e := range entities {
		var cols []projectdb.Column
		for _, a := range e.Attributes {
			sys := ""
			if a.System != "" && a.System != "staticStandard" {
				sys = a.System
			}
			refTable := ""
			refSchema := ""
			if a.RefEntityID != "" {
				if target, ok := entityByID[a.RefEntityID]; ok {
					refTable = target.Name
					refSchema = target.Schema
				}
			}
			cols = append(cols, projectdb.Column{
				Name:       a.Name,
				Type:       a.DataType,
				Length:     a.Length,
				Mandatory:  a.Mandatory,
				Default:    a.DefaultValue,
				AutoNumber: a.AutoNumber,
				Unique:     a.Unique,
				RefSchema:  refSchema,
				RefTable:   refTable,
				DeleteRule: a.DeleteRule,
				System:     sys,
			})
		}
		tables = append(tables, projectdb.Table{
			Schema:  e.Schema,
			Name:    e.Name,
			Columns: cols,
		})
	}
	return engine, schemas, tables, doc.Elements, nil
}

func applySnapshotToProjectData(projectData string, schemas []string, elements []json.RawMessage) (string, error) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(projectData), &doc); err != nil || doc == nil {
		return "", domain.ErrInvalidProject
	}
	if schemas != nil {
		doc["schemas"] = schemas
	}
	if elements != nil {
		doc["elements"] = elements
	}
	doc["updatedAt"] = time.Now().UTC().UnixMilli()
	encoded, err := json.Marshal(doc)
	if err != nil {
		return "", domain.ErrInvalidProject
	}
	return string(encoded), nil
}

func statementStats(stmts []projectdb.Statement) (changes int, destructive bool) {
	for _, s := range stmts {
		if s.SQL != "" && s.Action != "skip" {
			changes++
		}
		if s.Destructive {
			destructive = true
		}
	}
	return changes, destructive
}

func (s *server) requireMigrations(c *fiber.Ctx) (user *domain.User, ok bool, err error) {
	user, ok, err = s.requireUser(c)
	if !ok {
		return nil, false, err
	}
	if s.opt.Projects == nil || s.opt.Migrations == nil {
		return nil, false, writeProblem(c, fiber.StatusServiceUnavailable, "migrations_not_configured", "Migrations are not configured on this server.")
	}
	return user, true, nil
}

func (s *server) listMigrations(c *fiber.Ctx) error {
	if _, ok, err := s.requireMigrations(c); !ok {
		return err
	}
	proj, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	items, err := s.opt.Migrations.ListMigrations(c.UserContext(), proj.ID)
	if err != nil {
		return err
	}
	out := make([]migrationDTO, 0, len(items))
	for _, item := range items {
		out = append(out, toMigrationDTO(item))
	}
	return c.JSON(out)
}

func computePlanFingerprint(engine string, stmts []projectdb.Statement) string {
	return projectdb.ComputePlanFingerprint(engine, stmts)
}

func (s *server) publishProject(c *fiber.Ctx) error {
	user, ok, err := s.requireMigrations(c)
	if !ok {
		return err
	}
	id := c.Params("project")
	if !domain.ValidProjectID(id) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
	}
	var body struct {
		DryRun             bool   `json:"dryRun"`
		ConfirmDestructive bool   `json:"confirmDestructive"`
		PlanFingerprint    string `json:"planFingerprint"`
	}
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&body); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid body")
		}
	}

	// Serialize per project so concurrent publishes cannot race on version numbers or DDL.
	unlock := s.lockProjectPublish(id)
	defer unlock()

	proj, err := s.opt.Projects.ProjectByID(c.UserContext(), id)
	if err != nil {
		return projectError(c, err)
	}
	if !canAccessProject(user, proj) {
		return writeProblem(c, fiber.StatusForbidden, "project_access_denied", "You do not have permission to access this project.")
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, proj.ID, "", proj.AuthoringMode, s.currentProjectOrSourceRevision(c, proj)); !admitted {
		return aErr
	}
	engine, schemas, tables, elements, err := extractModelFromProjectData(proj.Data)
	if err != nil {
		return projectError(c, err)
	}

	var prevSchemas []string
	var prevTables []projectdb.Table
	var prevElements []json.RawMessage
	if prev, err := s.opt.Migrations.LatestAppliedMigration(c.UserContext(), id); err == nil {
		var snap migrationSnapshot
		if json.Unmarshal([]byte(prev.SnapshotJSON), &snap) == nil {
			prevSchemas = snap.Schemas
			prevTables = snap.Tables
			prevElements = snap.Elements
		}
	}

	pending, _ := s.opt.Migrations.LatestPendingMigration(c.UserContext(), id)

	syncReq := projectdb.DataRequest{
		Action:          projectdb.ActionSync,
		Schemas:         schemas,
		Tables:          tables,
		PreviousSchemas: prevSchemas,
		PreviousTables:  prevTables,
		DryRun:          true,
	}
	preview, err := s.opt.Sandbox.Data(c.UserContext(), id, syncReq)
	if err != nil {
		return sandboxProblem(c, err)
	}
	changes, destructive := statementStats(preview.Statements)
	fp := computePlanFingerprint(engine, preview.Statements)

	// Reconcile an interrupted pending migration against its stored pending target snapshot.
	if pending != nil && !body.DryRun {
		var pendingSnap migrationSnapshot
		if json.Unmarshal([]byte(pending.SnapshotJSON), &pendingSnap) == nil && len(pendingSnap.Tables)+len(pendingSnap.Schemas) > 0 {
			pendingCheck, checkErr := s.opt.Sandbox.Data(c.UserContext(), id, projectdb.DataRequest{
				Action:          projectdb.ActionSync,
				Schemas:         pendingSnap.Schemas,
				Tables:          pendingSnap.Tables,
				PreviousSchemas: prevSchemas,
				PreviousTables:  prevTables,
				DryRun:          true,
			})
			if checkErr == nil && pendingCheck.OK {
				pendingChanges, _ := statementStats(pendingCheck.Statements)
				if pendingChanges == 0 {
					const reconciledSummary = "Reconciled after interrupted publish."
					if err := s.withProjectCommitLock(c.UserContext(), id, func() error {
						return s.opt.Migrations.FinalizeMigration(c.UserContext(), id, pending.ID, domain.MigrationApplied, reconciledSummary, "", "")
					}); err != nil {
						return err
					}
					pending.Status = domain.MigrationApplied
					pending.Summary = reconciledSummary
					dto := toMigrationDTO(*pending)
					return c.JSON(fiber.Map{
						"ok":              true,
						"applied":         true,
						"reconciled":      true,
						"hasChanges":      false,
						"hasDestructive":  false,
						"planFingerprint": fp,
						"message":         reconciledSummary,
						"statements":      pendingCheck.Statements,
						"migration":       dto,
					})
				}
			}
		} else if preview.OK && changes == 0 {
			const reconciledSummary = "Reconciled after interrupted publish."
			if err := s.withProjectCommitLock(c.UserContext(), id, func() error {
				return s.opt.Migrations.FinalizeMigration(c.UserContext(), id, pending.ID, domain.MigrationApplied, reconciledSummary, "", "")
			}); err != nil {
				return err
			}
			pending.Status = domain.MigrationApplied
			pending.Summary = reconciledSummary
			dto := toMigrationDTO(*pending)
			return c.JSON(fiber.Map{
				"ok":              true,
				"applied":         true,
				"reconciled":      true,
				"hasChanges":      false,
				"hasDestructive":  false,
				"planFingerprint": fp,
				"message":         reconciledSummary,
				"statements":      preview.Statements,
				"migration":       dto,
			})
		}
		if changes > 0 && pending.PlanFingerprint != fp {
			_ = s.withProjectCommitLock(c.UserContext(), id, func() error {
				return s.opt.Migrations.FinalizeMigration(c.UserContext(), id, pending.ID, domain.MigrationFailed, "Superseded by updated migration plan.", "", "superseded")
			})
			pending = nil
		}
	}

	if body.DryRun || !preview.OK || changes == 0 {
		return c.JSON(fiber.Map{
			"ok":              preview.OK,
			"applied":         false,
			"hasChanges":      changes > 0,
			"hasDestructive":  destructive,
			"planFingerprint": fp,
			"message":         preview.Message,
			"statements":      preview.Statements,
		})
	}
	if strings.TrimSpace(body.PlanFingerprint) == "" {
		return writeProblemWithExtensions(c, fiber.StatusBadRequest, "plan_fingerprint_required", "Migration plan fingerprint is required.", map[string]any{"planFingerprint": fp})
	}
	if body.PlanFingerprint != fp {
		return writeProblemWithExtensions(c, fiber.StatusConflict, "plan_changed", "The migration plan changed before confirmation.", map[string]any{"planFingerprint": fp})
	}
	if destructive && !body.ConfirmDestructive {
		return writeProblemWithExtensions(c, fiber.StatusBadRequest, "confirmation_required", "Destructive migration requires explicit confirmation.", map[string]any{"planFingerprint": fp})
	}

	stmtsJSON, _ := json.Marshal(preview.Statements)
	snapJSON, _ := json.Marshal(migrationSnapshot{
		Schemas:          schemas,
		Tables:           tables,
		Elements:         elements,
		PreviousSchemas:  prevSchemas,
		PreviousElements: prevElements,
	})

	// Compensating Transaction Pattern: persist pending journal BEFORE external DDL runs.
	var journal *domain.MigrationJournal
	if pending != nil && pending.PlanFingerprint == fp {
		journal = pending
	} else {
		mid, err := security.RandomToken(16)
		if err != nil {
			return err
		}
		journal = &domain.MigrationJournal{
			ID:              mid,
			ProjectID:       id,
			PlanFingerprint: fp,
			Summary:         "Migration pending execution.",
			PublishedBy:     user.Email,
			Engine:          engine,
			StatementsJSON:  string(stmtsJSON),
			SnapshotJSON:    string(snapJSON),
			CreatedAt:       time.Now().UTC(),
		}
		if err := s.withProjectCommitLock(c.UserContext(), id, func() error {
			return s.opt.Migrations.CreatePendingMigration(c.UserContext(), journal)
		}); err != nil {
			return err
		}
	}

	syncReq.DryRun = false
	syncReq.ExpectedPlanFingerprint = fp
	res, err := s.opt.Sandbox.Data(c.UserContext(), id, syncReq)
	if err != nil {
		// Leave journal in pending state so a subsequent publish can reconcile or retry idempotently.
		return sandboxProblem(c, err)
	}
	if res.PlanMismatch {
		_ = s.withProjectCommitLock(c.UserContext(), id, func() error {
			return s.opt.Migrations.FinalizeMigration(c.UserContext(), id, journal.ID, domain.MigrationFailed, "Plan changed before execution; no DDL applied.", "", "plan_changed")
		})
		return writeProblemWithExtensions(c, fiber.StatusConflict, "plan_changed", "The migration plan changed before execution.", map[string]any{"planFingerprint": res.PlanFingerprint})
	}

	stmts := res.Statements
	if stmts == nil {
		stmts = preview.Statements
	} else if execFP := computePlanFingerprint(engine, stmts); execFP != fp {
		_ = s.withProjectCommitLock(c.UserContext(), id, func() error {
			return s.opt.Migrations.FinalizeMigration(c.UserContext(), id, journal.ID, domain.MigrationFailed, "Executed plan diverged from approved fingerprint.", "", "plan_changed")
		})
		return writeProblemWithExtensions(c, fiber.StatusConflict, "plan_changed", "Executed plan diverged from approved fingerprint.", map[string]any{"planFingerprint": execFP})
	}
	finalStmtsJSON, _ := json.Marshal(stmts)
	status := domain.MigrationApplied
	errMsg := ""
	if !res.OK || !res.Applied {
		status = domain.MigrationFailed
		errMsg = res.Message
	}
	if err := s.withProjectCommitLock(c.UserContext(), id, func() error {
		return s.opt.Migrations.FinalizeMigration(c.UserContext(), id, journal.ID, status, res.Message, string(finalStmtsJSON), errMsg)
	}); err != nil {
		return err
	}
	journal.Status = status
	journal.Summary = res.Message
	journal.StatementsJSON = string(finalStmtsJSON)
	journal.ErrorMessage = errMsg

	slog.Info("project published", "userId", user.ID, "project", id, "version", journal.Version, "status", status)
	dto := toMigrationDTO(*journal)
	return c.JSON(fiber.Map{
		"ok":              res.OK,
		"applied":         res.Applied,
		"hasChanges":      changes > 0,
		"hasDestructive":  destructive,
		"planFingerprint": fp,
		"message":         res.Message,
		"statements":      stmts,
		"migration":       dto,
	})
}

func (s *server) rollbackMigration(c *fiber.Ctx) error {
	user, ok, err := s.requireMigrations(c)
	if !ok {
		return err
	}
	id := c.Params("project")
	mid := c.Params("migration")
	if !domain.ValidProjectID(id) || strings.TrimSpace(mid) == "" {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project or migration identifier.")
	}
	var body struct {
		DryRun       bool `json:"dryRun"`
		RestoreModel bool `json:"restoreModel"`
	}
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&body); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid body")
		}
	}

	proj, err := s.opt.Projects.ProjectByID(c.UserContext(), id)
	if err != nil {
		return projectError(c, err)
	}
	if !canAccessProject(user, proj) {
		return writeProblem(c, fiber.StatusForbidden, "project_access_denied", "You do not have permission to access this project.")
	}
	// Share the per-project publish lock so rollback and publish cannot interleave DDL or journal writes.
	unlock := s.lockProjectPublish(id)
	defer unlock()

	journal, err := s.opt.Migrations.MigrationByID(c.UserContext(), id, mid)
	if err != nil {
		return projectError(c, err)
	}
	if journal.Status != domain.MigrationApplied {
		return writeProblem(c, fiber.StatusConflict, "not_applied", "Only applied migrations can be rolled back.")
	}

	var stmts []projectdb.Statement
	_ = json.Unmarshal([]byte(journal.StatementsJSON), &stmts)
	var down []projectdb.Statement
	for i := len(stmts) - 1; i >= 0; i-- {
		if strings.TrimSpace(stmts[i].DownSQL) != "" {
			down = append(down, stmts[i])
		}
	}
	if len(down) == 0 {
		return writeProblem(c, fiber.StatusConflict, "no_rollback_sql", "This migration has no rollback SQL.")
	}
	if body.DryRun {
		return c.JSON(fiber.Map{
			"ok":         true,
			"rolledBack": false,
			"message":    "Rollback SQL ready to preview.",
			"statements": down,
		})
	}

	res, err := s.opt.Sandbox.Data(c.UserContext(), id, projectdb.DataRequest{
		Action:             projectdb.ActionRollback,
		RollbackStatements: down,
	})
	if err != nil {
		return sandboxProblem(c, err)
	}
	if !res.OK || !res.Applied {
		return c.JSON(fiber.Map{
			"ok":         false,
			"rolledBack": false,
			"message":    res.Message,
			"statements": down,
		})
	}

	now := time.Now().UTC()
	if err := s.withProjectCommitLock(c.UserContext(), id, func() error {
		return s.opt.Migrations.MarkMigrationRolledBack(c.UserContext(), id, mid, user.Email, now)
	}); err != nil {
		return projectError(c, err)
	}
	journal.Status = domain.MigrationRolledBack
	journal.RolledBackBy = user.Email
	journal.RolledBackAt = &now
	dto := toMigrationDTO(*journal)

	var restoredProject json.RawMessage
	if body.RestoreModel {
		var snap migrationSnapshot
		if json.Unmarshal([]byte(journal.SnapshotJSON), &snap) == nil && (snap.PreviousElements != nil || snap.PreviousSchemas != nil) {
			if atomic, ok := s.opt.Projects.(AtomicProjectStore); ok {
				if updated, nextVer, err := atomic.MutateProject(c.UserContext(), id, nil, func(current domain.Project) (domain.Project, error) {
					nextData, err := applySnapshotToProjectData(current.Data, snap.PreviousSchemas, snap.PreviousElements)
					if err != nil {
						return domain.Project{}, err
					}
					current.Data = nextData
					current.UpdatedAt = now
					return current, nil
				}); err == nil {
					restoredProject = json.RawMessage(updated.Data)
					if s.events != nil {
						s.events.Publish(studio.ProjectEvent{Type: "project.updated", ProjectID: id, Version: nextVer, Source: "http"})
					}
				}
			} else if proj, err := s.opt.Projects.ProjectByID(c.UserContext(), id); err == nil {
				if nextData, err := applySnapshotToProjectData(proj.Data, snap.PreviousSchemas, snap.PreviousElements); err == nil {
					proj.Data = nextData
					proj.UpdatedAt = now
					if err := s.opt.Projects.SaveProject(c.UserContext(), proj); err == nil {
						restoredProject = json.RawMessage(nextData)
					}
				}
			}
		}
	}

	slog.Info("migration rolled back", "userId", user.ID, "project", id, "version", journal.Version)
	out := fiber.Map{
		"ok":         true,
		"rolledBack": true,
		"message":    res.Message,
		"statements": down,
		"migration":  dto,
	}
	if len(restoredProject) > 0 && !slices.Equal(restoredProject, []byte("null")) {
		out["project"] = restoredProject
	}
	return c.JSON(out)
}
