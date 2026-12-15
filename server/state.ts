import { createHash } from "node:crypto";
import type { Project } from "../apps/src/domain/project.ts";
import { seedProjects } from "../apps/src/domain/seed.ts";
import type { Connector } from "../apps/src/domain/connectors.ts";
import type { ToolchainItem, CodegenArtifact } from "../apps/src/adapters/codegen-api.ts";
import type { ConnectionInfo } from "../apps/src/domain/data.ts";
import type { MigrationEntry } from "../apps/src/domain/migrations.ts";
import type { QueryHistoryEntry } from "../apps/src/domain/sql-query.ts";
import type { RuntimeStatus } from "../apps/src/adapters/runtime-api.ts";
import type { LibraryDocument } from "../apps/src/domain/documents.ts";
import type { RetainedCandidate } from "../apps/src/adapters/assistant-candidates-api.ts";
import type { StageEvent } from "../apps/src/store/assistant-trace-events.ts";

export interface StoredAsset {
  projectId: string;
  storageKey: string;
  fileName: string;
  mimeType: string;
  size: number;
  data: Buffer;
}

export interface UploadSession {
  id: string;
  projectId: string;
  fileName: string;
  mimeType: string;
  size: number;
  chunks: Map<number, Buffer>;
  receivedBytes: number;
}

export type TableRowRecord = Record<string, string | null>;

class WorkspaceState {
  readonly projects = new Map<string, Project>();
  readonly connections = new Map<string, ConnectionInfo>();
  readonly migrations = new Map<string, MigrationEntry[]>();
  readonly publishedSignatures = new Map<string, string>();
  readonly tableRows = new Map<string, Map<string, TableRowRecord[]>>();
  readonly queryHistory = new Map<string, QueryHistoryEntry[]>();
  readonly assets = new Map<string, StoredAsset>();
  readonly uploadSessions = new Map<string, UploadSession>();
  readonly codegens = new Map<string, CodegenArtifact>();
  readonly runtimes = new Map<string, RuntimeStatus>();
  readonly documents = new Map<string, LibraryDocument>();
  readonly candidates = new Map<string, RetainedCandidate>();
  readonly traceEvents = new Map<string, StageEvent[]>();

  readonly connectors: Connector[] = [
    { engine: "sqlite", name: "SQLite", driver: "sqlite3", bundled: "3.46.0", installed: "3.46.0", update: false, skipped: false },
    { engine: "postgres", name: "PostgreSQL", driver: "pg", bundled: "16.4", installed: "16.4", update: false, skipped: false },
    { engine: "mysql", name: "MySQL", driver: "mysql2", bundled: "8.4", installed: "8.4", update: false, skipped: false },
    { engine: "mariadb", name: "MariaDB", driver: "mariadb", bundled: "11.4", installed: "11.4", update: false, skipped: false },
  ];

  readonly toolchains: ToolchainItem[] = [
    {
      stack: "nodejs",
      name: "Node.js 22 (TypeScript)",
      bundled: process.version.replace(/^v/, ""),
      installed: process.version.replace(/^v/, ""),
      tools: ["node", "npm", "tsc", "vitest"],
    },
    {
      stack: "video",
      name: "Remotion & Chromium Video Renderer",
      bundled: "4.0",
      tools: ["remotion", "chromium", "ffmpeg", "playwright"],
    },
  ];

  constructor() {
    for (const project of seedProjects()) {
      this.projects.set(project.id, project);
      if (project.database) {
        this.connections.set(project.id, {
          engine: project.database.engine,
          host: project.database.host ?? "",
          port: project.database.port ?? 0,
          database: project.database.database,
          username: project.database.username ?? "",
          schema: project.database.schema ?? "public",
          hasPassword: true,
        });
      }
      this.seedRowsForProject(project);
    }
  }

  seedRowsForProject(project: Project): void {
    const projectTables = this.tableRows.get(project.id) ?? new Map<string, TableRowRecord[]>();
    for (const element of project.elements) {
      if (element.kind !== "entity") continue;
      const key = element.name.toLowerCase();
      if (projectTables.has(key)) continue;
      const rows: TableRowRecord[] = [];
      for (const rec of element.records ?? []) {
        const row: TableRowRecord = { Id: rec.id, Name: rec.name };
        for (const [k, v] of Object.entries(rec.values ?? {})) {
          row[k] = v;
        }
        rows.push(row);
      }
      projectTables.set(key, rows);
    }
    this.tableRows.set(project.id, projectTables);
  }

  projectRevision(project: Project): string {
    return createHash("sha256").update(JSON.stringify(project)).digest("hex").slice(0, 16);
  }

  assetKey(projectId: string, storageKey: string): string {
    return `${projectId}:${storageKey}`;
  }
}

export const state = new WorkspaceState();
