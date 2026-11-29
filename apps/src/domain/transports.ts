import { decodePackets, decodePublish, encodeConnect, encodeDisconnect, encodePublish, encodeSubscribe } from "./mqtt";

/** What a run does with the lines a transport writes: the calls it makes and what they answer. */
type WireLevel = "http" | "error" | "info";

export interface Wire {
  emit: (level: WireLevel, text: string, detail?: string) => void;
  fetch: typeof fetch;
  /** The browser's WebSocket, or another in a test. */
  webSocket?: typeof WebSocket;
  signal?: AbortSignal;
}

interface Outcome {
  status: number;
  body: string;
}

/** Something that stops a run with a message to read. */
export class RunError extends Error {}

/** A failure identified by an upstream status or by the transport itself. */
export class UpstreamError extends RunError {
  constructor(message: string, readonly status: number, readonly isResponse = false) {
    super(message);
  }
}

/** A call as it goes out, with the sign-in already in it. `hidden` names the headers whose values are secret. */
export interface Outgoing {
  method: string;
  url: string;
  /** The address as it can be shown, with a secret in the query hidden. */
  shown: string;
  headers: Record<string, string>;
  body?: string;
  hidden: readonly string[];
}

const SHOWN = 2000;
/** Streams and sockets can go on for ever, so a test call listens for a short while. */
const REQUEST_MS = 30000;
const STREAM_ITEMS = 10;
const STREAM_MS = 8000;
const SOCKET_MS = 5000;

const cut = (value: string) => (value.length > SHOWN ? `${value.slice(0, SHOWN)}\n… (${value.length - SHOWN} more characters)` : value);

function pretty(body: string): string {
  try {
    return JSON.stringify(JSON.parse(body), null, 2);
  } catch {
    return body;
  }
}

const describe = (call: Outgoing) =>
  [...Object.entries(call.headers).map(([key, value]) => `${key}: ${call.hidden.includes(key) ? "••••" : value}`), ...(call.body ? ["", pretty(call.body)] : [])].join("\n");

function networkError(wire: Pick<Wire, "signal">, error: unknown): RunError {
  if (wire.signal?.aborted) return new RunError("Stopped.");
  if (error instanceof Error && error.name === "TimeoutError") return new UpstreamError(error.message || "The upstream call timed out.", 504);
  return new UpstreamError(`The call could not be made: ${error instanceof Error ? error.message : "the network refused it"}. A browser can only reach services that allow it (CORS).`, 502);
}

export async function fetchUpstream(wire: Pick<Wire, "fetch" | "signal">, url: string, init: RequestInit): Promise<Response> {
  const deadline = AbortSignal.timeout(REQUEST_MS);
  const signal = wire.signal ? AbortSignal.any([wire.signal, deadline]) : deadline;
  try {
    return await wire.fetch(url, { ...init, signal });
  } catch (error) {
    throw networkError(wire, error);
  }
}

export async function readUpstreamBody(wire: Pick<Wire, "signal" | "emit">, response: Response): Promise<string> {
  try {
    return await response.text();
  } catch (error) {
    const failure = networkError(wire, error);
    if (response.status < 400 || wire.signal?.aborted) throw failure;
    // Status is already known. A second failure while reading its body must not replace it.
    wire.emit("error", `Could not read the HTTP ${response.status} response body.`, failure.message);
    return "";
  }
}

/** One request and its whole answer. REST uses it, and so does gRPC through the Connect protocol. */
export async function httpExchange(wire: Wire, call: Outgoing): Promise<Outcome> {
  wire.emit("http", `${call.method} ${call.shown}`, describe(call));
  const started = Date.now();
  const response = await fetchUpstream(wire, call.url, { method: call.method, headers: call.headers, body: call.body });
  const text = await readUpstreamBody(wire, response);
  wire.emit(response.ok ? "http" : "error", `${[response.status, response.statusText].filter(Boolean).join(" ")} in ${Date.now() - started} ms`, cut(pretty(text)));
  return { status: response.status, body: text };
}

