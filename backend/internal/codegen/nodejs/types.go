package nodejs

import (
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"sort"
	"strings"
)

type tsTypeImport struct {
	FromJS string
	Symbol string
	Alias  string
}

func tableFilePath(proj ir.IRProject, ent ir.IREntity) string {
	return layoutFor(proj).entityPath(proj, ent)
}

func tableJSPath(proj ir.IRProject, ent ir.IREntity) string {
	return layoutFor(proj).jsPath(tableFilePath(proj, ent))
}

func structureFilePath(proj ir.IRProject, st ir.IRStructure) string {
	return layoutFor(proj).structurePath(proj, st)
}

func structureJSPath(proj ir.IRProject, st ir.IRStructure) string {
	return layoutFor(proj).jsPath(structureFilePath(proj, st))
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
	proj ir.IRProject,
	fromFilePath string,
	selfSymbol string,
	ref ir.IRTypeRef,
	usedSymbols map[string]string,
) (tsType string, defaultExpr string, imports []tsTypeImport) {
	dt := strings.ToLower(strings.TrimSpace(ref.DataType))
	switch dt {
	case "structure":
		if st, ok := proj.FindStructure(ref.RefStructureID); ok {
			sym := ir.ToPascal(st.Name)
			targetJS := structureJSPath(proj, st)
			if sym != selfSymbol {
				alias := allocImportAlias(sym, targetJS, usedSymbols)
				imports = append(imports, tsTypeImport{
					FromJS: ir.RelativeImport(fromFilePath, targetJS),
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
		if ent, ok := proj.FindEntity(ref.RefEntityID); ok {
			sym := ir.ToPascal(ent.Name)
			targetJS := tableJSPath(proj, ent)
			if sym != selfSymbol {
				alias := allocImportAlias(sym, targetJS, usedSymbols)
				imports = append(imports, tsTypeImport{
					FromJS: ir.RelativeImport(fromFilePath, targetJS),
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
		t := proj.EntityIdentifierTSType(ref.RefEntityID)
		if t == "number" {
			return "number", "0", nil
		}
		if t == "string" {
			return "string", `""`, nil
		}
		return "number | string", "0", nil
	default:
		t := ir.MapTSType(ref.DataType)
		return t, defaultExprForTS(t), nil
	}
}

func resolveParamTS(
	proj ir.IRProject,
	fromFilePath string,
	selfSymbol string,
	p ir.IRParam,
	usedSymbols map[string]string,
) (tsType string, defaultExpr string, imports []tsTypeImport) {
	if strings.EqualFold(strings.TrimSpace(p.DataType), "list") {
		if p.Item != nil {
			itemTS, _, imps := resolveTypeRefTS(proj, fromFilePath, selfSymbol, *p.Item, usedSymbols)
			if strings.Contains(itemTS, " | ") {
				return "(" + itemTS + ")[]", "[]", imps
			}
			return itemTS + "[]", "[]", imps
		}
		return "unknown[]", "[]", nil
	}
	return resolveTypeRefTS(proj, fromFilePath, selfSymbol, ir.IRTypeRef{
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
