import { connectorFailureMessage, parseConnectors, type Connector } from "@/domain/connectors";
import { apiProblemMessage, readApiProblem } from "@/adapters/dependencies-api";

export type ConnectorsResult = { ok: true; items: Connector[] } | { ok: false; message: string };
export type ConnectorResult = { ok: true; item: Connector } | { ok: false; message: string };
export type ConnectorsInventoryResult =
  | { ok: true; items: Connector[] }
  | { ok: false; message: string; code?: string; remediation?: string; retryable?: boolean };

const JSON_HEADERS = { "Content-Type": "application/json" };

async function connectorProblemMessage(response: Response): Promise<string> {
  const problem = await readApiProblem(response);
  if (problem.message === "The dependency request failed.") {
    return connectorFailureMessage(response.status);
  }
  return apiProblemMessage(problem);
}

export async function fetchConnectors(): Promise<ConnectorsResult> {
  try {
    const response = await fetch("/api/v1/connectors", { cache: "no-store" });
    if (!response.ok) return { ok: false, message: await connectorProblemMessage(response) };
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
    if (!response.ok) return { ok: false, message: await connectorProblemMessage(response) };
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

/** Inventory read for Workspace Settings with optional explicit bounded recheck. */
export async function fetchConnectorsInventory(
  signal?: AbortSignal,
  recheck = false,
): Promise<ConnectorsInventoryResult> {
  try {
    const response = await fetch(`/api/v1/connectors${recheck ? "?recheck=1" : ""}`, {
      cache: "no-store",
      signal,
    });
    if (!response.ok) {
      const problem = await readApiProblem(response);
      return { ok: false, message: apiProblemMessage(problem), code: problem.code, remediation: problem.remediation, retryable: problem.retryable };
    }
    return { ok: true, items: parseConnectors(await response.json()) };
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") return { ok: false, message: "Request canceled.", code: "aborted" };
    return { ok: false, message: connectorFailureMessage(0), code: "network_error", retryable: true };
  }
}

/** Compatibility skip endpoint shared with legacy callers; no UI installer mutates directly outside Settings. */
export async function skipConnectorUpdate(engine: string): Promise<ConnectorResult> {
  return change(engine, "skip");
}