/** The `data:` of each event in a stream of server-sent events, as it arrives. Events are told apart by a blank line. */
function takeEvents(buffer: string): { items: string[]; rest: string } {
  const parts = buffer.split(/\r?\n\r?\n/);
  const rest = parts.pop() ?? "";
  const items = parts
    .map((event) => event.split(/\r?\n/).filter((line) => line.startsWith("data:")).map((line) => line.slice(5).replace(/^ /, "")).join("\n"))
    .filter((data) => data !== "");
  return { items, rest };
}

/** Each line of a stream of newline-delimited JSON, as it arrives. */
function takeLines(buffer: string): { items: string[]; rest: string } {
  const parts = buffer.split(/\r?\n/);
  const rest = parts.pop() ?? "";
  return { items: parts.filter((line) => line.trim() !== ""), rest };
}

/**
 * A response that keeps coming: server-sent events or newline-delimited JSON, read as it arrives. It stops when the
 * stream ends, after a few items, or after a few seconds, whichever is first, and gives back the items as a JSON list.
 */
export async function streamExchange(wire: Wire, call: Outgoing): Promise<Outcome> {
  wire.emit("http", `${call.method} ${call.shown}`, describe(call));
  const started = Date.now();
  const own = new AbortController();
  const stop = () => own.abort();
  wire.signal?.addEventListener("abort", stop);
  let timedOut = false;
  const timer = setTimeout(() => {
    timedOut = true;
    stop();
  }, STREAM_MS);
  const items: unknown[] = [];
  try {
    let response: Response;
    try {
      response = await wire.fetch(call.url, { method: call.method, headers: { ...call.headers, Accept: "text/event-stream, application/x-ndjson, application/json" }, body: call.body, signal: own.signal });
    } catch (error) {
      if (timedOut && !wire.signal?.aborted) throw new UpstreamError("The upstream stream did not respond in time.", 504);
      throw networkError(wire, error);
    }
    if (!response.ok || !response.body) {
      const text = await readUpstreamBody(wire, response);
      wire.emit(response.ok ? "http" : "error", `${[response.status, response.statusText].filter(Boolean).join(" ")} in ${Date.now() - started} ms`, cut(pretty(text)));
      return { status: response.status, body: text };
    }
    wire.emit("http", `${[response.status, response.statusText].filter(Boolean).join(" ")}: listening for up to ${STREAM_ITEMS} items or ${STREAM_MS / 1000} s`);
    const events = (response.headers.get("content-type") ?? "").includes("text/event-stream");
    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    try {
      while (items.length < STREAM_ITEMS) {
        const { done, value } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        const taken = (events ? takeEvents : takeLines)(buffer);
        buffer = taken.rest;
        for (const raw of taken.items) {
          if (items.length >= STREAM_ITEMS) break;
          let item: unknown = raw;
          try {
            item = JSON.parse(raw);
          } catch {
            // Not JSON: the item is its text.
          }
          items.push(item);
          wire.emit("http", `item ${items.length}`, cut(pretty(raw)));
        }
      }
      // A last line with no newline after it still counts when the stream ends.
      if (items.length < STREAM_ITEMS && buffer.trim() !== "" && !events) {
        let item: unknown = buffer.trim();
        try {
          item = JSON.parse(buffer.trim());
        } catch {
          // Text.
        }
        items.push(item);
        wire.emit("http", `item ${items.length}`, cut(pretty(buffer.trim())));
      }
    } catch (error) {
      // Stopping on purpose (enough items, or the time was up) shows up as an abort. Anything else is a real failure.
      if (!own.signal.aborted) throw networkError(wire, error);
      if (wire.signal?.aborted) throw new RunError("Stopped.");
      if (timedOut && items.length === 0) throw new UpstreamError("The upstream stream did not send any items before its deadline.", 504);
    } finally {
      await reader.cancel().catch(() => undefined);
    }
    wire.emit("http", `${items.length} item${items.length === 1 ? "" : "s"} in ${Date.now() - started} ms`);
    return { status: response.status, body: JSON.stringify(items) };
  } finally {
    clearTimeout(timer);
    wire.signal?.removeEventListener("abort", stop);
  }
}

interface RpcAnswer {
  result?: unknown;
  error?: { code?: number; message?: string };
}

