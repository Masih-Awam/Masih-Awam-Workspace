package codegen

import (
	"fmt"
	"strconv"
	"strings"
)

func emitRepoAction(ir IRProject, filePath string, ra IRFlow) string {
	dbImport := RelativeImport(filePath, "src/repository/db.js")
	errImport := RelativeImport(filePath, "src/repository/errors.js")
	pascal := ToPascal(ra.Name)
	usedSymbols := map[string]string{
		pascal + "Input":  filePath,
		pascal + "Output": filePath,
	}
	var allImports []tsTypeImport

	var inputFields strings.Builder
	for _, in := range ra.Inputs {
		tsType, _, imps := resolveParamTS(ir, filePath, "", in, usedSymbols)
		allImports = append(allImports, imps...)
		inputFields.WriteString(fmt.Sprintf("  %s?: %s;\n", ToCamel(in.Name), tsType))
	}

	var outputFields strings.Builder
	var outputDefaults strings.Builder
	for _, out := range ra.Outputs {
		tsType, defExpr, imps := resolveParamTS(ir, filePath, "", out, usedSymbols)
		allImports = append(allImports, imps...)
		name := ToCamel(out.Name)
		outputFields.WriteString(fmt.Sprintf("  %s: %s;\n", name, tsType))
		outputDefaults.WriteString(fmt.Sprintf("      %s: %s,\n", name, defExpr))
	}

	var localDecls strings.Builder
	seenLocals := map[string]bool{"db": true, "input": true, "err": true}
	for _, loc := range ra.Locals {
		varName := ToCamel(loc.Name)
		if varName == "" || seenLocals[varName] {
			continue
		}
		seenLocals[varName] = true
		tsType, defExpr, imps := resolveParamTS(ir, filePath, "", loc, usedSymbols)
		allImports = append(allImports, imps...)
		localDecls.WriteString(fmt.Sprintf("    const %s: %s = %s;\n    void %s;\n", varName, tsType, defExpr, varName))
	}

	defaultReturn := "return { ok: true };"
	if len(ra.Outputs) > 0 {
		defaultReturn = "return {\n" + outputDefaults.String() + "    };"
	}

	tryStmts, usesInMemory, usesRepoErrInTry, tryTerminates := compileRepoBranch(ir, ra, "start", defaultReturn)
	catchStmts, catchRepoErr, catchToRepoErr, catchTerminates := compileRepoCatchBranch(ir, ra, defaultReturn)

	var dbSpecifiers []string
	if usesInMemory {
		dbSpecifiers = append(dbSpecifiers, "InMemoryDatabase")
	}
	dbSpecifiers = append(dbSpecifiers, "type DatabasePort")

	var errSpecifiers []string
	if usesRepoErrInTry || catchRepoErr {
		errSpecifiers = append(errSpecifiers, "RepositoryError")
	}
	if catchToRepoErr {
		errSpecifiers = append(errSpecifiers, "toRepositoryError")
	}

	var b strings.Builder
	b.WriteString(generatedHeader)
	b.WriteString(fmt.Sprintf("import { %s } from %q;\n", strings.Join(dbSpecifiers, ", "), dbImport))
	if len(errSpecifiers) > 0 {
		b.WriteString(fmt.Sprintf("import { %s } from %q;\n", strings.Join(errSpecifiers, ", "), errImport))
	}
	if impStr := formatTypeImports(allImports); impStr != "" {
		b.WriteString(impStr)
	} else {
		b.WriteString("\n")
	}

	if len(ra.Inputs) == 0 {
		b.WriteString("export type " + pascal + "Input = Record<string, unknown>;\n\n")
	} else {
		b.WriteString("export interface " + pascal + "Input {\n" + inputFields.String() + "}\n\n")
	}

	b.WriteString("export interface " + pascal + "Output {\n")
	if len(ra.Outputs) == 0 {
		b.WriteString("  ok: boolean;\n")
	} else {
		b.WriteString(outputFields.String())
	}
	b.WriteString("}\n\n")

	b.WriteString(fmt.Sprintf("export async function %s(db: DatabasePort, input: %sInput = {}): Promise<%sOutput> {\n", ToCamel(ra.Name), pascal, pascal))
	b.WriteString("  void db;\n  void input;\n")
	b.WriteString("  try {\n")
	if localDecls.Len() > 0 {
		b.WriteString(localDecls.String())
	}
	for _, stmt := range tryStmts {
		b.WriteString(stmt)
	}
	if !tryTerminates {
		b.WriteString("    " + defaultReturn + "\n")
	}
	b.WriteString("  } catch (err) {\n")
	for _, stmt := range catchStmts {
		b.WriteString(stmt)
	}
	if !catchTerminates {
		b.WriteString("    throw toRepositoryError(err, \"REPOSITORY_ERROR\");\n")
	}
	b.WriteString("  }\n")
	b.WriteString("}\n")
	return b.String()
}

