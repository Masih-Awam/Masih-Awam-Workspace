import { validateConnection, engineOf, type ConnectionTester } from "@/domain/database";
import { SLOT_LABELS, isEncrypted, slotsToReselect } from "@/domain/database-ssl";

/**
 * Stand-in used until the backend exists. It only checks that the settings are
 * well formed and says so; it never claims a real connection was made.
 */
export const testConnection: ConnectionTester = async (connection) => {
  await new Promise((resolve) => setTimeout(resolve, 400));
  if (Object.keys(validateConnection(connection)).length > 0) {
    return { ok: false, simulated: true, message: "Fix the highlighted fields before testing." };
  }
  if (engineOf(connection.engine).server && isEncrypted(connection.engine, connection.ssl)) {
    const missing = slotsToReselect(connection.ssl);
    if (missing.length > 0) {
      const names = missing.map((slot) => SLOT_LABELS[slot].toLowerCase()).join(" and ");
      return {
        ok: false,
        simulated: true,
        message: `Select the ${names} again to test it. Private keys and wallets are not saved.`,
      };
    }
  }
  return {
    ok: true,
    simulated: true,
    message: "Settings look valid. Preview mode: no real connection was attempted.",
  };
};
