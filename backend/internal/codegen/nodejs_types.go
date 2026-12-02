package codegen

import (
	"fmt"
	"sort"
	"strings"
)

type tsTypeImport struct {
	FromJS string
	Symbol string
	Alias  string
}

func tableFilePath(ir IRProject, ent IREntity) string {
	return JoinFilePath("src/data/entities", ir.FolderPath(ent.FolderID), ToKebab(ent.Name)+".entity.ts")
}

func tableJSPath(ir IRProject, ent IREntity) string {
	return strings.TrimSuffix(tableFilePath(ir, ent), ".ts") + ".js"
}

func structureFilePath(ir IRProject, st IRStructure) string {
	if st.Layer == "repository" {
		return JoinFilePath("src/repository/structures", ir.FolderPath(st.FolderID), ToKebab(st.Name)+".structure.ts")
	}
	return JoinFilePath("src/logic/structures", ir.FolderPath(st.FolderID), ToKebab(st.Name)+".structure.ts")
}

func structureJSPath(ir IRProject, st IRStructure) string {
	return strings.TrimSuffix(structureFilePath(ir, st), ".ts") + ".js"
}

func defaultExprForTS(tsType string) string {
	switch tsType {
	case "number":
		return "0"
	case "boolean":
		return "false"
	case "Uint8Array":
		return "new Uint8Array()"
	case "string", "number | string":
		return `""`
	default:
		if strings.HasSuffix(tsType, "[]") {
			return "[]"
		}
		return "{}"
	}
}

func resolveTypeRefTS(
	ir IRProject,
	fromFilePath string,
	selfSymbol string,
	ref IRTypeRef,
	usedSymbols map[string]string,
) (tsType string, defaultExpr string, imports []tsTypeImport) {
	dt := strings.ToLower(strings.TrimSpace(ref.DataType))
	switch dt {
	case "structure":
		if st, ok := ir.FindStructure(ref.RefStructureID); ok {
			sym := ToPascal(st.Name)
			targetJS := structureJSPath(ir, st)
			if sym != selfSymbol {
				alias := allocImportAlias(sym, targetJS, usedSymbols)
				imports = append(imports, tsTypeImport{
					FromJS: RelativeImport(fromFilePath, targetJS),
					Symbol: sym,
					Alias:  alias,
				})
				if alias != "" {
					sym = alias
				}
			}
			return sym, fmt.Sprintf("{} as %s", sym), imports
		}
		return "Record<string, unknown>", "{}", nil
	case "record":
		if ent, ok := ir.FindEntity(ref.RefEntityID); ok {
			sym := ToPascal(ent.Name)
			targetJS := tableJSPath(ir, ent)
			if sym != selfSymbol {
				alias := allocImportAlias(sym, targetJS, usedSymbols)
				imports = append(imports, tsTypeImport{
					FromJS: RelativeImport(fromFilePath, targetJS),
					Symbol: sym,
					Alias:  alias,
				})
				if alias != "" {
					sym = alias
				}
			}
			return sym, fmt.Sprintf("{} as %s", sym), imports
		}
		return "Record<string, unknown>", "{}", nil
	case "identifier":
		t := ir.EntityIdentifierTSType(ref.RefEntityID)
		if t == "number" {
			return "number", "0", nil
		}
		if t == "string" {
			return "string", `""`, nil
		}
		return "number | string", "0", nil
	default:
		t := MapTSType(ref.DataType)
		return t, defaultExprForTS(t), nil
	}
}

func resolveParamTS(
	ir IRProject,
	fromFilePath string,
	selfSymbol string,
	p IRParam,
	usedSymbols map[string]string,
) (tsType string, defaultExpr string, imports []tsTypeImport) {
	if strings.EqualFold(strings.TrimSpace(p.DataType), "list") {
		if p.Item != nil {
			itemTS, _, imps := resolveTypeRefTS(ir, fromFilePath, selfSymbol, *p.Item, usedSymbols)
			if strings.Contains(itemTS, " | ") {
				return "(" + itemTS + ")[]", "[]", imps
			}
			return itemTS + "[]", "[]", imps
		}
		return "unknown[]", "[]", nil
	}
	return resolveTypeRefTS(ir, fromFilePath, selfSymbol, IRTypeRef{
		DataType:       p.DataType,
		RefEntityID:    p.RefEntityID,
		RefStructureID: p.RefStructureID,
	}, usedSymbols)
}

func allocImportAlias(symbol, targetJS string, usedSymbols map[string]string) string {
	if usedSymbols == nil {
		return ""
	}
	if prevPath, exists := usedSymbols[symbol]; exists {
		if prevPath == targetJS {
			return ""
		}
		for i := 2; ; i++ {
			candidate := fmt.Sprintf("%s%d", symbol, i)
			if _, taken := usedSymbols[candidate]; !taken {
				usedSymbols[candidate] = targetJS
				return candidate
			}
		}
	}
	usedSymbols[symbol] = targetJS
	return ""
}

func formatTypeImports(imports []tsTypeImport) string {
	if len(imports) == 0 {
		return ""
	}
	byPath := map[string][]tsTypeImport{}
	seen := map[string]bool{}
	for _, imp := range imports {
		key := imp.FromJS + "::" + imp.Symbol + "::" + imp.Alias
		if seen[key] {
			continue
		}
		seen[key] = true
		byPath[imp.FromJS] = append(byPath[imp.FromJS], imp)
	}
	paths := make([]string, 0, len(byPath))
	for p := range byPath {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	var b strings.Builder
	for _, p := range paths {
		specs := byPath[p]
		sort.Slice(specs, func(i, j int) bool { return specs[i].Symbol < specs[j].Symbol })
		parts := make([]string, 0, len(specs))
		for _, s := range specs {
			if s.Alias != "" && s.Alias != s.Symbol {
				parts = append(parts, fmt.Sprintf("type %s as %s", s.Symbol, s.Alias))
			} else {
				parts = append(parts, fmt.Sprintf("type %s", s.Symbol))
			}
		}
		b.WriteString(fmt.Sprintf("import { %s } from %q;\n", strings.Join(parts, ", "), p))
	}
	b.WriteString("\n")
	return b.String()
}
