# Backend (`mawam`)

One pure-Go binary serving the embedded Studio SPA, REST/OIDC API, SSE live sync, MCP server, and isolated OS sandbox.

![Go backend runtime topology showing the single mawam binary with embedded SPA, REST/OIDC, MCP server, domain engines, OS sandboxd, app DB, and multicall connectors](../docs/assets/diagrams/backend-runtime.svg)

## Entry Points

| Path | Responsibility |
| --- | --- |
| `cmd/mawam/` | CLI, HTTP server, daemon, `stdio` MCP, `_connector` multicall |
| `cmd/mawam-desktop/` | Wails v3.2.0 native shell (separate `go.mod`) |
| `internal/http/` | Fiber routes, Nexus device-pairing BFF, CSRF, SSE, OpenAPI |
| `internal/studio/` | Low-Code IR, validators, auto-layout, OCC |
| `internal/sourcefiles/` | High-Code canonical revisions and diffs |
| `internal/mcpserver/` | Streamable HTTP `/mcp` and `stdio` adapters |
| `internal/sandboxd/` | OS isolation (`bwrap`, Landlock, Seatbelt) and provisioning |
| `internal/projectdeps/` | Dependency graph, evidence, consent-gated OSV audit |

## Quick Start

```bash
# Run from source (after building apps/dist)
go -C backend run ./cmd/mawam serve

# Build standalone binary
go -C backend build -o ../bin/mawam ./cmd/mawam
./bin/mawam doctor

# Targeted test example
cd backend && go test ./internal/mcpserver -run 'TestMCPToolsAndResourcesEndToEnd' -count=1
```

## Sign-In & Config

- Default listen address: `127.0.0.1:8787` (`BIND_HOST`, `PORT`).
- Browser and desktop sign-in use built-in Nexus Device Authorization pairing (official issuer, public client `workspace`, browser-bound `HttpOnly` cookies; no upstream OAuth env overrides or callback).
- Default app database: SQLite WAL under XDG data dir (`MAWAM_HOME` overrides all paths).

See [CLI & Environment](../docs/cli-and-env.md) for all environment variables and [Architecture](../docs/architecture.md) for trust boundaries.
