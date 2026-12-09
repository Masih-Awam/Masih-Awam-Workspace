package nodejs

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func nestDefaultStatus(method string) int {
	if strings.EqualFold(method, "POST") {
		return 201
	}
	return 200
}

func nestNeedsHttpCode(proj ir.IRProject, h ir.IRHandler, op ir.IRHandlerOp) (int, bool) {
	status := operationSuccessStatus(proj, h, op)
	return status, status != nestDefaultStatus(op.Method)
}

func emitNestJSHandlers(proj ir.IRProject) string {
	actionFns := collectHandlerActionImports(proj)
	nestImports := map[string]bool{
		"Controller": true,
		"Get":        true,
		"Header":     true,
		"Module":     true,
	}
	if len(proj.Workflows) > 0 {
		nestImports["Body"] = true
		nestImports["Param"] = true
		nestImports["Post"] = true
		nestImports["Query"] = true
	}
	if len(actionFns) > 0 {
		nestImports["Body"] = true
		nestImports["Headers"] = true
		nestImports["Param"] = true
		nestImports["Query"] = true
		for _, h := range proj.Handlers {
			for _, op := range h.Ops {
				if _, ok := proj.FindServerAction(op.ActionID); ok {
					switch strings.ToLower(op.Method) {
					case "post":
						nestImports["Post"] = true
					case "put":
						nestImports["Put"] = true
					case "patch":
						nestImports["Patch"] = true
					case "delete":
						nestImports["Delete"] = true
					default:
						nestImports["Get"] = true
					}
					if _, needs := nestNeedsHttpCode(proj, h, op); needs {
						nestImports["HttpCode"] = true
					}
				}
			}
		}
	}
	sortedNest := make([]string, 0, len(nestImports))
	for k := range nestImports {
		sortedNest = append(sortedNest, k)
	}
	sort.Strings(sortedNest)

	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	b.WriteString(fmt.Sprintf("import { %s } from \"@nestjs/common\";\n", strings.Join(sortedNest, ", ")))
	b.WriteString(infraHandlerImportLine(proj))
	if len(actionFns) > 0 {
		b.WriteString(emitHandlerDomainImports(proj))
	}
	b.WriteString(workflowImportBlock(proj))
	b.WriteString("\n@Controller()\nexport class AppController {\n")
	if len(actionFns) > 0 {
		b.WriteString("  private readonly db = new InMemoryDatabase();\n")
	}
	if len(proj.Workflows) > 0 {
		b.WriteString("  private readonly workflowEngine = new WorkflowEngine(new InMemoryWorkflowQueue());\n\n")
	}
	b.WriteString(`  @Get("healthz")
  healthz() {
    return { ok: true, service: ` + fmt.Sprintf("%q", proj.Slug) + ` };
  }

  @Get("openapi.json")
  openapi() {
    return OPENAPI_SPEC;
  }

  @Get("docs")
  @Header("Content-Type", "text/html; charset=utf-8")
  @Header("Content-Security-Policy", DOCS_CSP)
  docs() {
    return renderScalarDocsHtml(` + fmt.Sprintf("%q", proj.Name) + `);
  }
`)
	wfCtx := ""
	if len(proj.Workflows) > 0 {
		wfCtx = ", workflowEngine: this.workflowEngine"
	}
	opIdx := 0
	for _, h := range proj.Handlers {
		authFn := ""
		if h.AuthActionID != "" {
			if authSA, ok := proj.FindServerAction(h.AuthActionID); ok {
				authFn = ir.ToCamel(authSA.Name)
			}
		}
		for _, op := range h.Ops {
			sa, ok := proj.FindServerAction(op.ActionID)
			if !ok {
				continue
			}
			opIdx++
			dec := "Get"
			switch strings.ToLower(op.Method) {
			case "post":
				dec = "Post"
			case "put":
				dec = "Put"
			case "patch":
				dec = "Patch"
			case "delete":
				dec = "Delete"
			}
			routePath := strings.TrimPrefix(expressStylePath(normalizeHandlerPath(h.BasePath, op.Path)), "/")
			fn := ir.ToCamel(sa.Name)
			methodName := fmt.Sprintf("handle%s%d", ir.ToPascal(op.Name), opIdx)
			authParam := ""
			authStep := ""
			if authFn != "" && !op.AllowAnonymous {
				authParam = ",\n    @Headers(\"authorization\") authHeader?: string"
				authStep = fmt.Sprintf(`    const token = typeof authHeader === "string" && authHeader.startsWith("Bearer ") ? authHeader.slice(7).trim() : "";
    await %s({ request: { token } } as Parameters<typeof %s>[0], { db: this.db, roles%s });
`, authFn, authFn, wfCtx)
			}
			httpCodeAttr := ""
			if status, needs := nestNeedsHttpCode(proj, h, op); needs {
				httpCodeAttr = fmt.Sprintf("\n  @HttpCode(%d)", status)
			}
			b.WriteString(fmt.Sprintf(`
  @%s(%q)%s
  async %s(
    @Param() params: Record<string, unknown>,
    @Query() query: Record<string, unknown>,
    @Body() body: Record<string, unknown>,
    @Headers("x-roles") rolesHeader?: string%s,
  ) {
    const roles = typeof rolesHeader === "string" ? rolesHeader.split(",").map((s) => s.trim()).filter(Boolean) : [];
%s    const payload = { ...params, ...query, ...(body ?? {}) };
    return %s(payload as Parameters<typeof %s>[0], { db: this.db, roles%s });
  }
`, dec, routePath, httpCodeAttr, methodName, authParam, authStep, fn, fn, wfCtx))
		}
	}
	if len(proj.Workflows) > 0 {
		b.WriteString(`
  @Post("api/workflows/:name/start")
  async startWorkflow(@Param("name") name: string, @Body() body: Record<string, unknown>) {
    return this.workflowEngine.startRun(name, body ?? {});
  }

  @Get("api/workflows/tasks")
  async listTasks(@Query("role") role?: string) {
    return { tasks: await this.workflowEngine.listTasks(role) };
  }

  @Post("api/workflows/tasks/:taskId/decide")
  async decideTask(
    @Param("taskId") taskId: string,
    @Body() body: { decision?: "approved" | "rejected"; actor?: string },
  ) {
    const decision = body?.decision === "rejected" ? "rejected" : "approved";
    const task = await this.workflowEngine.decideTask(taskId, decision, body?.actor);
    if (!task) {
      throw new NotFoundError("Workflow task was not found.", "task_not_found");
    }
    return task;
  }

  @Post("api/workflows/events/:eventName")
  async triggerEvent(@Param("eventName") eventName: string, @Body() body: Record<string, unknown>) {
    return this.workflowEngine.triggerEvent(eventName, body ?? {});
  }
`)
	}
	b.WriteString(`}

@Module({
  controllers: [AppController],
})
export class AppModule {}
`)
	return b.String()
}

