package nodejs

import (
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitNodeHandlers(proj ir.IRProject) []toolchain.File {
	files := emitHandlerTimers(proj)
	switch proj.FrameworkID {
	case "fastify":
		return append(files,
			toolchain.File{Path: "src/handlers/index.ts", Content: emitFastifyHandlers(proj)},
			toolchain.File{Path: "src/server.ts", Content: emitFastifyServer()},
		)
	case "nestjs":
		return append(files,
			toolchain.File{Path: "src/handlers/index.ts", Content: emitNestJSHandlers(proj)},
			toolchain.File{Path: "src/server.ts", Content: emitNestJSServer()},
		)
	case "hapi":
		return append(files,
			toolchain.File{Path: "src/handlers/index.ts", Content: emitHapiHandlers(proj)},
			toolchain.File{Path: "src/server.ts", Content: emitHapiServer()},
		)
	default:
		return append(files,
			toolchain.File{Path: "src/handlers/index.ts", Content: emitExpressHandlers(proj)},
			toolchain.File{Path: "src/server.ts", Content: emitExpressServer()},
		)
	}
}

func emitHandlerTimers(proj ir.IRProject) []toolchain.File {
	if len(proj.Timers) == 0 {
		return []toolchain.File{
			{Path: "src/handlers/timers/index.ts", Content: ir.GeneratedHeader + "export {};\n"},
		}
	}
	var files []toolchain.File
	var idx strings.Builder
	idx.WriteString(ir.GeneratedHeader)
	idx.WriteString("export interface TimerDefinition {\n  name: string;\n  schedule: string;\n  cron: string;\n}\n\n")
	var names []string
	for _, t := range proj.Timers {
		tPath := ir.JoinFilePath("src/handlers/timers", proj.FolderPath(t.FolderID), ir.ToKebab(t.Name)+".timer.ts")
		vName := ir.ToCamel(t.Name) + "Timer"
		names = append(names, vName)
		files = append(files, toolchain.File{
			Path: tPath,
			Content: ir.GeneratedHeader + fmt.Sprintf("export const %s = {\n  name: %q,\n  schedule: %q,\n  cron: %q,\n} as const;\n",
				vName, t.Name, t.Schedule, t.Cron),
		})
		rel := ir.RelativeImport("src/handlers/timers/index.ts", strings.TrimSuffix(tPath, ".ts")+".js")
		idx.WriteString(fmt.Sprintf("import { %s } from %q;\n", vName, rel))
	}
	idx.WriteString(fmt.Sprintf("\nexport const TIMERS: readonly TimerDefinition[] = [%s];\n", strings.Join(names, ", ")))
	files = append(files, toolchain.File{Path: "src/handlers/timers/index.ts", Content: idx.String()})
	return files
}

func expressStylePath(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		if p[i] == '{' {
			end := strings.IndexByte(p[i:], '}')
			if end > 1 {
				b.WriteByte(':')
				b.WriteString(p[i+1 : i+end])
				i += end
				continue
			}
		}
		b.WriteByte(p[i])
	}
	return b.String()
}

func normalizeHandlerPath(base, opPath string) string {
	p := strings.TrimSpace(base)
	sub := strings.TrimSpace(opPath)
	if !strings.HasPrefix(p, "/") && p != "" {
		p = "/" + p
	}
	if sub != "" && !strings.HasPrefix(sub, "/") {
		sub = "/" + sub
	}
	full := strings.TrimRight(p, "/") + sub
	if full == "" {
		return "/api"
	}
	return full
}

func workflowImportBlock(proj ir.IRProject) string {
	if len(proj.Workflows) == 0 {
		return ""
	}
	l := layoutFor(proj)
	rel := ir.RelativeImport("src/handlers/index.ts", l.jsPath(l.workflowEnginePath()))
	return fmt.Sprintf("import { InMemoryWorkflowQueue, WorkflowEngine } from %q;\n", rel)
}

