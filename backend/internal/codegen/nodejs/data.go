package nodejs

import (
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func queryFilePath(proj ir.IRProject, q ir.IRQuery) string {
	return layoutFor(proj).queryPath(proj, q)
}

func emitNodeData(proj ir.IRProject) []toolchain.File {
	l := layoutFor(proj)
	var files []toolchain.File

	for _, ent := range proj.Entities {
		fp := tableFilePath(proj, ent)
		files = append(files, toolchain.File{
			Path:    fp,
			Content: emitSingleTable(proj, ent),
		})
	}

	for _, q := range proj.Queries {
		fp := queryFilePath(proj, q)
		files = append(files, toolchain.File{
			Path:    fp,
			Content: emitSingleQuery(proj, fp, q),
		})
	}

	files = append(files, toolchain.File{
		Path:    l.envPath(),
		Content: emitStudioEnvTS(proj),
	})
	if len(proj.ServerVariables) > 0 {
		files = append(files, toolchain.File{
			Path:    l.serverVarsPath(),
			Content: emitServerVariablesTS(proj),
		})
	}

	return files
}

func emitStudioEnvTS(proj ir.IRProject) string {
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

	for _, g := range collectInfraEnvGroups(proj, false) {
		for _, e := range g.entries {
			fallback := e.value
			if ir.IsSecretEnvName(e.key) {
				fallback = ""
			}
			addEntry(e.key, ir.ToCamel(strings.ToLower(e.key)), fallback)
		}
	}

	for _, ev := range proj.Environments {
		prop := ir.ToCamel(ev.Name)
		key := strings.ToUpper(ir.ToSnake(ev.Name))
		vis := ir.NormalizeEnvVisibility(string(ev.Visibility), ev.Name, proj.Kind)
		fallback := ""
		if vis == ir.EnvVisibilityPublic {
			fallback = ev.Value
		}
		addEntry(key, prop, fallback)
	}

	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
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

func emitServerVariablesTS(proj ir.IRProject) string {
	l := layoutFor(proj)
	filePath := l.serverVarsPath()
	usedSymbols := map[string]string{
		"ServerVariablesState": filePath,
		"ServerVariableStore":  filePath,
	}
	var allImports []tsTypeImport
	var fields strings.Builder
	var defaults strings.Builder
	seen := map[string]bool{}
	for _, sv := range proj.ServerVariables {
		prop := ir.ToCamel(sv.Name)
		if prop == "" || seen[prop] {
			continue
		}
		seen[prop] = true
		tsType, defExpr, imps := resolveParamTS(proj, filePath, "", sv, usedSymbols)
		allImports = append(allImports, imps...)
		fields.WriteString(fmt.Sprintf("  %s: %s;\n", prop, tsType))
		defaults.WriteString(fmt.Sprintf("  %s: %s,\n", prop, defExpr))
	}

	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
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

func emitNodeStructures(proj ir.IRProject) []toolchain.File {
	var files []toolchain.File
	for _, st := range proj.Structures {
		fp := structureFilePath(proj, st)
		files = append(files, toolchain.File{
			Path:    fp,
			Content: emitSingleStructure(proj, fp, st),
		})
	}
	return files
}

func emitSingleTable(proj ir.IRProject, ent ir.IREntity) string {
	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	b.WriteString(fmt.Sprintf("export interface %s {\n", ir.ToPascal(ent.Name)))
	seen := make(map[string]bool, len(ent.Attributes))
	for _, attr := range ent.Attributes {
		field := ir.ToCamel(attr.Name)
		if field == "" || seen[field] {
			continue
		}
		seen[field] = true
		opt := ""
		if !attr.Mandatory && !attr.AutoNumber {
			opt = "?"
		}
		tsType := ir.MapTSType(attr.DataType)
		if strings.EqualFold(attr.DataType, "identifier") && attr.RefEntity != "" {
			for _, candidate := range proj.Entities {
				if strings.EqualFold(candidate.Name, attr.RefEntity) {
					tsType = proj.EntityIdentifierTSType(candidate.ID)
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

func emitSingleStructure(proj ir.IRProject, filePath string, st ir.IRStructure) string {
	selfSym := ir.ToPascal(st.Name)
	usedSymbols := map[string]string{selfSym: structureJSPath(proj, st)}
	var allImports []tsTypeImport
	var fields strings.Builder

	seenFields := make(map[string]bool, len(st.Attributes))
	for _, attr := range st.Attributes {
		field := ir.ToCamel(attr.Name)
		if field == "" || seenFields[field] {
			continue
		}
		seenFields[field] = true
		tsType, _, imps := resolveParamTS(proj, filePath, selfSym, attr, usedSymbols)
		allImports = append(allImports, imps...)
		fields.WriteString(fmt.Sprintf("  %s: %s;\n", field, tsType))
	}

	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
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

func emitSingleQuery(proj ir.IRProject, filePath string, q ir.IRQuery) string {
	l := layoutFor(proj)
	dbImport := ir.RelativeImport(filePath, l.jsPath(l.dbPath()))
	params := make([]string, 0, len(q.Inputs))
	argNames := make([]string, 0, len(q.Inputs))
	for _, in := range q.Inputs {
		pName := ir.ToCamel(in.Name)
		params = append(params, fmt.Sprintf("%s: %s", pName, ir.MapTSType(in.DataType)))
		argNames = append(argNames, pName)
	}
	sqlLiteral := fmt.Sprintf("%q", q.SQL)
	if strings.Contains(q.SQL, "\n") {
		sqlLiteral = "`" + strings.ReplaceAll(q.SQL, "`", "'") + "`"
	}
	return ir.GeneratedHeader + fmt.Sprintf(`import type { DatabasePort, QueryResult } from %q;

export class %sQuery {
  constructor(private readonly db: DatabasePort) {}

  async execute(%s): Promise<QueryResult> {
    const sql = %s;
    return this.db.query(sql, [%s]);
  }
}
`, dbImport, ir.ToPascal(q.Name), strings.Join(params, ", "), sqlLiteral, strings.Join(argNames, ", "))
}
