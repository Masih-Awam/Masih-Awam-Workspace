package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

type LiveColumn struct {
	Name     string
	TypeSQL  string
	Nullable bool
	Default  string
	HasDef   bool
}

type LiveFK struct {
	Name       string
	Column     string
	RefTable   string
	DeleteRule string
}

type LiveTable struct {
	Name    string
	Columns map[string]LiveColumn
	FKs     map[string]LiveFK
}

type LiveState struct {
	Tables map[string]LiveTable
}

var (
	intWidthRe       = regexp.MustCompile(`^(int|bigint|smallint|mediumint)\(\d+\)$`)
	mysqlQuotedNumRe = regexp.MustCompile(`^'(-?\d+(?:\.\d+)?)'$`)
	mysqlShortTimeRe = regexp.MustCompile(`^'(\d{2}:\d{2})'$`)
	mysqlShortDTRe   = regexp.MustCompile(`^'(\d{4}-\d{2}-\d{2} \d{2}:\d{2})'$`)
)

func normalizeMySQLType(t string) string {
	s := strings.ToLower(strings.TrimSpace(t))
	if m := intWidthRe.FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	if s == "integer" {
		return "int"
	}
	if strings.HasPrefix(s, "numeric(") {
		s = "decimal(" + strings.TrimPrefix(s, "numeric(")
	}
	return s
}

func normalizeMySQLDefault(s string) string {
	v := strings.TrimSpace(s)
	lower := strings.ToLower(v)
	if lower == "current_timestamp()" || lower == "current_timestamp" || lower == "now()" {
		return "current_timestamp"
	}
	if m := mysqlQuotedNumRe.FindStringSubmatch(v); m != nil {
		return m[1]
	}
	if m := mysqlShortTimeRe.FindStringSubmatch(v); m != nil {
		return "'" + m[1] + ":00'"
	}
	if m := mysqlShortDTRe.FindStringSubmatch(v); m != nil {
		return "'" + m[1] + ":00'"
	}
	if strings.HasPrefix(v, "'") && strings.HasSuffix(v, "'") {
		return v
	}
	return lower
}

func desiredDefaultClause(c projectdb.Column, typ string) (has bool, expr string, err error) {
	if c.AutoNumber && (c.Type == "integer" || c.Type == "longInteger") {
		return false, "", nil
	}
	if c.System == "audit" {
		return true, "CURRENT_TIMESTAMP", nil
	}
	if !supportsLiteralDefault(c, typ) {
		return false, "", nil
	}
	lit, err := literal(c)
	if err != nil {
		return false, "", err
	}
	if lit == "" {
		return false, "", nil
	}
	return true, lit, nil
}

func buildLiveColumnDef(colIdent string, lc LiveColumn) string {
	def := colIdent + " " + lc.TypeSQL
	if !lc.Nullable {
		def += " NOT NULL"
	}
	if lc.HasDef && lc.Default != "" {
		if strings.EqualFold(lc.Default, "current_timestamp()") || strings.EqualFold(lc.Default, "current_timestamp") {
			def += " DEFAULT CURRENT_TIMESTAMP"
		} else if strings.HasPrefix(lc.Default, "'") || mysqlQuotedNumRe.MatchString("'"+lc.Default+"'") {
			def += " DEFAULT " + lc.Default
		} else {
			def += " DEFAULT '" + strings.ReplaceAll(lc.Default, "'", "''") + "'"
		}
	}
	return def
}

