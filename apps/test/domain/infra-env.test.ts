import { describe, expect, it } from "vitest";
import { defaultSsl } from "@/domain/database-ssl";
import { deriveInfraEnvGroups, envPrefixFromName } from "@/domain/infra-env";
import type { Project } from "@/domain/project";

describe("deriveInfraEnvGroups", () => {
  const sharedPostgres: Project = {
    id: "shared-postgres",
    name: "Shared PostgreSQL",
    description: "",
    kind: "database",
    stackId: "postgres",
    colorId: "blue",
    database: {
      engine: "postgres",
      host: "100.89.159.121",
      port: 5432,
      database: "erp_hr",
      username: "erp_hr",
      schema: "public",
      ssl: defaultSsl("postgres"),
    },
    updatedAt: 0,
    elements: [],
  };

  const analyticsMysql: Project = {
    id: "analytics-mysql",
    name: "Analytics MySQL",
    description: "",
    kind: "database",
    stackId: "mysql",
    colorId: "amber",
    database: {
      engine: "mysql",
      host: "10.0.0.5",
      port: 3306,
      database: "analytics",
      username: "analyst",
      ssl: defaultSsl("mysql"),
    },
    updatedAt: 0,
    elements: [],
  };

  const backendWith3PlusConnectors: Project = {
    id: "erp-hr-backend",
    name: "ERP HR Backend",
    description: "",
    kind: "backend",
    stackId: "nodejs",
    frameworkId: "express",
    colorId: "blue",
    redis: { enabled: true, host: "redis", port: 6379 },
    imports: [
      { projectId: "shared-postgres", entityId: "ent-1" },
      { projectId: "shared-postgres", entityId: "ent-2" },
      { projectId: "analytics-mysql", entityId: "ent-3" },
    ],
    updatedAt: 0,
    elements: [],
  };

  it("derives Internal SQLite, N External DBs, and External Redis 1:1 with codegen", () => {
    expect(envPrefixFromName("shared-postgres")).toBe("SHARED_POSTGRES");

    const groups = deriveInfraEnvGroups(backendWith3PlusConnectors, [sharedPostgres, analyticsMysql]);
    expect(groups.map((g) => g.kind)).toEqual(["Server", "Internal DB", "External DB", "External DB", "External Cache"]);

    const allVars = Object.fromEntries(groups.flatMap((g) => g.vars.map((v) => [v.key, v])));

    // Internal SQLite
    expect(allVars.DB_ENGINE?.value).toBe("sqlite");
    expect(allVars.DB_FILE?.value).toBe("data/app.db");
    expect(allVars.DATABASE_URL?.value).toBe("file:data/app.db");

    // External Postgres
    expect(allVars.DB_SHARED_POSTGRES_ENGINE?.value).toBe("postgres");
    expect(allVars.DB_SHARED_POSTGRES_URL?.value).toBe("postgresql://erp_hr:<password>@100.89.159.121:5432/erp_hr");
    expect(allVars.DB_SHARED_POSTGRES_URL?.masked).toBe(true);

    // External MySQL
    expect(allVars.DB_ANALYTICS_MYSQL_ENGINE?.value).toBe("mysql");
    expect(allVars.DB_ANALYTICS_MYSQL_URL?.value).toBe("mysql://analyst:<password>@10.0.0.5:3306/analytics");

    // External Redis
    expect(allVars.REDIS_URL?.value).toBe("redis://redis:6379");
  });

  it("returns empty array for frontend projects", () => {
    expect(deriveInfraEnvGroups({ ...backendWith3PlusConnectors, kind: "frontend" }, [sharedPostgres])).toEqual([]);
  });
});
