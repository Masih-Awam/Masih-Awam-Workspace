import { describe, expect, it } from "vitest";
import { deriveInfraEnvGroups, deriveInfraEnvVars, envPrefixFromName } from "@/domain/infra-env";
import type { Project } from "@/domain/project";

describe("infra-env extra coverage", () => {
  it("envPrefixFromName normalizes names and falls back to EXTERNAL", () => {
    expect(envPrefixFromName("  Billing DB-1! ")).toBe("BILLING_DB_1");
    expect(envPrefixFromName("___")).toBe("EXTERNAL");
  });

  it("deriveInfraEnvGroups returns [] for non-backend/fullstack and derives server, internal DB, external DBs, and Redis", () => {
    const fe = { id: "fe", kind: "frontend", name: "FE", elements: [] } as unknown as Project;
    expect(deriveInfraEnvGroups(fe)).toEqual([]);

    const extSqlite: Project = {
      id: "ext-sq",
      name: "Legacy SQLite",
      kind: "database",
      stackId: "sqlite",
      colorId: "amber",
      description: "",
      updatedAt: 1,
      elements: [],
      database: { engine: "sqlite", host: "", port: 0, database: "", username: "", ssl: { mode: "disable", files: {}, trustServerCertificate: false, hostNameInCertificate: "", serverDn: "" } },
    };
    const extMysql1: Project = {
      id: "ext-my",
      name: "Orders",
      kind: "database",
      stackId: "mysql",
      colorId: "amber",
      description: "",
      updatedAt: 1,
      elements: [],
      database: { engine: "mysql", host: "db1", port: 0, database: "", username: "root", schema: "sales", ssl: { mode: "disable", files: {}, trustServerCertificate: false, hostNameInCertificate: "", serverDn: "" } },
    };
    const extMysqlDup: Project = {
      id: "ext_my",
      name: "Orders 2",
      kind: "database",
      stackId: "mariadb",
      colorId: "amber",
      description: "",
      updatedAt: 1,
      elements: [],
    };

    const backend: Project = {
      id: "be-1",
      name: "Backend",
      kind: "backend",
      stackId: "nodejs",
      colorId: "amber",
      description: "",
      updatedAt: 1,
      database: { engine: "postgres", host: "pg.local", port: 5432, database: "app", username: "pg", schema: "core", ssl: { mode: "disable", files: {}, trustServerCertificate: false, hostNameInCertificate: "", serverDn: "" } },
      redis: { enabled: true, host: " ", port: 6380 },
      imports: [
        { projectId: "", entityId: "e0" },
        { projectId: "ext-sq", entityId: "e1" },
        { projectId: "ext-sq", entityId: "e2" },
        { projectId: "fe", entityId: "e3" },
        { projectId: "ext-my", entityId: "e4" },
        { projectId: "ext_my", entityId: "e5" },
      ],
      elements: [{ id: "w1", kind: "workflow", name: "WF" } as never],
    };

    const groups = deriveInfraEnvGroups(backend, [extSqlite, extMysql1, extMysqlDup, fe]);
    expect(groups.map((g) => g.kind)).toEqual(["Server", "Internal DB", "External DB", "External DB", "External DB", "External Cache"]);
    expect(groups[1].vars.some((v) => v.key === "DB_SCHEMA" && v.value === "core")).toBe(true);
    expect(groups[4].vars.some((v) => v.key === "DB_EXT_MY_2_ENGINE")).toBe(true);

    const flat = deriveInfraEnvVars({ id: "be-2", kind: "fullstack", name: "FS", stackId: "nodejs", colorId: "amber", description: "", updatedAt: 1, elements: [] });
    expect(flat.some((v) => v.key === "DB_ENGINE" && v.value === "sqlite")).toBe(true);
  });
});
