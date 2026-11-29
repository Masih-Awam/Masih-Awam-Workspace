import { buildElement } from "./factories";
import { addNode, connect, isRequiredEdge, newServiceFlow, patchNode, type NodePatch } from "./flow";
import { createId } from "./ids";
import type { ExternalServiceElement, ModelElement, NodeType, RepositoryActionElement, ServiceOperation, ServiceProtocol } from "./model";

/** The name the example action has, so it is added once and only where it is missing. */
export const PROTOCOLS_DEMO_ACTION = "TryProtocols";

interface Sample {
  service: string;
  protocol: ServiceProtocol;
  address: string;
  operation: Pick<ServiceOperation, "name" | "route"> & { body?: string };
  /** What the action writes to the log about the answer: its text, or just how long it is. */
  log: "text" | "length";
}

/**
 * One public place to try each protocol from the browser. Each is a free service made for testing, and they are the
 * ways a browser can reach each protocol: a WebSocket echo, a stream of items, an MCP server, a gRPC server through
 * the Connect protocol, an MQTT broker over WebSocket, and AMQP, which a browser cannot reach and so is simulated.
 */
function samples(): Sample[] {
  return [
    { service: "EchoSocket", protocol: "websocket", address: "wss://ws.postman-echo.com/raw", operation: { name: "Echo", route: "echo", body: `'{"text":"Hello socket"}'` }, log: "text" },
    { service: "NewsStream", protocol: "httpStream", address: "https://httpbin.org", operation: { name: "Items", route: "/stream/3" }, log: "length" },
    { service: "DeepWiki", protocol: "mcp", address: "https://mcp.deepwiki.com/mcp", operation: { name: "read_wiki_structure", route: "", body: `'{"repoName":"facebook/react"}'` }, log: "length" },
    { service: "Eliza", protocol: "grpc", address: "demo.connectrpc.com:443", operation: { name: "Say", route: "connectrpc.eliza.v1.ElizaService/Say", body: `'{"sentence":"I feel happy today"}'` }, log: "text" },
    // A public broker shares its topics with everyone, so the topic has something of its own in it.
    { service: "PublicBroker", protocol: "mqtt", address: "wss://broker.emqx.io:8084/mqtt", operation: { name: "Publish", route: `mawam-demo-${createId().slice(0, 8)}/hello`, body: `'{"text":"Hello from Masih Awam"}'` }, log: "text" },
    { service: "OrderQueue", protocol: "amqp", address: "amqps://broker.example.com", operation: { name: "Publish", route: "orders.created", body: `'{"orderId":1}'` }, log: "text" },
  ];
}

export function createProtocolsDemo(): ModelElement[] {
  const services = samples().map((sample): [Sample, ExternalServiceElement, ServiceOperation] => {
    const operation: ServiceOperation = { id: createId(), httpMethod: "GET", actionId: "", ...sample.operation };
    const service: ExternalServiceElement = {
      ...(buildElement("externalService", sample.service) as ExternalServiceElement),
      protocol: sample.protocol,
      address: sample.address,
      operations: [operation],
      ...newServiceFlow(sample.protocol),
    };
    return [sample, service, operation];
  });

  const base = buildElement("repositoryAction", PROTOCOLS_DEMO_ACTION) as RepositoryActionElement;
  const [start, end] = base.nodes;
  let action: RepositoryActionElement = { ...base, edges: base.edges.filter((edge) => isRequiredEdge(base, edge)) };
  let previous = start.id;
  let y = 120;
  const add = (type: NodeType, patch: NodePatch): string => {
    action = addNode(action, type, 200, y);
    const added = action.nodes[action.nodes.length - 1];
    action = connect(patchNode(action, added.id, patch), previous, "out", added.id);
    previous = added.id;
    y += 110;
    return added.name;
  };
  for (const [sample, service, operation] of services) {
    const call = add("callExternalService", { props: { serviceId: service.id, operationId: operation.id } });
    const answer = sample.log === "text" ? `${call}.Response` : `IntegerToText(Length(${call}.Response)) + " characters"`;
    add("log", { props: { message: `"${sample.service}: " + ${answer}` } });
  }
  action = connect(action, previous, "out", end.id);
  action = { ...action, nodes: action.nodes.map((node) => (node.id === end.id ? { ...node, y } : node)) };
  return [...services.map(([, service]) => service), action];
}
