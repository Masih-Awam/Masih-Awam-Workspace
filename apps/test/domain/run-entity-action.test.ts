import { describe, expect, it, vi } from "vitest";
import { entityActions } from "../../src/domain/attributes";
import { defaultConnection } from "../../src/domain/database";
import { buildElement, createProject } from "../../src/domain/factories";
import { insertOnEdge, nodeOutputs, patchNode } from "../../src/domain/flow";
import type { EntityElement, RepositoryActionElement, StructureElement } from "../../src/domain/model";
import { runFlow, type EntityActionExecutor, type EntityActionRequest, type RunLine } from "../../src/domain/run";

function makeProjects() {
  const db = createProject({
    name: "ERP Core Database",
    description: "",
    kind: "database",
    stackId: "postgres",
    colorId: "blue",
    database: defaultConnection("postgres"),
  });
  db.schemas = ["public", "org", "hr"];

  const jobGrade = {
    ...(buildElement("entity", "JobGrade") as EntityElement),
    schema: "org",
    deleteMode: "soft" as const,
  };
  const staticStatus = {
    ...(buildElement("entity", "EmploymentStatus") as EntityElement),
    schema: "hr",
    isStatic: true,
  };
  db.elements.push(jobGrade, staticStatus);

  const backend = createProject({
    name: "ERP HR Backend",
    description: "",
    kind: "backend",
    stackId: "express",
    colorId: "indigo",
    imports: [
      { projectId: db.id, entityId: jobGrade.id },
      { projectId: db.id, entityId: staticStatus.id },
    ],
  });
  return { db, backend, jobGrade, staticStatus };
}

describe("entityActions & nodeOutputs", () => {
  it("includes List on regular, static, and soft-delete entities", () => {
    const { jobGrade, staticStatus } = makeProjects();
    const hard = { ...(buildElement("entity", "LogEntry") as EntityElement), deleteMode: "hard" as const };
    expect(entityActions(hard)).toContain("List");
    expect(entityActions(staticStatus)).toEqual(["List", "Get"]);
    expect(entityActions(jobGrade)).toEqual(expect.arrayContaining(["List", "Delete", "Restore", "DeletePermanently"]));
  });

  it("exposes Table Action outputs by action kind", () => {
    let repo = buildElement("repositoryAction", "Grades") as RepositoryActionElement;
    repo = insertOnEdge(repo, repo.edges[0].id, "entityAction", 200, 120);
    const node = repo.nodes.find((n) => n.type === "entityAction")!;

    const withAction = (action: string) =>
      nodeOutputs(patchNode(repo, node.id, { props: { action } })).map((item) => item.insert);

    expect(withAction("List")).toEqual([`${node.name}.List`, `${node.name}.Count`]);
    expect(withAction("Get")).toEqual([`${node.name}.Record`, `${node.name}.Found`]);
    expect(withAction("GetForUpdate")).toEqual([`${node.name}.Record`, `${node.name}.Found`]);
    expect(withAction("Create")).toEqual([`${node.name}.Id`, `${node.name}.Record`]);
    expect(withAction("CreateOrUpdate")).toEqual([`${node.name}.Id`, `${node.name}.Record`]);
    expect(withAction("Update")).toEqual([`${node.name}.Id`]);
    expect(withAction("Delete")).toEqual([`${node.name}.Id`]);
    expect(withAction("Restore")).toEqual([`${node.name}.Id`]);
    expect(withAction("DeletePermanently")).toEqual([`${node.name}.Id`]);
  });
});

