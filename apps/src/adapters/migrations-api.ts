import {
  parseMigrations,
  parsePublishOutcome,
  parseRollbackOutcome,
  type MigrationEntry,
  type PublishOutcome,
  type RollbackOutcome,
} from "@/domain/migrations";
import { projectFailureMessage } from "@/domain/projects-api";

export type MigrationsResult = { ok: true; items: MigrationEntry[] } | { ok: false; message: string };
export type PublishCallResult = { ok: true; outcome: PublishOutcome } | { ok: false; message: string };
export type RollbackCallResult = { ok: true; outcome: RollbackOutcome } | { ok: false; message: string };

const JSON_HEADERS = { "Content-Type": "application/json" };

async function readErrorCode(response: Response): Promise<string> {
  try {
    return ((await response.json()) as { error?: string }).error ?? "";
  } catch {
    return "";
  }
}

export async function fetchMigrations(projectId: string): Promise<MigrationsResult> {
  try {
    const response = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/migrations`, { cache: "no-store" });
    if (!response.ok) return { ok: false, message: projectFailureMessage(response.status, await readErrorCode(response)) };
    return { ok: true, items: parseMigrations(await response.json()) };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}

export async function publishProjectApi(
  projectId: string,
  options: { dryRun: boolean; confirmDestructive: boolean; planFingerprint?: string },
): Promise<PublishCallResult> {
  try {
    const response = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/publish`, {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify(options),
    });
    if (!response.ok) {
      const code = await readErrorCode(response);
      if (code === "no_connection") {
        return { ok: false, message: "Save the project's database connection first before publishing." };
      }
      if (code === "not_installed") {
        return { ok: false, message: "Install the database connector first before publishing." };
      }
      if (code === "confirmation_required") {
        return { ok: false, message: "Confirm destructive schema changes before publishing." };
      }
      if (code === "plan_fingerprint_required") {
        return { ok: false, message: "Preview the migration plan before publishing." };
      }
      if (code === "plan_changed") {
        return { ok: false, message: "The migration plan changed since preview. Re-open Publish to review the updated plan." };
      }
      return { ok: false, message: projectFailureMessage(response.status, code) };
    }
    return { ok: true, outcome: parsePublishOutcome(await response.json()) };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}

export async function rollbackMigrationApi(
  projectId: string,
  migrationId: string,
  options: { dryRun: boolean; restoreModel: boolean },
): Promise<RollbackCallResult> {
  try {
    const response = await fetch(
      `/api/v1/projects/${encodeURIComponent(projectId)}/migrations/${encodeURIComponent(migrationId)}/rollback`,
      {
        method: "POST",
        headers: JSON_HEADERS,
        body: JSON.stringify(options),
      },
    );
    if (!response.ok) {
      const code = await readErrorCode(response);
      if (code === "not_applied") {
        return { ok: false, message: "Only an applied migration can be rolled back." };
      }
      if (code === "no_rollback_sql") {
        return { ok: false, message: "This migration has no rollback SQL." };
      }
      return { ok: false, message: projectFailureMessage(response.status, code) };
    }
    return { ok: true, outcome: parseRollbackOutcome(await response.json()) };
  } catch {
    return { ok: false, message: projectFailureMessage(0) };
  }
}
