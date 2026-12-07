import { describe, expect, it } from "vitest";
import {
  describeNode,
  insertOnEdge,
  isServiceNode,
  nodeOutputs,
  patchNode,
  newServiceFlow,
  placeNode,
  removeNode } from "../../src/domain/flow";
import { upgradeProjects } from "../../src/domain/migrate";
import {  scopeFor } from "../../src/domain/expression-catalog";
import { addOperation, addParam, authTypesFor, serializedBodies, valuePaths, addressProblem, authProblems, changeAuthType, defaultAuth, patchParam, pathNames, sendsBody, setSecret, changeProtocol, changeTlsMode, defaultTls, patchOperation, setTlsFile, tlsProblems, protocolProblem, protocolsFor, removeOperation, routeProblem, protocolOf } from "../../src/domain/services";
import type { ExposedServiceElement, ExternalServiceElement } from "../../src/domain/model";
import { buildElement,  createProject } from "../../src/domain/factories";
import {  type FlowNode } from "../../src/domain/model";
import type {  ModelElement, RepositoryActionElement, ServerActionElement, StructureElement, VariableElement } from "../../src/domain/model";
import { nodeTarget, nodesFor } from "../../src/domain/flow";
import { validateProject } from "../../src/domain/validate";


const backendProject = () => createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });

