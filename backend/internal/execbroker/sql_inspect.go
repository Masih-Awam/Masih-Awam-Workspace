package execbroker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/sqlite"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

// SQLColumnMeta describes a parsed column in a SQL-first High-Code project.
type SQLColumnMeta struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	PrimaryKey bool   `json:"primaryKey,omitempty"`
	References string `json:"references,omitempty"`
}

// SQLTableMeta describes a derived table from committed SQL migrations.
type SQLTableMeta struct {
	Name    string          `json:"name"`
	Source  string          `json:"source"`
	Columns []SQLColumnMeta `json:"columns"`
}

// SQLErdEdge represents a foreign-key relationship derived from SQL REFERENCES clauses.
type SQLErdEdge struct {
	FromTable  string `json:"fromTable"`
	FromColumn string `json:"fromColumn"`
	ToTable    string `json:"toTable"`
	ToColumn   string `json:"toColumn"`
}

// SQLMigrationFile summarizes a committed SQL migration file and its SHA-256 digest.
type SQLMigrationFile struct {
	Path       string   `json:"path"`
	SHA256     string   `json:"sha256"`
	Statements []string `json:"statements"`
}

// SQLWorkspaceInspection holds derived schema, ERD edges, migration plan metadata, and mutation policy status.
type SQLWorkspaceInspection struct {
	ProjectID      string             `json:"projectId"`
	Revision       int64              `json:"revision"`
	TreeDigest     string             `json:"treeDigest"`
	SourceHintNote string             `json:"sourceHintNote"`
	Tables         []SQLTableMeta     `json:"tables"`
	Edges          []SQLErdEdge       `json:"edges"`
	Migrations     []SQLMigrationFile `json:"migrations"`
	MutationStatus string             `json:"mutationStatus"`
	MutationPolicy string             `json:"mutationPolicy"`
}

var (
	createTableRe = regexp.MustCompile(`(?is)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?([a-zA-Z_][a-zA-Z0-9_]*)\s*\((.*?)\)\s*;`)
	referencesRe  = regexp.MustCompile(`(?is)\bREFERENCES\s+([a-zA-Z_][a-zA-Z0-9_]*)\s*\(\s*([a-zA-Z_][a-zA-Z0-9_]*)\s*\)`)
)

// InspectSQLWorkspace parses committed .sql files at the same revision into static schema/ERD hints and migration plan metadata.
func InspectSQLWorkspace(ctx context.Context, src *sourcefiles.Service, projectID string) (SQLWorkspaceInspection, error) {
	tree, err := src.Tree(ctx, projectID)
	if err != nil {
		return SQLWorkspaceInspection{}, err
	}
	var sqlPaths []string
	for _, e := range tree.Files {
		if strings.HasSuffix(strings.ToLower(e.Path), ".sql") {
			sqlPaths = append(sqlPaths, e.Path)
		}
	}
	sort.Strings(sqlPaths)

	out := SQLWorkspaceInspection{
		ProjectID:      projectID,
		Revision:       tree.Revision,
		TreeDigest:     tree.TreeDigest,
		SourceHintNote: "Static .sql heuristic hint only (not engine-authoritative); use connector-native read-only inspection for live database schemas.",
		Tables:         []SQLTableMeta{},
		Edges:          []SQLErdEdge{},
		Migrations:     []SQLMigrationFile{},
		MutationStatus: StatusBlocked,
		MutationPolicy: "Raw SQL migration execution is BLOCKED by AGENTS.md §6 pending explicit owner SQL-execution authorization.",
	}
	for _, p := range sqlPaths {
		f, rErr := src.ReadFile(ctx, projectID, p, tree.Revision)
		if rErr != nil {
			continue
		}
		sum := sha256.Sum256([]byte(f.Content))
		var stmts []string
		for _, rawStmt := range strings.Split(f.Content, ";") {
			trimmed := strings.TrimSpace(rawStmt)
			if trimmed == "" {
				continue
			}
			fields := strings.Fields(trimmed)
			if len(fields) >= 2 {
				stmts = append(stmts, strings.ToUpper(fields[0]+" "+fields[1]))
			}
		}
		out.Migrations = append(out.Migrations, SQLMigrationFile{
			Path:       p,
			SHA256:     hex.EncodeToString(sum[:]),
			Statements: stmts,
		})

		for _, m := range createTableRe.FindAllStringSubmatch(f.Content, -1) {
			tblName := m[1]
			body := m[2]
			tbl := SQLTableMeta{Name: tblName, Source: p}
			for _, line := range strings.Split(body, ",") {
				colDef := strings.TrimSpace(line)
				if colDef == "" {
					continue
				}
				upper := strings.ToUpper(colDef)
				if strings.HasPrefix(upper, "PRIMARY KEY") || strings.HasPrefix(upper, "FOREIGN KEY") || strings.HasPrefix(upper, "CONSTRAINT") || strings.HasPrefix(upper, "UNIQUE") {
					continue
				}
				parts := strings.Fields(colDef)
				if len(parts) < 2 {
					continue
				}
				col := SQLColumnMeta{
					Name:       strings.Trim(parts[0], "`\"[]"),
					Type:       parts[1],
					PrimaryKey: strings.Contains(upper, "PRIMARY KEY"),
				}
				if ref := referencesRe.FindStringSubmatch(colDef); len(ref) == 3 {
					col.References = ref[1] + "." + ref[2]
					out.Edges = append(out.Edges, SQLErdEdge{
						FromTable:  tblName,
						FromColumn: col.Name,
						ToTable:    ref[1],
						ToColumn:   ref[2],
					})
				}
				tbl.Columns = append(tbl.Columns, col)
			}
			out.Tables = append(out.Tables, tbl)
		}
	}
	return out, nil
}

// InspectSQLiteReadOnly executes a read-only SQLite query strictly scoped to the authorized project's private data/project.db.
func InspectSQLiteReadOnly(ctx context.Context, projectsDir, projectID, sqlQuery string, maxRows int) projectdb.DataResult {
	projDataDir := filepath.Join(projectsDir, projectID, "data")
	conn := sqlite.New(projectdb.Config{Dir: projDataDir})
	return conn.Data(ctx, projectdb.DataRequest{
		Action:     "query",
		Connection: projectdb.Request{Engine: "sqlite", Database: "project.db"},
		SQL:        sqlQuery,
		ReadOnly:   true,
		MaxRows:    maxRows,
	})
}

// BlockRawSQLMigration enforces AGENTS.md §6 by denying raw SQL migration execution.
func BlockRawSQLMigration() error {
	return fmt.Errorf("%w: raw SQL migration execution is BLOCKED by AGENTS.md §6", ErrPolicyDenied)
}