func BuildSyncPlan(req projectdb.DataRequest, live LiveState) ([]projectdb.Statement, error) {
	desiredTables := map[string]projectdb.Table{}
	for _, t := range req.Tables {
		key := strings.ToLower(t.Name)
		if _, dup := desiredTables[key]; dup {
			return nil, fmt.Errorf("two tables are called %q", t.Name)
		}
		desiredTables[key] = t
	}
	knownTable := func(name string) bool {
		if _, ok := desiredTables[strings.ToLower(name)]; ok {
			return true
		}
		if _, ok := live.Tables[name]; ok {
			return true
		}
		return false
	}

	var stmts []projectdb.Statement

	prevTables := map[string]projectdb.Table{}
	for _, pt := range req.PreviousTables {
		prevTables[pt.Name] = pt
	}

	// 1. Drop removed or changed foreign keys on existing modeled tables.
	for _, t := range req.Tables {
		lt, exists := live.Tables[t.Name]
		if !exists {
			continue
		}
		target, err := ident(t.Name)
		if err != nil {
			return nil, err
		}
		desiredFKs := map[string]projectdb.Column{}
		for _, c := range t.Columns {
			if c.Type == "identifier" && c.RefTable != "" && c.DeleteRule != "ignore" {
				desiredFKs[c.Name] = c
			}
		}
		var fkCols []string
		for colName := range lt.FKs {
			fkCols = append(fkCols, colName)
		}
		sort.Strings(fkCols)
		for _, colName := range fkCols {
			fk := lt.FKs[colName]
			dc, kept := desiredFKs[colName]
			wantAction := "RESTRICT"
			if kept && dc.DeleteRule == "delete" {
				wantAction = "CASCADE"
			}
			if kept && fk.RefTable == dc.RefTable && strings.EqualFold(fk.DeleteRule, wantAction) {
				continue
			}
			cname, err := ident(fk.Name)
			if err != nil {
				return nil, err
			}
			colIdent, err := ident(fk.Column)
			if err != nil {
				return nil, err
			}
			refTarget, err := ident(fk.RefTable)
			if err != nil {
				return nil, err
			}
			stmts = append(stmts, projectdb.Statement{
				Table:   t.Name,
				Action:  "drop foreign key",
				SQL:     fmt.Sprintf("ALTER TABLE %s DROP FOREIGN KEY %s", target, cname),
				DownSQL: fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s (`Id`) ON DELETE %s", target, cname, colIdent, refTarget, fk.DeleteRule),
			})
		}
	}

	// Also drop FKs on tables about to be dropped.
	var prevDropKeys []string
	for name := range prevTables {
		if _, stillModeled := desiredTables[strings.ToLower(name)]; stillModeled {
			continue
		}
		if _, existsInDB := live.Tables[name]; existsInDB {
			prevDropKeys = append(prevDropKeys, name)
		}
	}
	sort.Strings(prevDropKeys)
	for _, name := range prevDropKeys {
		lt := live.Tables[name]
		target, err := ident(name)
		if err != nil {
			continue
		}
		var fkCols []string
		for colName := range lt.FKs {
			fkCols = append(fkCols, colName)
		}
		sort.Strings(fkCols)
		for _, colName := range fkCols {
			fk := lt.FKs[colName]
			cname, err := ident(fk.Name)
			if err != nil {
				continue
			}
			colIdent, err := ident(fk.Column)
			if err != nil {
				continue
			}
			refTarget, err := ident(fk.RefTable)
			if err != nil {
				continue
			}
			stmts = append(stmts, projectdb.Statement{
				Table:   name,
				Action:  "drop foreign key",
				SQL:     fmt.Sprintf("ALTER TABLE %s DROP FOREIGN KEY %s", target, cname),
				DownSQL: fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s (`Id`) ON DELETE %s", target, cname, colIdent, refTarget, fk.DeleteRule),
			})
		}
	}

	// 2. Create missing tables & alter existing modeled tables.
	var addFKs []projectdb.Statement
	for _, t := range req.Tables {
		target, err := ident(t.Name)
		if err != nil {
			return nil, err
		}
		lt, exists := live.Tables[t.Name]
		if !exists {
			sqlText, err := buildCreateTableSQL(t)
			if err != nil {
				return nil, err
			}
			stmts = append(stmts, projectdb.Statement{
				Table:   t.Name,
				Action:  "create table",
				SQL:     sqlText,
				DownSQL: "DROP TABLE IF EXISTS " + target,
			})
		} else {
			desiredCols := map[string]bool{}
			for _, c := range t.Columns {
				desiredCols[c.Name] = true
				colIdent, err := ident(c.Name)
				if err != nil {
					return nil, fmt.Errorf("table %q: %w", t.Name, err)
				}
				lc, colExists := lt.Columns[c.Name]
				if !colExists {
					colDef, err := buildColumnDef(t.Name, c)
					if err != nil {
						return nil, err
					}
					stmts = append(stmts, projectdb.Statement{
						Table:   t.Name,
						Action:  "add column",
						SQL:     fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s", target, colDef),
						DownSQL: fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", target, colIdent),
					})
					continue
				}

				wantType, err := sqlType(c)
				if err != nil {
					return nil, fmt.Errorf("table %q: %w", t.Name, err)
				}
				hasDef, wantDef, err := desiredDefaultClause(c, wantType)
				if err != nil {
					return nil, fmt.Errorf("table %q: %w", t.Name, err)
				}
				wantNullable := !c.Mandatory
				typeChanged := normalizeMySQLType(lc.TypeSQL) != normalizeMySQLType(wantType)
				nullChanged := lc.Nullable != wantNullable
				defChanged := hasDef != lc.HasDef || (hasDef && normalizeMySQLDefault(wantDef) != normalizeMySQLDefault(lc.Default))

				if typeChanged || nullChanged || defChanged {
					colDef, err := buildColumnDef(t.Name, c)
					if err != nil {
						return nil, err
					}
					stmts = append(stmts, projectdb.Statement{
						Table:   t.Name,
						Action:  "alter column",
						SQL:     fmt.Sprintf("ALTER TABLE %s MODIFY COLUMN %s", target, colDef),
						DownSQL: fmt.Sprintf("ALTER TABLE %s MODIFY COLUMN %s", target, buildLiveColumnDef(colIdent, lc)),
					})
				}
			}

			var liveColNames []string
			for colName := range lt.Columns {
				if colName != "Id" && !desiredCols[colName] {
					liveColNames = append(liveColNames, colName)
				}
			}
			sort.Strings(liveColNames)
			for _, colName := range liveColNames {
				colIdent, err := ident(colName)
				if err != nil {
					return nil, err
				}
				stmts = append(stmts, projectdb.Statement{
					Table:       t.Name,
					Action:      "drop column",
					Destructive: true,
					SQL:         fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", target, colIdent),
					DownSQL:     fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s", target, buildLiveColumnDef(colIdent, lt.Columns[colName])),
				})
			}
		}

		for _, c := range t.Columns {
			if c.Type != "identifier" || c.RefTable == "" || c.DeleteRule == "ignore" {
				continue
			}
			if !knownTable(c.RefTable) {
				return nil, fmt.Errorf("column %q of table %q points at %q, which is not in this project's tables", c.Name, t.Name, c.RefTable)
			}
			action := "RESTRICT"
			if c.DeleteRule == "delete" {
				action = "CASCADE"
			}
			if exists {
				if fk, hasFK := lt.FKs[c.Name]; hasFK && fk.RefTable == c.RefTable && strings.EqualFold(fk.DeleteRule, action) {
					continue
				}
			}
			colIdent, err := ident(c.Name)
			if err != nil {
				return nil, err
			}
			refTarget, err := ident(c.RefTable)
			if err != nil {
				return nil, err
			}
			cname, err := ident(fkName(t.Name, c.Name))
			if err != nil {
				return nil, err
			}
			addFKs = append(addFKs, projectdb.Statement{
				Table:   t.Name,
				Action:  "add foreign key",
				SQL:     fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s (`Id`) ON DELETE %s", target, cname, colIdent, refTarget, action),
				DownSQL: fmt.Sprintf("ALTER TABLE %s DROP FOREIGN KEY %s", target, cname),
			})
		}
	}
	stmts = append(stmts, addFKs...)

	// 3. Drop removed tables from previous published snapshot.
	for _, name := range prevDropKeys {
		pt := prevTables[name]
		target, err := ident(pt.Name)
		if err != nil {
			continue
		}
		downSQL, _ := buildCreateTableSQL(pt)
		stmts = append(stmts, projectdb.Statement{
			Table:       pt.Name,
			Action:      "drop table",
			Destructive: true,
			SQL:         "DROP TABLE " + target,
			DownSQL:     downSQL,
		})
	}

	return stmts, nil
}

