package codegen

import (
	"fmt"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func queryFilePath(ir IRProject, q IRQuery) string {
	return JoinFilePath("src/data/queries", ir.FolderPath(q.FolderID), ToKebab(q.Name)+".query.ts")
}

func emitNodeData(ir IRProject) []toolchain.File {
	var files []toolchain.File
	var dataExports strings.Builder
	dataExports.WriteString(generatedHeader)

	// 1. Database Entities barrel (always emitted for Barrel Pattern)
	var entityExports strings.Builder
	entityExports.WriteString(generatedHeader)
	if len(ir.Entities) == 0 {
		entityExports.WriteString("export {};\n")
	} else {
		seenExports := map[string]bool{}
		for _, ent := range ir.Entities {
			fp := tableFilePath(ir, ent)
			files = append(files, toolchain.File{
				Path:    fp,
				Content: emitSingleTable(ir, ent),
			})
			sym := ToPascal(ent.Name)
			if !seenExports[sym] {
				seenExports[sym] = true
				rel := RelativeImport("src/data/entities/index.ts", tableJSPath(ir, ent))
				entityExports.WriteString(fmt.Sprintf("export type { %s } from %q;\n", sym, rel))
			}
		}
	}
	files = append(files, toolchain.File{Path: "src/data/entities/index.ts", Content: entityExports.String()})
	dataExports.WriteString("export * from \"./entities/index.js\";\n")

	// 2. Custom SQL Queries barrel (always emitted for Barrel Pattern)
	var qExports strings.Builder
	qExports.WriteString(generatedHeader)
	if len(ir.Queries) == 0 {
		qExports.WriteString("export {};\n")
	} else {
		for _, q := range ir.Queries {
			fp := queryFilePath(ir, q)
			files = append(files, toolchain.File{
				Path:    fp,
				Content: emitSingleQuery(fp, q),
			})
			rel := RelativeImport("src/data/queries/index.ts", strings.TrimSuffix(fp, ".ts")+".js")
			qExports.WriteString(fmt.Sprintf("export { %sQuery } from %q;\n", ToPascal(q.Name), rel))
		}
	}
	files = append(files, toolchain.File{Path: "src/data/queries/index.ts", Content: qExports.String()})
	dataExports.WriteString("export * from \"./queries/index.js\";\n")

	// 3. Variables barrel (env.ts + server-variables.ts)
	var varExports strings.Builder
	varExports.WriteString(generatedHeader)
	files = append(files, toolchain.File{
		Path:    "src/data/variables/env.ts",
		Content: emitStudioEnvTS(ir),
	})
	varExports.WriteString("export * from \"./env.js\";\n")
	if len(ir.ServerVariables) > 0 {
		files = append(files, toolchain.File{
			Path:    "src/data/variables/server-variables.ts",
			Content: emitServerVariablesTS(ir),
		})
		varExports.WriteString("export * from \"./server-variables.js\";\n")
	}
	files = append(files, toolchain.File{Path: "src/data/variables/index.ts", Content: varExports.String()})
	dataExports.WriteString("export * from \"./variables/index.js\";\n")

	// 4. Migrations barrel
	files = append(files, toolchain.File{
		Path:    "src/data/migrations/index.ts",
		Content: generatedHeader + "export * from \"./migrator.js\";\n",
	})
	dataExports.WriteString("export * from \"./migrations/index.js\";\n")

	files = append(files, toolchain.File{Path: "src/data/index.ts", Content: dataExports.String()})
	return files
}

func emitStudioEnvTS(ir IRProject) string {
	type envEntry struct {
		key      string
		camel    string
		fallback string
	}
	var entries []envEntry
	seenKeys := map[string]bool{}
	seenCamels := map[string]bool{}
	addEntry := func(key, camel, fallback string) {
		if key == "" || camel == "" || seenKeys[key] || seenCamels[camel] {
			return
		}
		seenKeys[key] = true
		seenCamels[camel] = true
		entries = append(entries, envEntry{key: key, camel: camel, fallback: fallback})
	}

	for _, g := range collectInfraEnvGroups(ir, false) {
		for _, e := range g.entries {
			addEntry(e.key, ToCamel(strings.ToLower(e.key)), e.value)
		}
	}

	for _, ev := range ir.Environments {
		prop := ToCamel(ev.Name)
		key := strings.ToUpper(ToSnake(ev.Name))
		addEntry(key, prop, ev.Value)
	}

	var b strings.Builder
	b.WriteString(generatedHeader)
	b.WriteString("export const studioEnv = {\n")
	for _, e := range entries {
		b.WriteString(fmt.Sprintf("  %s: process.env.%s ?? %q,\n", e.camel, e.key, e.fallback))
	}
	b.WriteString("} as const;\n\n")
	b.WriteString("export const ENV = {\n")
	for _, e := range entries {
		b.WriteString(fmt.Sprintf("  %s: studioEnv.%s,\n", e.key, e.camel))
	}
	b.WriteString("} as const;\n")
	return b.String()
}

func emitServerVariablesTS(ir IRProject) string {
	filePath := "src/data/variables/server-variables.ts"
	usedSymbols := map[string]string{
		"ServerVariablesState": filePath,
		"ServerVariableStore":  filePath,
	}
	var allImports []tsTypeImport
	var fields strings.Builder
	var defaults strings.Builder
	seen := map[string]bool{}
	for _, sv := range ir.ServerVariables {
		prop := ToCamel(sv.Name)
		if prop == "" || seen[prop] {
			continue
		}
		seen[prop] = true
		tsType, defExpr, imps := resolveParamTS(ir, filePath, "", sv, usedSymbols)
		allImports = append(allImports, imps...)
		fields.WriteString(fmt.Sprintf("  %s: %s;\n", prop, tsType))
		defaults.WriteString(fmt.Sprintf("  %s: %s,\n", prop, defExpr))
	}

	var b strings.Builder
	b.WriteString(generatedHeader)
	b.WriteString(formatTypeImports(allImports))
	b.WriteString("export interface ServerVariablesState {\n")
	b.WriteString(fields.String())
	b.WriteString("}\n\n")
	b.WriteString("export function createDefaultServerVariables(): ServerVariablesState {\n  return {\n")
	b.WriteString(defaults.String())
	b.WriteString("  };\n}\n\n")
	b.WriteString(`/** Per-session isolated server variable store (safe across concurrent requests). */
export class ServerVariableStore {
  private readonly sessions = new Map<string, ServerVariablesState>();

  get(sessionId: string): ServerVariablesState {
    let state = this.sessions.get(sessionId);
    if (!state) {
      state = createDefaultServerVariables();
      this.sessions.set(sessionId, state);
    }
    return state;
  }

  set(sessionId: string, patch: Partial<ServerVariablesState>): ServerVariablesState {
    const next = { ...this.get(sessionId), ...patch };
    this.sessions.set(sessionId, next);
    return next;
  }

  clear(sessionId: string): void {
    this.sessions.delete(sessionId);
  }
}
`)
	return b.String()
}

func emitNodeStructures(ir IRProject) []toolchain.File {
	var files []toolchain.File

	var entExports strings.Builder
	entExports.WriteString(generatedHeader)
	var dtoExports strings.Builder
	dtoExports.WriteString(generatedHeader)

	seenEntityExports := map[string]bool{}
	seenDtoExports := map[string]bool{}
	entityCount := 0
	dtoCount := 0

	for _, st := range ir.Structures {
		fp := structureFilePath(ir, st)
		files = append(files, toolchain.File{
			Path:    fp,
			Content: emitSingleStructure(ir, fp, st),
		})
		sym := ToPascal(st.Name)
		if st.Layer == "repository" {
			entityCount++
			if !seenEntityExports[sym] {
				seenEntityExports[sym] = true
				rel := RelativeImport("src/repository/structures/index.ts", structureJSPath(ir, st))
				entExports.WriteString(fmt.Sprintf("export type { %s } from %q;\n", sym, rel))
			}
		} else {
			dtoCount++
			if !seenDtoExports[sym] {
				seenDtoExports[sym] = true
				rel := RelativeImport("src/logic/structures/index.ts", structureJSPath(ir, st))
				dtoExports.WriteString(fmt.Sprintf("export type { %s } from %q;\n", sym, rel))
			}
		}
	}

	if entityCount == 0 {
		entExports.WriteString("export {};\n")
	}
	if dtoCount == 0 {
		dtoExports.WriteString("export {};\n")
	}
	files = append(files,
		toolchain.File{Path: "src/repository/structures/index.ts", Content: entExports.String()},
		toolchain.File{Path: "src/logic/structures/index.ts", Content: dtoExports.String()},
	)
	return files
}

func emitSingleTable(ir IRProject, ent IREntity) string {
	var b strings.Builder
	b.WriteString(generatedHeader)
	b.WriteString(fmt.Sprintf("export interface %s {\n", ToPascal(ent.Name)))
	seen := make(map[string]bool, len(ent.Attributes))
	for _, attr := range ent.Attributes {
		field := ToCamel(attr.Name)
		if field == "" || seen[field] {
			continue
		}
		seen[field] = true
		opt := ""
		if !attr.Mandatory && !attr.AutoNumber {
			opt = "?"
		}
		tsType := MapTSType(attr.DataType)
		if strings.EqualFold(attr.DataType, "identifier") && attr.RefEntity != "" {
			for _, candidate := range ir.Entities {
				if strings.EqualFold(candidate.Name, attr.RefEntity) {
					tsType = ir.EntityIdentifierTSType(candidate.ID)
					break
				}
			}
		}
		b.WriteString(fmt.Sprintf("  %s%s: %s;\n", field, opt, tsType))
	}
	if !seen["id"] {
		b.WriteString("  id: number;\n")
	}
	if ent.TrackTimes {
		if !seen["createdAt"] {
			b.WriteString("  createdAt?: string;\n")
		}
		if !seen["updatedAt"] {
			b.WriteString("  updatedAt?: string;\n")
		}
	}
	b.WriteString("}\n")
	return b.String()
}

func emitSingleStructure(ir IRProject, filePath string, st IRStructure) string {
	selfSym := ToPascal(st.Name)
	usedSymbols := map[string]string{selfSym: structureJSPath(ir, st)}
	var allImports []tsTypeImport
	var fields strings.Builder

	seenFields := make(map[string]bool, len(st.Attributes))
	for _, attr := range st.Attributes {
		field := ToCamel(attr.Name)
		if field == "" || seenFields[field] {
			continue
		}
		seenFields[field] = true
		tsType, _, imps := resolveParamTS(ir, filePath, selfSym, attr, usedSymbols)
		allImports = append(allImports, imps...)
		fields.WriteString(fmt.Sprintf("  %s: %s;\n", field, tsType))
	}

	var b strings.Builder
	b.WriteString(generatedHeader)
	b.WriteString(formatTypeImports(allImports))
	b.WriteString(fmt.Sprintf("export interface %s {\n", selfSym))
	if fields.Len() == 0 {
		b.WriteString("  [key: string]: unknown;\n")
	} else {
		b.WriteString(fields.String())
	}
	b.WriteString("}\n")
	return b.String()
}

func emitSingleQuery(filePath string, q IRQuery) string {
	dbImport := RelativeImport(filePath, "src/repository/db.js")
	params := make([]string, 0, len(q.Inputs))
	argNames := make([]string, 0, len(q.Inputs))
	for _, in := range q.Inputs {
		pName := ToCamel(in.Name)
		params = append(params, fmt.Sprintf("%s: %s", pName, MapTSType(in.DataType)))
		argNames = append(argNames, pName)
	}
	sqlLiteral := fmt.Sprintf("%q", q.SQL)
	if strings.Contains(q.SQL, "\n") {
		sqlLiteral = "`" + strings.ReplaceAll(q.SQL, "`", "'") + "`"
	}
	return generatedHeader + fmt.Sprintf(`import type { DatabasePort, QueryResult } from %q;

export class %sQuery {
  constructor(private readonly db: DatabasePort) {}

  async execute(%s): Promise<QueryResult> {
    const sql = %s;
    return this.db.query(sql, [%s]);
  }
}
`, dbImport, ToPascal(q.Name), strings.Join(params, ", "), sqlLiteral, strings.Join(argNames, ", "))
}
