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

	logicIndex := generatedHeader + `export { DomainError, DomainForbiddenError, DomainNotFoundError, toDomainError } from "./errors.js";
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
  public readonly cause?: unknown;
  public readonly errors?: { pointer: string; detail: string; code?: string }[];

  constructor(
    code: string,
    message: string,
    statusCode = 400,
    cause?: unknown,
    errors?: { pointer: string; detail: string; code?: string }[],
  ) {
    super(message);
    this.name = "DomainError";
    this.code = code;
    this.statusCode = statusCode;
    this.cause = cause;
    this.errors = errors;
  }
}

export function toDomainError(err: unknown, code = "DOMAIN_ERROR", statusCode = 500): DomainError {
  if (err instanceof DomainError) {
    return err;
  }
  const message = err instanceof Error ? err.message : String(err);
  return new DomainError(code, message, statusCode, err);
}

export class DomainNotFoundError extends DomainError {
  constructor(entity: string, id: string | number) {
    super("NOT_FOUND", ` + "`${entity} (${String(id)}) not found`" + `, 404);
  }
}

export class DomainForbiddenError extends DomainError {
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
