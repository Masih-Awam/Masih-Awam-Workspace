package codegen

import (
	"fmt"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitNodeLogic(ir IRProject) []toolchain.File {
	files := []toolchain.File{
		{Path: "src/logic/errors.ts", Content: emitLogicErrors()},
		{Path: "src/logic/roles.ts", Content: emitLogicRoles(ir)},
	}

	var indexExports strings.Builder
	indexExports.WriteString(generatedHeader)
	if len(ir.ServerActions) == 0 {
		indexExports.WriteString("export {};\n")
	} else {
		for _, act := range ir.ServerActions {
			actPath := JoinFilePath("src/logic/actions", ir.FolderPath(act.FolderID), ToKebab(act.Name)+".action.ts")
			files = append(files, toolchain.File{
				Path:    actPath,
				Content: emitServerAction(ir, actPath, act),
			})
			rel := RelativeImport("src/logic/actions/index.ts", strings.TrimSuffix(actPath, ".ts")+".js")
			indexExports.WriteString(fmt.Sprintf("export { %s, type %sInput, type %sOutput } from %q;\n", ToCamel(act.Name), ToPascal(act.Name), ToPascal(act.Name), rel))
		}
	}
	files = append(files, toolchain.File{Path: "src/logic/actions/index.ts", Content: indexExports.String()})

	if len(ir.Workflows) == 0 {
		files = append(files, toolchain.File{
			Path:    "src/logic/workflows/index.ts",
			Content: generatedHeader + "export {};\n",
		})
	}

	logicIndex := generatedHeader + `export * from "./errors.js";
export * from "./roles.js";
export * from "./structures/index.js";
export * from "./actions/index.js";
export * from "./workflows/index.js";
`
	files = append(files, toolchain.File{Path: "src/logic/index.ts", Content: logicIndex})
	return files
}

func emitLogicErrors() string {
	return generatedHeader + `export class DomainError extends Error {
  public readonly code: string;
  public readonly statusCode: number;

  constructor(code: string, message: string, statusCode = 400) {
    super(message);
    this.name = "DomainError";
    this.code = code;
    this.statusCode = statusCode;
  }
}

export class NotFoundError extends DomainError {
  constructor(entity: string, id: string | number) {
    super("NOT_FOUND", ` + "`${entity} (${String(id)}) not found`" + `, 404);
  }
}

export class ForbiddenError extends DomainError {
  constructor(message = "Forbidden") {
    super("FORBIDDEN", message, 403);
  }
}
`
}

func emitLogicRoles(ir IRProject) string {
	var b strings.Builder
	b.WriteString(generatedHeader)
	if len(ir.Roles) == 0 {
		b.WriteString("export const ROLES = [] as const;\n")
		b.WriteString("export type RoleName = string;\n")
		return b.String()
	}
	b.WriteString("export const ROLES = [\n")
	for _, r := range ir.Roles {
		b.WriteString(fmt.Sprintf("  %q,\n", r))
	}
	b.WriteString("] as const;\n\nexport type RoleName = (typeof ROLES)[number];\n")
	return b.String()
}

func emitServerAction(ir IRProject, filePath string, act IRFlow) string {
	pascal := ToPascal(act.Name)
	usedSymbols := map[string]string{
		pascal + "Input":  filePath,
		pascal + "Output": filePath,
	}
	var allImports []tsTypeImport

	var inputFields strings.Builder
	for _, in := range act.Inputs {
		tsType, _, imps := resolveParamTS(ir, filePath, "", in, usedSymbols)
		allImports = append(allImports, imps...)
		inputFields.WriteString(fmt.Sprintf("  %s?: %s;\n", ToCamel(in.Name), tsType))
	}

	var outputFields strings.Builder
	var outputDefaults strings.Builder
	for _, out := range act.Outputs {
		tsType, defExpr, imps := resolveParamTS(ir, filePath, "", out, usedSymbols)
		allImports = append(allImports, imps...)
		name := ToCamel(out.Name)
		outputFields.WriteString(fmt.Sprintf("  %s: %s;\n", name, tsType))
		outputDefaults.WriteString(fmt.Sprintf("    %s: %s,\n", name, defExpr))
	}

	var localDecls strings.Builder
	seenLocals := map[string]bool{"input": true}
	for _, loc := range act.Locals {
		varName := ToCamel(loc.Name)
		if varName == "" || seenLocals[varName] {
			continue
		}
		seenLocals[varName] = true
		tsType, defExpr, imps := resolveParamTS(ir, filePath, "", loc, usedSymbols)
		allImports = append(allImports, imps...)
		localDecls.WriteString(fmt.Sprintf("  const %s: %s = %s;\n  void %s;\n", varName, tsType, defExpr, varName))
	}

	var b strings.Builder
	b.WriteString(generatedHeader)
	b.WriteString(formatTypeImports(allImports))
	if len(act.Inputs) == 0 {
		b.WriteString("export type " + pascal + "Input = Record<string, unknown>;\n\n")
	} else {
		b.WriteString("export interface " + pascal + "Input {\n" + inputFields.String() + "}\n\n")
	}

	b.WriteString("export interface " + pascal + "Output {\n")
	if len(act.Outputs) == 0 {
		b.WriteString("  ok: boolean;\n")
	} else {
		b.WriteString(outputFields.String())
	}
	b.WriteString("}\n\n")

	b.WriteString(fmt.Sprintf("export async function %s(input: %sInput = {}): Promise<%sOutput> {\n", ToCamel(act.Name), pascal, pascal))
	b.WriteString("  void input;\n")
	if localDecls.Len() > 0 {
		b.WriteString(localDecls.String())
	}
	for _, n := range act.Nodes {
		if n.Type == "log" && n.Props["message"] != "" {
			b.WriteString(fmt.Sprintf("  console.info(%q, %q);\n", act.Name, n.Props["message"]))
		}
	}
	if len(act.Outputs) == 0 {
		b.WriteString("  return { ok: true };\n")
	} else {
		b.WriteString("  return {\n" + outputDefaults.String() + "  };\n")
	}
	b.WriteString("}\n")
	return b.String()
}

func emitServices() string {
	return generatedHeader + `export interface ServiceCallResult {
  ok: boolean;
  status: number;
  data?: unknown;
}

export async function callExternalService(url: string, init?: RequestInit): Promise<ServiceCallResult> {
  const res = await fetch(url, init);
  const data = await res.json().catch(() => undefined);
  return { ok: res.ok, status: res.status, data };
}
`
}