/** The data of one JSON-RPC answer, whether the server sent plain JSON or a stream of events with it inside. */
function rpcAnswer(response: Response, text: string, id: number): RpcAnswer | null {
  if (text.trim() === "") return null;
  const candidates = (response.headers.get("content-type") ?? "").includes("text/event-stream") ? takeEvents(`${text}\n\n`).items : [text];
  for (const candidate of candidates) {
    try {
      const message = JSON.parse(candidate) as RpcAnswer & { id?: number };
      if (message.id === id) return message;
    } catch {
      // Not a message.
    }
  }
  return null;
}

/** The revisions of MCP's Streamable HTTP this client speaks, newest first. The first is the one it offers. */
export const MCP_VERSIONS = ["2025-11-25", "2025-06-18", "2025-03-26"] as const;

/** A server answered a request with an HTTP error. The status is kept, since 404 means the session is over. */
class McpHttpError extends UpstreamError {}

/**
 * A tool call over MCP's Streamable HTTP, as the 2025 revisions define it: initialize (offering the newest version and
 * taking the one the server picks), tell the server it is ready, call the tool with its arguments, and end the session
 * if the server gave one. All of it is JSON-RPC over POST. A session the server ended (404) is started again once.
 * The newest revision, 2026-07-28, has no initialize step and no session; a server that speaks only that one answers
 * initialize with an error, and the message says so.
 */
export async function mcpExchange(wire: Wire, call: Outgoing, tool: string): Promise<Outcome> {
  let args: unknown;
  try {
    args = call.body ? JSON.parse(call.body) : {};
  } catch {
    throw new RunError("The arguments of an MCP tool must be a JSON object.");
  }
  const base = { ...call.headers, "Content-Type": "application/json", Accept: "application/json, text/event-stream" };
  let session: string | null = null;
  let version = "";

  const headersNow = (): Record<string, string> => ({ ...base, ...(session ? { "Mcp-Session-Id": session } : {}), ...(version ? { "MCP-Protocol-Version": version } : {}) });
  const shownHeaders = (headers: Record<string, string>) => Object.entries(headers).map(([key, value]) => `${key}: ${call.hidden.includes(key) || key === "Mcp-Session-Id" ? "••••" : value}`);

  const post = async (label: string, payload: Record<string, unknown>, id?: number): Promise<RpcAnswer | null> => {
    const headers = headersNow();
    wire.emit("http", `POST ${call.shown} (${label})`, [...shownHeaders(headers), "", JSON.stringify(payload, null, 2)].join("\n"));
    const started = Date.now();
    const response = await fetchUpstream(wire, call.url, { method: "POST", headers, body: JSON.stringify({ jsonrpc: "2.0", ...payload }) });
    session = response.headers.get("mcp-session-id") ?? session;
    const text = await readUpstreamBody(wire, response);
    if (!response.ok) {
      wire.emit("error", `${[response.status, response.statusText].filter(Boolean).join(" ")} in ${Date.now() - started} ms`, cut(pretty(text)));
      throw new McpHttpError(`The MCP server answered ${response.status} to ${label}.`, response.status, true);
    }
    if (id === undefined) {
      wire.emit("http", `${response.status} in ${Date.now() - started} ms`);
      return null;
    }
    const answer = rpcAnswer(response, text, id);
    wire.emit(answer?.error ? "error" : "http", `${response.status} in ${Date.now() - started} ms`, cut(pretty(JSON.stringify(answer ?? {}))));
    return answer;
  };

  const connect = async () => {
    session = null;
    version = "";
    let initialized;
    try {
      initialized = await post("initialize", { id: 1, method: "initialize", params: { protocolVersion: MCP_VERSIONS[0], capabilities: {}, clientInfo: { name: "masih-awam", version: "0.1" } } }, 1);
    } catch (error) {
      if (error instanceof McpHttpError && [400, 404, 405].includes(error.status)) {
        throw new UpstreamError(`The MCP server answered ${error.status} to initialize. It may speak only the newest MCP revision (2026-07-28), which has no initialize step and which this client does not speak yet.`, error.status, true);
      }
      throw error;
    }
    if (initialized?.error) {
      throw new UpstreamError(initialized.error.code === -32601 ? "The MCP server has no initialize method. It may speak only the newest MCP revision (2026-07-28), which this client does not speak yet." : `The MCP server refused to initialize: ${initialized.error.message ?? "no reason given"}.`, 502);
    }
    const chosen = (initialized?.result as { protocolVersion?: string } | undefined)?.protocolVersion ?? "";
    if (!(MCP_VERSIONS as readonly string[]).includes(chosen)) {
      throw new UpstreamError(`The MCP server picked version ${chosen || "(none)"}, which this client does not speak. It speaks ${MCP_VERSIONS.join(", ")}.`, 502);
    }
    version = chosen;
    await post("initialized", { method: "notifications/initialized" });
  };

  const callTool = () => post(`tools/call ${tool}`, { id: 2, method: "tools/call", params: { name: tool, arguments: args } }, 2);

  try {
    await connect();
    let answer;
    try {
      answer = await callTool();
    } catch (error) {
      // 404 on a request that carries a session says the server ended it: start over, once, as the spec asks.
      if (!(error instanceof McpHttpError && error.status === 404 && session)) throw error;
      wire.emit("info", "The server ended the session, so a new one is started.");
      await connect();
      answer = await callTool();
    }
    if (!answer) throw new UpstreamError(`The MCP server gave no answer to ${tool}.`, 502);
    if (answer.error) return { status: 500, body: JSON.stringify(answer.error) };
    // A tool that ran and failed says so in its result, not as a protocol error.
    if ((answer.result as { isError?: boolean } | undefined)?.isError === true) {
      wire.emit("error", `${tool} reported an error`);
      return { status: 500, body: JSON.stringify(answer.result) };
    }
    return { status: 200, body: JSON.stringify(answer.result) };
  } finally {
    // The client ends a session it was given. A server may refuse (405) and that is fine: it ends the session itself.
    if (session) {
      try {
        const response = await fetchUpstream(wire, call.url, { method: "DELETE", headers: headersNow() });
        wire.emit("http", `DELETE ${call.shown} (end the session): ${response.status}`);
      } catch {
        // Best effort.
      }
    }
  }
}

