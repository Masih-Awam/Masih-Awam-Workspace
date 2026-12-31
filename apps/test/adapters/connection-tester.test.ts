import { afterEach, describe, expect, it, vi } from "vitest";
import { testConnection } from "../../src/adapters/connection-tester";
import * as dbDomain from "../../src/domain/database";
import { DB_ENGINES, defaultConnection, testFailureMessage, testPayload, type DbConnection } from "../../src/domain/database";

const postgres: DbConnection = { ...defaultConnection("postgres"), host: "postgres", database: "app", username: "app" };

function answer(status: number, body?: unknown) {
  return vi.fn().mockResolvedValue({ ok: status >= 200 && status < 300, status, json: () => Promise.resolve(body) });
}

afterEach(() => vi.unstubAllGlobals());

describe("database engines", () => {
  it("offers SQLite, PostgreSQL, MySQL, and MariaDB", () => {
    expect(DB_ENGINES.filter((engine) => engine.available).map((engine) => engine.id)).toEqual([
      "sqlite",
      "postgres",
      "mysql",
      "mariadb",
    ]);
  });
});

describe("testConnection", () => {
  it("calls the backend for MySQL connections", async () => {
    const fetchMock = answer(200, { ok: true, message: "Connected to MySQL 8.4." });
    vi.stubGlobal("fetch", fetchMock);
    const result = await testConnection({ ...defaultConnection("mysql"), host: "shared-mysql", database: "shared", username: "mysql" }, "pw");
    expect(result).toEqual({ ok: true, message: "Connected to MySQL 8.4." });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("checks the form first, without a request", async () => {
    const fetchMock = answer(200, { ok: true, message: "x" });
    vi.stubGlobal("fetch", fetchMock);
    expect((await testConnection({ ...postgres, host: "" }, "pw")).message).toMatch(/Fix the highlighted fields/);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("posts the connection and the password as JSON and shows the backend's verdict", async () => {
    const fetchMock = answer(200, { ok: true, message: "Connected to PostgreSQL 17.0 (encrypted)." });
    vi.stubGlobal("fetch", fetchMock);
    const result = await testConnection(postgres, "s3cret");
    expect(result).toEqual({ ok: true, message: "Connected to PostgreSQL 17.0 (encrypted)." });
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/db/test");
    expect(init.headers).toEqual({ "Content-Type": "application/json" });
    expect(JSON.parse(init.body as string)).toMatchObject({ engine: "postgres", host: "postgres", port: 5432, database: "app", username: "app", password: "s3cret" });
  });

  it("passes a refusal on and turns failures into advice", async () => {
    vi.stubGlobal("fetch", answer(200, { ok: false, message: "The user name or password was refused." }));
    expect(await testConnection(postgres, "bad")).toEqual({ ok: false, message: "The user name or password was refused." });
    vi.stubGlobal("fetch", answer(401));
    expect((await testConnection(postgres, "pw")).message).toMatch(/session has expired/);
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("network")));
    expect((await testConnection(postgres, "pw")).message).toMatch(/Cannot reach the backend/);
  });

  it("passes the schemas the server found on, only after a success", async () => {
    vi.stubGlobal("fetch", answer(200, { ok: true, message: "Connected.", schemas: ["billing", "public", 7] }));
    expect(await testConnection(postgres, "pw")).toEqual({ ok: true, message: "Connected.", schemas: ["billing", "public"] });
    vi.stubGlobal("fetch", answer(200, { ok: false, message: "No.", schemas: ["public"] }));
    expect(await testConnection(postgres, "pw")).toEqual({ ok: false, message: "No." });
  });

  it("never treats a malformed answer as success", async () => {
    vi.stubGlobal("fetch", answer(200, { message: "no ok field" }));
    expect((await testConnection(postgres, "pw")).ok).toBe(false);
  });
});

describe("testPayload", () => {
  it("sends certificates as PEM text and trims the free text fields", () => {
    const payload = testPayload(
      {
        ...postgres,
        host: " postgres ",
        ssl: { ...postgres.ssl, mode: "verify-full", files: { ca: { name: "ca.crt", content: "CA-PEM" } } },
      },
      "pw",
    );
    expect(payload).toMatchObject({ host: "postgres", ssl: { mode: "verify-full", ca: "CA-PEM", cert: "", key: "" } });
    expect(payload).not.toHaveProperty("projectId");
    expect(testPayload(postgres, "pw", "proj-1")).toMatchObject({ projectId: "proj-1" });
  });
});

describe("testFailureMessage", () => {
  it("explains each status", () => {
    expect(testFailureMessage(401)).toMatch(/Sign in again/);
    expect(testFailureMessage(429)).toMatch(/Too many/);
    expect(testFailureMessage(404)).toMatch(/not served by the Masih Awam backend/);
    expect(testFailureMessage(409)).toMatch(/Install the connector/);
    expect(testFailureMessage(503)).toMatch(/sandbox is unavailable/);
    expect(testFailureMessage(403)).toMatch(/refused/);
    expect(testFailureMessage(500)).toMatch(/Cannot reach/);
  });

  it("asks to reselect missing encrypted SSL slots before calling fetch", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    const res = await testConnection(
      {
        ...postgres,
        ssl: {
          mode: "verify-full",
          files: {
            ca: { name: "ca.pem", content: "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----" },
            cert: { name: "client.crt", content: "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----" },
            key: { name: "client.key", content: "" },
          },
          trustServerCertificate: false,
          hostNameInCertificate: "",
          serverDn: "",
        },
      },
      "pw",
    );
    expect(res.ok).toBe(false);
    expect(res.message).toMatch(/Select the .* again to test it/);
    expect(fetchMock).not.toHaveBeenCalled();

    // Encrypted SSL with all slots filled proceeds to fetch; non-string message falls back
    vi.stubGlobal("fetch", answer(200, { ok: false, message: 123 }));
    const sslOk = await testConnection(
      {
        ...postgres,
        ssl: {
          mode: "verify-full",
          files: {
            ca: { name: "ca.pem", content: "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----" },
            cert: { name: "client.crt", content: "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----" },
            key: { name: "client.key", content: "-----BEGIN PRIVATE KEY-----\nMIIB\n-----END PRIVATE KEY-----" },
          },
          trustServerCertificate: false,
          hostNameInCertificate: "",
          serverDn: "",
        },
      },
      "pw",
    );
    expect(sslOk).toEqual({ ok: false, message: "No answer from the backend." });

    // Unavailable engine branch
    vi.spyOn(dbDomain, "engineOf").mockReturnValueOnce({
      id: "postgres",
      label: "Oracle",
      defaultPort: 1521,
      databaseLabel: "DB",
      server: true,
      available: false,
      defaultSchema: "",
    } as unknown as ReturnType<typeof dbDomain.engineOf>);
    expect(await testConnection(postgres, "pw")).toEqual({ ok: false, message: "Oracle support is coming soon." });
    vi.restoreAllMocks();
  });
});
