import { describe, expect, it } from "vitest";
import { HTTP_STATUSES } from "../../src/domain/http-status";
import { alignInvoiceRepositoryFlow } from "../../src/domain/invoice-workflows";
import { upgradeProjects } from "../../src/domain/migrate";
import { buildElement, createProject } from "../../src/domain/factories";
import { NODE_DEFS, addNode, connect, insertOnEdge, nodesFor, patchNode, placeNode, removeEdge, removeNode, withDefaultExceptionHandler } from "../../src/domain/flow";
import type { ExternalServiceElement, RepositoryActionElement, ServerActionElement } from "../../src/domain/model";
import { runFlow, type RunLine } from "../../src/domain/run";
import { validateProject } from "../../src/domain/validate";

const project = () => createProject({ name: "Test", description: "", kind: "backend", stackId: "go", colorId: "blue" });
const run = async (p: ReturnType<typeof project>, action: ServerActionElement | RepositoryActionElement | ExternalServiceElement, fetch?: typeof globalThis.fetch) => {
  const lines: RunLine[] = [];
  const ok = await runFlow(p, action, { onLine: (line) => lines.push(line), fetch });
  return { ok, lines };
};

const externalService = () => {
  const fresh = buildElement("externalService", "Upstream") as ExternalServiceElement;
  const service = placeNode(fresh, "restService", 200, 120, fresh.edges[0].id);
  return { ...service, address: "https://upstream.example", operations: [{ id: "probe", name: "Probe", httpMethod: "GET" as const, route: "/status", actionId: "" }] };
};
const response = (lines: RunLine[]) => lines.filter((line) => line.level === "response");

