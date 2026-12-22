import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchMigrations, publishProjectApi, rollbackMigrationApi } from "@/adapters/migrations-api";

describe("migrations-api", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("fetchMigrations handles success, HTTP errors, malformed JSON, and network failure", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: true, json: async () => [] }));
    expect(await fetchMigrations("p1")).toEqual({ ok: true, items: [] });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 500,
        json: async () => ({ error: "db_error" }),
      }),
    );
    expect((await fetchMigrations("p1")).ok).toBe(false);

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 500,
        json: async () => {
          throw new Error("bad");
        },
      }),
    );
    expect((await fetchMigrations("p1")).ok).toBe(false);

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect((await fetchMigrations("p1")).ok).toBe(false);
  });

  it("publishProjectApi handles success, mapped codes, fallback error, and network failure", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: true,
        json: async () => ({ ok: true, hasChanges: false, statements: [] }),
      }),
    );
    expect((await publishProjectApi("p1", { dryRun: true, confirmDestructive: false })).ok).toBe(true);

    for (const [code, msg] of [
      ["no_connection", "Save the project's database connection first before publishing."],
      ["not_installed", "Install the database connector first before publishing."],
      ["confirmation_required", "Confirm destructive schema changes before publishing."],
      ["plan_fingerprint_required", "Preview the migration plan before publishing."],
      ["plan_changed", "The migration plan changed since preview. Re-open Publish to review the updated plan."],
    ]) {
      vi.stubGlobal(
        "fetch",
        vi.fn().mockResolvedValueOnce({
          ok: false,
          status: 400,
          json: async () => ({ error: code }),
        }),
      );
      expect(await publishProjectApi("p1", { dryRun: false, confirmDestructive: false })).toEqual({
        ok: false,
        message: msg,
      });
    }

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 502,
        json: async () => ({}),
      }),
    );
    expect((await publishProjectApi("p1", { dryRun: false, confirmDestructive: true })).ok).toBe(false);

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect((await publishProjectApi("p1", { dryRun: true, confirmDestructive: false })).ok).toBe(false);
  });

  it("rollbackMigrationApi handles success, mapped codes, fallback error, and network failure", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: true,
        json: async () => ({ ok: true, statements: [] }),
      }),
    );
    expect((await rollbackMigrationApi("p1", "m1", { dryRun: true, restoreModel: false })).ok).toBe(true);

    for (const [code, msg] of [
      ["not_applied", "Only an applied migration can be rolled back."],
      ["no_rollback_sql", "This migration has no rollback SQL."],
    ]) {
      vi.stubGlobal(
        "fetch",
        vi.fn().mockResolvedValueOnce({
          ok: false,
          status: 400,
          json: async () => ({ error: code }),
        }),
      );
      expect(await rollbackMigrationApi("p1", "m1", { dryRun: false, restoreModel: false })).toEqual({
        ok: false,
        message: msg,
      });
    }

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 500,
        json: async () => ({ error: "boom" }),
      }),
    );
    expect((await rollbackMigrationApi("p1", "m1", { dryRun: false, restoreModel: true })).ok).toBe(false);

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect((await rollbackMigrationApi("p1", "m1", { dryRun: true, restoreModel: false })).ok).toBe(false);
  });
});