func emitNestJSServer() string {
	return ir.GeneratedHeader + `import "reflect-metadata";
import { type ArgumentsHost, Catch, type ExceptionFilter, HttpException } from "@nestjs/common";
import { NestFactory } from "@nestjs/core";
import { AppModule } from "./handlers/index.js";
import {
  OWASP_SECURITY_HEADERS,
  createRequestContext,
  logger,
  runWithRequestContext,
  toProblemDetails,
} from "./infra/index.js";

interface HttpRequestLike {
  url?: string;
  originalUrl?: string;
  headers: Record<string, string | string[] | undefined>;
}

interface HttpResponseLike {
  setHeader(name: string, value: string): void;
  status(code: number): HttpResponseLike;
  json(body: unknown): void;
}

@Catch()
class ProblemExceptionFilter implements ExceptionFilter {
  catch(exception: unknown, host: ArgumentsHost): void {
    const ctx = host.switchToHttp();
    const req = ctx.getRequest<HttpRequestLike>();
    const res = ctx.getResponse<HttpResponseLike>();
    const instance = req.originalUrl ?? req.url ?? "/";
    const normalized =
      exception instanceof HttpException
        ? { statusCode: exception.getStatus(), message: exception.message }
        : exception;
    const problem = toProblemDetails(normalized, instance);
    if (problem.status >= 500) {
      logger.error("unhandled request error", {
        status: problem.status,
        path: instance,
        err: exception instanceof Error ? exception.message : String(exception),
      });
    }
    for (const [key, value] of Object.entries(problem.headers)) {
      res.setHeader(key, value);
    }
    res.status(problem.status).json(problem.body);
  }
}

export async function buildApp() {
  const app = await NestFactory.create(AppModule, { logger: false });
  app.use((req: HttpRequestLike, res: HttpResponseLike, next: () => void) => {
    const reqCtx = createRequestContext(req.headers);
    res.setHeader("traceparent", reqCtx.traceparent);
    res.setHeader("X-Request-Id", reqCtx.requestId);
    for (const [key, value] of Object.entries(OWASP_SECURITY_HEADERS)) {
      res.setHeader(key, value);
    }
    runWithRequestContext(reqCtx, () => next());
  });
  app.useGlobalFilters(new ProblemExceptionFilter());
  return app;
}

if (process.env.NODE_ENV !== "test") {
  const port = Number(process.env.PORT ?? 3000);
  void buildApp().then((app) => app.listen(port));
}
`
}

