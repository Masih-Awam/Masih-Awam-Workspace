import { describe, expect, it, vi } from "vitest";
import { buildElement, createProject } from "../../src/domain/factories";
import { placeNode } from "../../src/domain/flow";
import type { ExternalServiceElement, ServiceOperation, ServiceProtocol } from "../../src/domain/model";
import { decodePackets, decodePublish, encodeConnect, encodePublish, encodeSubscribe } from "../../src/domain/mqtt";
import { runFlow, type RunLine } from "../../src/domain/run";
import { createProtocolsDemo } from "../../src/domain/protocols-demo";
import { validateProject } from "../../src/domain/validate";
import { MCP_VERSIONS, amqpSimulated, mcpExchange, mqttExchange, streamExchange, websocketExchange, type Outgoing, type Wire } from "../../src/domain/transports";

const bytes = (value: Uint8Array) => [...value];

describe("MQTT packets", () => {
  it("writes connect, subscribe and publish the way the broker reads them", () => {
    expect(bytes(encodeConnect("c1"))).toEqual([0x10, 0x0e, 0, 4, 77, 81, 84, 84, 4, 0x02, 0, 30, 0, 2, 99, 49]);
    expect(bytes(encodeSubscribe(1, "a/b"))).toEqual([0x82, 0x08, 0, 1, 0, 3, 97, 47, 98, 0]);
    expect(bytes(encodePublish("a/b", "hi"))).toEqual([0x30, 0x07, 0, 3, 97, 47, 98, 104, 105]);
  });
  it("sets the user name and password flags, and sends both", () => {
    const connect = encodeConnect("c", 30, { username: "u", password: "p" });
    expect(connect[9]).toBe(0xc2);
    expect(bytes(connect).slice(-6)).toEqual([0, 1, 117, 0, 1, 112]);
  });
  it("reads a long message, whose length takes two bytes, and several packets in one frame", () => {
    const long = "x".repeat(200);
    const [published] = decodePackets(encodePublish("t", long));
    expect(published.type).toBe(3);
    expect(decodePublish(published)).toEqual({ topic: "t", payload: long });
    const frame = Uint8Array.from([0x20, 0x02, 0x00, 0x00, ...encodePublish("t", "hi")]);
    expect(decodePackets(frame).map((packet) => packet.type)).toEqual([2, 3]);
    // A frame that stops short of its last packet drops that one.
    expect(decodePackets(frame.slice(0, frame.length - 1)).map((packet) => packet.type)).toEqual([2]);
  });
});

const lines = () => {
  const written: { level: string; text: string; detail?: string }[] = [];
  return { written, emit: (level: string, text: string, detail?: string) => written.push({ level, text, detail }) };
};
const wireOf = (extra: Partial<Wire>): { wire: Wire; written: ReturnType<typeof lines>["written"] } => {
  const log = lines();
  return { wire: { emit: log.emit as Wire["emit"], fetch: (async () => new Response("")) as typeof fetch, ...extra }, written: log.written };
};
const outgoing = (patch: Partial<Outgoing> = {}): Outgoing => ({ method: "GET", url: "https://x.test/stream", shown: "https://x.test/stream", headers: {}, hidden: [], ...patch });

/** A WebSocket that answers like a server would, written by the test. */
function socketThat(onSend: (data: unknown, reply: (data: string | Uint8Array) => void, url: string, protocol?: string | string[]) => void): typeof WebSocket {
  return class FakeSocket {
    binaryType = "blob";
    onopen: (() => void) | null = null;
    onmessage: ((event: { data: unknown }) => void) | null = null;
    onerror: (() => void) | null = null;
    closed = false;
    constructor(public url: string, public protocol?: string | string[]) {
      queueMicrotask(() => this.onopen?.());
    }
    send(data: unknown) {
      onSend(data, (reply) => queueMicrotask(() => this.onmessage?.({ data: typeof reply === "string" ? reply : reply.buffer.slice(reply.byteOffset, reply.byteOffset + reply.byteLength) })), this.url, this.protocol);
    }
    close() {
      this.closed = true;
    }
  } as unknown as typeof WebSocket;
}