func traceLinearNodes(fl IRFlow, startType string) []IRNode {
	byID := make(map[string]IRNode, len(fl.Nodes))
	var rootID string
	for _, n := range fl.Nodes {
		byID[n.ID] = n
		if n.Type == startType && rootID == "" {
			rootID = n.ID
		}
	}
	if rootID == "" {
		return nil
	}
	nextByFrom := map[string]string{}
	for _, e := range fl.Edges {
		if _, exists := nextByFrom[e.From]; !exists {
			nextByFrom[e.From] = e.To
		}
	}
	var chain []IRNode
	seen := map[string]bool{}
	cur := rootID
	for cur != "" && !seen[cur] {
		seen[cur] = true
		n, ok := byID[cur]
		if !ok {
			break
		}
		if n.Type != startType {
			chain = append(chain, n)
		}
		cur = nextByFrom[cur]
	}
	return chain
}

func formatSQLLiteral(sql string) string {
	trimmed := strings.TrimSpace(sql)
	if trimmed == "" {
		return `"SELECT 1"`
	}
	if strings.Contains(trimmed, "\n") {
		return "`" + strings.ReplaceAll(trimmed, "`", "'") + "`"
	}
	return fmt.Sprintf("%q", trimmed)
}

func parseStatusCode(raw string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 100 || n > 599 {
		return fallback
	}
	return n
}

func formatLogCall(severity, label, msg string, withErr bool) string {
	fn := "console.info"
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "warn", "warning":
		fn = "console.warn"
	case "error":
		fn = "console.error"
	}
	text := msg
	if text == "" {
		text = label
	}
	if withErr {
		return fmt.Sprintf("    %s(%q, err);\n", fn, text)
	}
	return fmt.Sprintf("    %s(%q);\n", fn, text)
}

func compileRepoBranch(ir IRProject, ra IRFlow, startType, defaultReturn string) (stmts []string, usesInMemory bool, usesRepoErr bool, terminates bool) {
	nodes := traceLinearNodes(ra, startType)
	for _, n := range nodes {
		switch n.Type {
		case "sql":
			sqlLit := formatSQLLiteral(n.Props["sql"])
			usesInMemory = true
			stmts = append(stmts, fmt.Sprintf("    if (!(db instanceof InMemoryDatabase)) {\n      await db.query(%s);\n    }\n", sqlLit))
		case "aggregate":
			if ent, ok := ir.FindEntity(n.Props["entityId"]); ok {
				usesInMemory = true
				stmts = append(stmts, fmt.Sprintf("    if (!(db instanceof InMemoryDatabase)) {\n      await db.query(%q);\n    }\n", "SELECT * FROM "+ent.TableName))
			}
		case "entityAction":
			if ent, ok := ir.FindEntity(n.Props["entityId"]); ok {
				usesInMemory = true
				stmts = append(stmts, fmt.Sprintf("    if (!(db instanceof InMemoryDatabase)) {\n      await db.query(%q);\n    }\n", "SELECT * FROM "+ent.TableName+" LIMIT 1"))
			}
		case "log":
			stmts = append(stmts, formatLogCall(n.Props["severity"], ra.Name, n.Props["message"], false))
		case "raiseException":
			usesRepoErr = true
			status := parseStatusCode(n.Props["status"], 400)
			msg := strings.TrimSpace(n.Props["message"])
			if msg == "" {
				msg = n.Name
			}
			if msg == "" {
				msg = "Repository error"
			}
			stmts = append(stmts, fmt.Sprintf("    throw new RepositoryError(%q, %q, %d);\n", ToSnake(ra.Name)+"_error", msg, status))
			terminates = true
			return stmts, usesInMemory, usesRepoErr, terminates
		case "end":
			stmts = append(stmts, "    "+defaultReturn+"\n")
			terminates = true
			return stmts, usesInMemory, usesRepoErr, terminates
		}
	}
	return stmts, usesInMemory, usesRepoErr, terminates
}

func compileRepoCatchBranch(ir IRProject, ra IRFlow, defaultReturn string) (stmts []string, usesRepoErr bool, usesToRepoErr bool, terminates bool) {
	nodes := traceLinearNodes(ra, "exceptionHandler")
	for _, n := range nodes {
		switch n.Type {
		case "log":
			stmts = append(stmts, formatLogCall("error", ra.Name, n.Props["message"], true))
		case "raiseException":
			usesRepoErr = true
			status := parseStatusCode(n.Props["status"], 500)
			msg := strings.TrimSpace(n.Props["message"])
			if msg == "" {
				msg = n.Name
			}
			if msg == "" {
				msg = "Repository operation failed"
			}
			stmts = append(stmts, fmt.Sprintf("    throw new RepositoryError(%q, %q, %d, err);\n", ToSnake(ra.Name)+"_error", msg, status))
			terminates = true
			return stmts, usesRepoErr, usesToRepoErr, terminates
		case "end":
			_ = ir
			stmts = append(stmts, "    "+defaultReturn+"\n")
			terminates = true
			return stmts, usesRepoErr, usesToRepoErr, terminates
		}
	}
	usesToRepoErr = true
	return stmts, usesRepoErr, usesToRepoErr, terminates
}
