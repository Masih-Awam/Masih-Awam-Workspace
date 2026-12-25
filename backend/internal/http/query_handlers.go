package httpapi

import (
	"context"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

// QueryHistoryStore persists per-project SQL console execution history.
type QueryHistoryStore interface {
	ListQueryHistory(ctx context.Context, projectID string, limit int) ([]domain.QueryHistory, error)
	CreateQueryHistory(ctx context.Context, entry *domain.QueryHistory) error
	DeleteProjectQueryHistory(ctx context.Context, projectID string) error
}

type queryHistoryDTO struct {
	ID           string    `json:"id"`
	ProjectID    string    `json:"projectId"`
	ExecutedBy   string    `json:"executedBy"`
	Engine       string    `json:"engine"`
	Schema       string    `json:"schema,omitempty"`
	SQL          string    `json:"sql"`
	ReadOnly     bool      `json:"readOnly"`
	Status       string    `json:"status"`
	RowCount     int       `json:"rowCount"`
	RowsAffected int64     `json:"rowsAffected"`
	DurationMs   int64     `json:"durationMs"`
	ErrorMessage string    `json:"errorMessage,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

func toQueryHistoryDTO(h domain.QueryHistory) queryHistoryDTO {
	return queryHistoryDTO{
		ID:           h.ID,
		ProjectID:    h.ProjectID,
		ExecutedBy:   h.ExecutedBy,
		Engine:       h.Engine,
		Schema:       h.Schema,
		SQL:          h.SQL,
		ReadOnly:     h.ReadOnly,
		Status:       h.Status,
		RowCount:     h.RowCount,
		RowsAffected: h.RowsAffected,
		DurationMs:   h.DurationMs,
		ErrorMessage: h.ErrorMessage,
		CreatedAt:    h.CreatedAt,
	}
}

// stripSQLCommentsAndLiterals replaces comments and quoted strings/identifiers with spaces
// so destructive keyword checks only inspect SQL keywords and statement boundaries.
func stripSQLCommentsAndLiterals(sql string) string {
	var b strings.Builder
	b.Grow(len(sql))
	n := len(sql)
	for i := 0; i < n; {
		ch := sql[i]
		// -- line comment
		if ch == '-' && i+1 < n && sql[i+1] == '-' {
			b.WriteByte(' ')
			i += 2
			for i < n && sql[i] != '\n' {
				i++
			}
			continue
		}
		// /* block comment */
		if ch == '/' && i+1 < n && sql[i+1] == '*' {
			b.WriteByte(' ')
			i += 2
			for i+1 < n && (sql[i] != '*' || sql[i+1] != '/') {
				i++
			}
			if i+1 < n {
				i += 2
			} else {
				i = n
			}
			continue
		}
		// PostgreSQL dollar-quoted strings ($$...$$ or $tag$...$tag$)
		if ch == '$' {
			endTag := i + 1
			for endTag < n && (sql[endTag] == '_' || (sql[endTag] >= 'a' && sql[endTag] <= 'z') || (sql[endTag] >= 'A' && sql[endTag] <= 'Z') || (sql[endTag] >= '0' && sql[endTag] <= '9')) {
				endTag++
			}
			if endTag < n && sql[endTag] == '$' {
				tag := sql[i : endTag+1]
				b.WriteByte(' ')
				closeIdx := strings.Index(sql[endTag+1:], tag)
				if closeIdx >= 0 {
					i = endTag + 1 + closeIdx + len(tag)
				} else {
					i = n
				}
				continue
			}
		}
		// 'string', "identifier", or `mysql_identifier`
		if ch == '\'' || ch == '"' || ch == '`' {
			quote := ch
			b.WriteByte(' ')
			i++
			for i < n {
				if sql[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if sql[i] == quote {
					if i+1 < n && sql[i+1] == quote {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			continue
		}
		// [sqlserver_identifier]
		if ch == '[' {
			b.WriteByte(' ')
			i++
			for i < n {
				if sql[i] == ']' {
					if i+1 < n && sql[i+1] == ']' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			continue
		}
		b.WriteByte(ch)
		i++
	}
	return b.String()
}

var (
	reDrop         = regexp.MustCompile(`(?i)\bDROP\b`)
	reTruncate     = regexp.MustCompile(`(?i)\bTRUNCATE\b`)
	reAlter        = regexp.MustCompile(`(?i)\bALTER\b`)
	reReplace      = regexp.MustCompile(`(?i)\bREPLACE\b`)
	reMerge        = regexp.MustCompile(`(?i)\bMERGE\b`)
	reGrantRevoke  = regexp.MustCompile(`(?i)\b(GRANT|REVOKE)\b`)
	reAttachDetach = regexp.MustCompile(`(?i)\b(ATTACH|DETACH)\b`)
	reBulkIO       = regexp.MustCompile(`(?i)\b(COPY|LOAD\s+DATA)\b`)
	reDoBlock      = regexp.MustCompile(`(?i)^\s*DO\b`)
	reWritePragma  = regexp.MustCompile(`(?i)^\s*PRAGMA\s+[A-Za-z0-9_.]+\s*=`)
	reDelete       = regexp.MustCompile(`(?i)\bDELETE\b`)
	reUpdate       = regexp.MustCompile(`(?i)\bUPDATE\b`)
	reSet          = regexp.MustCompile(`(?i)\bSET\b`)
	reWhere        = regexp.MustCompile(`(?i)\bWHERE\b`)
	reTautology    = regexp.MustCompile(`(?i)\bWHERE\s+(1\s*=\s*1|TRUE|NOT\s+FALSE)\s*$`)
	reSecretLit    = regexp.MustCompile(`(?i)(\b(?:PASSWORD|IDENTIFIED\s+BY|SECRET|TOKEN|API_KEY)\b\s*(?:=|\s)\s*)(?:'[^']*'|"[^"]*")`)
)

func redactSensitiveSQL(sqlText string) string {
	return reSecretLit.ReplaceAllString(sqlText, "${1}'[REDACTED]'")
}

func detectDestructiveSQL(sqlText string) []string {
	cleaned := stripSQLCommentsAndLiterals(sqlText)
	stmts := strings.Split(cleaned, ";")
	var reasons []string
	add := func(r string) {
		if !slices.Contains(reasons, r) {
			reasons = append(reasons, r)
		}
	}
	nonEmpty := 0
	for _, stmt := range stmts {
		s := strings.TrimSpace(stmt)
		if s == "" {
			continue
		}
		nonEmpty++
		if reDrop.MatchString(s) {
			add("Contains DROP statement")
		}
		if reTruncate.MatchString(s) {
			add("Contains TRUNCATE statement")
		}
		if reAlter.MatchString(s) {
			add("Contains ALTER statement")
		}
		if reReplace.MatchString(s) {
			add("Contains REPLACE statement")
		}
		if reMerge.MatchString(s) {
			add("Contains MERGE statement")
		}
		if reGrantRevoke.MatchString(s) {
			add("Contains GRANT/REVOKE privilege statement")
		}
		if reAttachDetach.MatchString(s) {
			add("Contains ATTACH/DETACH database statement")
		}
		if reBulkIO.MatchString(s) {
			add("Contains COPY/LOAD DATA bulk statement")
		}
		if reDoBlock.MatchString(s) {
			add("Contains anonymous DO block")
		}
		if reWritePragma.MatchString(s) {
			add("Contains mutating PRAGMA statement")
		}
		if reDelete.MatchString(s) && (!reWhere.MatchString(s) || reTautology.MatchString(s)) {
			add("Contains DELETE without selective WHERE clause")
		}
		if reUpdate.MatchString(s) && reSet.MatchString(s) && (!reWhere.MatchString(s) || reTautology.MatchString(s)) {
			add("Contains UPDATE without selective WHERE clause")
		}
	}
	if nonEmpty > 1 {
		add("Contains multiple SQL statements")
	}
	return reasons
}

func (s *server) requireQueryHistory(c *fiber.Ctx) (*domain.User, bool, error) {
	user, ok, err := s.requireUser(c)
	if !ok {
		return nil, false, err
	}
	if s.opt.Projects == nil || s.opt.QueryHistory == nil {
		return nil, false, writeProblem(c, fiber.StatusServiceUnavailable, "query_history_not_configured", "Query history is not configured on this server.")
	}
	return user, true, nil
}

const (
	maxQueryParams     = 256
	maxQueryParamBytes = 32 * 1024
)

func (s *server) executeQuery(c *fiber.Ctx) error {
	user, ok, err := s.requireQueryHistory(c)
	if !ok {
		return err
	}
	id := c.Params("project")
	if !domain.ValidProjectID(id) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
	}

	var body struct {
		SQL                string    `json:"sql"`
		Params             []*string `json:"params"`
		Schema             string    `json:"schema"`
		ReadOnly           *bool     `json:"readOnly"`
		MaxRows            int       `json:"maxRows"`
		ConfirmDestructive bool      `json:"confirmDestructive"`
		RecordHistory      *bool     `json:"recordHistory"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	sqlText := strings.TrimSpace(body.SQL)
	if sqlText == "" {
		return writeProblem(c, fiber.StatusBadRequest, "empty_sql", "SQL query text is required.")
	}
	if len(body.SQL) > projectdb.MaxQueryLength {
		return writeProblem(c, fiber.StatusBadRequest, "sql_too_large", "SQL query exceeds maximum allowed length.")
	}
	if len(body.Schema) > 63 || projectdb.HasControl(body.Schema) {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_schema", "Invalid schema name.")
	}
	if len(body.Params) > maxQueryParams {
		return writeProblem(c, fiber.StatusBadRequest, "too_many_params", "Too many query parameters.")
	}
	totalParamBytes := 0
	for _, p := range body.Params {
		if p != nil {
			totalParamBytes += len(*p)
			if totalParamBytes > maxQueryParamBytes {
				return writeProblem(c, fiber.StatusBadRequest, "params_too_large", "Query parameters exceed maximum allowed size.")
			}
		}
	}

	proj, err := s.opt.Projects.ProjectByID(c.UserContext(), id)
	if err != nil {
		return projectError(c, err)
	}
	engine, _, _, _, _ := extractModelFromProjectData(proj.Data)

	readOnly := true
	if body.ReadOnly != nil {
		readOnly = *body.ReadOnly
	}

	if !readOnly && !body.ConfirmDestructive {
		if reasons := detectDestructiveSQL(body.SQL); len(reasons) > 0 {
			return writeProblemWithExtensions(c, fiber.StatusBadRequest, "confirmation_required", "Destructive SQL requires explicit confirmation.", map[string]any{"reasons": reasons})
		}
	}

	res, err := s.opt.Sandbox.Data(c.UserContext(), id, projectdb.DataRequest{
		Action:   projectdb.ActionQuery,
		Schema:   strings.TrimSpace(body.Schema),
		SQL:      body.SQL,
		Params:   body.Params,
		ReadOnly: readOnly,
		MaxRows:  body.MaxRows,
	})
	if err != nil {
		return sandboxProblem(c, err)
	}

	status := domain.QueryStatusOK
	errMsg := ""
	if !res.OK {
		status = domain.QueryStatusError
		errMsg = res.Message
	}

	recordHistory := true
	if body.RecordHistory != nil {
		recordHistory = *body.RecordHistory
	}

	var historyDTO *queryHistoryDTO
	if recordHistory {
		hid, err := security.RandomToken(16)
		if err != nil {
			return err
		}
		entry := &domain.QueryHistory{
			ID:           hid,
			ProjectID:    id,
			ExecutedBy:   user.Email,
			Engine:       engine,
			Schema:       strings.TrimSpace(body.Schema),
			SQL:          redactSensitiveSQL(body.SQL),
			ReadOnly:     readOnly,
			Status:       status,
			RowCount:     len(res.Rows),
			RowsAffected: res.RowsAffected,
			DurationMs:   res.DurationMs,
			ErrorMessage: errMsg,
			CreatedAt:    time.Now().UTC(),
		}
		if err := s.opt.QueryHistory.CreateQueryHistory(c.UserContext(), entry); err != nil {
			slog.Warn("failed to record query history", "project", id, "err", err)
		}
		dto := toQueryHistoryDTO(*entry)
		historyDTO = &dto
	}

	slog.Info("sql query executed", "user", user.Email, "project", id, "readOnly", readOnly, "status", status, "rows", len(res.Rows), "durationMs", res.DurationMs)

	resp := fiber.Map{
		"ok":           res.OK,
		"message":      res.Message,
		"columns":      res.Columns,
		"rows":         res.Rows,
		"rowsAffected": res.RowsAffected,
		"truncated":    res.Truncated,
		"durationMs":   res.DurationMs,
		"commandTag":   res.CommandTag,
	}
	if historyDTO != nil {
		resp["history"] = historyDTO
	}
	return c.JSON(resp)
}

func (s *server) listQueryHistory(c *fiber.Ctx) error {
	if _, ok, err := s.requireQueryHistory(c); !ok {
		return err
	}
	id := c.Params("project")
	if !domain.ValidProjectID(id) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
	}
	if _, err := s.opt.Projects.ProjectByID(c.UserContext(), id); err != nil {
		return projectError(c, err)
	}
	items, err := s.opt.QueryHistory.ListQueryHistory(c.UserContext(), id, 50)
	if err != nil {
		return err
	}
	out := make([]queryHistoryDTO, 0, len(items))
	for _, item := range items {
		out = append(out, toQueryHistoryDTO(item))
	}
	return c.JSON(out)
}

func (s *server) clearQueryHistory(c *fiber.Ctx) error {
	if _, ok, err := s.requireQueryHistory(c); !ok {
		return err
	}
	id := c.Params("project")
	if !domain.ValidProjectID(id) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
	}
	if _, err := s.opt.Projects.ProjectByID(c.UserContext(), id); err != nil {
		return projectError(c, err)
	}
	if err := s.opt.QueryHistory.DeleteProjectQueryHistory(c.UserContext(), id); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}