describe("runFlow Table Action execution", () => {
  it("executes List on an imported table and feeds downstream Assign and Log", async () => {
    const { db, backend, jobGrade } = makeProjects();
    let repo = buildElement("repositoryAction", "ListJobGrades") as RepositoryActionElement;
    repo = {
      ...repo,
      outputs: [{ id: "out-count", name: "Total", dataType: "integer" }],
    };
    repo = insertOnEdge(repo, repo.edges[0].id, "entityAction", 200, 100);
    const entityNode = repo.nodes.find((n) => n.type === "entityAction")!;
    repo = patchNode(repo, entityNode.id, { props: { entityId: jobGrade.id, action: "List", filter: '"G"' } });
    const afterEntityEdge = repo.edges.find((e) => e.from === entityNode.id)!;
    repo = insertOnEdge(repo, afterEntityEdge.id, "assign", 200, 180);
    const assignNode = repo.nodes.find((n) => n.type === "assign")!;
    repo = patchNode(repo, assignNode.id, {
      assignments: [{ id: "a-total", variableId: "out-count", value: `${entityNode.name}.Count` }],
    });
    const afterAssignEdge = repo.edges.find((e) => e.from === assignNode.id)!;
    repo = insertOnEdge(repo, afterAssignEdge.id, "log", 200, 240);
    const logNode = repo.nodes.find((n) => n.type === "log")!;
    repo = patchNode(repo, logNode.id, { props: { message: '"Total=" + Total' } });
    backend.elements.push(repo);

    const calls: EntityActionRequest[] = [];
    const runEntityAction: EntityActionExecutor = async (req) => {
      calls.push(req);
      return {
        ok: true,
        rows: [
          { Id: "1", Code: "G1", Name: "Junior" },
          { Id: "2", Code: "G2", Name: "Senior" },
        ],
        count: 2,
      };
    };

    const lines: RunLine[] = [];
    const ok = await runFlow(backend, repo, {
      onLine: (line) => lines.push(line),
      projects: [db, backend],
      runEntityAction,
    });

    expect(ok).toBe(true);
    expect(calls).toHaveLength(1);
    expect(calls[0]).toMatchObject({
      targetProjectId: db.id,
      schema: "org",
      table: "JobGrade",
      action: "List",
      search: "G",
    });
    expect(lines.some((line) => line.level === "info" && line.text.includes("org.JobGrade.List -> 2 row(s)"))).toBe(true);
    expect(lines.some((line) => line.level === "log" && line.text === "Total=2")).toBe(true);
  });

  it("executes Get with Id = <expr> filter and reads Record fields", async () => {
    const { db, backend, jobGrade } = makeProjects();
    let repo = buildElement("repositoryAction", "GetJobGrade") as RepositoryActionElement;
    repo = {
      ...repo,
      inputs: [{ id: "in-id", name: "GradeId", dataType: "text" }],
      outputs: [{ id: "out-name", name: "GradeName", dataType: "text" }],
    };
    repo = insertOnEdge(repo, repo.edges[0].id, "assign", 200, 80);
    const initAssign = repo.nodes.find((n) => n.type === "assign")!;
    repo = patchNode(repo, initAssign.id, {
      assignments: [{ id: "a-init", variableId: "in-id", value: '"2"' }],
    });
    const afterInitEdge = repo.edges.find((e) => e.from === initAssign.id)!;
    repo = insertOnEdge(repo, afterInitEdge.id, "entityAction", 200, 140);
    const entityNode = repo.nodes.find((n) => n.type === "entityAction")!;
    repo = patchNode(repo, entityNode.id, { props: { entityId: jobGrade.id, action: "Get", filter: "Id = GradeId" } });
    const afterEntityEdge = repo.edges.find((e) => e.from === entityNode.id)!;
    repo = insertOnEdge(repo, afterEntityEdge.id, "assign", 200, 200);
    const assignNode = repo.nodes.filter((n) => n.type === "assign")[1]!;
    repo = patchNode(repo, assignNode.id, {
      assignments: [{ id: "a-name", variableId: "out-name", value: `If(${entityNode.name}.Found, ${entityNode.name}.Record.Name, "")` }],
    });
    const afterAssignEdge = repo.edges.find((e) => e.from === assignNode.id)!;
    repo = insertOnEdge(repo, afterAssignEdge.id, "log", 200, 260);
    const logNode = repo.nodes.find((n) => n.type === "log")!;
    repo = patchNode(repo, logNode.id, { props: { message: '"GradeName=" + GradeName' } });
    backend.elements.push(repo);

    const runEntityAction: EntityActionExecutor = async (req) => {
      expect(req.id).toBe("2");
      return { ok: true, found: true, record: { Id: "2", Code: "G2", Name: "Senior" } };
    };

    const lines: RunLine[] = [];
    const ok = await runFlow(backend, repo, {
      onLine: (line) => lines.push(line),
      projects: [db, backend],
      runEntityAction,
    });

    expect(ok).toBe(true);
    expect(lines.some((line) => line.level === "log" && line.text === "GradeName=Senior")).toBe(true);
  });

  it("supports Create with JSON literal or Structure variable, plus Update, Delete, Restore, and DeletePermanently", async () => {
    const { db, backend, jobGrade } = makeProjects();
    const payloadStruct: StructureElement = {
      id: "struct-grade",
      kind: "structure",
      layer: "repository",
      name: "GradeInput",
      attributes: [
        { id: "a1", name: "Code", dataType: "text", mandatory: true, length: 20, defaultValue: '"G5"', autoNumber: false, deleteRule: "protect", unique: false },
        { id: "a2", name: "Name", dataType: "text", mandatory: true, length: 50, defaultValue: '"Principal"', autoNumber: false, deleteRule: "protect", unique: false },
      ],
    };
    backend.elements.push(payloadStruct);

    const calls: EntityActionRequest[] = [];
    const executor: EntityActionExecutor = async (req) => {
      calls.push(req);
      return { ok: true, id: req.id ?? "5", record: { ...(req.values ?? {}), Id: req.id ?? "5" } };
    };

    // Create with inline JSON literal
    let createRepo = buildElement("repositoryAction", "CreateGrade") as RepositoryActionElement;
    createRepo = insertOnEdge(createRepo, createRepo.edges[0].id, "entityAction", 200, 100);
    const createNode = createRepo.nodes.find((n) => n.type === "entityAction")!;
    createRepo = patchNode(createRepo, createNode.id, {
      props: { entityId: jobGrade.id, action: "Create", values: '{"Code":"G6","Name":"Director"}' },
    });
    backend.elements.push(createRepo);

    expect(
      await runFlow(backend, createRepo, {
        onLine: () => {},
        projects: [db, backend],
        runEntityAction: executor,
      }),
    ).toBe(true);
    expect(calls.at(-1)).toMatchObject({ action: "Create", values: { Code: "G6", Name: "Director" } });

    // CreateOrUpdate with structure input + Update + Delete + Restore + DeletePermanently
    for (const [actionName, filter, values] of [
      ["CreateOrUpdate", "", "Payload"],
      ["Update", '"5"', "Payload"],
      ["Delete", '"5"', ""],
      ["Restore", '"5"', ""],
      ["DeletePermanently", '"5"', ""],
    ] as const) {
      let r = buildElement("repositoryAction", `Op_${actionName}`) as RepositoryActionElement;
      r = {
        ...r,
        inputs: [{ id: "in-p", name: "Payload", dataType: "structure", refStructureId: payloadStruct.id }],
      };
      r = insertOnEdge(r, r.edges[0].id, "entityAction", 200, 100);
      const n = r.nodes.find((node) => node.type === "entityAction")!;
      r = patchNode(r, n.id, {
        props: { entityId: jobGrade.id, action: actionName, ...(filter ? { filter } : {}), ...(values ? { values } : {}) },
      });
      backend.elements.push(r);
      expect(
        await runFlow(backend, r, {
          onLine: () => {},
          projects: [db, backend],
          runEntityAction: executor,
        }),
      ).toBe(true);
    }

    expect(calls.map((c) => c.action)).toEqual(["Create", "CreateOrUpdate", "Update", "Delete", "Restore", "DeletePermanently"]);
  });

  it("routes executor errors through the Repository ExceptionHandler and guards missing Ids", async () => {
    const { db, backend, jobGrade } = makeProjects();

    // Executor failure -> ExceptionHandler
    let failRepo = buildElement("repositoryAction", "FailingDelete") as RepositoryActionElement;
    failRepo = insertOnEdge(failRepo, failRepo.edges[0].id, "entityAction", 200, 100);
    const n1 = failRepo.nodes.find((n) => n.type === "entityAction")!;
    failRepo = patchNode(failRepo, n1.id, { props: { entityId: jobGrade.id, action: "Delete", filter: '"99"' } });
    backend.elements.push(failRepo);

    const lines: RunLine[] = [];
    const ok = await runFlow(backend, failRepo, {
      onLine: (line) => lines.push(line),
      projects: [db, backend],
      runEntityAction: vi.fn(async () => ({ ok: false as const, message: "That row no longer exists." })),
    });
    expect(ok).toBe(false);
    expect(lines.some((line) => line.level === "error" && line.text.includes("That row no longer exists."))).toBe(true);
    expect(lines.some((line) => line.level === "response" && line.text.includes("500"))).toBe(true);

    // Missing Id on Update
    let missingIdRepo = buildElement("repositoryAction", "MissingIdUpdate") as RepositoryActionElement;
    missingIdRepo = insertOnEdge(missingIdRepo, missingIdRepo.edges[0].id, "entityAction", 200, 100);
    const n2 = missingIdRepo.nodes.find((n) => n.type === "entityAction")!;
    missingIdRepo = patchNode(missingIdRepo, n2.id, { props: { entityId: jobGrade.id, action: "Update", values: '{"Name":"X"}' } });
    backend.elements.push(missingIdRepo);

    const lines2: RunLine[] = [];
    const ok2 = await runFlow(backend, missingIdRepo, {
      onLine: (line) => lines2.push(line),
      projects: [db, backend],
      runEntityAction: vi.fn(async () => ({ ok: true as const, id: "1" })),
    });
    expect(ok2).toBe(false);
    expect(lines2.some((line) => line.level === "error" && line.text.includes("requires a record Id"))).toBe(true);
  });
});