describe("HTTP response simulation", () => {
  it.each(["repositoryAction", "externalService"] as const)("keeps one linked exception path when dropping nodes from the %s toolbox", (kind) => {
    const p = project();
    const action = buildElement(kind, "Storage") as RepositoryActionElement | ExternalServiceElement;
    const handler = action.nodes.find((node) => node.type === "exceptionHandler")!;
    const raise = action.nodes.find((node) => node.type === "raiseException")!;
    const link = action.edges.find((edge) => edge.from === handler.id)!;
    expect(link).toMatchObject({ to: raise.id, port: "out" });
    expect(nodesFor(kind).map((node) => node.type)).toEqual(expect.arrayContaining(["exceptionHandler", "raiseException"]));
    expect(removeNode(action, handler.id)).toBe(action);
    expect(removeNode(action, raise.id)).toBe(action);
    expect(removeEdge(action, link.id)).toBe(action);
    expect(insertOnEdge(action, link.id, "log", 0, 0)).toBe(action);
    expect(connect(action, handler.id, "out", action.nodes[1].id)).toBe(action);
    // The handler starts on its own, so nothing can be connected into it.
    expect(connect(action, action.nodes[0].id, "out", handler.id)).toBe(action);

    const movedHandler = placeNode(action, "exceptionHandler", 310, 140, action.edges[0].id);
    const moved = placeNode(movedHandler, "raiseException", 320, 280);
    expect(moved.nodes.filter((node) => node.type === "exceptionHandler")).toEqual([{ ...handler, x: 310, y: 140 }]);
    expect(moved.nodes.filter((node) => node.type === "raiseException")).toEqual([{ ...raise, x: 320, y: 280 }]);
    expect(moved.edges).toEqual(action.edges);

    const issues = (flow: typeof action) => validateProject({ ...p, elements: [flow] });
    const needsPair = (flow: typeof action) => issues(flow).some((issue) => issue.message.includes("needs exactly one Exception Handler and one Raise Exception"));
    const missingRaise = { ...action, nodes: action.nodes.filter((node) => node !== raise), edges: action.edges.filter((edge) => edge !== link) };
    expect(needsPair(moved)).toBe(false);
    expect(needsPair(missingRaise)).toBe(true);
    expect(needsPair(placeNode(missingRaise, "raiseException", 320, 280))).toBe(false);
    expect(needsPair(addNode(action, "raiseException", 0, 0))).toBe(true);
    expect(issues({ ...action, edges: missingRaise.edges }).some((issue) => issue.message.includes("must connect directly to Raise Exception"))).toBe(true);
  });
  it("does not require an exception in Logic", () => {
    const p = project();
    p.elements.push(buildElement("serverAction", "Logic"));
    expect(validateProject(p)).toEqual([]);
  });
  it("inlines a saved named exception and preserves its 401 response", async () => {
    const p = project();
    const exception = {
      id: "auth-exception", name: "NotSignedIn", kind: "exception" as const,
      status: 401, message: 'Sign in as "Finance"', detail: "Session expired", challenge: 'Bearer realm="invoice"',
    };
    let before = buildElement("serverAction", "Act") as ServerActionElement;
    before = insertOnEdge(before, before.edges[0].id, "raiseException", 0, 0);
    const raise = before.nodes.find((node) => node.type === "raiseException")!;
    before = patchNode(before, raise.id, { props: { exceptionId: exception.id } });
    const legacy = {
      ...p,
      elements: [...p.elements, exception, before],
      folders: [
        { id: "auth", scope: "exceptions", name: "Auth" },
        { id: "logic", scope: "server-actions", name: "Logic" },
      ],
    };
    const [upgraded] = upgradeProjects([legacy]);
    expect(upgraded.elements.some((entry) => entry.id === exception.id)).toBe(false);
    expect(upgraded.folders).toEqual([legacy.folders[1]]);
    const action = upgraded.elements.find((entry): entry is ServerActionElement => entry.id === before.id && entry.kind === "serverAction")!;
    expect(action.nodes.find((node) => node.id === raise.id)?.props).toEqual({
      status: "401", message: '"Sign in as ""Finance"""', detail: '"Session expired"', challenge: 'Bearer realm="invoice"',
    });
    const result = await run(upgraded, action);
    expect(result.ok).toBe(false);
    const output = response(result.lines)[0];
    expect(output.text).toContain("401 Unauthorized");
    expect(JSON.parse(output.detail!)).toEqual({
      headers: { "Content-Type": "application/problem+json", "WWW-Authenticate": 'Bearer realm="invoice"' },
      body: { type: "about:blank", title: "Unauthorized", status: 401, detail: 'Sign in as "Finance"\nSession expired' },
    });

    const override = patchNode(before, raise.id, { props: { status: "403", message: '"Use this message"', detail: '""', challenge: "" } });
    const [migratedOverride] = upgradeProjects([{ ...legacy, elements: [...p.elements, exception, override] }]);
    const overridden = migratedOverride.elements.find((entry): entry is ServerActionElement => entry.id === before.id && entry.kind === "serverAction")!;
    expect(overridden.nodes.find((node) => node.id === raise.id)?.props).toEqual({
      status: "403", message: '"Use this message"', detail: '""', challenge: "",
    });
  });
  it("lets Logic select a 4xx directly without a named exception", async () => {
    const p = project();
    let action = buildElement("serverAction", "Act") as ServerActionElement;
    action = insertOnEdge(action, action.edges[0].id, "raiseException", 0, 0);
    action = patchNode(action, action.nodes.find((n) => n.type === "raiseException")!.id, { props: { status: "401", message: '"Sign in"', detail: '"Session expired"', challenge: "Bearer" } });
    p.elements.push(action);
    const result = await run(p, action);
    expect(result.ok).toBe(false);
    expect(JSON.parse(response(result.lines)[0].detail!)).toEqual({ headers: { "Content-Type": "application/problem+json", "WWW-Authenticate": "Bearer" }, body: { type: "about:blank", title: "Unauthorized", status: 401, detail: "Sign in\nSession expired" } });
    expect(validateProject(p).some((issue) => issue.severity === "error")).toBe(false);
  });
  it.each([400, 422])("returns field errors for validation status %s", async (status) => {
    const p = project();
    let action = buildElement("serverAction", "Act") as ServerActionElement;
    action = insertOnEdge(action, action.edges[0].id, "raiseException", 0, 0);
    action = patchNode(action, action.nodes.find((n) => n.type === "raiseException")!.id, { props: { status: String(status), message: '"Invalid input"', validationErrors: JSON.stringify([{ pointer: "#/email", detail: "Invalid email" }]) } });
    p.elements.push(action);
    const result = await run(p, action);
    expect(JSON.parse(response(result.lines)[0].detail!).body).toMatchObject({ status, detail: "Invalid input", errors: [{ pointer: "#/email", detail: "Invalid email" }] });
  });
  it("does not return stale field errors for other statuses", async () => {
    const p = project();
    let action = buildElement("serverAction", "Act") as ServerActionElement;
    action = insertOnEdge(action, action.edges[0].id, "raiseException", 0, 0);
    action = patchNode(action, action.nodes.find((n) => n.type === "raiseException")!.id, { props: { status: "403", validationErrors: JSON.stringify([{ pointer: "#/email", detail: "Invalid email" }]) } });
    p.elements.push(action);
    const result = await run(p, action);
    expect(JSON.parse(response(result.lines)[0].detail!).body).not.toHaveProperty("errors");
  });
  it("validates incomplete field errors before running", () => {
    const p = project();
    let action = buildElement("serverAction", "Act") as ServerActionElement;
    action = insertOnEdge(action, action.edges[0].id, "raiseException", 0, 0);
    action = patchNode(action, action.nodes.find((n) => n.type === "raiseException")!.id, { props: { status: "400", validationErrors: JSON.stringify([{ pointer: "email", detail: "" }]) } });
    p.elements.push(action);
    expect(validateProject(p).some((issue) => issue.message.includes("valid JSON Pointer"))).toBe(true);
  });
  it("continues after informational response and suppresses bodies for 204", async () => {
    const p = project();
    let action = buildElement("serverAction", "Act") as ServerActionElement;
    action = insertOnEdge(action, action.edges[0].id, "httpInformational", 0, 0);
    const info = action.nodes.find((n) => n.type === "httpInformational")!;
    action = patchNode(action, info.id, { props: { status: "103" } });
    const edge = action.edges.find((e) => e.from === info.id)!;
    action = insertOnEdge(action, edge.id, "httpResponse", 0, 0);
    action = patchNode(action, action.nodes.find((n) => n.type === "httpResponse")!.id, { props: { status: "204", body: '"secret"' } });
    p.elements.push(action);
    const result = await run(p, action);
    expect(result.ok).toBe(true);
    expect(response(result.lines).map((line) => line.text)).toEqual(["HTTP 103 Early Hints (informational)", "HTTP 204 No Content"]);
    expect(response(result.lines)[1].detail).not.toContain("secret");
  });
  it("requires a Location for redirect responses", () => {
    const p = project();
    let action = buildElement("serverAction", "Act") as ServerActionElement;
    action = insertOnEdge(action, action.edges[0].id, "httpResponse", 0, 0);
    action = patchNode(action, action.nodes.find((n) => n.type === "httpResponse")!.id, { props: { status: "302" } });
    p.elements.push(action);
    expect(validateProject(p).some((issue) => issue.message.includes("needs a Location"))).toBe(true);
  });
  const statusTitles = Object.entries(HTTP_STATUSES)
    .filter(([code]) => Number(code) >= 500)
    .map(([code, title]) => [Number(code), title] as const);

  it.each([...statusTitles, [599, "Server Error"] as const])("preserves upstream %s and returns its public HTTP title", async (status, title) => {
    const p = project();
    const service = externalService();
    p.elements.push(service);
    const { ok, lines } = await run(p, service, async () => new Response("Private upstream detail", { status, statusText: "Private title" }));
    expect(ok).toBe(false);
    expect(response(lines)[0].text).toBe(`HTTP ${status} ${title}`);
    expect(JSON.parse(response(lines)[0].detail!)).toEqual({ headers: { "Content-Type": "application/problem+json" }, body: { type: "about:blank", title, status } });
    expect(lines.some((line) => line.level === "error" && line.detail === "Private upstream detail")).toBe(true);
  });

  it("preserves an upstream error across both Repository handlers even with Keep going enabled", async () => {
    const p = project();
    const service = externalService();
    let repository = buildElement("repositoryAction", "Storage") as RepositoryActionElement;
    repository = insertOnEdge(repository, repository.edges[0].id, "callExternalService", 0, 0);
    repository = patchNode(repository, repository.nodes.find((node) => node.type === "callExternalService")!.id, {
      props: { serviceId: service.id, operationId: "probe", keepGoing: "true" },
    });
    let logic = buildElement("serverAction", "Act") as ServerActionElement;
    logic = insertOnEdge(logic, logic.edges[0].id, "runRepositoryAction", 0, 0);
    logic = patchNode(logic, logic.nodes.find((node) => node.type === "runRepositoryAction")!.id, { props: { actionId: repository.id } });
    p.elements.push(service, repository, logic);
    const { ok, lines } = await run(p, logic, async () => new Response(null, { status: 503 }));
    expect(ok).toBe(false);
    expect(response(lines).map((line) => line.text)).toEqual(["HTTP 503 Service Unavailable"]);
    expect(lines.filter((line) => line.text.startsWith("Handling exception")).map((line) => line.text)).toEqual([
      "Handling exception in Upstream",
      "Handling exception in Storage",
    ]);
    expect(validateProject(p)).toEqual([]);
  });

  it.each([
    [502, new TypeError("Failed to fetch")],
    [504, new DOMException("The request took too long", "TimeoutError")],
  ] as const)("maps a transport failure to %s", async (status, error) => {
    const p = project();
    const service = externalService();
    p.elements.push(service);
    const { ok, lines } = await run(p, service, async () => { throw error; });
    expect(ok).toBe(false);
    expect(JSON.parse(response(lines)[0].detail!).body).toEqual({ type: "about:blank", title: HTTP_STATUSES[status], status });
    expect(lines.some((line) => line.level === "error" && line.text.includes(error.message))).toBe(true);
  });

  it("preserves a known 503 when its response body cannot be read", async () => {
    const p = project();
    const service = externalService();
    const broken = new ReadableStream({ start(controller) { controller.error(new TypeError("Connection reset")); } });
    const { ok, lines } = await run(p, service, async () => new Response(broken, { status: 503 }));
    expect(ok).toBe(false);
    expect(response(lines)[0].text).toBe("HTTP 503 Service Unavailable");
    expect(lines.some((line) => line.level === "error" && line.detail?.includes("Connection reset"))).toBe(true);
  });

  it("accepts an empty successful HTTP response", async () => {
    const p = project();
    const service = externalService();
    const { ok, lines } = await run(p, service, async () => new Response(null, { status: 204 }));
    expect(ok).toBe(true);
    expect(response(lines)).toEqual([]);
    expect(lines.some((line) => line.level === "error")).toBe(false);
  });

  it("migrates a single-node handler and old manual branches to the automatic pair", () => {
    const p = project();
    const fresh = buildElement("repositoryAction", "Storage") as RepositoryActionElement;
    const handler = fresh.nodes.find((node) => node.type === "exceptionHandler")!;
    const single = { ...fresh, nodes: fresh.nodes.filter((node) => node.type !== "raiseException"), edges: fresh.edges.filter((edge) => edge.from !== handler.id) };
    let legacy = insertOnEdge({ ...single, id: "legacy" }, single.edges[0].id, "raiseException", 0, 0);
    const manualRaise = legacy.nodes.find((node) => node.type === "raiseException")!;
    legacy = patchNode(legacy, manualRaise.id, { props: { status: "505", message: "old", detail: "old" } });
    let logic = buildElement("serverAction", "Logic") as ServerActionElement;
    logic = insertOnEdge(logic, logic.edges[0].id, "raiseException", 0, 0);
    logic = patchNode(logic, logic.nodes.find((node) => node.type === "raiseException")!.id, { props: { message: '"Client message"' } });
    p.elements.push(single, legacy, logic);
    const upgraded = upgradeProjects([p])[0];
    const upgradedSingle = upgraded.elements.find((entry) => entry.id === single.id) as RepositoryActionElement;
    const upgradedLegacy = upgraded.elements.find((entry) => entry.id === legacy.id) as RepositoryActionElement;
    const upgradedLogic = upgraded.elements.find((entry) => entry.id === logic.id) as ServerActionElement;
    const generated = upgradedSingle.nodes.find((node) => node.type === "raiseException")!;
    expect(upgradedSingle.edges).toEqual([single.edges[0], expect.objectContaining({ from: handler.id, to: generated.id })]);
    expect(upgradedLegacy.nodes.filter((node) => node.type === "exceptionHandler")).toEqual([handler]);
    expect(upgradedLegacy.nodes.filter((node) => node.type === "raiseException")).toEqual([manualRaise]);
    // The node that led to its own Raise Exception still does, and the handler now leads there too.
    expect(upgradedLegacy.edges).toEqual([legacy.edges[0], expect.objectContaining({ from: handler.id, to: manualRaise.id })]);
    expect(upgradedLogic.nodes.find((node) => node.type === "raiseException")?.props.message).toBe('"Client message"');
  });
  it("keeps the Exception Handler on its own, and lets any node lead to Raise Exception", async () => {
    const p = project();
    const fresh = buildElement("repositoryAction", "Storage") as RepositoryActionElement;
    const handler = fresh.nodes.find((node) => node.type === "exceptionHandler")!;
    const raise = fresh.nodes.find((node) => node.type === "raiseException")!;
    const start = fresh.nodes.find((node) => node.type === "start")!;
    expect(NODE_DEFS.exceptionHandler.hasInput).toBe(false);
    expect(fresh.edges.some((edge) => edge.to === handler.id)).toBe(false);

    // A flow saved with a line into the handler has it moved to Raise Exception, and keeps the handler's own line.
    const entry = fresh.edges.find((edge) => edge.from === start.id)!;
    const stale = { ...fresh, edges: fresh.edges.map((edge) => (edge === entry ? { ...edge, to: handler.id } : edge)) };
    expect(validateProject({ ...p, elements: [stale] }).map((issue) => issue.message)).toContain(`${handler.name} in Storage starts on its own, so nothing can lead into it. Lead to Raise Exception instead.`);
    const mended = withDefaultExceptionHandler(stale);
    expect(mended.edges.some((edge) => edge.to === handler.id)).toBe(false);
    expect(mended.edges.find((edge) => edge.from === start.id)?.to).toBe(raise.id);
    expect(mended.edges.filter((edge) => edge.from === handler.id)).toHaveLength(1);
    expect(withDefaultExceptionHandler(mended)).toBe(mended);

    // Going straight to Raise Exception is fine, and fails the run the way any failure does.
    const direct = connect(fresh, start.id, "out", raise.id);
    expect(direct.edges.find((edge) => edge.from === start.id)?.to).toBe(raise.id);
    expect(validateProject({ ...p, elements: [direct] }).filter((issue) => issue.severity === "error")).toEqual([]);
    p.elements.push(direct);
    const result = await run(p, direct);
    expect(result.ok).toBe(false);
    expect(result.lines.filter((line) => line.level === "step").map((line) => line.text)).toEqual(["Start", raise.name]);
    expect(response(result.lines)[0].text).toContain("500");
  });
  it("aligns the saved Invoice main and exception lanes without editing their graph", () => {
    const service = externalService();
    const old = { ...service, nodes: service.nodes.map((node) => node.type === "end" ? { ...node, x: 590, y: 170 } : node) };
    const aligned = alignInvoiceRepositoryFlow(old);
    const byType = (type: string) => aligned.nodes.find((node) => node.type === type)!;
    const [start, rest, end] = ["start", "restService", "end"].map(byType);
    const [handler, raise] = ["exceptionHandler", "raiseException"].map(byType);
    expect([start.x, rest.x, end.x]).toEqual([start.x, start.x, start.x]);
    expect(rest.y).toBeGreaterThan(start.y + 40);
    expect(end.y).toBeGreaterThan(rest.y + 52);
    expect(handler.x).toBe(raise.x);
    expect(raise.y).toBeGreaterThan(handler.y + 52);
    expect(aligned.edges).toBe(old.edges);
    expect(aligned.operations).toBe(old.operations);
  });
  it("routes repository failures through its handler while preserving the original message", async () => {
    const p = project();
    let repository = buildElement("repositoryAction", "Storage") as RepositoryActionElement;
    repository = insertOnEdge(repository, repository.edges[0].id, "entityAction", 0, 0);
    p.elements.push(repository);
    const result = await run(p, repository);
    expect(result.ok).toBe(false);
    expect(result.lines.filter((line) => line.level === "step").map((line) => line.text).slice(-2)).toEqual(
      repository.nodes.filter((node) => node.type === "exceptionHandler" || node.type === "raiseException").map((node) => node.name),
    );
    expect(result.lines.some((line) => line.level === "error" && line.text.includes("database"))).toBe(true);
    expect(response(result.lines)[0].text).toContain("500");
    expect(response(result.lines)[0].detail).not.toContain("database");
  });
  it("does not execute the exception handler on success", async () => {
    const p = project();
    const repository = buildElement("repositoryAction", "Storage") as RepositoryActionElement;
    p.elements.push(repository);
    const result = await run(p, repository);
    expect(result.ok).toBe(true);
    expect(result.lines.some((line) => line.text.includes("Handling exception"))).toBe(false);
    expect(validateProject(p).filter((issue) => issue.severity === "warning")).toEqual([]);
  });
  it("logs repository errors internally and returns a generic 500", async () => {
    const p = project();
    let repository = buildElement("repositoryAction", "Storage") as RepositoryActionElement;
    repository = insertOnEdge(repository, repository.edges[0].id, "entityAction", 0, 0);
    let action = buildElement("serverAction", "Act") as ServerActionElement;
    action = insertOnEdge(action, action.edges[0].id, "runRepositoryAction", 0, 0);
    action = patchNode(action, action.nodes.find((n) => n.type === "runRepositoryAction")!.id, { props: { actionId: repository.id } });
    p.elements.push(repository, action);
    const result = await run(p, action);
    expect(result.ok).toBe(false);
    expect(result.lines.some((line) => line.level === "error" && line.text.includes("database"))).toBe(true);
    expect(response(result.lines)[0].text).toContain("500");
    expect(response(result.lines)[0].detail).not.toContain("database");
  });
});
