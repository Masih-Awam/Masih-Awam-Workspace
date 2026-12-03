import type { Project } from "./project";

export interface InfraEnvVar {
  key: string;
  value: string;
  masked?: boolean;
}

export interface InfraEnvGroup {
  id: string;
  label: string;
  kind: "Server" | "Internal DB" | "External DB" | "External Cache";
  engine?: string;
  vars: InfraEnvVar[];
}

export function envPrefixFromName(raw: string): string {
  const cleaned = raw
    .trim()
    .replaceAll(/[^A-Za-z0-9]+/g, "_")
    .replaceAll(/^_+|_+$/g, "")
    .toUpperCase();
  return cleaned || "EXTERNAL";
}

/**
 * Derives read-only infrastructure environment groups (Server, Internal DB, 1..N External DBs,
 * and External Redis) 1:1 with the Go codegen's `.env`, `.env.example`, and `src/data/variables/env.ts`.
 */
export function deriveInfraEnvGroups(project: Project, allProjects: readonly Project[] = []): InfraEnvGroup[] {
  if (project.kind !== "backend" && project.kind !== "fullstack") {
    return [];
  }

  const groups: InfraEnvGroup[] = [
    {
      id: "server",
      label: "HTTP Server",
      kind: "Server",
      vars: [{ key: "PORT", value: "3000" }],
    },
  ];

  // 1. Internal Database (defaults to SQLite when no explicit external/server DB is configured on the project)
  if (!project.database || project.database.engine === "sqlite") {
    const file = project.database?.database?.trim() || "data/app.db";
    groups.push({
      id: "internal-db",
      label: "Internal Database",
      kind: "Internal DB",
      engine: "sqlite",
      vars: [
        { key: "DB_ENGINE", value: "sqlite" },
        { key: "DB_FILE", value: file },
        { key: "DATABASE_URL", value: `file:${file}` },
      ],
    });
  } else {
    const engine = project.database.engine;
    const host = project.database.host?.trim() || "localhost";
    const port = project.database.port || (engine === "mysql" || engine === "mariadb" ? 3306 : 5432);
    const dbName = project.database.database?.trim() || project.id;
    const user = project.database.username?.trim() || "postgres";
    const schema = project.database.schema?.trim() || "";
    const scheme = engine === "mysql" || engine === "mariadb" ? "mysql" : "postgresql";

    const dbVars: InfraEnvVar[] = [
      { key: "DB_ENGINE", value: engine },
      { key: "DB_HOST", value: host },
      { key: "DB_PORT", value: String(port) },
      { key: "DB_NAME", value: dbName },
      { key: "DB_USER", value: user },
    ];
    if (schema) {
      dbVars.push({ key: "DB_SCHEMA", value: schema });
    }
    dbVars.push({
      key: "DATABASE_URL",
      value: `${scheme}://${user}:<password>@${host}:${port}/${dbName}`,
      masked: true,
    });

    groups.push({
      id: "internal-db",
      label: "Internal Database",
      kind: "Internal DB",
      engine,
      vars: dbVars,
    });
  }

  // 2. External / Imported Databases (1..N)
  const projectsById = new Map(allProjects.map((p) => [p.id, p]));
  const seenExtIds = new Set<string>();
  const prefixCounts = new Map<string, number>();

  for (const imp of project.imports ?? []) {
    if (!imp.projectId || seenExtIds.has(imp.projectId)) {
      continue;
    }
    const extProj = projectsById.get(imp.projectId);
    if (!extProj || extProj.kind !== "database") {
      continue;
    }
    seenExtIds.add(imp.projectId);

    const basePrefix = `DB_${envPrefixFromName(extProj.id || extProj.name)}`;
    const count = (prefixCounts.get(basePrefix) ?? 0) + 1;
    prefixCounts.set(basePrefix, count);
    const prefix = count > 1 ? `${basePrefix}_${count}` : basePrefix;

    const engine = extProj.database?.engine ?? (extProj.stackId as string) ?? "postgres";
    if (engine === "sqlite") {
      const file = extProj.database?.database?.trim() || `data/${extProj.id}.db`;
      groups.push({
        id: `ext-db-${extProj.id}`,
        label: extProj.name || extProj.id,
        kind: "External DB",
        engine: "sqlite",
        vars: [
          { key: `${prefix}_ENGINE`, value: "sqlite" },
          { key: `${prefix}_FILE`, value: file },
          { key: `${prefix}_URL`, value: `file:${file}` },
        ],
      });
    } else {
      const host = extProj.database?.host?.trim() || "localhost";
      const port = extProj.database?.port || (engine === "mysql" || engine === "mariadb" ? 3306 : 5432);
      const dbName = extProj.database?.database?.trim() || extProj.id;
      const user = extProj.database?.username?.trim() || "postgres";
      const schema = extProj.database?.schema?.trim() || "";
      const scheme = engine === "mysql" || engine === "mariadb" ? "mysql" : "postgresql";

      const extVars: InfraEnvVar[] = [
        { key: `${prefix}_ENGINE`, value: engine },
        { key: `${prefix}_HOST`, value: host },
        { key: `${prefix}_PORT`, value: String(port) },
        { key: `${prefix}_NAME`, value: dbName },
        { key: `${prefix}_USER`, value: user },
      ];
      if (schema) {
        extVars.push({ key: `${prefix}_SCHEMA`, value: schema });
      }
      extVars.push({
        key: `${prefix}_URL`,
        value: `${scheme}://${user}:<password>@${host}:${port}/${dbName}`,
        masked: true,
      });

      groups.push({
        id: `ext-db-${extProj.id}`,
        label: extProj.name || extProj.id,
        kind: "External DB",
        engine,
        vars: extVars,
      });
    }
  }

  // 3. External Redis
  const hasWorkflows = project.elements.some((el) => el.kind === "workflow");
  if (project.redis?.enabled || hasWorkflows) {
    const rHost = project.redis?.host?.trim() || "redis";
    const rPort = project.redis?.port || 6379;
    groups.push({
      id: "external-redis",
      label: "Redis",
      kind: "External Cache",
      engine: "redis",
      vars: [
        { key: "REDIS_HOST", value: rHost },
        { key: "REDIS_PORT", value: String(rPort) },
        { key: "REDIS_URL", value: `redis://${rHost}:${rPort}` },
      ],
    });
  }

  return groups;
}

export function deriveInfraEnvVars(
  project: Project,
  allProjects: readonly Project[] = [],
): (InfraEnvVar & { group: string })[] {
  return deriveInfraEnvGroups(project, allProjects).flatMap((g) => g.vars.map((v) => ({ ...v, group: g.label })));
}
