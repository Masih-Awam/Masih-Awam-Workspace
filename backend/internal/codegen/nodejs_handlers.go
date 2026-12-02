package codegen

import (
	"fmt"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitNodeHandlers(ir IRProject) []toolchain.File {
	files := emitHandlerTimers(ir)
	switch ir.FrameworkID {
	case "fastify":
		return append(files,
			toolchain.File{Path: "src/handlers/index.ts", Content: emitFastifyHandlers(ir)},
			toolchain.File{Path: "src/server.ts", Content: emitFastifyServer()},
		)
	case "nestjs":
		return append(files,
			toolchain.File{Path: "src/handlers/index.ts", Content: emitNestJSHandlers(ir)},
			toolchain.File{Path: "src/server.ts", Content: emitNestJSServer()},
		)
	case "hapi":
		return append(files,
			toolchain.File{Path: "src/handlers/index.ts", Content: emitHapiHandlers(ir)},
			toolchain.File{Path: "src/server.ts", Content: emitHapiServer()},
		)
	default:
		return append(files,
			toolchain.File{Path: "src/handlers/index.ts", Content: emitExpressHandlers(ir)},
			toolchain.File{Path: "src/server.ts", Content: emitExpressServer()},
		)
	}
}

func emitHandlerTimers(ir IRProject) []toolchain.File {
	if len(ir.Timers) == 0 {
		return []toolchain.File{
			{Path: "src/handlers/timers/index.ts", Content: generatedHeader + "export {};\n"},
		}
	}
	var files []toolchain.File
	var idx strings.Builder
	idx.WriteString(generatedHeader)
	idx.WriteString("export interface TimerDefinition {\n  name: string;\n  schedule: string;\n  cron: string;\n}\n\n")
	var names []string
	for _, t := range ir.Timers {
		tPath := JoinFilePath("src/handlers/timers", ir.FolderPath(t.FolderID), ToKebab(t.Name)+".timer.ts")
		vName := ToCamel(t.Name) + "Timer"
		names = append(names, vName)
		files = append(files, toolchain.File{
			Path: tPath,
			Content: generatedHeader + fmt.Sprintf("export const %s = {\n  name: %q,\n  schedule: %q,\n  cron: %q,\n} as const;\n",
				vName, t.Name, t.Schedule, t.Cron),
		})
		rel := RelativeImport("src/handlers/timers/index.ts", strings.TrimSuffix(tPath, ".ts")+".js")
		idx.WriteString(fmt.Sprintf("import { %s } from %q;\n", vName, rel))
	}
	idx.WriteString(fmt.Sprintf("\nexport const TIMERS: readonly TimerDefinition[] = [%s];\n", strings.Join(names, ", ")))
	files = append(files, toolchain.File{Path: "src/handlers/timers/index.ts", Content: idx.String()})
	return files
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

func workflowImportBlock(ir IRProject) string {
	if len(ir.Workflows) == 0 {
		return ""
	}
	return `import { InMemoryWorkflowQueue, WorkflowEngine } from "../logic/workflows/index.js";
`
}

func emitExpressHandlers(ir IRProject) string {
	var b strings.Builder
	b.WriteString(generatedHeader)
	b.WriteString(`import { Router, type Request, type Response } from "express";
`)
	b.WriteString(workflowImportBlock(ir))
	b.WriteString("\nexport function createApiRouter(): Router {\n  const router = Router();\n")
	if len(ir.Workflows) > 0 {
		b.WriteString("  const workflowEngine = new WorkflowEngine(new InMemoryWorkflowQueue());\n")
	}
	b.WriteString(`
  router.get("/healthz", (_req: Request, res: Response) => {
    res.json({ ok: true, service: ` + fmt.Sprintf("%q", ir.Slug) + ` });
  });
`)
	for _, h := range ir.Handlers {
		for _, op := range h.Ops {
			method := strings.ToLower(op.Method)
			switch method {
			case "get", "post", "put", "patch", "delete":
			default:
				method = "get"
			}
			fullPath := normalizeHandlerPath(h.BasePath, op.Path)
			b.WriteString(fmt.Sprintf(`
  router.%s(%q, async (req: Request, res: Response) => {
    res.json({ ok: true, operation: %q, params: req.params });
  });
`, method, fullPath, op.Name))
		}
	}
	if len(ir.Workflows) > 0 {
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

  router.post("/api/workflows/tasks/:taskId/decide", async (req: Request, res: Response) => {
    const body = (req.body as { decision?: "approved" | "rejected"; actor?: string }) ?? {};
    const decision = body.decision === "rejected" ? "rejected" : "approved";
    const task = await workflowEngine.decideTask(String(req.params.taskId ?? ""), decision, body.actor);
    if (!task) {
      res.status(404).json({ error: "task_not_found" });
      return;
    }
    res.json(task);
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
	return generatedHeader + `import express from "express";
import { createApiRouter } from "./handlers/index.js";

export function buildApp() {
  const app = express();
  app.use(express.json());
  app.use(createApiRouter());
  return app;
}

if (process.env.NODE_ENV !== "test") {
  const port = Number(process.env.PORT ?? 3000);
  buildApp().listen(port, () => {
    console.info(` + "`Express server listening on :${port}`" + `);
  });
}
`
}

func emitFastifyHandlers(ir IRProject) string {
	var b strings.Builder
	b.WriteString(generatedHeader)
	b.WriteString(`import type { FastifyInstance } from "fastify";
`)
	b.WriteString(workflowImportBlock(ir))
	b.WriteString("\nexport async function registerRoutes(app: FastifyInstance): Promise<void> {\n")
	if len(ir.Workflows) > 0 {
		b.WriteString("  const workflowEngine = new WorkflowEngine(new InMemoryWorkflowQueue());\n")
	}
	b.WriteString(`
  app.get("/healthz", async () => ({ ok: true, service: ` + fmt.Sprintf("%q", ir.Slug) + ` }));
`)
	for _, h := range ir.Handlers {
		for _, op := range h.Ops {
			method := strings.ToLower(op.Method)
			switch method {
			case "get", "post", "put", "patch", "delete":
			default:
				method = "get"
			}
			fullPath := normalizeHandlerPath(h.BasePath, op.Path)
			b.WriteString(fmt.Sprintf(`
  app.%s(%q, async (req) => ({
    ok: true,
    operation: %q,
    params: req.params,
  }));
`, method, fullPath, op.Name))
		}
	}
	if len(ir.Workflows) > 0 {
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

  app.post("/api/workflows/tasks/:taskId/decide", async (req, reply) => {
    const params = req.params as { taskId: string };
    const body = (req.body as { decision?: "approved" | "rejected"; actor?: string }) ?? {};
    const decision = body.decision === "rejected" ? "rejected" : "approved";
    const task = await workflowEngine.decideTask(params.taskId, decision, body.actor);
    if (!task) {
      return reply.code(404).send({ error: "task_not_found" });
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
	return generatedHeader + `import Fastify from "fastify";
import { registerRoutes } from "./handlers/index.js";

export async function buildApp() {
  const app = Fastify({ logger: false });
  await registerRoutes(app);
  return app;
}

if (process.env.NODE_ENV !== "test") {
  const port = Number(process.env.PORT ?? 3000);
  void buildApp().then((app) => app.listen({ port, host: "0.0.0.0" }));
}
`
}

func emitNestJSHandlers(ir IRProject) string {
	var b strings.Builder
	b.WriteString(generatedHeader)
	b.WriteString(`import { Body, Controller, Get, Module, Param, Post, Query } from "@nestjs/common";
`)
	b.WriteString(workflowImportBlock(ir))
	b.WriteString("\n@Controller()\nexport class AppController {\n")
	if len(ir.Workflows) > 0 {
		b.WriteString("  private readonly workflowEngine = new WorkflowEngine(new InMemoryWorkflowQueue());\n\n")
	}
	b.WriteString(`  @Get("healthz")
  healthz() {
    return { ok: true, service: ` + fmt.Sprintf("%q", ir.Slug) + ` };
  }
`)
	if len(ir.Workflows) > 0 {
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
    return task ?? { error: "task_not_found" };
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
	return generatedHeader + `import "reflect-metadata";
import { NestFactory } from "@nestjs/core";
import { AppModule } from "./handlers/index.js";

export async function buildApp() {
  return NestFactory.create(AppModule, { logger: false });
}

if (process.env.NODE_ENV !== "test") {
  const port = Number(process.env.PORT ?? 3000);
  void buildApp().then((app) => app.listen(port));
}
`
}

func emitHapiHandlers(ir IRProject) string {
	var b strings.Builder
	b.WriteString(generatedHeader)
	b.WriteString(`import type { Server } from "@hapi/hapi";
`)
	b.WriteString(workflowImportBlock(ir))
	b.WriteString("\nexport function registerHapiRoutes(server: Server): void {\n")
	if len(ir.Workflows) > 0 {
		b.WriteString("  const workflowEngine = new WorkflowEngine(new InMemoryWorkflowQueue());\n")
	}
	b.WriteString(`
  server.route({
    method: "GET",
    path: "/healthz",
    handler: () => ({ ok: true, service: ` + fmt.Sprintf("%q", ir.Slug) + ` }),
  });
`)
	for _, h := range ir.Handlers {
		for _, op := range h.Ops {
			method := strings.ToUpper(op.Method)
			if method == "" {
				method = "GET"
			}
			fullPath := normalizeHandlerPath(h.BasePath, op.Path)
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
	if len(ir.Workflows) > 0 {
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
    handler: async (request, h) => {
      const body = (request.payload as { decision?: "approved" | "rejected"; actor?: string }) ?? {};
      const decision = body.decision === "rejected" ? "rejected" : "approved";
      const task = await workflowEngine.decideTask(String(request.params.taskId ?? ""), decision, body.actor);
      if (!task) {
        return h.response({ error: "task_not_found" }).code(404);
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
	return generatedHeader + `import Hapi from "@hapi/hapi";
import { registerHapiRoutes } from "./handlers/index.js";

export function buildApp() {
  const server = Hapi.server({
    port: Number(process.env.PORT ?? 3000),
    host: "0.0.0.0",
  });
  registerHapiRoutes(server);
  return server;
}

if (process.env.NODE_ENV !== "test") {
  void buildApp().start();
}
`
}
