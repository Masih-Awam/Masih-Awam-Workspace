import { buildElement } from "./factories";
import { addNode, connect, isRequiredEdge, newServiceFlow, patchNode, type NodePatch } from "./flow";
import { createId } from "./ids";
import type { Assignment, ExposedServiceElement, ExternalServiceElement, ModelElement, NodeType, OperationParam, Parameter, RepositoryActionElement, ServerActionElement, ServiceOperation, StructureElement } from "./model";

const field = (name: string, type: Partial<Parameter> & Pick<Parameter, "dataType">): Parameter => ({ id: createId(), name, ...type });

function structure(name: string, attributes: Parameter[]): StructureElement {
  return { ...(buildElement("structure", name) as StructureElement), layer: "repository", attributes };
}

/** A name that stays the same for these examples, so the flows can be found and replaced when the example changes. */
export const RESTFUL_DEMO_NAMES = ["RestfulApi", "TryRestfulApi", "ApiObject", "ApiObjectInput", "ObjectData", "ObjectKey", "RunRestfulDemo"] as const;

/**
 * A working example to try with Run: an External Service for restful-api.dev, a free public API that keeps what
 * it is given, and a Repository Action that creates an object, reads it back, changes it and deletes it.
 *
 * The service does the work of talking to the API, so the action only hands over structures. Its inputs are a Key
 * (which object) and a Body (what to send), its flow turns the Body into JSON, makes the call, and turns the answer
 * into its output, and each operation says which parts of that it uses. Anyone can see that API's data, so
 * nothing private is sent.
 */
