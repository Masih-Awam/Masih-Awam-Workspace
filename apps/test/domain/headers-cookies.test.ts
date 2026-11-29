import { describe, expect, it } from "vitest";
import { cookieProblems, newCookie, readCookies, setCookieHeader } from "../../src/domain/cookies";
import { buildElement, createProject } from "../../src/domain/factories";
import { insertOnEdge, patchNode, placeNode } from "../../src/domain/flow";
import type { ExternalServiceElement, ServerActionElement, ServiceOperation, ServiceProtocol } from "../../src/domain/model";
import { runFlow, type RunLine } from "../../src/domain/run";
import { PROTOCOLS, addParam, addServiceValue, authProblems, changeAuthType, changeProtocol, defaultAuth, patchParam, patchServiceValue, removeServiceValue, serviceValueProblems, setSecret } from "../../src/domain/services";
import { validateProject } from "../../src/domain/validate";

const project = () => createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
const service = (protocol: ServiceProtocol, address: string, operation: Partial<ServiceOperation> = {}): ExternalServiceElement => {
  const fresh = buildElement("externalService", "Svc") as ExternalServiceElement;
  const placed = placeNode(fresh, `${protocol}Service`, 200, 120, fresh.edges[0].id);
  return { ...placed, address, operations: [{ id: "op", name: "Op", httpMethod: "GET", route: "/r", actionId: "", ...operation }] };
};
const env = (id: string, name: string, value: string) => ({ ...buildElement("siteProperty", name), id, dataType: "text", value }) as never;
async function run(element: ExternalServiceElement, extra: unknown[] = [], fetch?: typeof globalThis.fetch) {
  const p = project();
  p.elements = [element, ...extra] as typeof p.elements;
  const lines: RunLine[] = [];
  const ok = await runFlow(p, element, { onLine: (line) => lines.push(line), fetch });
  return { ok, lines, last: lines[lines.length - 1].text };
}

describe("cookies a response sets", () => {
  it("starts with the safe choices and writes them into Set-Cookie, encoding the value", () => {
    const cookie = { ...newCookie(), name: "session", maxAge: "3600" };
    expect(cookie).toMatchObject({ httpOnly: true, secure: true, sameSite: "Lax", path: "/", domain: "" });
    expect(setCookieHeader(cookie, "a b;c")).toBe("session=a%20b%3Bc; Path=/; Max-Age=3600; Secure; HttpOnly; SameSite=Lax");
    expect(setCookieHeader({ ...cookie, httpOnly: false, secure: false, maxAge: "", domain: "example.com", sameSite: "Strict" }, "x")).toBe("session=x; Path=/; Domain=example.com; SameSite=Strict");
  });
  it("reads what was saved, and refuses what is not a list of cookies", () => {
    const saved = JSON.stringify([{ ...newCookie(), name: "a", value: '"x"' }]);
    expect(readCookies(saved)).toEqual([{ ...newCookie(), name: "a", value: '"x"' }]);
    expect(readCookies(undefined)).toEqual([]);
    for (const bad of ["nope", "{}", "[1]", JSON.stringify([{ name: "a" }]), JSON.stringify([{ ...newCookie(), sameSite: "Wild" }])]) expect(readCookies(bad)).toBeNull();
  });
  it("flags names, values, attributes and the rules browsers hold cookies to", () => {
    const ok = { ...newCookie(), name: "session", value: "Token" };
    expect(cookieProblems([ok])).toEqual([]);
    const problems = (change: Partial<typeof ok>, extra: typeof ok[] = []) => cookieProblems([{ ...ok, ...change }, ...extra]).join("\n");
    expect(problems({ name: "bad name" })).toMatch(/needs a name/);
    expect(problems({}, [ok])).toMatch(/is set twice/);
    expect(problems({ value: " " })).toMatch(/needs a value/);
    expect(problems({ value: "Round(" })).toMatch(/does not read right/);
    expect(problems({ sameSite: "None", secure: false })).toMatch(/SameSite=None.*Secure/);
    expect(problems({ sameSite: "None" })).toBe("");
    expect(problems({ name: "__Host-id", domain: "example.com" })).toMatch(/__Host-/);
    expect(problems({ name: "__Host-id" })).toBe("");
    expect(problems({ name: "__Secure-id", secure: false })).toMatch(/__Secure-/);
    expect(problems({ path: "api" })).toMatch(/path that starts with/);
    expect(problems({ domain: "not a domain" })).toMatch(/domain/);
    expect(problems({ maxAge: "-1" })).toMatch(/whole number of seconds/);
  });
  it("sets them from an HTTP Response and shows them in the response", async () => {
    const p = project();
    let action = buildElement("serverAction", "Login") as ServerActionElement;
    action = insertOnEdge(action, action.edges[0].id, "httpResponse", 0, 0);
    const respond = action.nodes.find((node) => node.type === "httpResponse")!;
    const cookies = JSON.stringify([{ ...newCookie(), name: "session", value: '"abc"', maxAge: "60" }, { ...newCookie(), name: "theme", value: '"dark"', httpOnly: false, sameSite: "Strict" }]);
    action = patchNode(action, respond.id, { props: { status: "200", cookies } });
    p.elements.push(action);
    const lines: RunLine[] = [];
    expect(await runFlow(p, action, { onLine: (line) => lines.push(line) })).toBe(true);
    const response = lines.find((line) => line.level === "response")!;
    expect(JSON.parse(response.detail!).headers["Set-Cookie"]).toEqual([
      "session=abc; Path=/; Max-Age=60; Secure; HttpOnly; SameSite=Lax",
      "theme=dark; Path=/; Secure; SameSite=Strict",
    ]);
    // And TrueChange flags a cookie that browsers would refuse.
    expect(validateProject(p).filter((issue) => issue.severity === "error")).toEqual([]);
    const refused = patchNode(action, respond.id, { props: { cookies: JSON.stringify([{ ...newCookie(), name: "a", value: '"x"', sameSite: "None", secure: false }]) } });
    expect(validateProject({ ...p, elements: [refused] }).map((issue) => issue.message).join("\n")).toMatch(/SameSite=None/);
  });
});