const stream = (chunks: string[], type: string) => {
  const encoder = new TextEncoder();
  return new Response(new ReadableStream({ start(controller) { for (const chunk of chunks) controller.enqueue(encoder.encode(chunk)); controller.close(); } }), { headers: { "content-type": type } });
};

describe("the transports", () => {
  it("reads newline-delimited JSON as it arrives, even when a line is split between chunks", async () => {
    const { wire, written } = wireOf({ fetch: (async () => stream(['{"id":0}\n{"id"', ':1}\n{"id":2}'], "application/json")) as typeof fetch });
    const result = await streamExchange(wire, outgoing());
    expect(JSON.parse(result.body)).toEqual([{ id: 0 }, { id: 1 }, { id: 2 }]);
    expect(written.filter((line) => line.text.startsWith("item")).map((line) => line.text)).toEqual(["item 1", "item 2", "item 3"]);
  });
  it("reads server-sent events by their data lines, and stops after enough items", async () => {
    const many = Array.from({ length: 30 }, (_, index) => `event: change\nid: ${index}\ndata: {"n":${index}}\n\n`);
    const { wire } = wireOf({ fetch: (async () => stream([": comment\n\n", ...many], "text/event-stream")) as typeof fetch });
    const result = await streamExchange(wire, outgoing());
    const items = JSON.parse(result.body) as { n: number }[];
    expect(items).toHaveLength(10);
    expect(items[0]).toEqual({ n: 0 });
  });
  it("does the MCP handshake and then calls the tool, carrying the session and the version along", async () => {
    const seen: { method?: string; headers: Record<string, string> }[] = [];
    const { wire } = wireOf({
      fetch: (async (_url: string, init?: RequestInit) => {
        const body = JSON.parse(String(init?.body)) as { id?: number; method: string; params?: { name?: string; arguments?: unknown } };
        seen.push({ method: body.method, headers: init?.headers as Record<string, string> });
        if (body.method === "initialize") return new Response(`event: message\ndata: ${JSON.stringify({ jsonrpc: "2.0", id: 1, result: { protocolVersion: "2025-03-26" } })}\n\n`, { headers: { "content-type": "text/event-stream", "mcp-session-id": "s-1" } });
        if (body.method === "notifications/initialized") return new Response(null, { status: 202 });
        return new Response(JSON.stringify({ jsonrpc: "2.0", id: 2, result: { content: [{ type: "text", text: `ran ${body.params?.name} with ${JSON.stringify(body.params?.arguments)}` }] } }), { headers: { "content-type": "application/json" } });
      }) as typeof fetch,
    });
    const result = await mcpExchange(wire, outgoing({ method: "POST", body: '{"repoName":"a/b"}' }), "read_wiki_structure");
    expect(seen.map((call) => call.method)).toEqual(["initialize", "notifications/initialized", "tools/call"]);
    expect(seen[0].headers["Mcp-Session-Id"]).toBeUndefined();
    expect(seen[2].headers).toMatchObject({ "Mcp-Session-Id": "s-1", "MCP-Protocol-Version": "2025-03-26", Accept: "application/json, text/event-stream" });
    expect(result.status).toBe(200);
    expect(JSON.parse(result.body).content[0].text).toBe('ran read_wiki_structure with {"repoName":"a/b"}');
  });
  it("turns an MCP error into a failed call, and refuses arguments that are not JSON", async () => {
    const { wire } = wireOf({
      fetch: (async (_url: string, init?: RequestInit) => {
        const body = JSON.parse(String(init?.body)) as { method: string };
        if (body.method === "tools/call") return new Response(JSON.stringify({ jsonrpc: "2.0", id: 2, error: { code: -32602, message: "bad" } }));
        return body.method === "initialize" ? new Response(JSON.stringify({ jsonrpc: "2.0", id: 1, result: { protocolVersion: "2025-03-26" } })) : new Response(null, { status: 202 });
      }) as typeof fetch,
    });
    expect(await mcpExchange(wire, outgoing({ method: "POST" }), "t")).toEqual({ status: 500, body: '{"code":-32602,"message":"bad"}' });
    await expect(mcpExchange(wire, outgoing({ method: "POST", body: "not json" }), "t")).rejects.toThrow(/JSON object/);
  });
  describe("MCP session lifecycle", () => {
    interface Seen { method: string; id?: number; headers: Record<string, string>; body?: { params?: { protocolVersion?: string } } }
    /** A server that follows the 2025 revisions, with the parts a test wants to change. */
    const server = (options: { version?: string; sessionFor?: number; initialize?: Response | (() => Response); expireOnce?: boolean; result?: unknown } = {}) => {
      const seen: Seen[] = [];
      let initializes = 0;
      let expired = false;
      const fetcher = (async (_url: string, init?: RequestInit) => {
        const headers = init?.headers as Record<string, string>;
        if (init?.method === "DELETE") {
          seen.push({ method: "DELETE", headers });
          return new Response(null, { status: 405 });
        }
        const body = JSON.parse(String(init?.body)) as { id?: number; method: string; params?: { protocolVersion?: string } };
        seen.push({ method: body.method, id: body.id, headers, body });
        if (body.method === "initialize") {
          initializes += 1;
          if (options.initialize) return typeof options.initialize === "function" ? options.initialize() : options.initialize;
          return new Response(JSON.stringify({ jsonrpc: "2.0", id: 1, result: { protocolVersion: options.version ?? "2025-06-18" } }), { headers: { "mcp-session-id": `session-${initializes}` } });
        }
        if (body.method === "notifications/initialized") return new Response(null, { status: 202 });
        if (options.expireOnce && !expired) {
          expired = true;
          return new Response("session gone", { status: 404 });
        }
        return new Response(JSON.stringify({ jsonrpc: "2.0", id: 2, result: options.result ?? { content: [{ type: "text", text: "ok" }] } }));
      }) as typeof fetch;
      return { fetcher, seen, initializes: () => initializes };
    };

    it("offers the newest version it speaks, takes the one the server picks, and ends the session it was given", async () => {
      const mcp = server({ version: "2025-06-18" });
      const { wire } = wireOf({ fetch: mcp.fetcher });
      const result = await mcpExchange(wire, outgoing({ method: "POST" }), "t");
      expect(result.status).toBe(200);
      expect(MCP_VERSIONS[0]).toBe("2025-11-25");
      expect(mcp.seen[0].body?.params?.protocolVersion).toBe("2025-11-25");
      expect(mcp.seen.map((call) => call.method)).toEqual(["initialize", "notifications/initialized", "tools/call", "DELETE"]);
      // From then on, the version it agreed on and the session it was given go with every request, the DELETE too.
      expect(mcp.seen[3].headers).toMatchObject({ "Mcp-Session-Id": "session-1", "MCP-Protocol-Version": "2025-06-18" });
    });
    it("does not send a DELETE when the server gave no session", async () => {
      const mcp = server({ initialize: () => new Response(JSON.stringify({ jsonrpc: "2.0", id: 1, result: { protocolVersion: "2025-03-26" } })) });
      await mcpExchange(wireOf({ fetch: mcp.fetcher }).wire, outgoing({ method: "POST" }), "t");
      expect(mcp.seen.map((call) => call.method)).toEqual(["initialize", "notifications/initialized", "tools/call"]);
    });
    it("starts a new session once when the server says the old one is over", async () => {
      const mcp = server({ expireOnce: true });
      const { wire, written } = wireOf({ fetch: mcp.fetcher });
      expect((await mcpExchange(wire, outgoing({ method: "POST" }), "t")).status).toBe(200);
      expect(mcp.initializes()).toBe(2);
      expect(written.some((line) => /ended the session/.test(line.text))).toBe(true);
      expect(mcp.seen.filter((call) => call.method === "DELETE")[0].headers["Mcp-Session-Id"]).toBe("session-2");
    });
    it("refuses a version it does not speak, and says when a server may speak only the newest revision", async () => {
      await expect(mcpExchange(wireOf({ fetch: server({ version: "2024-11-05" }).fetcher }).wire, outgoing({ method: "POST" }), "t")).rejects.toThrow(/picked version 2024-11-05.*speaks 2025-11-25/);
      const refused = server({ initialize: () => new Response("", { status: 400 }) });
      await expect(mcpExchange(wireOf({ fetch: refused.fetcher }).wire, outgoing({ method: "POST" }), "t")).rejects.toThrow(/answered 400 to initialize.*2026-07-28/);
      const noMethod = server({ initialize: () => new Response(JSON.stringify({ jsonrpc: "2.0", id: 1, error: { code: -32601, message: "Method not found" } })) });
      await expect(mcpExchange(wireOf({ fetch: noMethod.fetcher }).wire, outgoing({ method: "POST" }), "t")).rejects.toThrow(/no initialize method.*2026-07-28/);
    });
    it("counts a tool that ran and failed as a failed call", async () => {
      const mcp = server({ result: { isError: true, content: [{ type: "text", text: "repo not found" }] } });
      const { wire, written } = wireOf({ fetch: mcp.fetcher });
      const result = await mcpExchange(wire, outgoing({ method: "POST" }), "t");
      expect(result.status).toBe(500);
      expect(JSON.parse(result.body).content[0].text).toBe("repo not found");
      expect(written.some((line) => line.level === "error" && /t reported an error/.test(line.text))).toBe(true);
    });
  });

  it("sends a message over a WebSocket and takes the first one back", async () => {
    const { wire } = wireOf({ webSocket: socketThat((data, reply) => reply(`echo:${data}`)) });
    expect(await websocketExchange(wire, "wss://echo.test/raw", "wss://echo.test/raw", "hi")).toEqual({ status: 200, body: "echo:hi" });
    await expect(websocketExchange({ ...wire, webSocket: undefined }, "wss://x", "wss://x", "hi")).rejects.toThrow(/no WebSocket/);
  });
  it("keeps an empty WebSocket reply distinct from a timeout", async () => {
    const empty = wireOf({ webSocket: socketThat((_data, reply) => reply("")) }).wire;
    await expect(websocketExchange(empty, "wss://x", "wss://x", "hi")).resolves.toEqual({ status: 200, body: "" });
    vi.useFakeTimers();
    try {
      const silent = wireOf({ webSocket: socketThat(() => {}) }).wire;
      const pending = expect(websocketExchange(silent, "wss://x", "wss://x", "hi")).rejects.toMatchObject({ status: 504 });
      await vi.advanceTimersByTimeAsync(5000);
      await pending;
    } finally {
      vi.useRealTimers();
    }
  });
  it("maps MQTT's explicit unavailable response to 503", async () => {
    const unavailable = socketThat((_data, reply) => reply(Uint8Array.from([0x20, 0x02, 0x00, 0x03])));
    await expect(mqttExchange(wireOf({ webSocket: unavailable }).wire, "wss://b", "wss://b", "t", "")).rejects.toMatchObject({ status: 503 });
  });
  it("publishes to a broker over MQTT and sees the message come back on the topic", async () => {
    const sent: number[] = [];
    const socket = socketThat((data, reply, _url, protocol) => {
      expect(protocol).toBe("mqtt");
      const [packet] = decodePackets(new Uint8Array(data as Uint8Array));
      sent.push(packet.type);
      if (packet.type === 1) reply(Uint8Array.from([0x20, 0x02, 0x00, 0x00]));
      else if (packet.type === 8) reply(Uint8Array.from([0x90, 0x03, 0x00, 0x01, 0x00]));
      else if (packet.type === 3) reply(encodePublish(decodePublish(packet).topic, decodePublish(packet).payload));
    });
    const { wire } = wireOf({ webSocket: socket });
    const result = await mqttExchange(wire, "wss://broker.test:8084/mqtt", "wss://broker.test:8084/mqtt", "demo/hello", '{"text":"hi"}');
    expect(result).toEqual({ status: 200, body: '{"text":"hi"}' });
    // Connect, subscribe, publish, and a disconnect at the end.
    expect(sent).toEqual([1, 8, 3, 14]);
  });
  it("says why when the broker refuses, and when it does not allow the topic", async () => {
    const refuse = socketThat((_data, reply) => reply(Uint8Array.from([0x20, 0x02, 0x00, 0x05])));
    await expect(mqttExchange(wireOf({ webSocket: refuse }).wire, "wss://b", "wss://b", "t", "")).rejects.toThrow(/refused the connection \(code 5\).*username and password/);
    const deny = socketThat((data, reply) => {
      const [packet] = decodePackets(new Uint8Array(data as Uint8Array));
      if (packet.type === 1) reply(Uint8Array.from([0x20, 0x02, 0x00, 0x00]));
      if (packet.type === 8) reply(Uint8Array.from([0x90, 0x03, 0x00, 0x01, 0x80]));
    });
    await expect(mqttExchange(wireOf({ webSocket: deny }).wire, "wss://b", "wss://b", "secret", "")).rejects.toThrow(/did not allow subscribing to secret/);
  });
  it("simulates AMQP in memory, and says that it does", () => {
    const { wire, written } = wireOf({});
    expect(amqpSimulated(wire, "amqps://broker.example.com", "orders.created", '{"id":1}')).toEqual({ status: 200, body: '{"id":1}' });
    expect(written[0]).toMatchObject({ level: "info" });
    expect(written[0].text).toMatch(/simulated in memory.*Nothing is sent/);
    expect(written.map((line) => line.text)).toEqual(expect.arrayContaining(["PUBLISH orders.created (simulated)", "consumer of orders.created received it (simulated)"]));
  });
});