/**
 * Sends one message over a WebSocket and takes the first message that comes back. A browser cannot put headers on
 * a WebSocket, so a sign-in has to travel in the address, which the caller has already done.
 */
export function websocketExchange(wire: Wire, url: string, shown: string, message: string): Promise<Outcome> {
  const Socket = wire.webSocket;
  if (!Socket) return Promise.reject(new RunError("This browser has no WebSocket."));
  return new Promise((resolve, reject) => {
    wire.emit("http", `CONNECT ${shown}`);
    const started = Date.now();
    let socket: WebSocket;
    try {
      socket = new Socket(url);
    } catch {
      // The browser's message repeats the address, which can carry a key in its query, so it is not passed on.
      reject(new RunError("The WebSocket could not be opened. Check that the address is a valid wss:// address."));
      return;
    }
    let settled = false;
    const finish = (action: () => void) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      wire.signal?.removeEventListener("abort", onAbort);
      try {
        socket.close();
      } catch {
        // Already closed.
      }
      action();
    };
    const onAbort = () => finish(() => reject(new RunError("Stopped.")));
    wire.signal?.addEventListener("abort", onAbort);
    const timer = setTimeout(() => {
      finish(() => reject(new UpstreamError(`The WebSocket did not reply within ${SOCKET_MS / 1000} s.`, 504)));
    }, SOCKET_MS);
    socket.onopen = () => {
      wire.emit("http", `open in ${Date.now() - started} ms; sending`, cut(pretty(message)));
      socket.send(message);
    };
    socket.onmessage = (event: MessageEvent) => {
      const data = typeof event.data === "string" ? event.data : new TextDecoder().decode(event.data as ArrayBuffer);
      wire.emit("http", "message received", cut(pretty(data)));
      finish(() => resolve({ status: 200, body: data }));
    };
    socket.onerror = () => finish(() => reject(new UpstreamError("The WebSocket could not connect. A secure address (wss://) is needed, and the server must accept this origin.", 502)));
    socket.onclose = ({ code }) => finish(() => reject(new UpstreamError(`The WebSocket closed before replying (code ${code}).`, 502)));
  });
}

/**
 * Publishes a message to a topic on an MQTT broker over a WebSocket (wss), after subscribing to the same topic, so
 * the message coming back shows that the broker took it. Public brokers share their topics with everyone.
 */
