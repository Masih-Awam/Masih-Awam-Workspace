import { callData } from "./data-api";
import type { TableData } from "@/domain/data";
import type { EntityElement } from "@/domain/model";
import type { EntityActionExecutor, EntityActionRequest, EntityActionResult } from "@/domain/run";

/** Converts tabular DataAnswer rows into plain objects keyed by column name. */
function rowsToObjects(data: TableData): Record<string, unknown>[] {
  return data.rows.map((cells) => {
    const obj: Record<string, unknown> = {};
    data.columns.forEach((col, index) => {
      const cell = cells[index] ?? null;
      if (cell !== null && /bool/i.test(col.type) && (cell === "True" || cell === "False")) {
        obj[col.name] = cell === "True";
      } else {
        obj[col.name] = cell;
      }
    });
    return obj;
  });
}

function isSoftDeleted(row: Record<string, unknown>): boolean {
  return row.DeletedAt !== null && row.DeletedAt !== undefined && row.DeletedAt !== "";
}

/** Converts JS record values into the string-keyed map expected by `/api/v1/projects/:id/data`. */
function toStringValues(values: Record<string, unknown> | undefined, entity: EntityElement, omitId: boolean): Record<string, string> {
  const out: Record<string, string> = {};
  if (!values) return out;
  const idAttr = entity.attributes.find((attr) => attr.name === "Id");
  const autoId = idAttr?.autoNumber ?? true;
  for (const [key, value] of Object.entries(values)) {
    if (value === undefined) continue;
    if (key === "Id" && (omitId || autoId || value === null || value === "" || value === 0)) continue;
    if (value === null) out[key] = "";
    else if (typeof value === "boolean") out[key] = value ? "True" : "False";
    else if (typeof value === "object") out[key] = JSON.stringify(value);
    else out[key] = String(value);
  }
  return out;
}

function failMessage(call: Awaited<ReturnType<typeof callData>>): string {
  if (!call.ok) return call.message;
  return call.value.message || "The database request failed.";
}

/**
 * Executes a Repository Table Action against the target project's saved database connection via the Sandbox
 * (`/api/v1/projects/:id/data`). Credentials never leave the Sandbox.
 */
export const executeEntityAction: EntityActionExecutor = async (req: EntityActionRequest): Promise<EntityActionResult> => {
  const startedAt = typeof performance !== "undefined" ? performance.now() : Date.now();
  const elapsed = () => Math.max(0, Math.round((typeof performance !== "undefined" ? performance.now() : Date.now()) - startedAt));
  const scope = req.schema ? { schema: req.schema } : {};

  switch (req.action) {
    case "List": {
      const call = await callData(req.targetProjectId, {
        action: "list",
        ...scope,
        table: req.table,
        limit: 200,
        ...(req.search ? { search: req.search } : {}),
      });
      if (!call.ok || !call.value.ok) return { ok: false, message: failMessage(call) };
      let rows = rowsToObjects(call.value.data);
      if (req.entity.deleteMode === "soft") rows = rows.filter((row) => !isSoftDeleted(row));
      return { ok: true, rows, count: rows.length, durationMs: elapsed() };
    }

    case "Get":
    case "GetForUpdate": {
      if (!req.id) return { ok: false, message: `${req.action} requires a record Id.` };
      const call = await callData(req.targetProjectId, {
        action: "list",
        ...scope,
        table: req.table,
        search: req.id,
        limit: 200,
      });
      if (!call.ok || !call.value.ok) return { ok: false, message: failMessage(call) };
      const rows = rowsToObjects(call.value.data);
      const match = rows.find((row) => String(row.Id ?? "") === req.id && (req.entity.deleteMode !== "soft" || !isSoftDeleted(row))) ?? null;
      return { ok: true, record: match, found: Boolean(match), durationMs: elapsed() };
    }

    case "Create": {
      const call = await callData(req.targetProjectId, {
        action: "insert",
        ...scope,
        table: req.table,
        values: toStringValues(req.values, req.entity, false),
      });
      if (!call.ok || !call.value.ok) return { ok: false, message: failMessage(call) };
      return { ok: true, id: call.value.id, record: { ...(req.values ?? {}), Id: call.value.id }, durationMs: elapsed() };
    }

    case "CreateOrUpdate": {
      if (req.id && req.id !== "0") {
        const call = await callData(req.targetProjectId, {
          action: "update",
          ...scope,
          table: req.table,
          id: req.id,
          values: toStringValues(req.values, req.entity, true),
        });
        if (!call.ok || !call.value.ok) return { ok: false, message: failMessage(call) };
        const id = call.value.id || req.id;
        return { ok: true, id, record: { ...(req.values ?? {}), Id: id }, durationMs: elapsed() };
      }
      const call = await callData(req.targetProjectId, {
        action: "insert",
        ...scope,
        table: req.table,
        values: toStringValues(req.values, req.entity, false),
      });
      if (!call.ok || !call.value.ok) return { ok: false, message: failMessage(call) };
      return { ok: true, id: call.value.id, record: { ...(req.values ?? {}), Id: call.value.id }, durationMs: elapsed() };
    }

    case "Update": {
      if (!req.id) return { ok: false, message: "Update requires a record Id." };
      const call = await callData(req.targetProjectId, {
        action: "update",
        ...scope,
        table: req.table,
        id: req.id,
        values: toStringValues(req.values, req.entity, true),
      });
      if (!call.ok || !call.value.ok) return { ok: false, message: failMessage(call) };
      return { ok: true, id: call.value.id || req.id, durationMs: elapsed() };
    }

    case "Delete": {
      if (!req.id) return { ok: false, message: "Delete requires a record Id." };
      if (req.entity.deleteMode === "soft") {
        const call = await callData(req.targetProjectId, {
          action: "update",
          ...scope,
          table: req.table,
          id: req.id,
          values: { DeletedAt: new Date().toISOString() },
        });
        if (!call.ok || !call.value.ok) return { ok: false, message: failMessage(call) };
        return { ok: true, id: call.value.id || req.id, durationMs: elapsed() };
      }
      const call = await callData(req.targetProjectId, {
        action: "delete",
        ...scope,
        table: req.table,
        id: req.id,
      });
      if (!call.ok || !call.value.ok) return { ok: false, message: failMessage(call) };
      return { ok: true, id: call.value.id || req.id, durationMs: elapsed() };
    }

    case "Restore": {
      if (!req.id) return { ok: false, message: "Restore requires a record Id." };
      const call = await callData(req.targetProjectId, {
        action: "update",
        ...scope,
        table: req.table,
        id: req.id,
        values: { DeletedAt: "" },
      });
      if (!call.ok || !call.value.ok) return { ok: false, message: failMessage(call) };
      return { ok: true, id: call.value.id || req.id, durationMs: elapsed() };
    }

    case "DeletePermanently": {
      if (!req.id) return { ok: false, message: "DeletePermanently requires a record Id." };
      const call = await callData(req.targetProjectId, {
        action: "delete",
        ...scope,
        table: req.table,
        id: req.id,
      });
      if (!call.ok || !call.value.ok) return { ok: false, message: failMessage(call) };
      return { ok: true, id: call.value.id || req.id, durationMs: elapsed() };
    }
  }
};
