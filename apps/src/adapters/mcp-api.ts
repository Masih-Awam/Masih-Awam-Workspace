export interface McpTokenState {
  active: boolean;
  id?: string;
  token?: string;
  createdAt?: string;
  expiresAt?: string;
  ttlSeconds?: number;
}

export async function ensureMcpToken(): Promise<McpTokenState> {
  const res = await fetch("/api/v1/mcp/token", {
    method: "POST",
    credentials: "include",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
  if (!res.ok) {
    throw new Error(`Failed to load MCP Bearer token (${res.status})`);
  }
  return (await res.json()) as McpTokenState;
}

export async function revokeMcpToken(): Promise<void> {
  const res = await fetch("/api/v1/mcp/token/revoke", {
    method: "POST",
    credentials: "include",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
  if (!res.ok) {
    throw new Error(`Failed to revoke MCP Bearer token (${res.status})`);
  }
}
