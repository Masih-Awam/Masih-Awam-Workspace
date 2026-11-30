package mysql

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

const maxIdentifier = 64

func ident(name string) (string, error) {
	switch {
	case name == "":
		return "", fmt.Errorf("a name is empty")
	case len(name) > maxIdentifier:
		return "", fmt.Errorf("%q is longer than %d bytes", name, maxIdentifier)
	case projectdb.HasControl(name):
		return "", fmt.Errorf("a name contains a control character")
	}
	return "`" + strings.ReplaceAll(name, "`", "``") + "`", nil
}

func sqlType(c projectdb.Column) (string, error) {
	text := func() string {
		if c.Length > 0 {
			return fmt.Sprintf("VARCHAR(%d)", c.Length)
		}
		return "TEXT"
	}
	switch c.Type {
	case "text", "email", "phoneNumber":
		return text(), nil
	case "integer":
		return "INT", nil
	case "longInteger", "identifier":
		return "BIGINT", nil
	case "decimal", "currency":
		return "DECIMAL(37,8)", nil
	case "boolean":
		return "TINYINT(1)", nil
	case "date":
		return "DATE", nil
	case "time":
		return "TIME", nil
	case "dateTime":
		return "DATETIME", nil
	case "binary":
		return "LONGBLOB", nil
	}
	return "", fmt.Errorf("column %q has the type %q, which a table cannot store", c.Name, c.Type)
}

func literal(c projectdb.Column) (string, error) {
	return projectdb.Literal(c, "1", "0")
}

func supportsLiteralDefault(c projectdb.Column, typ string) bool {
	if typ == "TEXT" || typ == "LONGBLOB" {
		return false
	}
	return true
}

func fkName(table, column string) string {
	name := table + "_" + column + "_fkey"
	if len(name) <= maxIdentifier {
		return name
	}
	sum := sha256.Sum256([]byte(name))
	return name[:maxIdentifier-9] + "_" + hex.EncodeToString(sum[:4])
}

func buildColumnDef(tableName string, c projectdb.Column) (string, error) {
	name, err := ident(c.Name)
	if err != nil {
		return "", fmt.Errorf("table %q: %w", tableName, err)
	}
	typ, err := sqlType(c)
	if err != nil {
		return "", fmt.Errorf("table %q: %w", tableName, err)
	}
	def := name + " " + typ
	if c.Mandatory {
		def += " NOT NULL"
	}
	switch {
	case c.AutoNumber && (c.Type == "integer" || c.Type == "longInteger"):
		def += " AUTO_INCREMENT"
	case c.System == "audit":
		def += " DEFAULT CURRENT_TIMESTAMP"
	case supportsLiteralDefault(c, typ):
		lit, err := literal(c)
		if err != nil {
			return "", fmt.Errorf("table %q: %w", tableName, err)
		}
		if lit != "" {
			def += " DEFAULT " + lit
		}
	}
	if c.Unique {
		def += " UNIQUE"
	}
	return def, nil
}

func buildCreateTableSQL(t projectdb.Table) (string, error) {
	target, err := ident(t.Name)
	if err != nil {
		return "", err
	}
	defs := []string{"`Id` BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY"}
	seen := map[string]bool{"id": true}
	for _, c := range t.Columns {
		if seen[strings.ToLower(c.Name)] {
			return "", fmt.Errorf("table %q has two columns called %q (Id is added automatically)", t.Name, c.Name)
		}
		seen[strings.ToLower(c.Name)] = true
		def, err := buildColumnDef(t.Name, c)
		if err != nil {
			return "", err
		}
		defs = append(defs, def)
	}
	return "CREATE TABLE " + target + " (\n  " + strings.Join(defs, ",\n  ") + "\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4", nil
}

// BuildPlan turns project tables into MySQL/MariaDB CREATE TABLE + FK statements for ActionApply.
func BuildPlan(tables []projectdb.Table, existing map[string]bool) ([]projectdb.Statement, error) {
	if len(tables) == 0 {
		return nil, fmt.Errorf("there are no tables to create")
	}
	byName := map[string]bool{}
	for _, t := range tables {
		key := strings.ToLower(t.Name)
		if byName[key] {
			return nil, fmt.Errorf("two tables are called %q", t.Name)
		}
		byName[key] = true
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

	var creates, keys []projectdb.Statement
	for _, t := range tables {
		target, err := ident(t.Name)
		if err != nil {
			return nil, err
		}
		if existing[t.Name] {
			creates = append(creates, projectdb.Statement{Table: t.Name, Action: "skip", Reason: "The table already exists, so it is left as it is."})
			continue
		}
		sqlText, err := buildCreateTableSQL(t)
		if err != nil {
			return nil, err
		}
		creates = append(creates, projectdb.Statement{
			Table:  t.Name,
			Action: "create table",
			SQL:    sqlText,
		})

		for _, c := range t.Columns {
			if c.Type != "identifier" || c.RefTable == "" || c.DeleteRule == "ignore" {
				continue
			}
			if !known(c.RefTable) {
				return nil, fmt.Errorf("column %q of table %q points at %q, which is not in this project's tables", c.Name, t.Name, c.RefTable)
			}
			colIdent, err := ident(c.Name)
			if err != nil {
				return nil, err
			}
			ref, err := ident(c.RefTable)
			if err != nil {
				return nil, err
			}
			cname, err := ident(fkName(t.Name, c.Name))
			if err != nil {
				return nil, err
			}
			action := "RESTRICT"
			if c.DeleteRule == "delete" {
				action = "CASCADE"
			}
			keys = append(keys, projectdb.Statement{
				Table:  t.Name,
				Action: "add foreign key",
				SQL:    fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s (`Id`) ON DELETE %s", target, cname, colIdent, ref, action),
			})
		}
	}
	return append(creates, keys...), nil
}
