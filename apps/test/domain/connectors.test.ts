import { describe, expect, it } from "vitest";
import { connectorFailureMessage, connectorLabel, connectorState, parseConnectors, type Connector } from "../../src/domain/connectors";

const postgres: Connector = { engine: "postgres", name: "PostgreSQL", driver: "pgx", bundled: "5.13.0", update: false, skipped: false };

describe("connectorState", () => {
  it("is missing until it is installed, and also for an engine the sandbox does not list", () => {
    expect(connectorState(postgres)).toBe("missing");
    expect(connectorState(undefined)).toBe("missing");
  });
  it("is ready when installed and current", () => {
    expect(connectorState({ ...postgres, installed: "5.13.0" })).toBe("ready");
  });
  it("offers an update, until the user skips that version", () => {
    const waiting = { ...postgres, bundled: "5.14.0", installed: "5.13.0", update: true };
    expect(connectorState(waiting)).toBe("update");
    expect(connectorState({ ...waiting, skipped: true })).toBe("ready");
  });
});

describe("connectorLabel", () => {
  it("says what the picker should print", () => {
    expect(connectorLabel(postgres)).toBe("Not installed");
    expect(connectorLabel(undefined)).toBe("Not installed");
    expect(connectorLabel({ ...postgres, installed: "5.13.0" })).toBe("pgx 5.13.0");
    expect(connectorLabel({ ...postgres, bundled: "5.14.0", installed: "5.13.0", update: true })).toBe("Update");
  });
});

describe("parseConnectors", () => {
  it("reads the sandbox's list", () => {
    expect(
      parseConnectors([
        { engine: "postgres", name: "PostgreSQL", driver: "pgx", bundled: "5.13.0", installed: "5.13.0", update: false, skipped: false },
        { engine: "sqlite", name: "SQLite", driver: "go-sqlite", bundled: "1.21.2", update: false, skipped: false },
      ]),
    ).toEqual([
      { engine: "postgres", name: "PostgreSQL", driver: "pgx", bundled: "5.13.0", installed: "5.13.0", update: false, skipped: false },
      { engine: "sqlite", name: "SQLite", driver: "go-sqlite", bundled: "1.21.2", update: false, skipped: false },
    ]);
  });
  it("treats an empty installed version as not installed", () => {
    expect(parseConnectors([{ engine: "x", name: "X", driver: "d", bundled: "1", installed: "" }])[0].installed).toBeUndefined();
  });
  it("drops anything malformed instead of guessing", () => {
    expect(parseConnectors([null, "x", 5, { engine: "a" }, { engine: 1, name: "n", bundled: "1" }, { engine: "ok", name: "OK", driver: "d", bundled: "1.0.0" }, { engine: "nodriver", name: "N", bundled: "1" }])).toHaveLength(1);
    for (const value of [null, undefined, {}, "list"]) expect(parseConnectors(value)).toEqual([]);
  });
});

describe("connectorFailureMessage", () => {
  it("explains each status", () => {
    expect(connectorFailureMessage(401)).toMatch(/Sign in/);
    expect(connectorFailureMessage(503)).toMatch(/sandbox is not running/);
    expect(connectorFailureMessage(404)).toMatch(/does not exist/);
    expect(connectorFailureMessage(0)).toMatch(/backend/);
  });
});
