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
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

// MigrationStore persists per-project 1-Click Publish migration journals.
type MigrationStore interface {
	ListMigrations(ctx context.Context, projectID string) ([]domain.MigrationJournal, error)
	MigrationByID(ctx context.Context, projectID, id string) (*domain.MigrationJournal, error)
	LatestAppliedMigration(ctx context.Context, projectID string) (*domain.MigrationJournal, error)
	NextMigrationVersion(ctx context.Context, projectID string) (int, error)
	CreateMigration(ctx context.Context, m *domain.MigrationJournal) error
	MarkMigrationRolledBack(ctx context.Context, projectID, id, by string, at time.Time) error
	DeleteProjectMigrations(ctx context.Context, projectID string) error
}

type migrationDTO struct {
	ID           string                `json:"id"`
	ProjectID    string                `json:"projectId"`
	Version      int                   `json:"version"`
	Status       string                `json:"status"`
	Summary      string                `json:"summary"`
	PublishedBy  string                `json:"publishedBy"`
	Engine       string                `json:"engine"`
	Statements   []projectdb.Statement `json:"statements"`
	ErrorMessage string                `json:"errorMessage,omitempty"`
	RolledBackBy string                `json:"rolledBackBy,omitempty"`
	RolledBackAt *time.Time            `json:"rolledBackAt,omitempty"`
	CreatedAt    time.Time             `json:"createdAt"`
}

func toMigrationDTO(m domain.MigrationJournal) migrationDTO {
	var stmts []projectdb.Statement
	_ = json.Unmarshal([]byte(m.StatementsJSON), &stmts)
	if stmts == nil {
		stmts = []projectdb.Statement{}
	}
	return migrationDTO{
		ID:           m.ID,
		ProjectID:    m.ProjectID,
		Version:      m.Version,
		Status:       m.Status,
		Summary:      m.Summary,
		PublishedBy:  m.PublishedBy,
		Engine:       m.Engine,
		Statements:   stmts,
		ErrorMessage: m.ErrorMessage,
		RolledBackBy: m.RolledBackBy,
		RolledBackAt: m.RolledBackAt,
		CreatedAt:    m.CreatedAt,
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
		return nil, false, c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "migrations_not_configured"})
	}
	return user, true, nil
}

func (s *server) listMigrations(c *fiber.Ctx) error {
	if _, ok, err := s.requireMigrations(c); !ok {
		return err
	}
	id := c.Params("project")
	if !domain.ValidProjectID(id) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "bad_request"})
	}
	if _, err := s.opt.Projects.ProjectByID(c.UserContext(), id); err != nil {
		return projectError(c, err)
	}
	items, err := s.opt.Migrations.ListMigrations(c.UserContext(), id)
	if err != nil {
		return err
	}
	out := make([]migrationDTO, 0, len(items))
	for _, item := range items {
		out = append(out, toMigrationDTO(item))
	}
	return c.JSON(out)
}

func (s *server) publishProject(c *fiber.Ctx) error {
	user, ok, err := s.requireMigrations(c)
	if !ok {
		return err
	}
	id := c.Params("project")
	if !domain.ValidProjectID(id) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "bad_request"})
	}
	var body struct {
		DryRun             bool `json:"dryRun"`
		ConfirmDestructive bool `json:"confirmDestructive"`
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
	if body.DryRun || !preview.OK || changes == 0 {
		return c.JSON(fiber.Map{
			"ok":             preview.OK,
			"applied":        false,
			"hasChanges":     changes > 0,
			"hasDestructive": destructive,
			"message":        preview.Message,
			"statements":     preview.Statements,
		})
	}
	if destructive && !body.ConfirmDestructive {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "confirmation_required"})
	}

	syncReq.DryRun = false
	res, err := s.opt.Sandbox.Data(c.UserContext(), id, syncReq)
	if err != nil {
		return sandboxProblem(c, err)
	}

	version, err := s.opt.Migrations.NextMigrationVersion(c.UserContext(), id)
	if err != nil {
		return err
	}
	mid, err := security.RandomToken(16)
	if err != nil {
		return err
	}
	stmts := res.Statements
	if stmts == nil {
		stmts = preview.Statements
	}
	stmtsJSON, _ := json.Marshal(stmts)
	snapJSON, _ := json.Marshal(migrationSnapshot{
		Schemas:          schemas,
		Tables:           tables,
		Elements:         elements,
		PreviousSchemas:  prevSchemas,
		PreviousElements: prevElements,
	})
	status := domain.MigrationApplied
	errMsg := ""
	if !res.OK || !res.Applied {
		status = domain.MigrationFailed
		errMsg = res.Message
	}
	journal := &domain.MigrationJournal{
		ID:             mid,
		ProjectID:      id,
		Version:        version,
		Status:         status,
		Summary:        res.Message,
		PublishedBy:    user.Email,
		Engine:         engine,
		StatementsJSON: string(stmtsJSON),
		SnapshotJSON:   string(snapJSON),
		ErrorMessage:   errMsg,
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.opt.Migrations.CreateMigration(c.UserContext(), journal); err != nil {
		return err
	}
	slog.Info("project published", "user", user.Email, "project", id, "version", version, "status", status)
	dto := toMigrationDTO(*journal)
	return c.JSON(fiber.Map{
		"ok":             res.OK,
		"applied":        res.Applied,
		"hasChanges":     changes > 0,
		"hasDestructive": destructive,
		"message":        res.Message,
		"statements":     stmts,
		"migration":      dto,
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
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "bad_request"})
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

	journal, err := s.opt.Migrations.MigrationByID(c.UserContext(), id, mid)
	if err != nil {
		return projectError(c, err)
	}
	if journal.Status != domain.MigrationApplied {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "not_applied"})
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
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "no_rollback_sql"})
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
	if err := s.opt.Migrations.MarkMigrationRolledBack(c.UserContext(), id, mid, user.Email, now); err != nil {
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
			if proj, err := s.opt.Projects.ProjectByID(c.UserContext(), id); err == nil {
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

	slog.Info("migration rolled back", "user", user.Email, "project", id, "version", journal.Version)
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
