import { describe, expect, it } from "vitest";
import { defaultConnection } from "../../src/domain/database";
import { buildElement, createProject } from "../../src/domain/factories";
import type { EntityElement, RepositoryActionElement, ServerActionElement } from "../../src/domain/model";
import { TraceRecorder, analyzeTrace, classifyDuration, formatDurationMs, type TraceSpan } from "../../src/domain/profiler";
import { runFlow } from "../../src/domain/run";

describe("profiler formatting and classification", () => {
  it("classifies fast, moderate, slow warn (>=250ms), and slow critical (>=1000ms)", () => {
    expect(classifyDuration(12)).toBe("fast");
    expect(classifyDuration(150)).toBe("moderate");
    expect(classifyDuration(250)).toBe("warn");
    expect(classifyDuration(999)).toBe("warn");
    expect(classifyDuration(1000)).toBe("critical");

    expect(formatDurationMs(0)).toBe("0ms");
    expect(formatDurationMs(0.4)).toBe("<1ms");
    expect(formatDurationMs(42)).toBe("42ms");
    expect(formatDurationMs(1420)).toBe("1.42s");
  });
});

describe("analyzeTrace anomaly detection", () => {
  it("detects slow queries, runtime N+1 loops, hot loops, and top bottleneck", () => {
    const spans: TraceSpan[] = [
      { id: "sp-1", parentId: null, name: "GetEmployees", kind: "serverAction", actionName: "GetEmployees", depth: 0, startMs: 0, durationMs: 1450, selfMs: 10, status: "ok" },
      { id: "sp-2", parentId: "sp-1", name: "SlowReport", kind: "db", actionName: "Repo", depth: 1, startMs: 5, durationMs: 1200, selfMs: 1200, dbMs: 1200, status: "ok", signature: "sql:SELECT * FROM big" },
      { id: "sp-3", parentId: "sp-1", name: "ForEachRow", kind: "loop", actionName: "GetEmployees", depth: 1, startMs: 1205, durationMs: 240, selfMs: 20, status: "ok", iterations: 75 },
      { id: "sp-4", parentId: "sp-3", name: "FetchDept", kind: "db", actionName: "Repo", depth: 2, startMs: 1210, durationMs: 80, selfMs: 80, dbMs: 80, status: "ok", signature: "aggregate:dept" },
      { id: "sp-5", parentId: "sp-3", name: "FetchDept", kind: "db", actionName: "Repo", depth: 2, startMs: 1290, durationMs: 70, selfMs: 70, dbMs: 70, status: "ok", signature: "aggregate:dept" },
      { id: "sp-6", parentId: "sp-3", name: "FetchDept", kind: "db", actionName: "Repo", depth: 2, startMs: 1360, durationMs: 70, selfMs: 70, dbMs: 70, status: "ok", signature: "aggregate:dept" },
    ];

    const res = analyzeTrace(spans, 1450);
    expect(res.summary.dbCount).toBe(4);
    expect(res.summary.dbMs).toBe(1420);
    expect(res.bottleneckSpanId).toBe("sp-2");

    const kinds = res.findings.map((f) => f.kind);
    expect(kinds).toContain("slow_query");
    expect(kinds).toContain("n_plus_one");
    expect(kinds).toContain("hot_loop");
    expect(kinds).toContain("bottleneck");
    expect(res.findings.find((f) => f.kind === "n_plus_one")?.count).toBe(3);
  });
});

describe("TraceRecorder integration with runFlow", () => {
  it("records nested ServerAction -> RepositoryAction -> DB spans with timing", async () => {
    const project = createProject({ name: "ProfTest", description: "", kind: "backend", stackId: "express", colorId: "blue" });
    project.database = { ...defaultConnection("postgres"), database: "erp", username: "app", schema: "auth" };
    const user: EntityElement = {
      ...(buildElement("entity", "User") as EntityElement),
      id: "ent-user",
      schema: "auth",
    };

    const repo: RepositoryActionElement = {
      id: "repo-find",
      kind: "repositoryAction",
      name: "FindUser",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [
        { id: "rs", type: "start", name: "Start", x: 100, y: 40, props: {}, assignments: [] },
        { id: "ra", type: "aggregate", name: "QueryUser", x: 100, y: 120, props: { entityId: user.id, maxRecords: "1" }, assignments: [] },
        { id: "re", type: "end", name: "End", x: 100, y: 200, props: {}, assignments: [] },
      ],
      edges: [
        { id: "re1", from: "rs", to: "ra", port: "out" },
        { id: "re2", from: "ra", to: "re", port: "out" },
      ],
    };

    const srv: ServerActionElement = {
      id: "srv-entry",
      kind: "serverAction",
      name: "ListUsersService",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [
        { id: "ss", type: "start", name: "Start", x: 100, y: 40, props: {}, assignments: [] },
        { id: "sc", type: "runRepositoryAction", name: "CallFind", x: 100, y: 120, props: { actionId: repo.id }, assignments: [] },
        { id: "se", type: "end", name: "End", x: 100, y: 200, props: {}, assignments: [] },
      ],
      edges: [
        { id: "se1", from: "ss", to: "sc", port: "out" },
        { id: "se2", from: "sc", to: "se", port: "out" },
      ],
    };
    project.elements.push(user, repo, srv);

    const profiler = new TraceRecorder();
    const ok = await runFlow(project, srv, {
      onLine: () => {},
      profiler,
      runQuery: async () => ({ ok: true, rows: [], count: 0, rowsAffected: 0, truncated: false, durationMs: 12 }),
    });
    expect(ok).toBe(true);

    const report = profiler.finish("ListUsersService");
    expect(report.summary.dbCount).toBe(1);
    expect(report.summary.dbMs).toBe(12);
    expect(report.spans.some((s) => s.kind === "serverAction" && s.name === "ListUsersService")).toBe(true);
    expect(report.spans.some((s) => s.kind === "repositoryAction" && s.name === "FindUser")).toBe(true);
    expect(report.spans.some((s) => s.kind === "db" && s.name === "QueryUser")).toBe(true);
  });
});