describe("headers and cookies sent with every call", () => {
  it("offers each protocol only what it has", () => {
    expect(PROTOCOLS.map((p) => [p.id, p.headerLabel, p.cookies, p.keyPlaces.map((place) => place.id)])).toEqual([
      ["rest", "Header", true, ["header", "query"]],
      ["grpc", "Metadata", false, ["header"]],
      ["mcp", "Header", false, ["header"]],
      ["httpStream", "Header", true, ["header", "query"]],
      ["websocket", "Header", true, ["header", "query"]],
      ["mqtt", null, false, []],
      ["amqp", null, false, []],
    ]);
  });
  it("adds, changes and removes them, and flags what a service cannot send", () => {
    let rest = service("rest", "https://x.test");
    rest = addServiceValue(addServiceValue(rest, "headers"), "cookies");
    const [header] = rest.headers;
    expect(header).toMatchObject({ name: "", value: "", fromEnvironment: false });
    const messages = (target: ExternalServiceElement, ids: string[] = []) => serviceValueProblems(target, new Set(ids)).join("\n");
    expect(messages(rest)).toMatch(/needs a name/);
    rest = patchServiceValue(patchServiceValue(rest, "headers", header.id, { name: "X-Tenant", value: "acme" }), "cookies", rest.cookies[0].id, { name: "region", value: "eu" });
    expect(messages(rest)).toBe("");
    expect(messages(patchServiceValue(rest, "headers", header.id, { name: "Authorization" }))).toMatch(/Use Authentication/);
    expect(messages(patchServiceValue(rest, "headers", header.id, { name: "cookie" }))).toMatch(/Use Cookies/);
    expect(messages(patchServiceValue(rest, "headers", header.id, { value: "a\nb" }))).toMatch(/one line/);
    expect(messages(patchServiceValue(rest, "headers", header.id, { fromEnvironment: true, value: "" }))).toMatch(/needs an Environment variable/);
    expect(messages(patchServiceValue(rest, "headers", header.id, { fromEnvironment: true, value: "gone" }), ["other"])).toMatch(/no longer exists/);
    expect(messages(patchServiceValue(rest, "headers", header.id, { fromEnvironment: true, value: "e" }), ["e"])).toBe("");
    const [named] = rest.headers;
    expect(messages({ ...rest, headers: [named, { ...named, id: "2", name: "x-tenant" }] })).toMatch(/set twice/);
    expect(removeServiceValue(rest, "headers", header.id).headers).toEqual([]);
    // A broker has neither, and gRPC has metadata but no cookies.
    expect(messages({ ...rest, protocol: "mqtt" })).toMatch(/cannot send headers over MQTT[\s\S]*cannot send cookies over MQTT/);
    expect(messages({ ...rest, protocol: "grpc" })).toBe("cannot send cookies over gRPC.");
  });
  it("drops what the new protocol has no place for when the protocol changes", () => {
    let rest = service("rest", "https://x.test");
    rest = { ...addServiceValue(addServiceValue(rest, "headers"), "cookies"), auth: { ...setSecret(changeAuthType(defaultAuth(), "cookie", "rest"), "cookie", "e"), keyName: "sid" } };
    const grpc = changeProtocol(rest, "grpc");
    expect(grpc.cookies).toEqual([]);
    expect(grpc.headers).toHaveLength(1);
    // gRPC has no cookies, so signing in with one starts over; WebSocket has them, so it stays.
    expect(grpc.auth.type).toBe("none");
    expect(changeProtocol(rest, "websocket").auth).toMatchObject({ type: "cookie", keyName: "sid" });
    expect(changeProtocol(rest, "mqtt").headers).toEqual([]);
  });
  it("signs in with a cookie where the protocol has them, for calling and for being called", () => {
    const cookie = { ...setSecret(changeAuthType(defaultAuth(), "cookie", "rest"), "cookie", "e"), keyName: "sid" };
    for (const exposed of [false, true]) expect(authProblems(cookie, "rest", new Set(["e"]), exposed)).toEqual([]);
    expect(authProblems({ ...cookie, keyName: "bad name" }, "rest", new Set(["e"])).join()).toMatch(/name of the cookie/);
    expect(authProblems(cookie, "rest", new Set()).join()).toMatch(/cookie value from an Environment variable that no longer exists/);
    expect(authProblems(cookie, "grpc", new Set(["e"]), true)).toEqual(["cannot ask callers to sign in with Cookie over gRPC."]);
    expect(authProblems(cookie, "mqtt", new Set(["e"]))).toEqual(["cannot sign in with Cookie over MQTT."]);
  });
  it("sends the headers with the call, and keeps one read from an Environment variable out of the log", async () => {
    let seen: Record<string, string> = {};
    const fetcher = (async (_url: string, init?: RequestInit) => {
      seen = init?.headers as Record<string, string>;
      return new Response("{}");
    }) as unknown as typeof fetch;
    let rest = service("rest", "https://x.test");
    rest = addServiceValue(addServiceValue(rest, "headers"), "headers");
    rest = patchServiceValue(patchServiceValue(rest, "headers", rest.headers[0].id, { name: "X-Tenant", value: "acme" }), "headers", rest.headers[1].id, { name: "X-Org", fromEnvironment: true, value: "e" });
    const result = await run(rest, [env("e", "Org", "secret-org")], fetcher);
    expect(result.ok).toBe(true);
    expect(seen).toMatchObject({ "X-Tenant": "acme", "X-Org": "secret-org" });
    const shown = result.lines.filter((line) => line.level === "http").map((line) => `${line.text}\n${line.detail ?? ""}`).join("\n");
    expect(shown).toContain("X-Tenant: acme");
    expect(shown).not.toContain("secret-org");
  });
  it("cannot send a cookie from a browser, and says so, however it was set", async () => {
    const fetcher = (async () => new Response("{}")) as unknown as typeof fetch;
    const withCookie = addServiceValue(service("rest", "https://x.test"), "cookies");
    const fixed = patchServiceValue(withCookie, "cookies", withCookie.cookies[0].id, { name: "region", value: "eu" });
    expect((await run(fixed, [], fetcher)).last).toMatch(/cannot send cookies/);
    const added = addParam(service("rest", "https://x.test"), "op");
    const cookieParam = patchParam(added, "op", added.operations[0].params![0].id, { name: "sid", in: "cookie", value: "'abc'" });
    expect((await run(cookieParam, [], fetcher)).last).toMatch(/cannot send cookies/);
    const key = { ...service("rest", "https://x.test"), auth: { ...setSecret(changeAuthType(defaultAuth(), "cookie", "rest"), "cookie", "e"), keyName: "sid" } };
    expect((await run(key, [env("e", "Key", "k")], fetcher)).last).toMatch(/cannot send cookies/);
    const socket = addServiceValue(service("websocket", "wss://x.test", { route: "ping" }), "headers");
    const named = patchServiceValue(socket, "headers", socket.headers[0].id, { name: "X-Tenant", value: "acme" });
    expect((await run(named)).last).toMatch(/cannot send headers over a WebSocket/);
  });
});
