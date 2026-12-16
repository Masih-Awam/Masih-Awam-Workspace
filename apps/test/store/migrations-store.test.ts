import { beforeEach, describe, expect, it, vi } from "vitest";
import type { MigrationEntry } from "@/domain/migrations";
import type { Project } from "@/domain/project";

const mocks = vi.hoisted(() => ({
  fetchMigrations: vi.fn(),
  publishProjectApi: vi.fn(),
  databaseSchemaSignature: vi.fn(() => "sig-1"),
}));

vi.mock("@/adapters/migrations-api", () => ({
  fetchMigrations: mocks.fetchMigrations,
  publishProjectApi: mocks.publishProjectApi,
}));

vi.mock("@/domain/publish-state", () => ({
  databaseSchemaSignature: mocks.databaseSchemaSignature,
}));

import { useMigrationsStore } from "@/store/migrations-store";

function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

const projectWithDb = {
  id: "p1",
  name: "App",
  kind: "backend",
  stackId: "nodejs",
  database: { engine: "postgres" },
} as unknown as Project;

describe("useMigrationsStore", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useMigrationsStore.getState().reset();
  });

  it("loads migrations and ignores stale responses", async () => {
    const entry = { version: 1, name: "init" } as unknown as MigrationEntry;
    const d1 = deferred<{ ok: true; items: MigrationEntry[] }>();
    const d2 = deferred<{ ok: false; message: string }>();

    mocks.fetchMigrations.mockReturnValueOnce(d1.promise);
    const p1 = useMigrationsStore.getState().load("p1");
    mocks.fetchMigrations.mockReturnValueOnce(d2.promise);
    const p2 = useMigrationsStore.getState().load("p2");

    d2.resolve({ ok: false, message: "db down" });
    await p2;
    d1.resolve({ ok: true, items: [entry] });
    await p1;

    expect(useMigrationsStore.getState().projectId).toBe("p2");
    expect(useMigrationsStore.getState().error).toBe("db down");

    mocks.fetchMigrations.mockResolvedValueOnce({ ok: true, items: [entry] });
    await useMigrationsStore.getState().load("p1");
    expect(useMigrationsStore.getState().items).toEqual([entry]);
    expect(useMigrationsStore.getState().error).toBeNull();
  });

  it("checks publish status across no-db, ready, error, fallback message, and superseded branches", async () => {
    const noDb = { id: "p0", name: "UI" } as unknown as Project;
    expect(await useMigrationsStore.getState().checkPublishStatus(noDb)).toEqual({ ok: true });

    // Ready with executable statements
    mocks.publishProjectApi.mockResolvedValueOnce({
      ok: true,
      outcome: {
        ok: true,
        hasChanges: true,
        statements: [
          { sql: "", action: "create" },
          { sql: "SELECT 1", action: "skip" },
          { sql: "CREATE TABLE t (id int)", action: "create" },
        ],
      },
    });
    expect(await useMigrationsStore.getState().checkPublishStatus(projectWithDb)).toEqual({ ok: true });
    expect(useMigrationsStore.getState().publishCheck.serverChangeCount).toBe(1);

    // Ready with hasChanges=true but 0 executable statements
    mocks.publishProjectApi.mockResolvedValueOnce({
      ok: true,
      outcome: { ok: true, hasChanges: true, statements: [] },
    });
    await useMigrationsStore.getState().checkPublishStatus(projectWithDb, projectWithDb);
    expect(useMigrationsStore.getState().publishCheck.serverChangeCount).toBe(1);

    // Ready with hasChanges=false
    mocks.publishProjectApi.mockResolvedValueOnce({
      ok: true,
      outcome: { ok: true, hasChanges: false, statements: [] },
    });
    await useMigrationsStore.getState().checkPublishStatus(projectWithDb);
    expect(useMigrationsStore.getState().publishCheck.serverChangeCount).toBe(0);

    // Error from API (!res.ok) and outcome (!res.outcome.ok) with fallback message
    mocks.publishProjectApi.mockResolvedValueOnce({ ok: false, message: "net err" });
    expect(await useMigrationsStore.getState().checkPublishStatus(projectWithDb)).toEqual({
      ok: false,
      message: "net err",
    });

    mocks.publishProjectApi.mockResolvedValueOnce({ ok: true, outcome: { ok: false, message: "" } });
    const fallbackRes = await useMigrationsStore.getState().checkPublishStatus(projectWithDb);
    expect(fallbackRes.ok).toBe(false);

    // Superseded by syncPublishPreview / markPublished
    const pending = deferred<{ ok: true; outcome: { ok: boolean; hasChanges: boolean; statements: [] } }>();
    mocks.publishProjectApi.mockReturnValueOnce(pending.promise);
    const checkPromise = useMigrationsStore.getState().checkPublishStatus(projectWithDb);
    useMigrationsStore.getState().markPublished("p1", "sig-2");
    pending.resolve({ ok: true, outcome: { ok: true, hasChanges: false, statements: [] } });
    expect(await checkPromise).toEqual({ ok: false, message: "Connection check was superseded." });
  });

  it("handles syncPublishPreview and markSimulatedPublished", () => {
    useMigrationsStore.getState().syncPublishPreview(
      "p1",
      { ok: true, hasChanges: true, statements: [{ sql: "ALTER TABLE a", action: "alter" }] } as never,
      "sig-3",
    );
    expect(useMigrationsStore.getState().publishCheck.status).toBe("ready");

    useMigrationsStore.getState().syncPublishPreview(
      "p1",
      { ok: false, message: "" } as never,
      "sig-4",
    );
    expect(useMigrationsStore.getState().publishCheck.status).toBe("error");
    expect(useMigrationsStore.getState().publishCheck.errorMessage).toContain("Cannot reach");

    useMigrationsStore.getState().syncPublishPreview(
      "p1",
      { ok: false, message: "custom err" } as never,
      "sig-5",
    );
    expect(useMigrationsStore.getState().publishCheck.errorMessage).toBe("custom err");

    useMigrationsStore.getState().markSimulatedPublished("p1", "sig-sim");
    expect(useMigrationsStore.getState().simulatedPublished.p1).toBe("sig-sim");
  });
});