describe("services in several protocols", () => {
  const exposed = () => buildElement("exposedService", "Api") as ExposedServiceElement;
  const external = () => buildElement("externalService", "Mailer") as ExternalServiceElement;

  it("adds, edits, and removes operations", () => {
    let next = addOperation(addOperation(exposed()));
    expect(next.operations.map((o) => o.name)).toEqual(["Operation1", "Operation2"]);
    next = patchOperation(next, next.operations[0].id, { httpMethod: "POST", route: "/x" });
    expect(next.operations[0]).toMatchObject({ httpMethod: "POST", route: "/x" });
    expect(removeOperation(next, next.operations[0].id).operations).toHaveLength(1);
  });
  it("starts a service as REST and resets addresses and routes when the protocol changes", () => {
    const api = addOperation(exposed());
    expect([api.protocol, api.address, api.operations[0].route]).toEqual(["rest", "/api", "/"]);
    const grpc = changeProtocol(api, "grpc");
    expect([grpc.protocol, grpc.address, grpc.operations[0].route]).toEqual(["grpc", "", ""]);
    expect(changeProtocol(external(), "mqtt").address).toBe("mqtts://");
    expect(changeProtocol(external(), "amqp").address).toBe("amqps://");
    expect(changeProtocol(api, "rest")).toBe(api);
  });
  it("checks an address against its protocol, for a service we expose and one we call", () => {
    expect(addressProblem("rest", true, "/api")).toBeNull();
    expect(addressProblem("rest", true, "api")).toMatch(/base path/);
    expect(addressProblem("rest", false, "https://x.test")).toBeNull();
    expect(addressProblem("rest", false, "ftp://x")).toMatch(/https/);
    // The way around TLS is closed: plain http, ws, mqtt and amqp are refused.
    expect(addressProblem("rest", false, "http://x.test")).toMatch(/Plain http:\/\/ is not allowed/);
    expect(addressProblem("websocket", false, "ws://live.test")).toMatch(/Plain ws:\/\/ is not allowed/);
    expect(addressProblem("mqtt", false, "mqtt://broker")).toMatch(/Plain mqtt:\/\/ is not allowed/);
    expect(addressProblem("amqp", false, "amqp://broker")).toMatch(/Plain amqp:\/\/ is not allowed/);
    expect(addressProblem("httpStream", false, "http://s.test")).toMatch(/https/);
    expect(addressProblem("grpc", false, "billing.internal:50051")).toBeNull();
    expect(addressProblem("grpc", false, "billing")).toMatch(/host and port/);
    expect(addressProblem("grpc", true, "invoices.InvoiceService")).toBeNull();
    expect(addressProblem("mqtt", false, "mqtts://broker:8883")).toBeNull();
    expect(addressProblem("mqtt", false, "wss://broker/mqtt")).toBeNull();
    expect(addressProblem("mqtt", false, "broker")).toMatch(/mqtts:\/\//);
    expect(addressProblem("amqp", false, "amqps://broker:5671")).toBeNull();
    expect(addressProblem("amqp", false, "http://broker")).toMatch(/amqps:\/\//);
    expect(addressProblem("mcp", true, "/mcp")).toBeNull();
    expect(addressProblem("mcp", true, "mcp")).toMatch(/endpoint path/);
    expect(addressProblem("mcp", false, "https://tools.test/mcp")).toBeNull();
    expect(addressProblem("httpStream", true, "/stream")).toBeNull();
    expect(addressProblem("httpStream", false, "ftp://x")).toMatch(/http/);
    expect(addressProblem("websocket", true, "/ws")).toBeNull();
    expect(addressProblem("websocket", false, "wss://live.test")).toBeNull();
    expect(addressProblem("websocket", false, "https://live.test")).toMatch(/wss:\/\//);
  });
  it("needs a path for REST, a topic for MQTT, a queue for AMQP, and nothing for gRPC", () => {
    expect(routeProblem("rest", "/x")).toBeNull();
    expect(routeProblem("rest", "x")).toMatch(/starting with/);
    expect(routeProblem("mqtt", "")).toMatch(/topic/);
    expect(routeProblem("amqp", " ")).toMatch(/queue/);
    // A service we call needs the method to call; one we expose is named once, in its address.
    expect(routeProblem("grpc", "")).toMatch(/method/);
    expect(routeProblem("grpc", "", true)).toBeNull();
    expect(routeProblem("grpc", "pkg.Service/Say")).toBeNull();
    // An MCP operation is a tool named by the operation, so it has no route either.
    expect(routeProblem("mcp", "")).toBeNull();
    expect(routeProblem("httpStream", "events")).toMatch(/starting with/);
    expect(routeProblem("httpStream", "/events")).toBeNull();
    expect(routeProblem("websocket", "")).toMatch(/message type/);
  });
  it("exposes only HTTP based protocols, but can call every one", () => {
    expect(protocolsFor(true).map((p) => p.id)).toEqual(["rest", "grpc", "mcp", "httpStream", "websocket"]);
    expect(protocolsFor(false).map((p) => p.id)).toEqual(["rest", "grpc", "mcp", "httpStream", "websocket", "mqtt", "amqp"]);
    expect(protocolProblem("mqtt", true)).toMatch(/broker/);
    expect(protocolProblem("amqp", true)).toMatch(/External Service/);
    expect(protocolProblem("mqtt", false)).toBeNull();
    expect(protocolProblem("websocket", true)).toBeNull();
  });
  it("flags a service saved as exposed over a broker protocol", () => {
    const project = backendProject();
    project.elements = [{ ...exposed(), protocol: "mqtt" as const, address: "/x" }];
    expect(validateProject(project).some((i) => /cannot be exposed over MQTT/.test(i.message))).toBe(true);
  });
  it("starts each protocol with a fitting address", () => {
    expect(changeProtocol(exposed(), "mcp").address).toBe("/mcp");
    expect(changeProtocol(exposed(), "websocket").address).toBe("/ws");
    expect(changeProtocol(external(), "websocket").address).toBe("wss://");
    expect(changeProtocol(external(), "grpc").address).toBe("");
  });
  it("validates a service address and operations in TrueChange", () => {
    const project = backendProject();
    const api = { ...exposed(), address: "api" };
    const mailer = { ...external(), protocol: "mqtt" as const, address: "broker", operations: [{ id: "o", name: "Send", httpMethod: "GET" as const, route: "", actionId: "" }] };
    project.elements = [api, mailer];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /Exposed Service "Api" needs a base path/.test(m))).toBe(true);
    expect(messages.some((m) => /External Service "Mailer" needs a broker URL/.test(m))).toBe(true);
    expect(messages.some((m) => /Operation "Send" needs a topic/.test(m))).toBe(true);
  });
  it("lets only a Repository Action call an external service, and needs a real operation", () => {
    expect(nodesFor("repositoryAction").some((def) => def.type === "callExternalService")).toBe(true);
    expect(nodesFor("serverAction").some((def) => def.type === "callExternalService")).toBe(false);
    const project = backendProject();
    const mailer = { ...external(), ...newServiceFlow("rest"), address: "https://mail.test", operations: [{ id: "op1", name: "Send", httpMethod: "POST" as const, route: "/send", actionId: "" }] };
    let repo = buildElement("repositoryAction", "Mail") as RepositoryActionElement;
    repo = insertOnEdge(repo, repo.edges[0].id, "callExternalService", 200, 100);
    const node = repo.nodes[repo.nodes.length - 1];
    project.elements = [mailer, repo];
    expect(validateProject(project).some((i) => /needs an external service and one of its operations/.test(i.message))).toBe(true);
    repo = { ...repo, nodes: repo.nodes.map((n) => (n.id === node.id ? { ...n, props: { serviceId: mailer.id, operationId: "op1" } } : n)) };
    project.elements = [mailer, repo];
    expect(validateProject(project)).toEqual([]);
    let logic = buildElement("serverAction", "L") as ServerActionElement;
    logic = insertOnEdge(logic, logic.edges[0].id, "callExternalService", 200, 100);
    project.elements = [mailer, logic];
    expect(validateProject(project).some((i) => /called from a Repository Action, not a Server Action/.test(i.message))).toBe(true);
  });
  it("draws an External Service with its automatic handler and offers protocols in the toolbox", () => {
    const service = external();
    expect(service.nodes.map((n) => n.type)).toEqual(["start", "end", "exceptionHandler", "raiseException"]);
    expect(nodesFor("externalService").map((def) => def.label)).toEqual(expect.arrayContaining(["REST", "gRPC", "MCP", "HTTP Stream", "WebSocket", "MQTT", "AMQP", "End"]));
    // The same nodes as a Repository Action, except the ones that reach a table/database.
    const reach = (kind: "repositoryAction" | "externalService") => nodesFor(kind).filter((def) => !def.protocol).map((def) => def.type).sort();
    expect(reach("externalService")).toEqual(reach("repositoryAction").filter((type) => type !== "entityAction" && type !== "aggregate" && type !== "sql"));
    expect(nodesFor("externalService").some((def) => def.type === "entityAction" || def.type === "aggregate" || def.type === "sql")).toBe(false);
    expect(nodesFor("repositoryAction").some((def) => def.protocol)).toBe(false);
    expect(newServiceFlow("grpc").nodes.map((n) => n.type)).toEqual(["start", "grpcService", "end", "exceptionHandler", "raiseException"]);
  });
  it("refuses a Table Action in an External Service and a service calling itself", () => {
    const project = backendProject();
    const fresh = external();
    let service = placeNode(fresh, "restService", 200, 120, fresh.edges[0].id);
    service = { ...service, address: "https://mail.test", operations: [{ id: "op", name: "Send", httpMethod: "POST" as const, route: "/send", actionId: "" }] };
    const rest = service.nodes.find(isServiceNode)!;
    service = insertOnEdge(service, service.edges.find((edge) => edge.from === rest.id)!.id, "entityAction", 200, 200);
    project.elements = [service];
    expect(validateProject(project).some((i) => /cannot reach tables/.test(i.message))).toBe(true);
    const clean = removeNode(service, service.nodes.find((n) => n.type === "entityAction")!.id);
    const start = clean.nodes.find((node) => node.type === "start")!;
    let calling = insertOnEdge(clean, clean.edges.find((edge) => edge.from === start.id)!.id, "callExternalService", 200, 200);
    const call = calling.nodes.find((n) => n.type === "callExternalService")!;
    calling = patchNode(calling, call.id, { props: { serviceId: calling.id, operationId: "op" } });
    project.elements = [calling];
    expect(validateProject(project).some((i) => /from itself/.test(i.message))).toBe(true);
  });
  it("sets the protocol from the node dropped, and keeps one node: another protocol replaces it in place", () => {
    let service = external();
    service = placeNode(service, "grpcService", 200, 120, service.edges[0].id);
    expect(service.protocol).toBe("grpc");
    expect(service.nodes.filter(isServiceNode)).toHaveLength(1);
    expect(service.edges).toHaveLength(3);
    const before = service.nodes.find(isServiceNode)!;
    service = placeNode(service, "mqttService", 0, 0);
    const after = service.nodes.find(isServiceNode)!;
    expect(service.protocol).toBe("mqtt");
    expect(service.nodes.filter(isServiceNode)).toHaveLength(1);
    expect(after).toMatchObject({ id: before.id, x: before.x, y: before.y, type: "mqttService", name: "MQTT" });
    expect(service.edges).toHaveLength(3);
  });
  it("needs a protocol node, only one, and a way from Start to End", () => {
    const project = backendProject();
    const service = external();
    project.elements = [service];
    expect(validateProject(project).some((i) => /needs a protocol node/.test(i.message))).toBe(true);
    const placed = placeNode(service, "restService", 200, 120, service.edges[0].id);
    project.elements = [{ ...placed, address: "https://mail.test" }];
    expect(validateProject(project)).toEqual([]);
    project.elements = [{ ...placed, address: "https://mail.test", nodes: [...placed.nodes, { ...placed.nodes.find(isServiceNode)!, id: "second" }] }];
    expect(validateProject(project).some((i) => /only one protocol node/.test(i.message))).toBe(true);
  });
  it("gives a saved service without a flow the node for its protocol", () => {
    const { nodes: _nodes, edges: _edges, ...saved } = { ...external(), protocol: "grpc" as const };
    const [upgraded] = upgradeProjects([{ ...backendProject(), elements: [saved as unknown as ModelElement] }]);
    const service = upgraded.elements[0] as ExternalServiceElement;
    expect(service.nodes.map((n) => n.type)).toEqual(["start", "grpcService", "end", "exceptionHandler", "raiseException"]);
    expect(service.edges).toHaveLength(3);
  });
  it("leads a call node to its service and describes it", () => {
    const mailer = { ...external(), operations: [{ id: "op1", name: "Send", httpMethod: "POST" as const, route: "/send", actionId: "" }] };
    const node: FlowNode = { id: "n", type: "callExternalService", name: "N", x: 0, y: 0, props: { serviceId: mailer.id, operationId: "op1" }, assignments: [] };
    expect(nodeTarget(node, [mailer])).toEqual({ elementId: mailer.id });
    expect(describeNode(node, [mailer])).toBe("Mailer.Send");
  });
  it("always uses TLS to call a service, and leaves TLS of an Exposed Service to the reverse proxy", () => {
    expect("tls" in exposed()).toBe(false);
    expect(external().tls).toEqual({ mode: "tls", files: {} });
    expect(defaultTls().mode).toBe("tls");
  });
  it("needs nothing embedded for TLS, and certificates for mutual TLS", () => {
    expect(tlsProblems(defaultTls())).toEqual([]);
    const mtls = changeTlsMode(defaultTls(), "mtls");
    expect(tlsProblems(mtls)).toEqual([expect.stringMatching(/client certificate/), expect.stringMatching(/client key/)]);
    const ready = setTlsFile(setTlsFile(mtls, "cert", { name: "c.pem", content: "" }), "key", { name: "k.pem", content: "" });
    expect(tlsProblems(ready)).toEqual([]);
  });
  it("keeps a private key's name but never its content", () => {
    const tls = setTlsFile(defaultTls(), "key", { name: "client.key", content: "-----BEGIN PRIVATE KEY-----secret" });
    expect(tls.files.key).toEqual({ name: "client.key", content: "" });
    expect(setTlsFile(tls, "ca", { name: "ca.pem", content: "pem" }).files.ca?.content).toBe("pem");
    expect(setTlsFile(tls, "key", undefined).files.key).toBeUndefined();
  });
  it("drops the client certificate and key when going back to TLS, but keeps a CA", () => {
    let tls = changeTlsMode(defaultTls(), "mtls");
    tls = setTlsFile(setTlsFile(setTlsFile(tls, "ca", { name: "ca.pem", content: "" }), "cert", { name: "c.pem", content: "" }), "key", { name: "k.pem", content: "" });
    expect(changeTlsMode(tls, "tls").files).toEqual({ ca: { name: "ca.pem", content: "" } });
    expect(changeTlsMode(defaultTls(), "tls").files).toEqual({});
  });
  it("flags missing mutual TLS files of a service we call in TrueChange", () => {
    const project = backendProject();
    project.elements = [
      { ...external(), address: "https://mail.test", tls: changeTlsMode(defaultTls(), "mtls") },
      exposed(),
    ];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /External Service "Mailer" needs a client certificate/.test(m))).toBe(true);
    expect(messages.some((m) => /Exposed Service "Api" .*(TLS|certificate)/.test(m))).toBe(false);
  });
  it("drops the TLS settings a saved Exposed Service kept", () => {
    const old = { ...backendProject(), elements: [{ ...exposed(), tls: { mode: "mtls", files: {} } }] } as unknown as Parameters<typeof upgradeProjects>[0][number];
    expect("tls" in upgradeProjects([old])[0].elements[0]).toBe(false);
  });
  it("gives a saved service without TLS settings plain TLS", () => {
    const old = { ...backendProject(), elements: [{ ...external(), tls: undefined }] } as unknown as Parameters<typeof upgradeProjects>[0][number];
    const upgraded = upgradeProjects([old])[0].elements[0];
    expect(upgraded.kind === "externalService" && upgraded.tls).toEqual({ mode: "tls", files: {} });
  });
  it("drops the old REST-only elements from saved projects", () => {
    const project = { ...backendProject(), elements: [{ id: "x", name: "Old", kind: "restExposed" }, { id: "y", name: "Old2", kind: "restConsumed" }] } as unknown as Parameters<typeof upgradeProjects>[0][number];
    expect(upgradeProjects([project])[0].elements.some((e) => String(e.kind).startsWith("rest"))).toBe(false);
  });
});