describe("running a service of each protocol on its own", () => {
  const service = (protocol: ServiceProtocol, address: string, operation: Partial<ServiceOperation>): ExternalServiceElement => {
    const fresh = buildElement("externalService", "Svc") as ExternalServiceElement;
    const placed = placeNode(fresh, `${protocol}Service`, 200, 120, fresh.edges[0].id);
    return { ...placed, address, operations: [{ id: "op", name: "Op", httpMethod: "GET", route: "", actionId: "", ...operation }] };
  };
  const run = async (element: ExternalServiceElement, options: { fetch?: typeof fetch; webSocket?: typeof WebSocket } = {}) => {
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    project.elements = [element];
    const out: RunLine[] = [];
    const ok = await runFlow(project, element, { onLine: (line) => out.push(line), ...options });
    return { ok, out };
  };

  it("calls gRPC through Connect: the method in the path, JSON in and out, and the protocol version header", async () => {
    let seen: { url: string; headers: Record<string, string>; body: unknown } | undefined;
    const fetcher = (async (url: string, init?: RequestInit) => {
      seen = { url, headers: init?.headers as Record<string, string>, body: init?.body };
      return new Response('{"sentence":"Hello"}');
    }) as typeof fetch;
    const { ok } = await run(service("grpc", "demo.connectrpc.com:443", { route: "connectrpc.eliza.v1.ElizaService/Say", body: `'{"sentence":"Hi"}'` }), { fetch: fetcher });
    expect(ok).toBe(true);
    expect(seen).toEqual({ url: "https://demo.connectrpc.com/connectrpc.eliza.v1.ElizaService/Say", headers: expect.objectContaining({ "Connect-Protocol-Version": "1", "Content-Type": "application/json" }), body: '{"sentence":"Hi"}' });
    // With nothing to send, an empty message goes.
    await run(service("grpc", "demo.connectrpc.com:443", { route: "a.B/C" }), { fetch: fetcher });
    expect(seen?.body).toBe("{}");
    const missing = await run(service("grpc", "h:1", { route: "" }), { fetch: fetcher });
    expect(missing.out[missing.out.length - 1].text).toMatch(/needs the method to call/);
  });
  it("uses the tool name of an MCP operation, the message of a WebSocket one, and the topic of an MQTT one", async () => {
    const methods: string[] = [];
    const mcp = await run(service("mcp", "https://mcp.test/mcp", { name: "read_wiki", httpMethod: "GET", body: `'{"a":1}'` }), {
      fetch: (async (_url: string, init?: RequestInit) => {
        const body = JSON.parse(String(init?.body)) as { method: string; params?: { name?: string } };
        methods.push(body.method + (body.params?.name ? `:${body.params.name}` : ""));
        return body.method === "notifications/initialized" ? new Response(null, { status: 202 }) : new Response(JSON.stringify({ jsonrpc: "2.0", id: body.method === "initialize" ? 1 : 2, result: body.method === "initialize" ? { protocolVersion: "2025-03-26" } : {} }));
      }) as typeof fetch,
    });
    expect(mcp.ok).toBe(true);
    expect(methods).toEqual(["initialize", "notifications/initialized", "tools/call:read_wiki"]);

    const echoed: unknown[] = [];
    const socket = socketThat((data, reply) => {
      echoed.push(data);
      reply("pong");
    });
    await run(service("websocket", "wss://ws.test/raw", { route: "ping" }), { webSocket: socket });
    expect(echoed).toEqual(["ping"]);
  });
  it("never sends in the clear: a plain address, or a plain token URL, stops the run before anything is sent", async () => {
    let sent = 0;
    const fetcher = (async () => {
      sent += 1;
      return new Response("");
    }) as typeof fetch;
    for (const [protocol, address, scheme] of [["rest", "http://x.test", "https://"], ["httpStream", "http://x.test", "https://"], ["mcp", "http://x.test/mcp", "https://"], ["websocket", "ws://x.test", "wss://"]] as const) {
      const { ok, out } = await run(service(protocol, address, { route: "r", name: "Op" }), { fetch: fetcher, webSocket: socketThat(() => undefined) });
      expect(ok).toBe(false);
      expect(out[out.length - 1].text).toMatch(new RegExp(`must start with ${scheme.replace("/", "\\/")}`));
    }
    const oauth = { ...service("rest", "https://x.test", { route: "/r" }), auth: { type: "oauth2" as const, secrets: { clientId: "e", clientSecret: "e" }, keyName: "", keyIn: "header" as const, tokenUrl: "http://auth.test/token", scope: "" } };
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    project.elements = [oauth, { ...buildElement("siteProperty", "Secret"), id: "e", dataType: "text", value: "s" } as never];
    const lines: RunLine[] = [];
    await runFlow(project, oauth, { onLine: (line) => lines.push(line), fetch: fetcher });
    expect(lines[lines.length - 1].text).toMatch(/token URL must start with https:\/\//);
    expect(sent).toBe(0);
  });
  it("does not repeat the address in a failure, since a key can travel in it", async () => {
    const throwing = class {
      constructor() {
        throw new SyntaxError("The URL 'wss://x.test/?key=hunter2' is invalid.");
      }
    } as unknown as typeof WebSocket;
    const { wire } = wireOf({ webSocket: throwing });
    await expect(websocketExchange(wire, "wss://x.test/?key=hunter2", "wss://x.test/?key=••••", "hi")).rejects.toThrow(/could not be opened/);
    await expect(websocketExchange(wire, "wss://x.test/?key=hunter2", "wss://x.test/?key=••••", "hi")).rejects.not.toThrow(/hunter2/);
    await expect(mqttExchange(wire, "wss://x.test/?key=hunter2", "wss://x.test/?key=••••", "t", "")).rejects.not.toThrow(/hunter2/);
  });
  it("refuses what a browser cannot do, with a message that says what to use instead", async () => {
    const bearer = { ...service("websocket", "wss://ws.test/raw", { route: "ping" }), auth: { type: "bearer" as const, secrets: { token: "e" }, keyName: "", keyIn: "header" as const, tokenUrl: "", scope: "" } };
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    project.elements = [bearer, { ...buildElement("siteProperty", "Tok"), id: "e", dataType: "text", value: "t" } as never];
    const lines: RunLine[] = [];
    await runFlow(project, bearer, { onLine: (line) => lines.push(line) });
    expect(lines[lines.length - 1].text).toMatch(/cannot send Bearer token over a WebSocket.*API key sent in the query/);

    const plain = await run(service("mqtt", "mqtts://broker.test:8883", { route: "t" }));
    expect(plain.out[plain.out.length - 1].text).toMatch(/over a WebSocket.*wss:\/\//);
    const amqp = await run(service("amqp", "amqps://broker.test", { route: "orders", body: `'{"id":1}'` }));
    expect(amqp.ok).toBe(true);
    expect(amqp.out.some((line) => /simulated in memory/.test(line.text))).toBe(true);
  });
});

describe("the example for every protocol", () => {
  const demo = () => {
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    project.elements = createProtocolsDemo();
    return { project, action: project.elements.find((element) => element.name === "TryProtocols") as import("../../src/domain/model").RepositoryActionElement };
  };

  it("has a service for each protocol, an action that calls them all, and nothing wrong with it", () => {
    const { project } = demo();
    expect(validateProject(project).filter((issue) => !issue.id.endsWith(":missing-exception"))).toEqual([]);
    expect(project.elements.filter((element) => element.kind === "externalService").map((element) => (element as ExternalServiceElement).protocol)).toEqual(["websocket", "httpStream", "mcp", "grpc", "mqtt", "amqp"]);
    const mqtt = project.elements.find((element) => element.name === "PublicBroker") as ExternalServiceElement;
    expect(mqtt.operations[0].route).toMatch(/^mawam-demo-[0-9a-f]{8}\/hello$/);
  });
  it("runs through all six from one action, each over its own way of travelling", async () => {
    const { project, action } = demo();
    const touched: string[] = [];
    const fetcher = (async (url: string, init?: RequestInit) => {
      touched.push(`${init?.method} ${url}`);
      if (url.includes("httpbin")) return stream(['{"id":0}\n{"id":1}\n{"id":2}\n'], "application/json");
      if (url.includes("deepwiki")) {
        const body = JSON.parse(String(init?.body)) as { method: string };
        if (body.method === "notifications/initialized") return new Response(null, { status: 202 });
        return new Response(JSON.stringify({ jsonrpc: "2.0", id: body.method === "initialize" ? 1 : 2, result: body.method === "initialize" ? { protocolVersion: "2025-03-26" } : { content: [] } }));
      }
      return new Response('{"sentence":"Tell me more about being happy."}');
    }) as typeof fetch;
    const socket = socketThat((data, reply, url, protocol) => {
      if (protocol === "mqtt") {
        const [packet] = decodePackets(new Uint8Array(data as Uint8Array));
        if (packet.type === 1) reply(Uint8Array.from([0x20, 0x02, 0x00, 0x00]));
        else if (packet.type === 8) reply(Uint8Array.from([0x90, 0x03, 0x00, 0x01, 0x00]));
        else if (packet.type === 3) reply(encodePublish(decodePublish(packet).topic, decodePublish(packet).payload));
      } else {
        touched.push(`WS ${url}`);
        reply(String(data));
      }
    });
    const out: RunLine[] = [];
    const ok = await runFlow(project, action, { onLine: (line) => out.push(line), fetch: fetcher, webSocket: socket });
    expect(ok).toBe(true);
    expect(touched).toEqual([
      "WS wss://ws.postman-echo.com/raw",
      "GET https://httpbin.org/stream/3",
      "POST https://mcp.deepwiki.com/mcp",
      "POST https://mcp.deepwiki.com/mcp",
      "POST https://mcp.deepwiki.com/mcp",
      "POST https://demo.connectrpc.com/connectrpc.eliza.v1.ElizaService/Say",
    ]);
    const logs = out.filter((line) => line.level === "log").map((line) => line.text);
    expect(logs).toEqual([
      'EchoSocket: {"text":"Hello socket"}',
      expect.stringMatching(/^NewsStream: \d+ characters$/),
      expect.stringMatching(/^DeepWiki: \d+ characters$/),
      "Eliza: " + '{"sentence":"Tell me more about being happy."}',
      'PublicBroker: {"text":"Hello from Masih Awam"}',
      'OrderQueue: {"orderId":1}',
    ]);
    expect(out.some((line) => /simulated in memory/.test(line.text))).toBe(true);
  });
});