func emitHapiHandlers(proj ir.IRProject) string {
	actionFns := collectHandlerActionImports(proj)
	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	b.WriteString(`import type { Server } from "@hapi/hapi";
`)
	b.WriteString(infraHandlerImportLine(proj))
	if len(actionFns) > 0 {
		b.WriteString(emitHandlerDomainImports(proj))
	}
	b.WriteString(workflowImportBlock(proj))
	b.WriteString("\nexport function registerHapiRoutes(server: Server): void {\n")
	if len(actionFns) > 0 {
		b.WriteString("  const db = new InMemoryDatabase();\n")
	}
	if len(proj.Workflows) > 0 {
		b.WriteString("  const workflowEngine = new WorkflowEngine(new InMemoryWorkflowQueue());\n")
	}
	b.WriteString(`
  server.route({
    method: "GET",
    path: "/healthz",
    handler: () => ({ ok: true, service: ` + fmt.Sprintf("%q", proj.Slug) + ` }),
  });

  server.route({
    method: "GET",
    path: "/openapi.json",
    handler: () => OPENAPI_SPEC,
  });

  server.route({
    method: "GET",
    path: "/docs",
    handler: (_request, h) =>
      h
        .response(renderScalarDocsHtml(` + fmt.Sprintf("%q", proj.Name) + `))
        .type("text/html; charset=utf-8")
        .header("Content-Security-Policy", DOCS_CSP),
  });
`)
	wfCtx := ""
	if len(proj.Workflows) > 0 {
		wfCtx = ", workflowEngine"
	}
	for _, h := range proj.Handlers {
		authFn := ""
		if h.AuthActionID != "" {
			if authSA, ok := proj.FindServerAction(h.AuthActionID); ok {
				authFn = ir.ToCamel(authSA.Name)
			}
		}
		for _, op := range h.Ops {
			method := strings.ToUpper(op.Method)
			if method == "" {
				method = "GET"
			}
			fullPath := normalizeHandlerPath(h.BasePath, op.Path)
			if sa, ok := proj.FindServerAction(op.ActionID); ok {
				fn := ir.ToCamel(sa.Name)
				authStep := ""
				if authFn != "" && !op.AllowAnonymous {
					authStep = fmt.Sprintf(`      const authHeader = request.headers.authorization ?? "";
      const token = typeof authHeader === "string" && authHeader.startsWith("Bearer ") ? authHeader.slice(7).trim() : "";
      await %s({ request: { token } } as Parameters<typeof %s>[0], { db, roles%s });
`, authFn, authFn, wfCtx)
				}
				successStatus := operationSuccessStatus(proj, h, op)
				if successStatus == 204 {
					b.WriteString(fmt.Sprintf(`
  server.route({
    method: %q,
    path: %q,
    handler: async (request, h) => {
      const rolesHeader = request.headers["x-roles"];
      const roles = typeof rolesHeader === "string" ? rolesHeader.split(",").map((s) => s.trim()).filter(Boolean) : [];
%s      const payload = { ...request.params, ...request.query, ...((request.payload as Record<string, unknown>) ?? {}) };
      await %s(payload as Parameters<typeof %s>[0], { db, roles%s });
      return h.response().code(204);
    },
  });
`, method, fullPath, authStep, fn, fn, wfCtx))
				} else if successStatus != 200 {
					b.WriteString(fmt.Sprintf(`
  server.route({
    method: %q,
    path: %q,
    handler: async (request, h) => {
      const rolesHeader = request.headers["x-roles"];
      const roles = typeof rolesHeader === "string" ? rolesHeader.split(",").map((s) => s.trim()).filter(Boolean) : [];
%s      const payload = { ...request.params, ...request.query, ...((request.payload as Record<string, unknown>) ?? {}) };
      const result = await %s(payload as Parameters<typeof %s>[0], { db, roles%s });
      return h.response(result).code(%d);
    },
  });
`, method, fullPath, authStep, fn, fn, wfCtx, successStatus))
				} else {
					b.WriteString(fmt.Sprintf(`
  server.route({
    method: %q,
    path: %q,
    handler: async (request) => {
      const rolesHeader = request.headers["x-roles"];
      const roles = typeof rolesHeader === "string" ? rolesHeader.split(",").map((s) => s.trim()).filter(Boolean) : [];
%s      const payload = { ...request.params, ...request.query, ...((request.payload as Record<string, unknown>) ?? {}) };
      return %s(payload as Parameters<typeof %s>[0], { db, roles%s });
    },
  });
`, method, fullPath, authStep, fn, fn, wfCtx))
				}
			} else {
				authStep := ""
				if authFn != "" && !op.AllowAnonymous {
					authStep = fmt.Sprintf(`      const authHeader = request.headers.authorization ?? "";
      const token = typeof authHeader === "string" && authHeader.startsWith("Bearer ") ? authHeader.slice(7).trim() : "";
      const rolesHeader = request.headers["x-roles"];
      const roles = typeof rolesHeader === "string" ? rolesHeader.split(",").map((s) => s.trim()).filter(Boolean) : [];
      await %s({ request: { token } } as Parameters<typeof %s>[0], { db, roles%s });
`, authFn, authFn, wfCtx)
				}
				b.WriteString(fmt.Sprintf(`
  server.route({
    method: %q,
    path: %q,
    handler: async (request) => {
%s      return {
        ok: true,
        operation: %q,
        params: request.params,
      };
    },
  });
`, method, fullPath, authStep, op.Name))
			}
		}
	}
	if len(proj.Workflows) > 0 {
		b.WriteString(`
  server.route({
    method: "POST",
    path: "/api/workflows/{name}/start",
    handler: async (request, h) => {
      const run = await workflowEngine.startRun(
        String(request.params.name ?? ""),
        (request.payload as Record<string, unknown>) ?? {},
      );
      return h.response(run).code(201);
    },
  });

  server.route({
    method: "GET",
    path: "/api/workflows/tasks",
    handler: async (request) => {
      const role = typeof request.query.role === "string" ? request.query.role : undefined;
      return { tasks: await workflowEngine.listTasks(role) };
    },
  });

  server.route({
    method: "POST",
    path: "/api/workflows/tasks/{taskId}/decide",
    handler: async (request) => {
      const body = (request.payload as { decision?: "approved" | "rejected"; actor?: string }) ?? {};
      const decision = body.decision === "rejected" ? "rejected" : "approved";
      const task = await workflowEngine.decideTask(String(request.params.taskId ?? ""), decision, body.actor);
      if (!task) {
        throw new NotFoundError("Workflow task was not found.", "task_not_found");
      }
      return task;
    },
  });

  server.route({
    method: "POST",
    path: "/api/workflows/events/{eventName}",
    handler: async (request) =>
      workflowEngine.triggerEvent(
        String(request.params.eventName ?? ""),
        (request.payload as Record<string, unknown>) ?? {},
      ),
  });
`)
	}
	b.WriteString("}\n")
	return b.String()
}