describe("external service parameters", () => {
  it("takes inputs, outputs and locals as structures, and rejects a plain type", async () => {
    const { validateProject } = await import("../../src/domain/validate");
    const { addParameter, retypeParameter } = await import("../../src/domain/flow");
    const { seedProjects } = await import("../../src/domain/seed");
    const project = seedProjects().find((entry) => entry.kind === "backend")!;
    const service = buildElement("externalService", "Mailer") as ExternalServiceElement;
    const withInput = addParameter(service, "inputs");
    expect(withInput.inputs).toHaveLength(1);
    expect(withInput.inputs[0].dataType).toBe("structure");
    const plain = retypeParameter(withInput, "inputs", withInput.inputs[0].id, { dataType: "text" });
    const issues = validateProject({ ...project, elements: [...project.elements, plain] });
    expect(issues.some((issue) => issue.message.includes('Parameter "Input1" of Mailer'))).toBe(true);
  });
});

describe("JSON nodes", () => {
  const repo = () => buildElement("repositoryAction", "Mail") as RepositoryActionElement;
  const withParams = (action: RepositoryActionElement) => ({
    ...action,
    inputs: [{ id: "in", name: "Order", dataType: "structure" as const }],
    outputs: [{ id: "out", name: "Reply", dataType: "structure" as const }],
  });

  it("offers JSON Serialize and Deserialize only where data is reached, not in a Server Action", () => {
    expect(nodesFor("repositoryAction").map((def) => def.type)).toEqual(expect.arrayContaining(["jsonSerialize", "jsonDeserialize"]));
    expect(nodesFor("serverAction").some((def) => def.type === "jsonSerialize" || def.type === "jsonDeserialize")).toBe(false);
  });
  it("lets an expression read a Serialize result and a call's response by the node's name", () => {
    let action = withParams(repo());
    action = insertOnEdge(action, action.edges[0].id, "jsonSerialize", 200, 100);
    action = insertOnEdge(action, action.edges[1].id, "callExternalService", 200, 200);
    expect(nodeOutputs(action).map((item) => item.insert)).toEqual(["JSONSerialize1.JSON", "CallExternalService1.Response", "CallExternalService1.Status"]);
    expect(scopeFor(backendProject(), action).find((group) => group.title === "Node Results")?.items).toHaveLength(3);
  });
  it("needs the variable to serialize, and a JSON text and an output or local to deserialize into", () => {
    const project = backendProject();
    let action = withParams(repo());
    action = insertOnEdge(action, action.edges[0].id, "jsonSerialize", 200, 100);
    action = insertOnEdge(action, action.edges[1].id, "jsonDeserialize", 200, 200);
    project.elements = [action];
    const messages = () => validateProject(project).map((i) => i.message);
    expect(messages().some((m) => /needs the variable to turn into JSON/.test(m))).toBe(true);
    expect(messages().some((m) => /needs the JSON text to read/.test(m))).toBe(true);
    expect(messages().some((m) => /needs an output or local variable/.test(m))).toBe(true);
    const [serialize, deserialize] = action.nodes.filter((n) => n.type === "jsonSerialize" || n.type === "jsonDeserialize");
    // An input cannot receive the result, but it can be serialized.
    action = patchNode(action, serialize.id, { props: { data: "in" } });
    action = patchNode(action, deserialize.id, { props: { json: "JSONSerialize1.JSON", target: "in" } });
    project.elements = [action];
    expect(messages().some((m) => /needs an output or local variable/.test(m))).toBe(true);
    action = patchNode(action, deserialize.id, { props: { target: "out" } });
    project.elements = [action];
    // The test variables have no structure chosen, which is a separate problem; the nodes themselves are fine.
    expect(validateProject(project).filter((i) => i.severity === "error" && i.nodeId)).toEqual([]);
    expect(describeNode(action.nodes.find((n) => n.id === serialize.id)!, [], action)).toBe("Order to JSON");
    expect(describeNode(action.nodes.find((n) => n.id === deserialize.id)!, [], action)).toBe("JSON to Reply");
  });
});

