import { describe, expect, it } from "vitest";
import type { CryptoExecutor, CryptoRequest } from "../../src/domain/crypto";
import { buildElement, createProject } from "../../src/domain/factories";
import { insertOnEdge, moveNode, nodeOutputs, nodesFor, patchNode } from "../../src/domain/flow";
import type { ServerActionElement, VariableElement } from "../../src/domain/model";
import { runFlow, type RunLine } from "../../src/domain/run";
import { validateProject } from "../../src/domain/validate";

function baseProject() {
  const p = createProject({ name: "AuthTest", description: "", kind: "backend", stackId: "express", colorId: "blue" });
  const secret: VariableElement = {
    ...(buildElement("siteProperty", "JWT_SECRET") as VariableElement),
    dataType: "text",
    value: "super-secret-jwt-key-do-not-leak",
  };
  p.elements.push(secret);
  return { p, secret };
}

describe("Crypto node outputs, palette, and validation", () => {
  it("is offered only in Logic (serverAction) and exposes operation-specific outputs", () => {
    expect(nodesFor("serverAction").some((def) => def.type === "crypto")).toBe(true);
    expect(nodesFor("repositoryAction").some((def) => def.type === "crypto")).toBe(false);
    expect(nodesFor("clientAction").some((def) => def.type === "crypto")).toBe(false);

    let action = buildElement("serverAction", "AuthFlow") as ServerActionElement;
    action = insertOnEdge(action, action.edges[0].id, "crypto", 200, 120);
    const node = action.nodes.find((n) => n.type === "crypto")!;

    const outputsOf = (operation: string) =>
      nodeOutputs(patchNode(action, node.id, { props: { operation } })).map((o) => o.insert);

    expect(outputsOf("HashPassword")).toEqual([`${node.name}.Hash`]);
    expect(outputsOf("VerifyPassword")).toEqual([`${node.name}.Valid`]);
    expect(outputsOf("GenerateToken")).toEqual([`${node.name}.Token`]);
    expect(outputsOf("HashToken")).toEqual([`${node.name}.Hash`]);
    expect(outputsOf("SignJWT")).toEqual([`${node.name}.Token`]);
    expect(outputsOf("VerifyJWT")).toEqual([`${node.name}.Valid`, `${node.name}.Payload`]);
  });

  it("validates required inputs and JWT secret Environment variable", () => {
    const { p, secret } = baseProject();
    let action = buildElement("serverAction", "SignFlow") as ServerActionElement;
    action = moveNode(action, action.nodes[1].id, 200, 260);
    action = insertOnEdge(action, action.edges[0].id, "crypto", 200, 140);
    const node = action.nodes.find((n) => n.type === "crypto")!;

    // Missing operation
    p.elements.push(action);
    expect(validateProject(p).some((i) => i.message.includes("needs a crypto operation"))).toBe(true);

    // SignJWT missing secret and expiresIn invalid
    const badJwt = patchNode(action, node.id, {
      props: { operation: "SignJWT", input: '{"sub":"1"}', expiresIn: "0" },
    });
    p.elements = [secret, badJwt];
    const msgs = validateProject(p).map((i) => i.message);
    expect(msgs.some((m) => m.includes("Environment variable for the JWT signing secret"))).toBe(true);
    expect(msgs.some((m) => m.includes("positive whole number"))).toBe(true);

    // Valid SignJWT
    const goodJwt = patchNode(action, node.id, {
      props: { operation: "SignJWT", input: '{"sub":"1"}', secretEnvId: secret.id, expiresIn: "3600" },
    });
    p.elements = [secret, goodJwt];
    expect(validateProject(p).filter((i) => i.severity === "error")).toEqual([]);
  });
});

describe("runFlow Crypto execution", () => {
  it("runs all 6 Crypto operations and masks passwords and JWT secrets in Debugger logs", async () => {
    const { p, secret } = baseProject();
    let action = buildElement("serverAction", "CryptoPipeline") as ServerActionElement;
    const end = action.nodes.find((n) => n.type === "end")!;
    action = moveNode(action, end.id, 200, 900);

    const addCrypto = (y: number, props: Record<string, string>) => {
      const edgeToEnd = action.edges.find((e) => e.to === end.id)!;
      action = insertOnEdge(action, edgeToEnd.id, "crypto", 200, y);
      const added = action.nodes[action.nodes.length - 1];
      action = patchNode(action, added.id, { props });
      return added.name;
    };

    const hashNode = addCrypto(120, { operation: "HashPassword", algorithm: "argon2id", input: '"MySecretPass123!"' });
    addCrypto(220, { operation: "VerifyPassword", input: '"MySecretPass123!"', hash: `${hashNode}.Hash` });
    const genNode = addCrypto(320, { operation: "GenerateToken" });
    addCrypto(420, { operation: "HashToken", input: `${genNode}.Token` });
    const signNode = addCrypto(520, { operation: "SignJWT", input: '{"sub":"user-1"}', secretEnvId: secret.id, expiresIn: "900" });
    const verifyNode = addCrypto(620, { operation: "VerifyJWT", input: `${signNode}.Token`, secretEnvId: secret.id });

    const edgeToEnd = action.edges.find((e) => e.to === end.id)!;
    action = insertOnEdge(action, edgeToEnd.id, "log", 200, 740);
    const logNode = action.nodes[action.nodes.length - 1];
    action = patchNode(action, logNode.id, { props: { message: `"sub=" + ${verifyNode}.Payload.sub` } });
    p.elements.push(action);

    const seen: CryptoRequest[] = [];
    const runCrypto: CryptoExecutor = async (req) => {
      seen.push(req);
      switch (req.operation) {
        case "HashPassword":
          return { ok: true, hash: "$argon2id$v=19$m=65536,t=3,p=2$salt$hash" };
        case "VerifyPassword":
          return { ok: true, valid: true };
        case "GenerateToken":
          return { ok: true, token: "raw-token-32-bytes" };
        case "HashToken":
          return { ok: true, hash: "sha256-hex-digest" };
        case "SignJWT":
          return { ok: true, token: "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ1c2VyLTEifQ.sig" };
        case "VerifyJWT":
          return { ok: true, valid: true, payload: { sub: "user-1" } };
      }
    };

    const lines: RunLine[] = [];
    const ok = await runFlow(p, action, {
      onLine: (line) => lines.push(line),
      runCrypto,
    });

    expect(ok).toBe(true);
    expect(seen.map((r) => r.operation)).toEqual([
      "HashPassword",
      "VerifyPassword",
      "GenerateToken",
      "HashToken",
      "SignJWT",
      "VerifyJWT",
    ]);
    expect(seen[0]).toMatchObject({ algorithm: "argon2id", input: "MySecretPass123!" });
    expect(seen[4]).toMatchObject({ payload: { sub: "user-1" }, secret: "super-secret-jwt-key-do-not-leak", expiresIn: 900 });
    expect(lines.some((line) => line.level === "log" && line.text === "sub=user-1")).toBe(true);

    // Security check: plaintext password and JWT secret must NEVER appear in Debugger logs!
    const allLogText = lines.map((l) => `${l.text}\n${l.detail ?? ""}`).join("\n");
    expect(allLogText).not.toContain("MySecretPass123!");
    expect(allLogText).not.toContain("super-secret-jwt-key-do-not-leak");
  });
});