func inspectLiveState(ctx context.Context, db *sql.DB, dbName string) (LiveState, error) {
	state := LiveState{Tables: map[string]LiveTable{}}
	tables, err := existingTables(ctx, db, dbName)
	if err != nil {
		return state, err
	}
	for tableName := range tables {
		cols, err := inspectLiveColumns(ctx, db, dbName, tableName)
		if err != nil {
			return state, err
		}
		fks, err := inspectLiveFKs(ctx, db, dbName, tableName)
		if err != nil {
			return state, err
		}
		state.Tables[tableName] = LiveTable{
			Name:    tableName,
			Columns: cols,
			FKs:     fks,
		}
	}
	return state, nil
}

func inspectLiveColumns(ctx context.Context, db *sql.DB, dbName, table string) (map[string]LiveColumn, error) {
	rows, err := db.QueryContext(ctx,
		"SELECT column_name, column_type, is_nullable, column_default "+
			"FROM information_schema.columns WHERE table_schema = ? AND table_name = ? ORDER BY ordinal_position",
		dbName, table)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	cols := map[string]LiveColumn{}
	for rows.Next() {
		var name, colType, nullable string
		var def sql.NullString
		if err := rows.Scan(&name, &colType, &nullable, &def); err != nil {
			return nil, err
		}
		cols[name] = LiveColumn{
			Name:     name,
			TypeSQL:  colType,
			Nullable: strings.EqualFold(nullable, "YES"),
			Default:  def.String,
			HasDef:   def.Valid && !strings.EqualFold(def.String, "NULL"),
		}
	}
	return cols, rows.Err()
}