describe("calling a service: sign-in, parameters, body and response", () => {
  const rest = () => {
    const fresh = buildElement("externalService", "Mailer") as ExternalServiceElement;
    return { ...placeNode(fresh, "restService", 200, 120, fresh.edges[0].id), address: "https://mail.test" };
  };
  const env = (name: string) => ({ ...buildElement("siteProperty", name), dataType: "text" as const, value: "x" }) as VariableElement;
  const withOp = (service: ExternalServiceElement, patch: Partial<ExternalServiceElement["operations"][number]> = {}) => {
    const next = addOperation(service);
    return patchOperation(next, next.operations[0].id, patch);
  };

  it("offers each protocol the sign-in that exists for it", () => {
    expect(protocolsFor(false).map((p) => [p.id, p.auth.includes("oauth2"), p.auth.includes("basic")])).toEqual([
      ["rest", true, true],
      ["grpc", true, false],
      ["mcp", true, false],
      ["httpStream", true, true],
      ["websocket", false, true],
      ["mqtt", false, true],
      ["amqp", false, true],
    ]);
    expect(protocolOf("grpc").keyPlaces).toEqual([{ id: "header", label: "Metadata" }]);
    expect(protocolOf("mqtt").keyPlaces).toEqual([]);
  });
  it("asks callers of an Exposed Service for only what the protocol has, and never OAuth 2.0", () => {
    expect(protocolsFor(true).map((p) => [p.id, authTypesFor(p.id, true)])).toEqual([
      ["rest", ["none", "basic", "bearer", "apiKey", "cookie", "jwt", "action"]],
      ["grpc", ["none", "bearer", "apiKey", "jwt", "action"]],
      ["mcp", ["none", "bearer", "apiKey", "jwt", "action"]],
      ["httpStream", ["none", "basic", "bearer", "apiKey", "cookie", "jwt", "action"]],
      ["websocket", ["none", "basic", "bearer", "apiKey", "cookie", "jwt", "action"]],
    ]);
    expect(authTypesFor("rest", false)).toContain("oauth2");
    expect(authTypesFor("rest", false)).not.toContain("jwt");
    expect(authTypesFor("rest", false)).not.toContain("action");
    expect(authProblems(changeAuthType(defaultAuth(), "oauth2", "rest"), "rest", new Set(), true)).toEqual(["cannot ask callers to sign in with OAuth 2.0 (client credentials) over REST."]);
    let key = setSecret(changeAuthType(defaultAuth(), "apiKey", "rest"), "key", "e");
    key = { ...key, keyName: "X-API-Key" };
    expect(authProblems(key, "rest", new Set(["e"]), true)).toEqual([]);
    expect(authProblems(key, "rest", new Set(), true)[0]).toMatch(/no longer exists/);
    const jwt = changeAuthType(defaultAuth(), "jwt", "rest");
    expect(authProblems(jwt, "rest", new Set(), true)).toEqual(["needs an Environment variable for the signing secret."]);
    expect(authProblems(setSecret(jwt, "signingSecret", "e"), "rest", new Set(["e"]), true)).toEqual([]);
    const actionAuth = changeAuthType(defaultAuth(), "action", "rest");
    expect(authProblems(actionAuth, "rest", new Set(), true, new Set(["a1"]))).toEqual(["needs a Server Action to verify callers."]);
    expect(authProblems({ ...actionAuth, authActionId: "missing" }, "rest", new Set(), true, new Set(["a1"]))).toEqual(["uses an Auth Action that no longer exists."]);
    expect(authProblems({ ...actionAuth, authActionId: "a1" }, "rest", new Set(), true, new Set(["a1"]))).toEqual([]);
  });
  it("starts an Exposed Service with no authentication and drops one the new protocol lacks", () => {
    const exposed = buildElement("exposedService", "Api") as ExposedServiceElement;
    expect(exposed.auth.type).toBe("none");
    const basic = { ...exposed, auth: changeAuthType(defaultAuth(), "basic", "rest") };
    expect(changeProtocol(basic, "grpc").auth.type).toBe("none");
    expect(changeProtocol(basic, "websocket").auth.type).toBe("basic");
    const upgraded = upgradeProjects([{ ...backendProject(), elements: [{ ...exposed, auth: undefined } as never] }])[0];
    expect((upgraded.elements.find((element) => element.kind === "exposedService") as ExposedServiceElement).auth.type).toBe("none");
  });
  it("needs an Environment variable for every credential, and never keeps a secret", () => {
    const token = env("ApiToken");
    const ids = new Set([token.id]);
    let auth = changeAuthType(defaultAuth(), "bearer", "rest");
    expect(authProblems(auth, "rest", ids)).toEqual(["needs an Environment variable for the token."]);
    auth = setSecret(auth, "token", token.id);
    expect(authProblems(auth, "rest", ids)).toEqual([]);
    expect(authProblems(auth, "rest", new Set())[0]).toMatch(/no longer exists/);
    expect(JSON.stringify(auth)).not.toContain("x");
    expect(authProblems(defaultAuth(), "rest", ids)).toEqual([]);
  });
  it("checks an API key's name and place, and an OAuth token URL", () => {
    let key = changeAuthType(defaultAuth(), "apiKey", "rest");
    key = setSecret(key, "key", "e");
    expect(authProblems(key, "rest", new Set(["e"])).join()).toMatch(/name for the API key/);
    expect(authProblems({ ...key, keyName: "X-API-Key" }, "rest", new Set(["e"]))).toEqual([]);
    expect(authProblems({ ...key, keyName: "k", keyIn: "query" }, "grpc", new Set(["e"])).join()).toMatch(/cannot send an API key that way/);
    let oauth = changeAuthType(defaultAuth(), "oauth2", "rest");
    oauth = setSecret(setSecret(oauth, "clientId", "e"), "clientSecret", "e");
    expect(authProblems(oauth, "rest", new Set(["e"])).join()).toMatch(/token URL/);
    expect(authProblems({ ...oauth, tokenUrl: "https://a.test/token" }, "rest", new Set(["e"]))).toEqual([]);
  });
  it("drops a sign-in and parameters the new protocol has no place for, and keeps a body one that sends", () => {
    let service = rest();
    service = { ...service, auth: { ...defaultAuth(), type: "oauth2" as const } };
    service = withOp(service, { body: "JSONSerialize1.JSON" });
    service = addParam(service, service.operations[0].id);
    expect(service.operations[0].params).toHaveLength(1);
    const mqtt = changeProtocol(service, "mqtt");
    expect(mqtt.auth.type).toBe("none");
    expect(mqtt.operations[0].params).toEqual([]);
    expect(mqtt.operations[0].body).toBe("JSONSerialize1.JSON");
    expect(changeProtocol(service, "grpc").auth.type).toBe("oauth2");
  });
  it("needs {name} in the path for a path parameter and a parameter for each {name}", () => {
    const project = backendProject();
    expect(pathNames("/users/{id}/orders/{orderId}")).toEqual(["id", "orderId"]);
    let service = withOp(rest(), { route: "/users/{id}", name: "Get" });
    project.elements = [service];
    expect(validateProject(project).some((i) => /no path parameter by that name/.test(i.message))).toBe(true);
    service = addParam(service, service.operations[0].id);
    service = patchParam(service, service.operations[0].id, service.operations[0].params![0].id, { name: "id", in: "path" });
    project.elements = [service];
    expect(validateProject(project).some((i) => /needs a value/.test(i.message))).toBe(true);
    service = patchParam(service, service.operations[0].id, service.operations[0].params![0].id, { value: "Key.id" });
    project.elements = [service];
    expect(validateProject(project)).toEqual([]);
    service = patchOperation(service, service.operations[0].id, { route: "/users" });
    project.elements = [service];
    expect(validateProject(project).some((i) => /needs {id} in it/.test(i.message))).toBe(true);
  });
  it("sends no body on a GET, and only where the protocol has something to send", () => {
    expect(sendsBody("rest", { httpMethod: "GET" })).toBe(false);
    expect(sendsBody("rest", { httpMethod: "POST" })).toBe(true);
    expect(sendsBody("mqtt", { httpMethod: "GET" })).toBe(true);
    const project = backendProject();
    const service = withOp(rest(), { route: "/send", httpMethod: "GET", body: "JSONSerialize1.JSON" });
    project.elements = [service];
    expect(validateProject(project).some((i) => /GET cannot send a body/.test(i.message))).toBe(true);
    project.elements = [patchOperation(service, service.operations[0].id, { httpMethod: "POST" })];
    expect(validateProject(project)).toEqual([]);
  });
  it("offers an operation the fields of the service's inputs as values, and its Serialize results as the body", () => {
    const point = { ...buildElement("structure", "Point"), layer: "repository" as const, attributes: [{ id: "x", name: "x", dataType: "integer" as const }, { id: "tags", name: "tags", dataType: "list" as const, item: { dataType: "text" as const } }] } as StructureElement;
    const wrap = { ...buildElement("structure", "Wrap"), layer: "repository" as const, attributes: [{ id: "p", name: "at", dataType: "structure" as const, refStructureId: point.id }, { id: "n", name: "note", dataType: "text" as const }] } as StructureElement;
    const inputs = [
      { id: "i1", name: "Key", dataType: "text" as const },
      { id: "i2", name: "Body", dataType: "structure" as const, refStructureId: wrap.id },
    ];
    // Single values only: the list has no one value to take.
    expect(valuePaths(inputs, [point, wrap])).toEqual(["Key", "Body.at.x", "Body.note"]);
    let service = { ...rest(), inputs };
    service = insertOnEdge(service, service.edges[1].id, "jsonSerialize", 200, 200);
    const node = service.nodes.find((n) => n.type === "jsonSerialize")!;
    service = patchNode(service, node.id, { props: { data: "i2" } });
    expect(serializedBodies(service)).toEqual([{ value: "JSONSerialize1.JSON", label: "JSONSerialize1" }]);
  });
});

