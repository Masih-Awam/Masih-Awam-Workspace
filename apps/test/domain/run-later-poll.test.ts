import { describe, expect, it } from "vitest";
import { buildElement, createProject } from "../../src/domain/factories";
import { addNode, connect, patchNode } from "../../src/domain/flow";
import { createId } from "../../src/domain/ids";
import type { ExternalServiceElement, Parameter, RepositoryActionElement, ServerActionElement, StructureElement } from "../../src/domain/model";
import { createRestfulDemo } from "../../src/domain/restful-demo";
import { runFlow, type RunLine } from "../../src/domain/run";
import { validateProject } from "../../src/domain/validate";

const field = (name: string): Parameter => ({ id: createId(), name, dataType: "text" });
const asStructure = (name: string, target: StructureElement): Parameter => ({ id: createId(), name, dataType: "structure", refStructureId: target.id });

/**
 * The way a poll is built from the parts the editor has: a Server Action reads the status through a Repository
 * Action, which calls an External Service, and while the status is still "pending" it runs itself again later.
 */
function pollingProject() {
  const demo = createRestfulDemo();
  const service = demo.find((element): element is ExternalServiceElement => element.kind === "externalService")!;
  const apiObject = demo.find((element): element is StructureElement => element.kind === "structure" && element.name === "ApiObject")!;
  const objectKey = demo.find((element): element is StructureElement => element.kind === "structure" && element.name === "ObjectKey")!;
  const get = service.operations.find((operation) => operation.name === "Get")!;

  // Repository: read one object through the service.
  const keyInput = asStructure("Key", objectKey);
  const resultOutput = asStructure("Result", apiObject);
  let check = buildElement("repositoryAction", "CheckObject") as RepositoryActionElement;
  check = { ...check, inputs: [keyInput], outputs: [resultOutput] };
  check = addNode(check, "callExternalService", 200, 150);
  const call = check.nodes[check.nodes.length - 1];
  check = patchNode(check, call.id, { props: { serviceId: service.id, operationId: get.id, [`in:${service.inputs[0].id}`]: "Key", [`out:${service.outputs[0].id}`]: resultOutput.id } });
  const [start, end] = [check.nodes.find((node) => node.type === "start")!, check.nodes.find((node) => node.type === "end")!];
  check = connect(connect(check, start.id, "out", call.id), call.id, "out", end.id);
  check = { ...check, edges: check.edges.filter((edge) => !(edge.from === start.id && edge.to === end.id)) };

  // Logic: its own structures, since Logic never uses the Repository's.
  const logic = (name: string, attributes: Parameter[]): StructureElement => ({ ...(buildElement("structure", name) as StructureElement), layer: "logic", attributes });
  const pollRequest = logic("PollRequest", [field("id")]);
  const polled = logic("Polled", [field("name")]);
  const request = asStructure("Request", pollRequest);
  const found = asStructure("Found", polled);
  let poll = buildElement("serverAction", "PollObject") as ServerActionElement;
  poll = { ...poll, inputs: [request], locals: [found], edges: [] };
  const added = (type: "runRepositoryAction" | "if" | "runLater", props: Record<string, string>) => {
    poll = addNode(poll, type, 200, 100);
    const id = poll.nodes[poll.nodes.length - 1].id;
    poll = patchNode(poll, id, { props });
    return id;
  };
  const read = added("runRepositoryAction", { actionId: check.id, [`in:${keyInput.id}`]: "Request", [`out:${resultOutput.id}`]: found.id });
  const pending = added("if", { condition: 'Found.name = "pending"' });
  const later = added("runLater", { actionId: poll.id, [`in:${request.id}`]: "Request", wait: "30", waitUnit: "seconds", attempts: "5" });
  const pollStart = poll.nodes.find((node) => node.type === "start")!;
  const pollEnd = poll.nodes.find((node) => node.type === "end")!;
  for (const [from, port, to] of [[pollStart.id, "out", read], [read, "out", pending], [pending, "true", later], [pending, "false", pollEnd.id], [later, "scheduled", pollEnd.id], [later, "exhausted", pollEnd.id]] as const) {
    poll = connect(poll, from, port, to);
  }
  // Something that starts it with a real id: a Server Action that sets one and runs the poll.
  const seed = asStructure("Seed", pollRequest);
  let starter = buildElement("serverAction", "StartPolling") as ServerActionElement;
  starter = { ...starter, locals: [seed], edges: [] };
  starter = addNode(starter, "assign", 200, 100);
  const assign = starter.nodes[starter.nodes.length - 1].id;
  starter = patchNode(starter, assign, { assignments: [{ id: createId(), variableId: seed.id, field: "id", value: '"abc"' }] });
  starter = addNode(starter, "runServerAction", 200, 200);
  const runPoll = starter.nodes[starter.nodes.length - 1].id;
  starter = patchNode(starter, runPoll, { props: { actionId: poll.id, [`in:${request.id}`]: "Seed" } });
  const startNode = starter.nodes.find((node) => node.type === "start")!;
  const endNode = starter.nodes.find((node) => node.type === "end")!;
  for (const [from, to] of [[startNode.id, assign], [assign, runPoll], [runPoll, endNode.id]] as const) starter = connect(starter, from, "out", to);
  const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
  project.elements = [...demo, check, pollRequest, polled, poll, starter];
  return { project, poll, starter };
}

describe("a poll built from a Server Action, a Repository Action and an External Service", () => {
  it("is a valid project, with nothing the editor would flag", () => {
    const { project } = pollingProject();
    expect(validateProject(project).filter((issue) => issue.severity === "error").map((issue) => issue.message)).toEqual([]);
  });
  it("reads the status each time, hands the same input to the next run, and stops once it is ready", async () => {
    const { project, poll, starter } = pollingProject();
    const urls: string[] = [];
    const fetcher = (async (url: string) => {
      urls.push(url);
      return new Response(JSON.stringify({ id: "abc", name: urls.length < 3 ? "pending" : "ready" }));
    }) as unknown as typeof fetch;
    const lines: RunLine[] = [];
    const ok = await runFlow(project, starter, { onLine: (line) => lines.push(line), fetch: fetcher });
    const texts = lines.map((line) => line.text);
    expect(lines.filter((line) => line.level === "error").map((line) => line.text)).toEqual([]);
    expect(ok).toBe(true);
    // Three reads: the first run and two scheduled ones, the last of which found it ready.
    expect(urls).toHaveLength(3);
    // The id it started with reaches every scheduled run: the inputs of Run Later are handed over.
    expect(urls).toEqual(Array(3).fill("https://api.restful-api.dev/objects/abc"));
    expect(poll.name).toBe("PollObject");
    expect(texts.filter((text) => /^(Scheduled [A-Z]|After)/.test(text))).toEqual([
      "Scheduled PollObject in 30s (attempt 1 of 5)",
      "After 30s: running PollObject (attempt 1 of 5)",
      "Scheduled PollObject in 1m (attempt 2 of 5)",
      "After 1m 30s: running PollObject (attempt 2 of 5)",
    ]);
  });
});
