import { createHash, randomUUID } from "node:crypto";
import express, { type Request, type Response, Router } from "express";
import type { Project } from "../apps/src/domain/project.ts";
import { executeCryptoOp } from "./crypto.ts";
import { handleDataRequest, handlePublish, handleRollback, handleSqlQuery } from "./data.ts";
import { generateCodegenArtifact, renderRuntimePreviewHtml } from "./codegen.ts";
import { motionPreviewHTML } from "./motion-preview.ts";
import { state } from "./state.ts";

const DEFAULT_USER = {
  email: process.env.ADMIN_EMAIL || "admin@masihawam.com",
  name: "Administrator",
};

function parseCookies(header: string | undefined): Record<string, string> {
  const out: Record<string, string> = {};
  if (!header) return out;
  for (const part of header.split(";")) {
    const idx = part.indexOf("=");
    if (idx === -1) continue;
    out[part.slice(0, idx).trim()] = decodeURIComponent(part.slice(idx + 1).trim());
  }
  return out;
}

function getSessionUser(req: Request): { email: string; name: string } | null {
  const cookies = parseCookies(req.headers.cookie);
  if (cookies.mawam_signed_out === "1") return null;
  if (cookies.mawam_user_email) {
    return { email: cookies.mawam_user_email, name: cookies.mawam_user_name || "Administrator" };
  }
  return DEFAULT_USER;
}

function parseMultipartFile(buf: Buffer, contentType: string): { fileName: string; mimeType: string; data: Buffer } | null {
  const boundaryMatch = /boundary=([^\s;]+)/i.exec(contentType);
  if (!boundaryMatch) return null;
  const boundary = boundaryMatch[1].replace(/^"|"$/g, "");
  const sep = Buffer.from(`--${boundary}`);
  const firstIdx = buf.indexOf(sep);
  if (firstIdx === -1) return null;
  const headerStart = firstIdx + sep.length + 2;
  const headerEnd = buf.indexOf(Buffer.from("\r\n\r\n"), headerStart);
  if (headerEnd === -1) return null;
  const headersText = buf.slice(headerStart, headerEnd).toString("utf8");
  const filenameMatch = /filename="([^"]+)"/i.exec(headersText);
  const typeMatch = /Content-Type:\s*([^\r\n]+)/i.exec(headersText);
  const bodyStart = headerEnd + 4;
  const nextBoundary = buf.indexOf(sep, bodyStart);
  const bodyEnd = nextBoundary === -1 ? buf.length : nextBoundary - 2;
  return {
    fileName: filenameMatch?.[1] ?? "asset",
    mimeType: typeMatch?.[1]?.trim() ?? "application/octet-stream",
    data: buf.slice(bodyStart, Math.max(bodyStart, bodyEnd)),
  };
}

