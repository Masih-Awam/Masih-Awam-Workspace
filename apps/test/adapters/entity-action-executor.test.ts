import { beforeEach, describe, expect, it, vi } from "vitest";
import type { EntityElement } from "@/domain/model";
import type { EntityActionRequest } from "@/domain/run";

const mocks = vi.hoisted(() => ({
  callData: vi.fn(),
}));

vi.mock("@/adapters/data-api", () => ({
  callData: mocks.callData,
}));

import { executeEntityAction } from "@/adapters/entity-action-executor";

const baseEntity = (deleteMode: "hard" | "soft" = "hard", autoNumber = true): EntityElement =>
  ({
    id: "e1",
    type: "entity",
    name: "User",
    deleteMode,
    attributes: [{ id: "a1", name: "Id", dataType: "integer", autoNumber }],
  }) as unknown as EntityElement;

const eaReq = (overrides: Partial<EntityActionRequest>): EntityActionRequest => ({
  targetProjectId: "p1",
  targetProjectName: "App",
  schema: "",
  action: "List",
  table: "Users",
  entity: baseEntity(),
  ...overrides,
});

describe("executeEntityAction", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("handles List and Get/GetForUpdate with soft-delete filtering and failure branches", async () => {
    mocks.callData.mockResolvedValueOnce({
      ok: true,
      value: {
        ok: true,
        data: {
          columns: [
            { name: "Id", type: "int" },
            { name: "Active", type: "boolean" },
            { name: "DeletedAt", type: "text" },
          ],
          rows: [
            ["1", "True", ""],
            ["2", "False", "2026-01-01T00:00:00Z"],
            ["3", undefined as unknown as null, null],
          ],
        },
      },
    });
    const listRes = await executeEntityAction(
      eaReq({ action: "List", entity: baseEntity("soft"), schema: "public", search: "a" }),
    );
    expect(listRes).toMatchObject({ ok: true, count: 2 });

    mocks.callData.mockResolvedValueOnce({ ok: false, message: "conn err" });
    expect(await executeEntityAction(eaReq({ action: "List" }))).toEqual({ ok: false, message: "conn err" });

    mocks.callData.mockResolvedValueOnce({ ok: true, value: { ok: false, message: "" } });
    expect(await executeEntityAction(eaReq({ action: "List" }))).toEqual({
      ok: false,
      message: "The database request failed.",
    });

    expect(await executeEntityAction(eaReq({ action: "Get" }))).toEqual({
      ok: false,
      message: "Get requires a record Id.",
    });

    mocks.callData.mockResolvedValueOnce({ ok: false, message: "fail" });
    expect(await executeEntityAction(eaReq({ action: "Get", id: "1" }))).toEqual({ ok: false, message: "fail" });

    mocks.callData.mockResolvedValueOnce({
      ok: true,
      value: {
        ok: true,
        data: {
          columns: [
            { name: "Id", type: "int" },
            { name: "DeletedAt", type: "text" },
          ],
          rows: [["1", "2026-01-01"], [undefined as unknown as null, null]],
        },
      },
    });
    expect(
      await executeEntityAction(eaReq({ action: "GetForUpdate", id: "1", entity: baseEntity("soft") })),
    ).toMatchObject({ ok: true, found: false, record: null });

    mocks.callData.mockResolvedValueOnce({
      ok: true,
      value: { ok: true, data: { columns: [{ name: "Id", type: "int" }], rows: [["1"]] } },
    });
    expect(await executeEntityAction(eaReq({ action: "Get", id: "1" }))).toMatchObject({
      ok: true,
      found: true,
      record: { Id: "1" },
    });
  });

  it("handles Create, CreateOrUpdate, Update, Delete (soft/hard), Restore, and DeletePermanently", async () => {
    mocks.callData.mockResolvedValueOnce({ ok: true, value: { ok: true, id: "10" } });
    const cRes = await executeEntityAction(
      eaReq({
        action: "Create",
        entity: baseEntity("hard", false),
        values: { Id: "10", Active: true, Disabled: false, Bio: null, Meta: { a: 1 }, Skip: undefined },
      }),
    );
    expect(cRes).toMatchObject({ ok: true, id: "10" });

    mocks.callData.mockResolvedValueOnce({ ok: false, message: "dup" });
    expect(await executeEntityAction(eaReq({ action: "Create" }))).toEqual({ ok: false, message: "dup" });

    mocks.callData.mockResolvedValueOnce({ ok: true, value: { ok: true, id: "" } });
    expect(await executeEntityAction(eaReq({ action: "CreateOrUpdate", id: "5" }))).toMatchObject({ ok: true, id: "5" });

    mocks.callData.mockResolvedValueOnce({ ok: false, message: "upd err" });
    expect(
      await executeEntityAction(eaReq({ action: "CreateOrUpdate", id: "5", values: { Name: "A" } })),
    ).toEqual({ ok: false, message: "upd err" });

    mocks.callData.mockResolvedValueOnce({ ok: true, value: { ok: true, id: "6" } });
    expect(await executeEntityAction(eaReq({ action: "CreateOrUpdate" }))).toMatchObject({ ok: true, id: "6" });

    mocks.callData.mockResolvedValueOnce({ ok: false, message: "ins err" });
    expect(await executeEntityAction(eaReq({ action: "CreateOrUpdate", values: { Name: "B" } }))).toEqual({
      ok: false,
      message: "ins err",
    });

    expect(await executeEntityAction(eaReq({ action: "Update" }))).toEqual({
      ok: false,
      message: "Update requires a record Id.",
    });
    mocks.callData.mockResolvedValueOnce({ ok: false, message: "err" });
    expect(await executeEntityAction(eaReq({ action: "Update", id: "1" }))).toEqual({ ok: false, message: "err" });
    mocks.callData.mockResolvedValueOnce({ ok: true, value: { ok: true, id: "" } });
    expect(await executeEntityAction(eaReq({ action: "Update", id: "1" }))).toMatchObject({ ok: true, id: "1" });

    expect(await executeEntityAction(eaReq({ action: "Delete" }))).toEqual({
      ok: false,
      message: "Delete requires a record Id.",
    });
    mocks.callData.mockResolvedValueOnce({ ok: false, message: "soft err" });
    expect(await executeEntityAction(eaReq({ action: "Delete", id: "1", entity: baseEntity("soft") }))).toEqual({
      ok: false,
      message: "soft err",
    });
    mocks.callData.mockResolvedValueOnce({ ok: true, value: { ok: true, id: "" } });
    expect(
      await executeEntityAction(eaReq({ action: "Delete", id: "1", entity: baseEntity("soft") })),
    ).toMatchObject({ ok: true, id: "1" });
    mocks.callData.mockResolvedValueOnce({ ok: false, message: "hard err" });
    expect(await executeEntityAction(eaReq({ action: "Delete", id: "1" }))).toEqual({
      ok: false,
      message: "hard err",
    });
    mocks.callData.mockResolvedValueOnce({ ok: true, value: { ok: true, id: "" } });
    expect(await executeEntityAction(eaReq({ action: "Delete", id: "1" }))).toMatchObject({ ok: true, id: "1" });

    expect(await executeEntityAction(eaReq({ action: "Restore", entity: baseEntity("soft") }))).toEqual({
      ok: false,
      message: "Restore requires a record Id.",
    });
    mocks.callData.mockResolvedValueOnce({ ok: false, message: "res err" });
    expect(await executeEntityAction(eaReq({ action: "Restore", id: "1", entity: baseEntity("soft") }))).toEqual({
      ok: false,
      message: "res err",
    });
    mocks.callData.mockResolvedValueOnce({ ok: true, value: { ok: true, id: "" } });
    expect(
      await executeEntityAction(eaReq({ action: "Restore", id: "1", entity: baseEntity("soft") })),
    ).toMatchObject({ ok: true, id: "1" });

    expect(await executeEntityAction(eaReq({ action: "DeletePermanently", entity: baseEntity("soft") }))).toEqual({
      ok: false,
      message: "DeletePermanently requires a record Id.",
    });
    mocks.callData.mockResolvedValueOnce({ ok: false, message: "perm err" });
    expect(
      await executeEntityAction(eaReq({ action: "DeletePermanently", id: "1", entity: baseEntity("soft") })),
    ).toEqual({ ok: false, message: "perm err" });
    mocks.callData.mockResolvedValueOnce({ ok: true, value: { ok: true, id: "" } });
    expect(
      await executeEntityAction(eaReq({ action: "DeletePermanently", id: "1", entity: baseEntity("soft") })),
    ).toMatchObject({ ok: true, id: "1" });
    // Create with no Id attribute (autoId defaults true), Id: 0 omitted, and performance undefined fallback
    const noIdAttrEntity = { id: "e2", type: "entity", name: "Item", attributes: [] } as unknown as EntityElement;
    const origPerf = globalThis.performance;
    vi.stubGlobal("performance", undefined);
    mocks.callData.mockResolvedValueOnce({ ok: true, value: { ok: true, id: "99" } });
    expect(
      await executeEntityAction(
        eaReq({ action: "Create", entity: noIdAttrEntity, values: { Id: 0, Title: "X" } }),
      ),
    ).toMatchObject({ ok: true, id: "99" });

    // List with deleteMode="soft" filters deleted rows & Create with undefined values
    mocks.callData.mockResolvedValueOnce({
      ok: true,
      value: {
        ok: true,
        data: {
          columns: [
            { name: "Id", type: "text" },
            { name: "DeletedAt", type: "text" },
          ],
          rows: [
            ["1", null],
            ["2", "2026-01-01"],
          ],
        },
      },
    });
    expect(await executeEntityAction(eaReq({ action: "List", entity: baseEntity("soft") }))).toMatchObject({
      ok: true,
      count: 1,
    });
    // List with hard deleteMode skips soft-delete filter
    mocks.callData.mockResolvedValueOnce({
      ok: true,
      value: { ok: true, data: { columns: [{ name: "Id", type: "text" }], rows: [["1"]] } },
    });
    expect(await executeEntityAction(eaReq({ action: "List", entity: baseEntity("hard") }))).toMatchObject({
      ok: true,
      count: 1,
    });
    mocks.callData.mockResolvedValueOnce({ ok: true, value: { ok: true, id: "5" } });
    expect(await executeEntityAction(eaReq({ action: "Create", values: undefined }))).toMatchObject({
      ok: true,
      id: "5",
      record: { Id: "5" },
    });
    vi.stubGlobal("performance", origPerf);
  });
});
