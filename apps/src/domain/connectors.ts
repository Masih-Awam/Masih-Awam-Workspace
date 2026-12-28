/** A database connector as the sandbox reports it. Nothing is installed until someone chooses to. */
export interface Connector {
  engine: string;
  name: string;
  /** The library that really talks to the database (pgx, go-sqlite). The versions below are that library's. */
  driver: string;
  /** The version shipped in the sandbox. */
  bundled: string;
  /** The version installed, missing when the connector is not installed. */
  installed?: string;
  /** The bundled version is newer than the installed one. */
  update: boolean;
  /** The user declined that update; a newer one asks again. */
  skipped: boolean;
  /** Explicit backend capability/version state for Workspace Settings. */
  driverVersion?: string;
  installedVersion?: string;
  targetVersion?: string;
  source?: string;
  healthy?: boolean;
  state?: string;
  installable?: boolean;
  updatable?: boolean;
  repairable?: boolean;
  blockedReason?: string;
  compatibilityNote?: string;
  errorCode?: string;
  healthCheckedAt?: string;
}

/** missing: install it first. update: usable, with a newer version waiting. ready: usable and current. */
type ConnectorState = "missing" | "update" | "ready";

export function connectorState(connector: Connector | undefined): ConnectorState {
  if (!connector?.installed) return "missing";
  return connector.update && !connector.skipped ? "update" : "ready";
}

/** What the engine picker prints under an engine's name. */
export function connectorLabel(connector: Connector | undefined): string {
  switch (connectorState(connector)) {
    case "missing":
      return "Not installed";
    case "update":
      return "Update";
    default:
      return `${connector?.driver ?? ""} ${connector?.installed ?? ""}`.trim();
  }
}

/** Reads the sandbox's list. Anything that is not a well-formed connector is dropped. */
export function parseConnectors(value: unknown): Connector[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((entry): Connector[] => {
    if (typeof entry !== "object" || entry === null) return [];
    const item = entry as Record<string, unknown>;
    if (
      typeof item.engine !== "string" ||
      typeof item.name !== "string" ||
      typeof item.driver !== "string" ||
      typeof item.bundled !== "string"
    )
      return [];
    return [
      {
        engine: item.engine,
        name: item.name,
        driver: item.driver,
        bundled: item.bundled,
        ...(typeof item.installed === "string" && item.installed !== "" ? { installed: item.installed } : {}),
        update: item.update === true,
        skipped: item.skipped === true,
        ...(typeof item.driverVersion === "string" ? { driverVersion: item.driverVersion } : {}),
        ...(typeof item.installedVersion === "string" ? { installedVersion: item.installedVersion } : {}),
        ...(typeof item.targetVersion === "string" ? { targetVersion: item.targetVersion } : {}),
        ...(typeof item.source === "string" ? { source: item.source } : {}),
        ...(typeof item.healthy === "boolean" ? { healthy: item.healthy } : {}),
        ...(typeof item.state === "string" ? { state: item.state } : {}),
        ...(typeof item.installable === "boolean" ? { installable: item.installable } : {}),
        ...(typeof item.updatable === "boolean" ? { updatable: item.updatable } : {}),
        ...(typeof item.repairable === "boolean" ? { repairable: item.repairable } : {}),
        ...(typeof item.blockedReason === "string" ? { blockedReason: item.blockedReason } : {}),
        ...(typeof item.compatibilityNote === "string" ? { compatibilityNote: item.compatibilityNote } : {}),
        ...(typeof item.errorCode === "string" ? { errorCode: item.errorCode } : {}),
        ...(typeof item.healthCheckedAt === "string" ? { healthCheckedAt: item.healthCheckedAt } : {}),
      },
    ];
  });
}

/** What to tell the user when a connector request fails with this status. */
export function connectorFailureMessage(status: number): string {
  if (status === 401) return "Your session has expired. Sign in again.";
  if (status === 503) return "The sandbox is unavailable. Check `mawam doctor` or restart the Workspace CLI server.";
  if (status === 404) return "That connector does not exist.";
  return "Could not reach the backend. Check that it is running.";
}
