package nodejs

import (
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitNodeLogic(proj ir.IRProject) []toolchain.File {
	l := layoutFor(proj)
	files := []toolchain.File{
		{Path: l.logicErrorsPath(), Content: emitLogicErrors()},
		{Path: l.rolesPath(), Content: emitLogicRoles(proj)},
	}

	for _, act := range proj.ServerActions {
		actPath := l.logicActionPath(proj, act)
		files = append(files, toolchain.File{
			Path:    actPath,
			Content: emitServerAction(proj, actPath, act),
		})
	}
	return files
}

func emitLogicErrors() string {
	return ir.GeneratedHeader + `export class DomainError extends Error {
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

func emitLogicRoles(proj ir.IRProject) string {
	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	if len(proj.Roles) == 0 {
		b.WriteString("export const ROLES = [] as const;\n")
		b.WriteString("export type RoleName = string;\n")
		return b.String()
	}
	b.WriteString("export const ROLES = [\n")
	for _, r := range proj.Roles {
		b.WriteString(fmt.Sprintf("  %q,\n", r))
	}
	b.WriteString("] as const;\n\nexport type RoleName = (typeof ROLES)[number];\n")
	return b.String()
}