export function createApiRouter(): Router {
  const api = Router();

  api.post("/login", express.json({ limit: "1mb" }), (req: Request, res: Response) => {
    const { email, password } = (req.body ?? {}) as { email?: string; password?: string };
    if (!email?.trim() || !password) {
      res.status(401).json({ error: "invalid_credentials" });
      return;
    }
    res.cookie("mawam_signed_out", "", { path: "/", maxAge: 0 });
    res.cookie("mawam_user_email", email.trim(), { path: "/", httpOnly: true, sameSite: "lax" });
    res.status(204).end();
  });

  api.post("/logout", (_req: Request, res: Response) => {
    res.cookie("mawam_signed_out", "1", { path: "/", httpOnly: true, sameSite: "lax" });
    res.status(204).end();
  });

  api.get("/me", (req: Request, res: Response) => {
    const user = getSessionUser(req);
    if (!user) {
      res.status(401).json({ error: "unauthenticated" });
      return;
    }
    res.json(user);
  });

  api.post("/crypto", express.json({ limit: "1mb" }), (req: Request, res: Response) => {
    const out = executeCryptoOp((req.body ?? {}) as Record<string, unknown>);
    res.status(out.status).json(out.body);
  });

  api.get("/connectors", (_req: Request, res: Response) => {
    res.json(state.connectors);
  });

  api.post("/connectors/:engine/install", (req: Request, res: Response) => {
    const item = state.connectors.find((c) => c.engine === req.params.engine);
    if (!item) {
      res.status(404).json({ error: "unknown_engine" });
      return;
    }
    item.installed = item.bundled;
    item.update = false;
    item.skipped = false;
    res.json(item);
  });

  api.post("/connectors/:engine/skip", (req: Request, res: Response) => {
    const item = state.connectors.find((c) => c.engine === req.params.engine);
    if (!item) {
      res.status(404).json({ error: "unknown_engine" });
      return;
    }
    item.skipped = true;
    res.json(item);
  });

  api.get("/toolchains", (_req: Request, res: Response) => {
    res.json(state.toolchains);
  });

  api.post("/toolchains/:stack/install", (req: Request, res: Response) => {
    const item = state.toolchains.find((t) => t.stack === req.params.stack);
    if (!item) {
      res.status(404).json({ error: "unknown_toolchain" });
      return;
    }
    item.installed = item.bundled;
    res.json(item);
  });

  api.post("/db/test", express.json({ limit: "1mb" }), (_req: Request, res: Response) => {
    res.json({ ok: true, message: "Connection succeeded (in-memory workspace store).", schemas: ["public"] });
  });

  api.get("/preview/motion", (_req: Request, res: Response) => {
    res.setHeader("Content-Type", "text/html; charset=utf-8");
    res.setHeader("Cache-Control", "no-store");
    res.send(motionPreviewHTML);
  });

  api.get("/projects", (_req: Request, res: Response) => {
    res.json([...state.projects.values()]);
  });

  api.post("/projects", express.json({ limit: "8mb" }), (req: Request, res: Response) => {
    const doc = req.body as Project;
    if (!doc?.id || !doc?.name) {
      res.status(400).json({ error: "bad_request" });
      return;
    }
    if (state.projects.has(doc.id)) {
      res.status(409).json({ error: "already_exists" });
      return;
    }
    const saved: Project = { ...doc, updatedAt: Date.now() };
    state.projects.set(saved.id, saved);
    state.seedRowsForProject(saved);
    res.status(201).json(saved);
  });

  api.get("/projects/:project", (req: Request, res: Response) => {
    const project = state.projects.get(req.params.project);
    if (!project) {
      res.status(404).json({ error: "not_found" });
      return;
    }
    res.json(project);
  });

  api.put("/projects/:project", express.json({ limit: "8mb" }), (req: Request, res: Response) => {
    const doc = req.body as Project;
    if (!doc || doc.id !== req.params.project) {
      res.status(400).json({ error: "bad_request" });
      return;
    }
    const saved: Project = { ...doc, updatedAt: Date.now() };
    state.projects.set(saved.id, saved);
    state.seedRowsForProject(saved);
    res.json(saved);
  });

  api.delete("/projects/:project", (req: Request, res: Response) => {
    if (!state.projects.has(req.params.project)) {
      res.status(404).json({ error: "not_found" });
      return;
    }
    state.projects.delete(req.params.project);
    state.connections.delete(req.params.project);
    state.migrations.delete(req.params.project);
    state.runtimes.delete(req.params.project);
    res.status(204).end();
  });

  api.get("/projects/:project/revision", (req: Request, res: Response) => {
    const project = state.projects.get(req.params.project);
    if (!project) {
      res.status(404).json({ error: "not_found" });
      return;
    }
    res.json({ revision: state.projectRevision(project) });
  });

  api.put("/projects/:project/connection", express.json({ limit: "1mb" }), (req: Request, res: Response) => {
    const body = (req.body ?? {}) as Record<string, unknown>;
    const info = {
      engine: String(body.engine ?? "sqlite"),
      host: String(body.host ?? ""),
      port: Number(body.port ?? 0),
      database: String(body.database ?? "workspace.db"),
      username: String(body.username ?? ""),
      schema: String(body.schema ?? "public"),
      hasPassword: true,
    };
    state.connections.set(req.params.project, info);
    res.json(info);
  });

  api.get("/projects/:project/connection", (req: Request, res: Response) => {
    const info = state.connections.get(req.params.project);
    if (!info) {
      res.status(409).json({ error: "no_connection" });
      return;
    }
    res.json(info);
  });

  api.delete("/projects/:project/connection", (req: Request, res: Response) => {
    state.connections.delete(req.params.project);
    res.status(204).end();
  });

  api.post("/projects/:project/data", express.json({ limit: "2mb" }), (req: Request, res: Response) => {
    const project = state.projects.get(req.params.project);
    if (!project) {
      res.status(404).json({ error: "not_found" });
      return;
    }
    res.json(handleDataRequest(project, (req.body ?? {}) as Record<string, unknown>));
  });

  api.get("/projects/:project/migrations", (req: Request, res: Response) => {
    res.json(state.migrations.get(req.params.project) ?? []);
  });

  api.post("/projects/:project/publish", express.json({ limit: "1mb" }), (req: Request, res: Response) => {
    const project = state.projects.get(req.params.project);
    if (!project) {
      res.status(404).json({ error: "not_found" });
      return;
    }
    const user = getSessionUser(req) ?? DEFAULT_USER;
    res.json(handlePublish(project, (req.body ?? {}) as Record<string, unknown>, user.email));
  });

  api.post("/projects/:project/migrations/:migration/rollback", express.json({ limit: "1mb" }), (req: Request, res: Response) => {
    const project = state.projects.get(req.params.project);
    if (!project) {
      res.status(404).json({ error: "not_found" });
      return;
    }
    const user = getSessionUser(req) ?? DEFAULT_USER;
    const out = handleRollback(project, req.params.migration, (req.body ?? {}) as Record<string, unknown>, user.email);
    res.status(out.status).json(out.body);
  });

  api.post("/projects/:project/query", express.json({ limit: "1mb" }), (req: Request, res: Response) => {
    const project = state.projects.get(req.params.project);
    if (!project) {
      res.status(404).json({ error: "not_found" });
      return;
    }
    const user = getSessionUser(req) ?? DEFAULT_USER;
    const out = handleSqlQuery(project, (req.body ?? {}) as Record<string, unknown>, user.email);
    res.status(out.status).json(out.body);
  });

  api.get("/projects/:project/query/history", (req: Request, res: Response) => {
    res.json(state.queryHistory.get(req.params.project) ?? []);
  });

  api.delete("/projects/:project/query/history", (req: Request, res: Response) => {
    state.queryHistory.delete(req.params.project);
    res.status(204).end();
  });

  api.post("/projects/:project/assets", express.raw({ type: "*/*", limit: "16mb" }), (req: Request, res: Response) => {
    const parsed = parseMultipartFile(req.body as Buffer, req.headers["content-type"] ?? "");
    if (!parsed) {
      res.status(400).json({ error: "invalid_multipart" });
      return;
    }
    const storageKey = `${Date.now()}-${randomUUID().slice(0, 8)}-${parsed.fileName.replace(/[^a-zA-Z0-9._-]/g, "_")}`;
    const asset = {
      projectId: req.params.project,
      storageKey,
      fileName: parsed.fileName,
      mimeType: parsed.mimeType,
      size: parsed.data.length,
      data: parsed.data,
    };
    state.assets.set(state.assetKey(req.params.project, storageKey), asset);
    res.status(201).json({
      storageKey,
      fileName: asset.fileName,
      mimeType: asset.mimeType,
      size: asset.size,
      url: `/api/v1/projects/${encodeURIComponent(req.params.project)}/assets/${encodeURIComponent(storageKey)}`,
    });
  });

  api.post("/projects/:project/assets/uploads", express.json({ limit: "1mb" }), (req: Request, res: Response) => {
    const { fileName = "asset", mimeType = "application/octet-stream", size = 0 } = (req.body ?? {}) as {
      fileName?: string;
      mimeType?: string;
      size?: number;
    };
    const id = randomUUID();
    state.uploadSessions.set(id, {
      id,
      projectId: req.params.project,
      fileName,
      mimeType,
      size,
      chunks: new Map(),
      receivedBytes: 0,
    });
    res.status(201).json({ id, chunkSize: 1024 * 1024 });
  });

  api.head("/projects/:project/assets/uploads/:id", (req: Request, res: Response) => {
    const session = state.uploadSessions.get(req.params.id);
    if (!session) {
      res.status(404).end();
      return;
    }
    res.setHeader("Upload-Offset", String(session.receivedBytes));
    res.status(204).end();
  });

  api.patch("/projects/:project/assets/uploads/:id", express.raw({ type: "*/*", limit: "5mb" }), (req: Request, res: Response) => {
    const session = state.uploadSessions.get(req.params.id);
    if (!session) {
      res.status(404).end();
      return;
    }
    const offset = Number(req.headers["upload-offset"] ?? session.receivedBytes);
    const chunk = req.body as Buffer;
    session.chunks.set(offset, chunk);
    session.receivedBytes = offset + chunk.length;
    res.setHeader("Upload-Offset", String(session.receivedBytes));
    if (session.receivedBytes >= session.size) {
      const sorted = [...session.chunks.entries()].sort((a, b) => a[0] - b[0]).map(([, b]) => b);
      const data = Buffer.concat(sorted);
      const storageKey = `${Date.now()}-${randomUUID().slice(0, 8)}-${session.fileName.replace(/[^a-zA-Z0-9._-]/g, "_")}`;
      state.assets.set(state.assetKey(session.projectId, storageKey), {
        projectId: session.projectId,
        storageKey,
        fileName: session.fileName,
        mimeType: session.mimeType,
        size: data.length,
        data,
      });
      state.uploadSessions.delete(session.id);
      res.status(201).json({
        storageKey,
        fileName: session.fileName,
        mimeType: session.mimeType,
        size: data.length,
        url: `/api/v1/projects/${encodeURIComponent(session.projectId)}/assets/${encodeURIComponent(storageKey)}`,
      });
      return;
    }
    res.status(204).end();
  });

  api.delete("/projects/:project/assets/uploads/:id", (req: Request, res: Response) => {
    state.uploadSessions.delete(req.params.id);
    res.status(204).end();
  });

  api.get("/projects/:project/assets/:file", (req: Request, res: Response) => {
    const asset = state.assets.get(state.assetKey(req.params.project, req.params.file));
    if (!asset) {
      res.status(404).end();
      return;
    }
    res.setHeader("Content-Type", asset.mimeType);
    res.send(asset.data);
  });

  api.delete("/projects/:project/assets/:file", (req: Request, res: Response) => {
    state.assets.delete(state.assetKey(req.params.project, req.params.file));
    res.status(204).end();
  });

  api.post("/projects/:project/codegen", express.json({ limit: "1mb" }), (req: Request, res: Response) => {
    const project = state.projects.get(req.params.project);
    if (!project) {
      res.status(404).json({ error: "not_found" });
      return;
    }
    const artifact = generateCodegenArtifact(project);
    state.codegens.set(project.id, artifact);
    res.json(artifact);
  });

  api.get("/projects/:project/codegen/latest", (req: Request, res: Response) => {
    const artifact = state.codegens.get(req.params.project);
    if (!artifact) {
      res.status(404).json({ error: "not_found" });
      return;
    }
    res.json(artifact);
  });

  api.get("/projects/:project/codegen/download", (req: Request, res: Response) => {
    const artifact = state.codegens.get(req.params.project);
    if (!artifact) {
      res.status(404).json({ error: "not_found" });
      return;
    }
    res.setHeader("Content-Type", "application/json; charset=utf-8");
    res.setHeader("Content-Disposition", `attachment; filename="${req.params.project}-generated.json"`);
    res.send(JSON.stringify(artifact.files, null, 2));
  });

  api.post("/projects/:project/runtime/start", (req: Request, res: Response) => {
    const project = state.projects.get(req.params.project);
    if (!project) {
      res.status(404).json({ error: "not_found" });
      return;
    }
    const status = {
      projectId: project.id,
      stack: project.stackId,
      running: true,
      port: 0,
      proxyUrl: `/api/v1/runtime/${encodeURIComponent(project.id)}`,
      startedAt: new Date().toISOString(),
    };
    state.runtimes.set(project.id, status);
    res.json(status);
  });

  api.post("/projects/:project/runtime/stop", (req: Request, res: Response) => {
    const prev = state.runtimes.get(req.params.project);
    const status = {
      projectId: req.params.project,
      stack: prev?.stack ?? "react",
      running: false,
      port: 0,
    };
    state.runtimes.set(req.params.project, status);
    res.json(status);
  });

  api.get("/projects/:project/runtime/status", (req: Request, res: Response) => {
    const status = state.runtimes.get(req.params.project) ?? {
      projectId: req.params.project,
      stack: state.projects.get(req.params.project)?.stackId ?? "react",
      running: false,
      port: 0,
    };
    res.json(status);
  });

  api.get("/runtimes", (_req: Request, res: Response) => {
    res.json([...state.runtimes.values()]);
  });

  api.all("/runtime/:project", (req: Request, res: Response) => {
    const project = state.projects.get(req.params.project);
    if (!project) {
      res.status(404).send("Project not found");
      return;
    }
    res.setHeader("Content-Type", "text/html; charset=utf-8");
    res.send(renderRuntimePreviewHtml(project));
  });

  api.all("/runtime/:project/*", (req: Request, res: Response) => {
    const project = state.projects.get(req.params.project);
    if (!project) {
      res.status(404).json({ error: "not_found" });
      return;
    }
    res.json({ ok: true, project: project.id, path: req.params[0] ?? "" });
  });

  api.post("/projects/:project/tests/run", express.json({ limit: "1mb" }), (req: Request, res: Response) => {
    const project = state.projects.get(req.params.project);
    if (!project) {
      res.status(404).json({ error: "not_found" });
      return;
    }
    const suites = project.elements.filter((el) => el.kind === "testSuite");
    const cases = suites.flatMap((suite) =>
      suite.kind === "testSuite"
        ? suite.cases.map((tc) => ({
            suiteId: suite.id,
            caseId: tc.id,
            title: tc.name,
            fullName: `${suite.name} > ${tc.name}`,
            status: "passed",
            durationMs: 12,
          }))
        : [],
    );
    res.json({
      ok: true,
      total: cases.length,
      passed: cases.length,
      failed: 0,
      durationMs: Math.max(10, cases.length * 12),
      cases,
    });
  });

  api.get("/documents", (req: Request, res: Response) => {
    const project = typeof req.query.project === "string" ? req.query.project : undefined;
    const conversation = typeof req.query.conversation === "string" ? req.query.conversation : undefined;
    const kind = typeof req.query.kind === "string" ? req.query.kind : undefined;
    const items = [...state.documents.values()]
      .filter((d) => (!project || d.projectId === project) && (!conversation || d.conversationId === conversation) && (!kind || d.kind === kind))
      .sort((a, b) => b.updatedAt.localeCompare(a.updatedAt))
      .map(({ content: _content, ...summary }) => summary);
    res.json(items);
  });

  api.get("/documents/:id", (req: Request, res: Response) => {
    const doc = state.documents.get(req.params.id);
    if (!doc) {
      res.status(404).json({ code: "not_found", detail: "Document not found." });
      return;
    }
    res.json(doc);
  });

  api.put("/documents", express.json({ limit: "4mb" }), (req: Request, res: Response) => {
    const body = (req.body ?? {}) as Record<string, unknown>;
    const id = String(body.id ?? randomUUID());
    const now = new Date().toISOString();
    const doc = {
      id,
      projectId: typeof body.projectId === "string" ? body.projectId : undefined,
      conversationId: String(body.conversationId ?? ""),
      messageId: String(body.messageId ?? ""),
      kind: (body.kind as "research" | "plan") ?? "plan",
      name: String(body.name ?? "Untitled"),
      content: String(body.content ?? ""),
      createdAt: now,
      updatedAt: now,
    };
    state.documents.set(id, doc as never);
    res.json(doc);
  });

  api.delete("/documents/:id", (req: Request, res: Response) => {
    state.documents.delete(req.params.id);
    res.status(204).end();
  });

  api.put("/projects/:project/assistant-candidate", express.json({ limit: "4mb" }), (req: Request, res: Response) => {
    const project = state.projects.get(req.params.project);
    if (!project) {
      res.status(404).json({ code: "not_found", detail: "Project not found." });
      return;
    }
    const body = (req.body ?? {}) as Record<string, unknown>;
    const id = randomUUID();
    const base_revision = state.projectRevision(project);
    const digest = createHash("sha256").update(String(body.payload ?? "")).digest("hex").slice(0, 16);
    state.candidates.set(project.id, {
      id,
      operation_id: typeof body.operation_id === "string" ? body.operation_id : undefined,
      conversation_id: typeof body.conversation_id === "string" ? body.conversation_id : undefined,
      base_revision,
      digest,
      status: body.status === "rejected" ? "rejected" : "staged",
      payload: String(body.payload ?? ""),
      diagnostics: Array.isArray(body.diagnostics) ? body.diagnostics.map(String) : [],
      stale: false,
      current_revision: base_revision,
    });
    res.json({ id, digest, base_revision });
  });

  api.get("/projects/:project/assistant-candidate", (req: Request, res: Response) => {
    const candidate = state.candidates.get(req.params.project);
    if (!candidate) {
      res.status(404).json({ code: "candidate_not_found", detail: "No retained candidate." });
      return;
    }
    const project = state.projects.get(req.params.project);
    const current_revision = project ? state.projectRevision(project) : candidate.current_revision;
    res.json({
      ...candidate,
      current_revision,
      stale: current_revision !== candidate.base_revision,
    });
  });

  api.delete("/projects/:project/assistant-candidate/:id", (req: Request, res: Response) => {
    const candidate = state.candidates.get(req.params.project);
    if (candidate && candidate.id === req.params.id) {
      state.candidates.delete(req.params.project);
    }
    res.status(204).end();
  });

  api.post("/ai/trace-events", express.json({ limit: "1mb" }), (req: Request, res: Response) => {
    const { trace_id, events } = (req.body ?? {}) as { trace_id?: string; events?: unknown[] };
    if (trace_id && Array.isArray(events)) {
      const prev = state.traceEvents.get(trace_id) ?? [];
      state.traceEvents.set(trace_id, [...prev, ...(events as never[])]);
    }
    res.status(204).end();
  });

  api.get("/ai/trace-events/:trace", (req: Request, res: Response) => {
    res.json(state.traceEvents.get(req.params.trace) ?? []);
  });

  api.get("/ai/status", (_req: Request, res: Response) => {
    res.json({ configured: false, connected: false });
  });

  api.get("/ai/conversations", (_req: Request, res: Response) => {
    res.json([]);
  });

  return api;
}
