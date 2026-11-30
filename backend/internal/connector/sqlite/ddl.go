package sqlite

import (
	"fmt"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

const maxIdentifier = 128

func ident(name string) (string, error) { return projectdb.Ident(name, maxIdentifier) }

// sqlType maps an editor data type to the type name SQLite stores. SQLite keeps the name and decides the storage
// from it, so these are chosen to land on the right affinity (BOOLEAN, DATE and DATETIME are NUMERIC there).
func sqlType(c projectdb.Column) (string, error) {
	switch c.Type {
	case "text", "email", "phoneNumber":
		return "TEXT", nil
	case "integer", "longInteger", "identifier":
		return "INTEGER", nil
	case "decimal", "currency":
		return "NUMERIC", nil
	case "boolean":
		return "BOOLEAN", nil
	case "date":
		return "DATE", nil
	case "time":
		return "TIME", nil
	case "dateTime":
		return "DATETIME", nil
	case "binary":
		return "BLOB", nil
	}
	return "", fmt.Errorf("column %q has the type %q, which a table cannot store", c.Name, c.Type)
}

// BuildPlan turns project tables into CREATE TABLE statements. existing holds the tables already in the file: they are
// skipped, never altered or dropped. SQLite wants a foreign key inside CREATE TABLE and resolves it when rows are
// written, so tables may point at each other or at themselves in any order.
func BuildPlan(tables []projectdb.Table, existing map[string]bool) ([]projectdb.Statement, error) {
	if len(tables) == 0 {
		return nil, fmt.Errorf("there are no tables to create")
	}
	names := map[string]bool{}
	for _, t := range tables {
		if names[strings.ToLower(t.Name)] {
			return nil, fmt.Errorf("two tables are called %q", t.Name)
		}
		names[strings.ToLower(t.Name)] = true
	}
	known := func(name string) bool {
		if existing[name] {
			return true
		}
		for _, t := range tables {
			if t.Name == name {
				return true
			}
		}
		return false
	}

	var plan []projectdb.Statement
	for _, t := range tables {
		target, err := ident(t.Name)
		if err != nil {
			return nil, err
		}
		if existing[t.Name] {
			plan = append(plan, projectdb.Statement{Table: t.Name, Action: "skip", Reason: "The table already exists, so it is left as it is."})
			continue
		}
		defs := []string{`"Id" INTEGER PRIMARY KEY AUTOINCREMENT`}
		seen := map[string]bool{"id": true}
		for _, c := range t.Columns {
			name, err := ident(c.Name)
			if err != nil {
				return nil, fmt.Errorf("table %q: %w", t.Name, err)
			}
			if seen[strings.ToLower(c.Name)] {
				return nil, fmt.Errorf("table %q has two columns called %q (Id is added automatically)", t.Name, c.Name)
			}
			seen[strings.ToLower(c.Name)] = true
			typ, err := sqlType(c)
			if err != nil {
				return nil, fmt.Errorf("table %q: %w", t.Name, err)
			}
			def := name + " " + typ
			switch {
			case c.AutoNumber:
				// Only the Id column can count by itself in SQLite.
				return nil, fmt.Errorf("column %q of table %q: SQLite can only auto-number the Id column", c.Name, t.Name)
			case c.System == "audit":
				def += " DEFAULT (strftime('%Y-%m-%d %H:%M:%S', 'now'))"
			default:
				lit, err := projectdb.Literal(c, "1", "0")
				if err != nil {
					return nil, fmt.Errorf("table %q: %w", t.Name, err)
				}
				if lit != "" {
					def += " DEFAULT " + lit
				}
			}
			if c.Mandatory {
				def += " NOT NULL"
			}
			if c.Unique {
				def += " UNIQUE"
			}
			if c.Type == "identifier" && c.RefTable != "" && c.DeleteRule != "ignore" {
				if !known(c.RefTable) {
					return nil, fmt.Errorf("column %q of table %q points at %q, which is not in this project's tables", c.Name, t.Name, c.RefTable)
				}
				ref, err := ident(c.RefTable)
				if err != nil {
					return nil, err
				}
				action := "RESTRICT"
				if c.DeleteRule == "delete" {
					action = "CASCADE"
				}
				def += fmt.Sprintf(" REFERENCES %s (\"Id\") ON DELETE %s", ref, action)
			}
			defs = append(defs, def)
		}
		plan = append(plan, projectdb.Statement{
			Table:  t.Name,
			Action: "create table",
			SQL:    "CREATE TABLE " + target + " (\n  " + strings.Join(defs, ",\n  ") + "\n)",
		})
	}
	return plan, nil
}