export function mqttExchange(wire: Wire, url: string, shown: string, topic: string, payload: string, credentials?: { username: string; password: string }): Promise<Outcome> {
  const Socket = wire.webSocket;
  if (!Socket) return Promise.reject(new RunError("This browser has no WebSocket."));
  return new Promise((resolve, reject) => {
    wire.emit("http", `CONNECT ${shown} (MQTT over WebSocket)`);
    const started = Date.now();
    let socket: WebSocket;
    try {
      socket = new Socket(url, "mqtt");
    } catch {
      reject(new RunError("The broker could not be reached. Check that the address is a valid wss:// address."));
      return;
    }
    socket.binaryType = "arraybuffer";
    let settled = false;
    const finish = (action: () => void) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      wire.signal?.removeEventListener("abort", onAbort);
      try {
        socket.send(encodeDisconnect());
        socket.close();
      } catch {
        // Already closed.
      }
      action();
    };
    const onAbort = () => finish(() => reject(new RunError("Stopped.")));
    wire.signal?.addEventListener("abort", onAbort);
    const timer = setTimeout(() => {
      finish(() => reject(new UpstreamError(`The MQTT broker did not reply within ${SOCKET_MS / 1000} s.`, 504)));
    }, SOCKET_MS);
    socket.onopen = () => socket.send(encodeConnect(`masih-awam-${Math.random().toString(16).slice(2, 10)}`, 30, credentials));
    socket.onmessage = (event: MessageEvent) => {
      if (!(event.data instanceof ArrayBuffer)) return;
      for (const received of decodePackets(new Uint8Array(event.data))) {
        if (received.type === 2) {
          const code = received.body[1];
          if (code === 3) return finish(() => reject(new UpstreamError("The MQTT broker reported that its service is unavailable (code 3).", 503)));
          if (code !== 0) return finish(() => reject(new UpstreamError(`The broker refused the connection (code ${code}). ${code === 4 || code === 5 ? "Check the username and password." : ""}`.trim(), 502)));
          wire.emit("http", `connected in ${Date.now() - started} ms; subscribing to ${topic}`);
          socket.send(encodeSubscribe(1, topic));
        } else if (received.type === 9) {
          if (received.body[2] === 0x80) return finish(() => reject(new UpstreamError(`The broker did not allow subscribing to ${topic}.`, 502)));
          wire.emit("http", `PUBLISH ${topic}`, cut(pretty(payload)));
          socket.send(encodePublish(topic, payload));
        } else if (received.type === 3) {
          const message = decodePublish(received);
          if (message.topic === topic) {
            wire.emit("http", `message received on ${topic} in ${Date.now() - started} ms`, cut(pretty(message.payload)));
            finish(() => resolve({ status: 200, body: message.payload }));
          }
        }
      }
    };
    socket.onerror = () => finish(() => reject(new UpstreamError("The broker could not be reached. It needs a secure WebSocket address (wss://), such as wss://broker.emqx.io:8084/mqtt.", 502)));
    socket.onclose = ({ code }) => finish(() => reject(new UpstreamError(`The broker closed the connection before replying (code ${code}).`, 502)));
  });
}

/** Messages the simulated broker holds, by queue. They last as long as the page does. */
const simulatedQueues = new Map<string, string[]>();

/**
 * A browser cannot open the raw TCP connection AMQP needs, and open-source brokers do not speak AMQP over WebSocket,
 * so an AMQP call is simulated in memory: the message is queued and handed to a consumer. Nothing leaves the browser.
 */
export function amqpSimulated(wire: Wire, shown: string, queue: string, payload: string): Outcome {
  wire.emit("info", `AMQP cannot be reached from a browser, so this is simulated in memory. Nothing is sent to ${shown}.`);
  const waiting = simulatedQueues.get(queue) ?? [];
  waiting.push(payload);
  simulatedQueues.set(queue, waiting);
  wire.emit("http", `PUBLISH ${queue} (simulated)`, cut(pretty(payload)));
  const delivered = waiting.shift() ?? "";
  wire.emit("http", `consumer of ${queue} received it (simulated)`, cut(pretty(delivered)));
  return { status: 200, body: delivered };
}