export function createRestfulDemo(): ModelElement[] {
  const data = structure("ObjectData", [field("year", { dataType: "integer" })]);
  const object = structure("ApiObject", [field("id", { dataType: "text" }), field("name", { dataType: "text" }), field("data", { dataType: "structure", refStructureId: data.id })]);
  const objectInput = structure("ApiObjectInput", [field("name", { dataType: "text" }), field("data", { dataType: "structure", refStructureId: data.id })]);
  const key = structure("ObjectKey", [field("id", { dataType: "text" })]);

  const asStructure = (name: string, target: StructureElement): Parameter => ({ id: createId(), name, dataType: "structure", refStructureId: target.id });
  const keyInput = asStructure("Key", key);
  const bodyInput = asStructure("Body", objectInput);
  const result = asStructure("Result", object);

  const idParam: OperationParam = { id: createId(), name: "id", in: "path", dataType: "text", required: true, value: "Key.id" };
  const operation = (name: string, httpMethod: ServiceOperation["httpMethod"], route: string, patch: Partial<ServiceOperation> = {}): ServiceOperation => ({
    id: createId(),
    name,
    httpMethod,
    route,
    actionId: "",
    ...patch,
  });
  const sendsBody = { body: "JSONSerialize1.JSON" };
  const create = operation("Create", "POST", "/objects", sendsBody);
  const get = operation("Get", "GET", "/objects/{id}", { params: [idParam] });
  const update = operation("Update", "PUT", "/objects/{id}", { params: [{ ...idParam, id: createId() }], ...sendsBody });
  const remove = operation("Delete", "DELETE", "/objects/{id}", { params: [{ ...idParam, id: createId() }] });

  // Start, JSON Serialize (Body), REST, JSON Deserialize (to Result), End.
  const base: ExternalServiceElement = {
    ...(buildElement("externalService", "RestfulApi") as ExternalServiceElement),
    protocol: "rest",
    address: "https://api.restful-api.dev",
    operations: [create, get, update, remove],
    inputs: [keyInput, bodyInput],
    outputs: [result],
    ...newServiceFlow("rest"),
  };
  const [start, rest, end] = base.nodes;
  let service: ExternalServiceElement = { ...base, edges: base.edges.filter((edge) => isRequiredEdge(base, edge)) };
  const addStep = (type: NodeType, y: number, patch: NodePatch): string => {
    service = addNode(service, type, 200, y);
    const id = service.nodes[service.nodes.length - 1].id;
    service = patchNode(service, id, patch);
    return id;
  };
  const serialize = addStep("jsonSerialize", 140, { props: { data: bodyInput.id } });
  const deserialize = addStep("jsonDeserialize", 340, { props: { json: `${rest.name}.Response`, target: result.id } });
  service = { ...service, nodes: service.nodes.map((node) => (node.id === rest.id ? { ...node, y: 240 } : node.id === end.id ? { ...node, y: 440 } : node)) };
  for (const [from, to] of [[start.id, serialize], [serialize, rest.id], [rest.id, deserialize], [deserialize, end.id]] as const) service = connect(service, from, "out", to);

  const payload = asStructure("Payload", objectInput);
  const keyLocal = asStructure("Key", key);
  const created = asStructure("Created", object);
  const baseAction = buildElement("repositoryAction", "TryRestfulApi") as RepositoryActionElement;
  const [actionStart, actionEnd] = baseAction.nodes;
  let action: RepositoryActionElement = { ...baseAction, locals: [payload, keyLocal, created], edges: baseAction.edges.filter((edge) => isRequiredEdge(baseAction, edge)) };
  let previous = actionStart.id;
  let y = 120;
  const add = (type: NodeType, patch: NodePatch): string => {
    action = addNode(action, type, 200, y);
    const added = action.nodes[action.nodes.length - 1];
    action = connect(patchNode(action, added.id, patch), previous, "out", added.id);
    previous = added.id;
    y += 110;
    return added.name;
  };
  const assign = (...items: [Parameter, string | undefined, string][]) => {
    const assignments: Assignment[] = items.map(([variable, fieldPath, value]) => ({ id: createId(), variableId: variable.id, ...(fieldPath ? { field: fieldPath } : {}), value }));
    add("assign", { assignments });
  };
  const call = (op: ServiceOperation, inputs: Parameter[], output?: Parameter): string => {
    const props: Record<string, string> = { serviceId: service.id, operationId: op.id };
    for (const input of inputs) props[`in:${input.id}`] = input.name === "Key" ? "Key" : "Payload";
    if (output) props[`out:${output.id}`] = created.id;
    return add("callExternalService", { props });
  };
  const log = (message: string) => add("log", { props: { message } });

  assign([payload, "name", '"Claude test"'], [payload, "data.year", "2026"]);
  call(create, [bodyInput], result);
  log('"Created " + Created.name + " with the id " + Created.id');
  assign([keyLocal, "id", "Created.id"]);
  call(get, [keyInput], result);
  log('"Read back: " + Created.name');
  assign([payload, "name", '"Claude test (changed)"']);
  call(update, [keyInput, bodyInput], result);
  log('"Changed to: " + Created.name');
  const deleteCall = call(remove, [keyInput]);
  log(`"Deleted, the API answered " + IntegerToText(${deleteCall}.Status)`);
  action = connect(action, previous, "out", actionEnd.id);
  action = { ...action, nodes: action.nodes.map((node) => (node.id === actionEnd.id ? { ...node, y } : node)) };

  return [data, object, objectInput, key, service, action];
}

/**
 * Gives the Invoice example a way in from the top, to try that Run goes all the way down: an operation of its API
 * (a handler) runs a Server Action, which runs TryRestfulApi, which calls the RestfulApi service. Does nothing when
 * the pieces are not there or it is already added.
 */
export function withRestfulHandler(elements: ModelElement[]): ModelElement[] {
  const repository = elements.find((element) => element.kind === "repositoryAction" && element.name === "TryRestfulApi");
  const api = elements.find((element): element is ExposedServiceElement => element.kind === "exposedService" && element.name === "InvoicesApi");
  if (!repository || !api || elements.some((element) => element.name === "RunRestfulDemo")) return elements;

  const base = buildElement("serverAction", "RunRestfulDemo") as ServerActionElement;
  const [start, end] = base.nodes;
  let action: ServerActionElement = { ...base, edges: [] };
  action = addNode(action, "runRepositoryAction", 200, 120);
  const run = action.nodes[action.nodes.length - 1].id;
  action = patchNode(action, run, { props: { actionId: repository.id } });
  action = connect(connect(action, start.id, "out", run), run, "out", end.id);
  action = { ...action, nodes: action.nodes.map((node) => (node.id === end.id ? { ...node, y: 240 } : node)) };

  const operation: ServiceOperation = { id: createId(), name: "TryRestful", httpMethod: "GET", route: "/restful-demo", actionId: action.id };
  return [...elements.map((element) => (element === api ? { ...api, operations: [...api.operations, operation] } : element)), action];
}
