import {
  validateConnection,
  engineOf,
  testFailureMessage,
  testPayload,
  type ConnectionResult,
  type ConnectionTester,
} from "@/domain/database";
import { SLOT_LABELS, isEncrypted, slotsToReselect } from "@/domain/database-ssl";

/**
 * Asks the backend to open the connection. The backend, not the browser, dials the database, so it can use the
 * shared Docker network and only reaches servers the administrator allowed.
 */
export const testConnection: ConnectionTester = async (connection, password, projectId) => {
  const engine = engineOf(connection.engine);
  if (!engine.available) return { ok: false, message: `${engine.label} support is coming soon.` };
  if (Object.keys(validateConnection(connection)).length > 0) {
    return { ok: false, message: "Fix the highlighted fields before testing." };
  }
  if (engine.server && isEncrypted(connection.engine, connection.ssl)) {
    const missing = slotsToReselect(connection.ssl);
    if (missing.length > 0) {
      const names = missing.map((slot) => SLOT_LABELS[slot].toLowerCase()).join(" and ");
      return { ok: false, message: `Select the ${names} again to test it. Private keys and wallets are not saved.` };
    }
  }
  try {
    const response = await fetch("/api/v1/db/test", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(testPayload(connection, password, projectId)),
    });
    if (!response.ok) return { ok: false, message: testFailureMessage(response.status) };
    const result = (await response.json()) as Partial<ConnectionResult>;
    const schemas = Array.isArray(result.schemas) ? result.schemas.filter((name) => typeof name === "string") : undefined;
    return {
      ok: result.ok === true,
      message: typeof result.message === "string" ? result.message : "No answer from the backend.",
      ...(result.ok === true && schemas ? { schemas } : {}),
    };
  } catch {
    return { ok: false, message: testFailureMessage(0) };
  }
};