func inspectLiveFKs(ctx context.Context, db *sql.DB, dbName, table string) (map[string]LiveFK, error) {
	rows, err := db.QueryContext(ctx,
		"SELECT k.constraint_name, k.column_name, k.referenced_table_name, rc.delete_rule "+
			"FROM information_schema.key_column_usage k "+
			"JOIN information_schema.referential_constraints rc "+
			"  ON rc.constraint_schema = k.table_schema AND rc.constraint_name = k.constraint_name "+
			"WHERE k.table_schema = ? AND k.table_name = ? AND k.referenced_table_name IS NOT NULL",
		dbName, table)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	fks := map[string]LiveFK{}
	for rows.Next() {
		var name, col, refTable, delRule string
		if err := rows.Scan(&name, &col, &refTable, &delRule); err != nil {
			return nil, err
		}
		fks[col] = LiveFK{
			Name:       name,
			Column:     col,
			RefTable:   refTable,
			DeleteRule: delRule,
		}
	}
	return fks, rows.Err()
}

func runStatements(ctx context.Context, db *sql.DB, plan []projectdb.Statement) string {
	runCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	for _, s := range plan {
		if strings.TrimSpace(s.SQL) == "" {
			continue
		}
		if _, err := db.ExecContext(runCtx, s.SQL); err != nil {
			return fmt.Sprintf("Database refused to %s %q: %s", s.Action, s.Table, err.Error())
		}
	}
	return ""
}

func (c *Connector) Sync(ctx context.Context, req projectdb.DataRequest) projectdb.DataResult {
	db, _, failed := c.dial(ctx, req.Connection, false)
	if failed != nil {
		return dataFail("%s", failed.Message)
	}
	defer func() { _ = db.Close() }()

	live, err := inspectLiveState(ctx, db, req.Connection.Database)
	if err != nil {
		return dataFail("Connected, but the database schema could not be inspected.")
	}
	plan, err := BuildSyncPlan(req, live)
	if err != nil {
		return dataFail("%s.", upperFirst(err.Error()))
	}

	changes := 0
	for _, s := range plan {
		if s.SQL != "" {
			changes++
		}
	}
	if changes == 0 {
		return projectdb.DataResult{OK: true, Message: "Database is already up to date.", Statements: plan}
	}
	engine := strings.ToLower(strings.TrimSpace(req.Connection.Engine))
	if engine == "" {
		engine = "mysql"
	}
	actualFP := projectdb.ComputePlanFingerprint(engine, plan)
	if req.DryRun {
		return projectdb.DataResult{OK: true, PlanFingerprint: actualFP, Message: fmt.Sprintf("%d schema change%s planned.", changes, plural(changes)), Statements: plan}
	}
	if req.ExpectedPlanFingerprint != "" && actualFP != req.ExpectedPlanFingerprint {
		return projectdb.DataResult{
			OK:              false,
			Applied:         false,
			PlanMismatch:    true,
			PlanFingerprint: actualFP,
			Statements:      plan,
			Message:         "Migration plan changed since preview; no DDL executed.",
		}
	}
	if msg := runStatements(ctx, db, plan); msg != "" {
		return projectdb.DataResult{Message: msg, Statements: plan}
	}
	return projectdb.DataResult{OK: true, Applied: true, Message: fmt.Sprintf("Applied %d schema change%s.", changes, plural(changes)), Statements: plan}
}

func (c *Connector) Rollback(ctx context.Context, req projectdb.DataRequest) projectdb.DataResult {
	if len(req.RollbackStatements) == 0 {
		return dataFail("There are no rollback statements to run.")
	}
	db, _, failed := c.dial(ctx, req.Connection, false)
	if failed != nil {
		return dataFail("%s", failed.Message)
	}
	defer func() { _ = db.Close() }()

	plan := make([]projectdb.Statement, 0, len(req.RollbackStatements))
	for _, s := range req.RollbackStatements {
		sqlText := strings.TrimSpace(s.DownSQL)
		if sqlText == "" {
			sqlText = strings.TrimSpace(s.SQL)
		}
		if sqlText == "" {
			continue
		}
		plan = append(plan, projectdb.Statement{
			Table:  s.Table,
			Action: "rollback " + s.Action,
			SQL:    sqlText,
		})
	}
	if len(plan) == 0 {
		return dataFail("No executable rollback SQL was found.")
	}
	if msg := runStatements(ctx, db, plan); msg != "" {
		return projectdb.DataResult{Message: msg, Statements: plan}
	}
	return projectdb.DataResult{OK: true, Applied: true, Message: fmt.Sprintf("Rolled back %d statement%s.", len(plan), plural(len(plan))), Statements: plan}
}