func emitHapiServer() string {
	return ir.GeneratedHeader + `import Hapi from "@hapi/hapi";
import { registerHapiRoutes } from "./handlers/index.js";
import {
  OWASP_SECURITY_HEADERS,
  createRequestContext,
  logger,
  requestContextStorage,
  toProblemDetails,
} from "./infra/index.js";

export function buildApp() {
  const server = Hapi.server({
    port: Number(process.env.PORT ?? 3000),
    host: "0.0.0.0",
  });

  server.ext("onRequest", (request, h) => {
    const ctx = createRequestContext(request.headers as Record<string, string | string[] | undefined>);
    requestContextStorage.enterWith(ctx);
    const appState = request.app as Record<string, unknown>;
    appState.traceparent = ctx.traceparent;
    appState.requestId = ctx.requestId;
    return h.continue;
  });

  server.ext("onPreResponse", (request, h) => {
    const appState = request.app as Record<string, unknown>;
    const traceparent = typeof appState.traceparent === "string" ? appState.traceparent : "";
    const requestId = typeof appState.requestId === "string" ? appState.requestId : "";
    const res = request.response;

    if (res instanceof Error) {
      const boomOutput = (res as { output?: { statusCode?: number } }).output;
      const errInput =
        typeof boomOutput?.statusCode === "number"
          ? { statusCode: boomOutput.statusCode, message: res.message }
          : res;
      const problem = toProblemDetails(errInput, request.path);
      if (problem.status >= 500) {
        logger.error("unhandled request error", {
          status: problem.status,
          path: request.path,
          err: res.message,
        });
      }
      const reply = h.response(problem.body).code(problem.status);
      for (const [key, value] of Object.entries(OWASP_SECURITY_HEADERS)) {
        reply.header(key, value);
      }
      for (const [key, value] of Object.entries(problem.headers)) {
        reply.header(key, value);
      }
      if (traceparent) {
        reply.header("traceparent", traceparent);
      }
      if (requestId) {
        reply.header("X-Request-Id", requestId);
      }
      return reply;
    }

    for (const [key, value] of Object.entries(OWASP_SECURITY_HEADERS)) {
      if (key === "Content-Security-Policy" && request.path === "/docs") {
        continue;
      }
      res.header(key, value);
    }
    if (traceparent) {
      res.header("traceparent", traceparent);
    }
    if (requestId) {
      res.header("X-Request-Id", requestId);
    }
    return h.continue;
  });

  registerHapiRoutes(server);
  return server;
}

if (process.env.NODE_ENV !== "test") {
  void buildApp().start();
}
`
}