func emitHandlerDomainImports(proj ir.IRProject) string {
	l := layoutFor(proj)
	byPath := map[string]map[string]bool{}
	addAction := func(sa ir.IRFlow) {
		jsPath := l.jsPath(l.logicActionPath(proj, sa))
		if byPath[jsPath] == nil {
			byPath[jsPath] = map[string]bool{}
		}
		byPath[jsPath][ir.ToCamel(sa.Name)] = true
	}
	for _, h := range proj.Handlers {
		hasProtectedOp := false
		for _, op := range h.Ops {
			if sa, ok := proj.FindServerAction(op.ActionID); ok {
				addAction(sa)
				if !op.AllowAnonymous {
					hasProtectedOp = true
				}
			}
		}
		if hasProtectedOp && h.AuthActionID != "" {
			if authSA, ok := proj.FindServerAction(h.AuthActionID); ok {
				addAction(authSA)
			}
		}
	}
	if len(byPath) == 0 {
		return ""
	}
	paths := make([]string, 0, len(byPath))
	for p := range byPath {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b strings.Builder
	for _, p := range paths {
		syms := make([]string, 0, len(byPath[p]))
		for s := range byPath[p] {
			syms = append(syms, s)
		}
		sort.Strings(syms)
		rel := ir.RelativeImport("src/handlers/index.ts", p)
		b.WriteString(fmt.Sprintf("import { %s } from %q;\n", strings.Join(syms, ", "), rel))
	}
	dbRel := ir.RelativeImport("src/handlers/index.ts", l.jsPath(l.dbPath()))
	b.WriteString(fmt.Sprintf("import { InMemoryDatabase } from %q;\n", dbRel))
	return b.String()
}

func infraHandlerImportLine(proj ir.IRProject) string {
	if len(proj.Workflows) > 0 {
		return "import { DOCS_CSP, NotFoundError, OPENAPI_SPEC, renderScalarDocsHtml } from \"../infra/index.js\";\n"
	}
	return "import { DOCS_CSP, OPENAPI_SPEC, renderScalarDocsHtml } from \"../infra/index.js\";\n"
}

func operationSuccessStatus(proj ir.IRProject, h ir.IRHandler, op ir.IRHandlerOp) int {
	return analyzeOperationContract(proj, h, op).successStatus
}

func collectHandlerActionImports(proj ir.IRProject) []string {
	seen := map[string]bool{}
	for _, h := range proj.Handlers {
		hasProtectedOp := false
		for _, op := range h.Ops {
			if sa, ok := proj.FindServerAction(op.ActionID); ok {
				seen[ir.ToCamel(sa.Name)] = true
				if !op.AllowAnonymous {
					hasProtectedOp = true
				}
			}
		}
		if hasProtectedOp && h.AuthActionID != "" {
			if authSA, ok := proj.FindServerAction(h.AuthActionID); ok {
				seen[ir.ToCamel(authSA.Name)] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for fn := range seen {
		out = append(out, fn)
	}
	sort.Strings(out)
	return out
}

func emitExpressHandlers(proj ir.IRProject) string {
	actionFns := collectHandlerActionImports(proj)
	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	if len(actionFns) > 0 {
		b.WriteString(`import { type NextFunction, type Request, type Response, Router } from "express";
`)
		b.WriteString(emitHandlerDomainImports(proj))
	} else if len(proj.Workflows) > 0 {
		b.WriteString(`import { type NextFunction, type Request, type Response, Router } from "express";
`)
	} else {
		b.WriteString(`import { Router, type Request, type Response } from "express";
`)
	}
	b.WriteString(infraHandlerImportLine(proj))
	b.WriteString(workflowImportBlock(proj))
	b.WriteString("\nexport function createApiRouter(): Router {\n  const router = Router();\n")
	if len(actionFns) > 0 {
		b.WriteString("  const db = new InMemoryDatabase();\n")
	}
	if len(proj.Workflows) > 0 {
		b.WriteString("  const workflowEngine = new WorkflowEngine(new InMemoryWorkflowQueue());\n")
	}
	b.WriteString(`
  router.get("/healthz", (_req: Request, res: Response) => {
    res.json({ ok: true, service: ` + fmt.Sprintf("%q", proj.Slug) + ` });
  });

  router.get("/openapi.json", (_req: Request, res: Response) => {
    res.json(OPENAPI_SPEC);
  });

  router.get("/docs", (_req: Request, res: Response) => {
    res.setHeader("Content-Security-Policy", DOCS_CSP);
    res.type("text/html; charset=utf-8").send(renderScalarDocsHtml(` + fmt.Sprintf("%q", proj.Name) + `));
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
			method := strings.ToLower(op.Method)
			switch method {
			case "get", "post", "put", "patch", "delete":
			default:
				method = "get"
			}
			fullPath := expressStylePath(normalizeHandlerPath(h.BasePath, op.Path))
			if sa, ok := proj.FindServerAction(op.ActionID); ok {
				fn := ir.ToCamel(sa.Name)
				authStep := ""
				if authFn != "" && !op.AllowAnonymous {
					authStep = fmt.Sprintf(`      const authHeader = req.headers.authorization ?? "";
      const token = typeof authHeader === "string" && authHeader.startsWith("Bearer ") ? authHeader.slice(7).trim() : "";
      await %s({ request: { token } } as Parameters<typeof %s>[0], { db, roles%s });
`, authFn, authFn, wfCtx)
				}
				successStatus := operationSuccessStatus(proj, h, op)
				sendResult := "res.json(result);"
				if successStatus == 204 {
					sendResult = fmt.Sprintf(`await %s(payload as Parameters<typeof %s>[0], { db, roles%s });
      res.status(204).end();`, fn, fn, wfCtx)
				} else if successStatus != 200 {
					sendResult = fmt.Sprintf(`const result = await %s(payload as Parameters<typeof %s>[0], { db, roles%s });
      res.status(%d).json(result);`, fn, fn, wfCtx, successStatus)
				} else {
					sendResult = fmt.Sprintf(`const result = await %s(payload as Parameters<typeof %s>[0], { db, roles%s });
      res.json(result);`, fn, fn, wfCtx)
				}
				b.WriteString(fmt.Sprintf(`
  router.%s(%q, async (req: Request, res: Response, next: NextFunction) => {
    try {
      const rolesHeader = req.headers["x-roles"];
      const roles = typeof rolesHeader === "string" ? rolesHeader.split(",").map((s) => s.trim()).filter(Boolean) : [];
%s      const payload = { ...req.params, ...(req.query as Record<string, unknown>), ...((req.body as Record<string, unknown>) ?? {}) };
      %s
    } catch (err) {
      next(err);
    }
  });
`, method, fullPath, authStep, sendResult))
			} else {
				b.WriteString(fmt.Sprintf(`
  router.%s(%q, async (req: Request, res: Response) => {
    res.json({ ok: true, operation: %q, params: req.params });
  });
`, method, fullPath, op.Name))
			}
		}
	}
	if len(proj.Workflows) > 0 {
		b.WriteString(`
  router.post("/api/workflows/:name/start", async (req: Request, res: Response) => {
    const name = String(req.params.name ?? "");
    const run = await workflowEngine.startRun(name, (req.body as Record<string, unknown>) ?? {});
    res.status(201).json(run);
  });

  router.get("/api/workflows/tasks", async (req: Request, res: Response) => {
    const role = typeof req.query.role === "string" ? req.query.role : undefined;
    const tasks = await workflowEngine.listTasks(role);
    res.json({ tasks });
  });

  router.post("/api/workflows/tasks/:taskId/decide", async (req: Request, res: Response, next: NextFunction) => {
    try {
      const body = (req.body as { decision?: "approved" | "rejected"; actor?: string }) ?? {};
      const decision = body.decision === "rejected" ? "rejected" : "approved";
      const task = await workflowEngine.decideTask(String(req.params.taskId ?? ""), decision, body.actor);
      if (!task) {
        throw new NotFoundError("Workflow task was not found.", "task_not_found");
      }
      res.json(task);
    } catch (err) {
      next(err);
    }
  });

  router.post("/api/workflows/events/:eventName", async (req: Request, res: Response) => {
    const result = await workflowEngine.triggerEvent(String(req.params.eventName ?? ""), (req.body as Record<string, unknown>) ?? {});
    res.json(result);
  });
`)
	}
	b.WriteString("\n  return router;\n}\n")
	return b.String()
}

func emitExpressServer() string {
	return ir.GeneratedHeader + `import express, { type NextFunction, type Request, type Response } from "express";
import { createApiRouter } from "./handlers/index.js";
import {
  NotFoundError,
  OWASP_SECURITY_HEADERS,
  createRequestContext,
  logger,
  runWithRequestContext,
  toProblemDetails,
} from "./infra/index.js";

export function buildApp() {
  const app = express();
  app.disable("x-powered-by");
  app.use(express.json({ limit: "1mb" }));

  app.use((req: Request, res: Response, next: NextFunction) => {
    const ctx = createRequestContext(req.headers);
    res.setHeader("traceparent", ctx.traceparent);
    res.setHeader("X-Request-Id", ctx.requestId);
    for (const [key, value] of Object.entries(OWASP_SECURITY_HEADERS)) {
      res.setHeader(key, value);
    }
    runWithRequestContext(ctx, () => next());
  });

  app.use(createApiRouter());

  app.use((req: Request, res: Response) => {
    const problem = toProblemDetails(new NotFoundError(), req.originalUrl);
    res.status(problem.status).set(problem.headers).json(problem.body);
  });

  app.use((err: unknown, req: Request, res: Response, _next: NextFunction) => {
    const problem = toProblemDetails(err, req.originalUrl);
    if (problem.status >= 500) {
      logger.error("unhandled request error", {
        status: problem.status,
        path: req.originalUrl,
        err: err instanceof Error ? err.message : String(err),
      });
    }
    res.status(problem.status).set(problem.headers).json(problem.body);
  });

  return app;
}

if (process.env.NODE_ENV !== "test") {
  const port = Number(process.env.PORT ?? 3000);
  buildApp().listen(port, () => {
    logger.info("Express server listening", { port });
  });
}
`
}

func emitFastifyHandlers(proj ir.IRProject) string {
	actionFns := collectHandlerActionImports(proj)
	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	b.WriteString(`import type { FastifyInstance } from "fastify";
`)
	b.WriteString(infraHandlerImportLine(proj))
	if len(actionFns) > 0 {
		b.WriteString(emitHandlerDomainImports(proj))
	}
	b.WriteString(workflowImportBlock(proj))
	b.WriteString("\nexport async function registerRoutes(app: FastifyInstance): Promise<void> {\n")
	if len(actionFns) > 0 {
		b.WriteString("  const db = new InMemoryDatabase();\n")
	}
	if len(proj.Workflows) > 0 {
		b.WriteString("  const workflowEngine = new WorkflowEngine(new InMemoryWorkflowQueue());\n")
	}
	b.WriteString(`
  app.get("/healthz", async () => ({ ok: true, service: ` + fmt.Sprintf("%q", proj.Slug) + ` }));

  app.get("/openapi.json", async () => OPENAPI_SPEC);

  app.get("/docs", async (_req, reply) => {
    reply.header("Content-Security-Policy", DOCS_CSP);
    return reply.type("text/html; charset=utf-8").send(renderScalarDocsHtml(` + fmt.Sprintf("%q", proj.Name) + `));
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
			method := strings.ToLower(op.Method)
			switch method {
			case "get", "post", "put", "patch", "delete":
			default:
				method = "get"
			}
			fullPath := expressStylePath(normalizeHandlerPath(h.BasePath, op.Path))
			if sa, ok := proj.FindServerAction(op.ActionID); ok {
				fn := ir.ToCamel(sa.Name)
				authStep := ""
				if authFn != "" && !op.AllowAnonymous {
					authStep = fmt.Sprintf(`    const authHeader = req.headers.authorization ?? "";
    const token = typeof authHeader === "string" && authHeader.startsWith("Bearer ") ? authHeader.slice(7).trim() : "";
    await %s({ request: { token } } as Parameters<typeof %s>[0], { db, roles%s });
`, authFn, authFn, wfCtx)
				}
				successStatus := operationSuccessStatus(proj, h, op)
				if successStatus == 204 {
					b.WriteString(fmt.Sprintf(`
  app.%s(%q, async (req, reply) => {
    const rolesHeader = req.headers["x-roles"];
    const roles = typeof rolesHeader === "string" ? rolesHeader.split(",").map((s) => s.trim()).filter(Boolean) : [];
%s    const payload = { ...(req.params as Record<string, unknown>), ...(req.query as Record<string, unknown>), ...((req.body as Record<string, unknown>) ?? {}) };
    await %s(payload as Parameters<typeof %s>[0], { db, roles%s });
    return reply.code(204).send();
  });
`, method, fullPath, authStep, fn, fn, wfCtx))
				} else if successStatus != 200 {
					b.WriteString(fmt.Sprintf(`
  app.%s(%q, async (req, reply) => {
    const rolesHeader = req.headers["x-roles"];
    const roles = typeof rolesHeader === "string" ? rolesHeader.split(",").map((s) => s.trim()).filter(Boolean) : [];
%s    const payload = { ...(req.params as Record<string, unknown>), ...(req.query as Record<string, unknown>), ...((req.body as Record<string, unknown>) ?? {}) };
    const result = await %s(payload as Parameters<typeof %s>[0], { db, roles%s });
    return reply.code(%d).send(result);
  });
`, method, fullPath, authStep, fn, fn, wfCtx, successStatus))
				} else {
					b.WriteString(fmt.Sprintf(`
  app.%s(%q, async (req) => {
    const rolesHeader = req.headers["x-roles"];
    const roles = typeof rolesHeader === "string" ? rolesHeader.split(",").map((s) => s.trim()).filter(Boolean) : [];
%s    const payload = { ...(req.params as Record<string, unknown>), ...(req.query as Record<string, unknown>), ...((req.body as Record<string, unknown>) ?? {}) };
    return %s(payload as Parameters<typeof %s>[0], { db, roles%s });
  });
`, method, fullPath, authStep, fn, fn, wfCtx))
				}
			} else {
				b.WriteString(fmt.Sprintf(`
  app.%s(%q, async (req) => ({
    ok: true,
    operation: %q,
    params: req.params,
  }));
`, method, fullPath, op.Name))
			}
		}
	}
	if len(proj.Workflows) > 0 {
		b.WriteString(`
  app.post("/api/workflows/:name/start", async (req, reply) => {
    const params = req.params as { name: string };
    const run = await workflowEngine.startRun(params.name, (req.body as Record<string, unknown>) ?? {});
    return reply.code(201).send(run);
  });

  app.get("/api/workflows/tasks", async (req) => {
    const query = req.query as { role?: string };
    return { tasks: await workflowEngine.listTasks(query.role) };
  });

  app.post("/api/workflows/tasks/:taskId/decide", async (req) => {
    const params = req.params as { taskId: string };
    const body = (req.body as { decision?: "approved" | "rejected"; actor?: string }) ?? {};
    const decision = body.decision === "rejected" ? "rejected" : "approved";
    const task = await workflowEngine.decideTask(params.taskId, decision, body.actor);
    if (!task) {
      throw new NotFoundError("Workflow task was not found.", "task_not_found");
    }
    return task;
  });

  app.post("/api/workflows/events/:eventName", async (req) => {
    const params = req.params as { eventName: string };
    return workflowEngine.triggerEvent(params.eventName, (req.body as Record<string, unknown>) ?? {});
  });
`)
	}
	b.WriteString("}\n")
	return b.String()
}

func emitFastifyServer() string {
	return ir.GeneratedHeader + `import Fastify from "fastify";
import { registerRoutes } from "./handlers/index.js";
import {
  NotFoundError,
  OWASP_SECURITY_HEADERS,
  createRequestContext,
  logger,
  requestContextStorage,
  toProblemDetails,
} from "./infra/index.js";

export async function buildApp() {
  const app = Fastify({ logger: false, bodyLimit: 1048576 });

  app.addHook("onRequest", async (req, reply) => {
    const ctx = createRequestContext(req.headers);
    requestContextStorage.enterWith(ctx);
    reply.header("traceparent", ctx.traceparent);
    reply.header("X-Request-Id", ctx.requestId);
    for (const [key, value] of Object.entries(OWASP_SECURITY_HEADERS)) {
      reply.header(key, value);
    }
  });

  app.setNotFoundHandler(async (req, reply) => {
    const problem = toProblemDetails(new NotFoundError(), req.url);
    return reply.code(problem.status).headers(problem.headers).send(problem.body);
  });

  app.setErrorHandler(async (err, req, reply) => {
    const problem = toProblemDetails(err, req.url);
    if (problem.status >= 500) {
      logger.error("unhandled request error", {
        status: problem.status,
        path: req.url,
        err: err instanceof Error ? err.message : String(err),
      });
    }
    return reply.code(problem.status).headers(problem.headers).send(problem.body);
  });

  await registerRoutes(app);
  return app;
}

if (process.env.NODE_ENV !== "test") {
  const port = Number(process.env.PORT ?? 3000);
  void buildApp().then((app) => app.listen({ port, host: "0.0.0.0" }));
}
`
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
			b.WriteString(fmt.Sprintf(`
  @%s(%q)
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
`, dec, routePath, methodName, authParam, authStep, fn, fn, wfCtx))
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
				b.WriteString(fmt.Sprintf(`
  server.route({
    method: %q,
    path: %q,
    handler: (request) => ({
      ok: true,
      operation: %q,
      params: request.params,
    }),
  });
`, method, fullPath, op.Name))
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
