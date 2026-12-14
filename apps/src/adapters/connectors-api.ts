import { connectorFailureMessage, parseConnectors, type Connector } from "@/domain/connectors";

export type ConnectorsResult = { ok: true; items: Connector[] } | { ok: false; message: string };
export type ConnectorResult = { ok: true; item: Connector } | { ok: false; message: string };

const JSON_HEADERS = { "Content-Type": "application/json" };

export async function fetchConnectors(): Promise<ConnectorsResult> {
  try {
    const response = await fetch("/api/v1/connectors", { cache: "no-store" });
    if (!response.ok) return { ok: false, message: connectorFailureMessage(response.status) };
    return { ok: true, items: parseConnectors(await response.json()) };
  } catch {
    return { ok: false, message: connectorFailureMessage(0) };
  }
}

async function change(engine: string, action: "install" | "skip"): Promise<ConnectorResult> {
  try {
    const response = await fetch(`/api/v1/connectors/${encodeURIComponent(engine)}/${action}`, {
      method: "POST",
      headers: JSON_HEADERS,
      body: "{}",
    });
    if (!response.ok) return { ok: false, message: connectorFailureMessage(response.status) };
    const [item] = parseConnectors([await response.json()]);
    return item ? { ok: true, item } : { ok: false, message: connectorFailureMessage(0) };
  } catch {
    return { ok: false, message: connectorFailureMessage(0) };
  }
}

/** Installs the connector, or updates it to the version bundled in the sandbox. */
export const installConnector = (engine: string) => change(engine, "install");

/** Declines the waiting update. */
export const skipConnector = (engine: string) => change(engine, "skip");
