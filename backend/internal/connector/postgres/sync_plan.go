package postgres

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func BuildSyncPlan(req projectdb.DataRequest, live LiveState) ([]projectdb.Statement, error) {
	desiredSchemas, err := desiredSchemaList(req)
	if err != nil {
		return nil, err
	}
	desiredSchemaSet := map[string]bool{}
	for _, s := range desiredSchemas {
		desiredSchemaSet[s] = true
	}

	// Validate unique table names per schema and collect modeled tables.
	desiredTables := map[string]projectdb.Table{}
	for _, t := range req.Tables {
		s := tableSchemaOrDefault(t.Schema)
		key := tableKey(s, strings.ToLower(t.Name))
		if _, dup := desiredTables[key]; dup {
			return nil, fmt.Errorf("two tables in schema %q are called %q", s, t.Name)
		}
		tCopy := t
		tCopy.Schema = s
		desiredTables[key] = tCopy
	}
	knownTable := func(schema, name string) bool {
		schema = tableSchemaOrDefault(schema)
		if _, ok := desiredTables[tableKey(schema, strings.ToLower(name))]; ok {
			return true
		}
		if lt, ok := live.Tables[tableKey(schema, name)]; ok && lt.Name != "" {
			return true
		}
		return false
	}

	var stmts []projectdb.Statement

	// 1. Create missing schemas.
	for _, s := range desiredSchemas {
		if !live.Schemas[s] {
			sid, err := ident(s)
			if err != nil {
				return nil, err
			}
			stmts = append(stmts, projectdb.Statement{
				Schema:  s,
				Action:  "create schema",
				SQL:     "CREATE SCHEMA " + sid,
				DownSQL: "DROP SCHEMA IF EXISTS " + sid,
			})
		}
	}

	// 2. Drop foreign keys that were removed or changed on existing modeled tables, or on tables to be dropped.
	prevTables := map[string]projectdb.Table{}
	for _, pt := range req.PreviousTables {
		ptCopy := pt
		ptCopy.Schema = tableSchemaOrDefault(pt.Schema)
		prevTables[tableKey(ptCopy.Schema, ptCopy.Name)] = ptCopy
	}

	for _, t := range req.Tables {
		s := tableSchemaOrDefault(t.Schema)
		lt, exists := live.Tables[tableKey(s, t.Name)]
		if !exists {
			continue
		}
		target, err := qualified(s, t.Name)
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
			wantRefSchema := tableSchemaOrDefault(dc.RefSchema)
			if dc.RefSchema == "" {
				wantRefSchema = s
			}
			if kept && fk.RefSchema == wantRefSchema && fk.RefTable == dc.RefTable && strings.EqualFold(fk.DeleteRule, wantAction) {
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
			refTarget, err := qualified(fk.RefSchema, fk.RefTable)
			if err != nil {
				return nil, err
			}
			stmts = append(stmts, projectdb.Statement{
				Schema:  s,
				Table:   t.Name,
				Action:  "drop foreign key",
				SQL:     fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", target, cname),
				DownSQL: fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s (\"Id\") ON DELETE %s", target, cname, colIdent, refTarget, fk.DeleteRule),
			})
		}
	}

	// Also drop foreign keys on tables that belong to prevTables and are about to be dropped,
	// so multi-table drops (or schema drops) never fail due to FK dependency order.
	var prevDropFKKeys []string
	for k := range prevTables {
		pt := prevTables[k]
		if _, stillModeled := desiredTables[tableKey(pt.Schema, strings.ToLower(pt.Name))]; stillModeled {
			continue
		}
		if _, existsInDB := live.Tables[tableKey(pt.Schema, pt.Name)]; existsInDB {
			prevDropFKKeys = append(prevDropFKKeys, k)
		}
	}
	sort.Strings(prevDropFKKeys)
	for _, k := range prevDropFKKeys {
		pt := prevTables[k]
		lt := live.Tables[tableKey(pt.Schema, pt.Name)]
		target, err := qualified(pt.Schema, pt.Name)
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
			refTarget, err := qualified(fk.RefSchema, fk.RefTable)
			if err != nil {
				continue
			}
			stmts = append(stmts, projectdb.Statement{
				Schema:  pt.Schema,
				Table:   pt.Name,
				Action:  "drop foreign key",
				SQL:     fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", target, cname),
				DownSQL: fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s (\"Id\") ON DELETE %s", target, cname, colIdent, refTarget, fk.DeleteRule),
			})
		}
	}

	// 3. Create missing tables & alter existing modeled tables.
	var addFKs []projectdb.Statement
	for _, t := range req.Tables {
		s := tableSchemaOrDefault(t.Schema)
		target, err := qualified(s, t.Name)
		if err != nil {
			return nil, err
		}
		lt, exists := live.Tables[tableKey(s, t.Name)]
		if !exists {
			sqlText, err := buildCreateTableSQL(s, t)
			if err != nil {
				return nil, err
			}
			stmts = append(stmts, projectdb.Statement{
				Schema:  s,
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
						Schema:  s,
						Table:   t.Name,
						Action:  "add column",
						SQL:     fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s", target, colDef),
						DownSQL: fmt.Sprintf("ALTER TABLE %s DROP COLUMN IF EXISTS %s", target, colIdent),
					})
					continue
				}
				// Alter existing column if type, nullability, or default changed.
				wantType, err := sqlType(c)
				if err != nil {
					return nil, fmt.Errorf("table %q: %w", t.Name, err)
				}
				if normalizePgType(lc.TypeSQL) != normalizePgType(wantType) {
					stmts = append(stmts, projectdb.Statement{
						Schema:  s,
						Table:   t.Name,
						Action:  "alter column",
						SQL:     fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s USING %s::%s", target, colIdent, wantType, colIdent, wantType),
						DownSQL: fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s USING %s::%s", target, colIdent, lc.TypeSQL, colIdent, lc.TypeSQL),
					})
				}
				wantNullable := !c.Mandatory
				if lc.Nullable != wantNullable {
					if wantNullable {
						stmts = append(stmts, projectdb.Statement{
							Schema:  s,
							Table:   t.Name,
							Action:  "alter column",
							SQL:     fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL", target, colIdent),
							DownSQL: fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET NOT NULL", target, colIdent),
						})
					} else {
						stmts = append(stmts, projectdb.Statement{
							Schema:  s,
							Table:   t.Name,
							Action:  "alter column",
							SQL:     fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET NOT NULL", target, colIdent),
							DownSQL: fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL", target, colIdent),
						})
					}
				}
				hasDef, wantDef, err := desiredDefaultClause(c)
				if err != nil {
					return nil, fmt.Errorf("table %q: %w", t.Name, err)
				}
				if hasDef != lc.HasDef || (hasDef && normalizeDefaultExpr(wantDef) != normalizeDefaultExpr(lc.Default)) {
					var down string
					if lc.HasDef && lc.Default != "" {
						down = fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT %s", target, colIdent, lc.Default)
					} else {
						down = fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT", target, colIdent)
					}
					if hasDef {
						stmts = append(stmts, projectdb.Statement{
							Schema:  s,
							Table:   t.Name,
							Action:  "alter column",
							SQL:     fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT %s", target, colIdent, wantDef),
							DownSQL: down,
						})
					} else {
						stmts = append(stmts, projectdb.Statement{
							Schema:  s,
							Table:   t.Name,
							Action:  "alter column",
							SQL:     fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT", target, colIdent),
							DownSQL: down,
						})
					}
				}
			}

			// Drop removed columns (never drop Id).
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
					Schema:      s,
					Table:       t.Name,
					Action:      "drop column",
					Destructive: true,
					SQL:         fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", target, colIdent),
					DownSQL:     buildLiveColumnAddSQL(target, colIdent, lt.Columns[colName]),
				})
			}
		}

		// Queue missing foreign keys for this table.
		for _, c := range t.Columns {
			if c.Type != "identifier" || c.RefTable == "" || c.DeleteRule == "ignore" {
				continue
			}
			refSchema := tableSchemaOrDefault(c.RefSchema)
			if c.RefSchema == "" {
				refSchema = s
			}
			if !knownTable(refSchema, c.RefTable) {
				return nil, fmt.Errorf("column %q of table %q points at %q.%q, which is not in this project's tables", c.Name, t.Name, refSchema, c.RefTable)
			}
			action := "RESTRICT"
			if c.DeleteRule == "delete" {
				action = "CASCADE"
			}
			if exists {
				if fk, hasFK := lt.FKs[c.Name]; hasFK && fk.RefSchema == refSchema && fk.RefTable == c.RefTable && strings.EqualFold(fk.DeleteRule, action) {
					continue
				}
			}
			colIdent, err := ident(c.Name)
			if err != nil {
				return nil, err
			}
			refTarget, err := qualified(refSchema, c.RefTable)
			if err != nil {
				return nil, err
			}
			cname, err := ident(fkName(t.Name, c.Name))
			if err != nil {
				return nil, err
			}
			addFKs = append(addFKs, projectdb.Statement{
				Schema:  s,
				Table:   t.Name,
				Action:  "add foreign key",
				SQL:     fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s (\"Id\") ON DELETE %s", target, cname, colIdent, refTarget, action),
				DownSQL: fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT IF EXISTS %s", target, cname),
			})
		}
	}
	stmts = append(stmts, addFKs...)

	// 4. Drop tables that belonged to the previous published snapshot and were removed from the model.
	var droppedKeys []string
	for k := range prevTables {
		pt := prevTables[k]
		if _, stillModeled := desiredTables[tableKey(pt.Schema, strings.ToLower(pt.Name))]; stillModeled {
			continue
		}
		if _, existsInDB := live.Tables[tableKey(pt.Schema, pt.Name)]; !existsInDB {
			continue
		}
		droppedKeys = append(droppedKeys, k)
	}
	sort.Strings(droppedKeys)
	for _, k := range droppedKeys {
		pt := prevTables[k]
		target, err := qualified(pt.Schema, pt.Name)
		if err != nil {
			return nil, err
		}
		downSQL, err := buildCreateTableSQL(pt.Schema, pt)
		if err != nil {
			downSQL = ""
		}
		stmts = append(stmts, projectdb.Statement{
			Schema:      pt.Schema,
			Table:       pt.Name,
			Action:      "drop table",
			Destructive: true,
			SQL:         "DROP TABLE " + target,
			DownSQL:     downSQL,
		})
	}

	// 5. Drop schemas that belonged to the previous published snapshot (never public) and were removed.
	var droppedSchemas []string
	for _, ps := range req.PreviousSchemas {
		ps = tableSchemaOrDefault(ps)
		if ps == "public" || desiredSchemaSet[ps] || !live.Schemas[ps] {
			continue
		}
		if !slices.Contains(droppedSchemas, ps) {
			droppedSchemas = append(droppedSchemas, ps)
		}
	}
	sort.Strings(droppedSchemas)
	for _, ps := range droppedSchemas {
		sid, err := ident(ps)
		if err != nil {
			return nil, err
		}
		stmts = append(stmts, projectdb.Statement{
			Schema:      ps,
			Action:      "drop schema",
			Destructive: true,
			SQL:         "DROP SCHEMA " + sid,
			DownSQL:     "CREATE SCHEMA IF NOT EXISTS " + sid,
		})
	}

	return stmts, nil
}
