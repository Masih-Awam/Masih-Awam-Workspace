# Production Deployment & Recovery

Single-instance deployment guide for Masih Awam Workspace. Deep security/verification contracts and evidence live in [Production Readiness Evidence](agent-references/production-readiness-evidence.md).

![Single-instance production deployment with HTTPS reverse proxy, loopback Workspace binary, local state, and outbound Nexus pairing](assets/diagrams/production-deployment.svg)

## Supported Topology

| Mode | Public origin | Notes |
| --- | --- | --- |
| Local CLI / desktop | `http://localhost:<port>` or `http://127.0.0.1:<port>` | Loopback only; no reverse proxy required |
| Custom public deployment | `ISSUER=https://workspace.example.com` behind TLS reverse proxy | One Workspace replica; non-loopback plain HTTP fails closed |
| Unsupported | Multiple replicas / shared session store | Single-instance SQLite/state and in-memory pairing/session registry |

- Bind the app to loopback (`BIND_HOST=127.0.0.1`) and terminate TLS at a reverse proxy you control.
- Set `ISSUER` to the canonical public HTTPS origin. `Forwarded`/`X-Forwarded-*` headers are ignored unless the direct peer is listed in `TRUSTED_PROXIES` (proxy IP/CIDR); configure only your reverse proxy.
- Allow outbound HTTPS to `https://masihawam.com` for Nexus device pairing. GitHub/OSV egress is needed only for those features.
- Keep proxy request/upload limits at least as large as Workspace's handler limits, disable response buffering for `/api/v1/projects/*/events`, `/api/v1/catalog/events`, and `/api/v1/projects/*/ide/jobs/*/stream`, and preserve `Host`/cookies for the canonical origin.
- Use `SESSION_SECRET` (32-byte hex/base64) in production; malformed values fail startup, while an unset secret falls back to an ephemeral key and invalidates sealed cookies on restart. Pairing/provider registries are in memory: restart invalidates sessions and pending pairing, so users re-pair while users, projects, and GitHub credentials remain stored.
- Restrict connector/toolchain installation to `INSTANCE_ADMINS` (defaults to `ADMIN_EMAIL`). Instance-global mutations fail closed for other users.
- Run native Windows sandbox provisioning (`mawam sandbox-setup`) only on supported Windows hosts; see [Native Windows Sandbox](windows-native-sandbox.md).

## Health & Operations

- `GET /healthz` is the liveness/readiness check used by the CLI; it returns `ok` without diagnostic secrets.
- Logs go to stderr / `mawam logs`; avoid logging request bodies or credentials. Use `mawam status` and `mawam doctor --json` for local diagnostics.
- Stop cleanly with `mawam stop` before filesystem backups (`mawam restart` uses the same lifecycle).

## Backup, Restore & Upgrade

### SQLite (default) or external database

1. **Quiesce:** run `mawam stop` and confirm the process exited. Never copy a live SQLite database plus WAL/SHM files inconsistently. List effective paths with `mawam status` (XDG/`MAWAM_HOME` data, state, config; `PROJECTS_DIR`; `PROJECT_DB_DIR`; `SANDBOX_STATE_DIR`; `SANDBOX_TOOLCHAINS_DIR`).
2. **Backup:** for the default SQLite store, archive the complete state tree in one operation after stop — `data/` (including `masihawam.db`, canonical project source, published generations/receipts, `workspace-projects/`, `project-dbs/`), `state/` (encrypted sandbox connection store/key, desktop pairing/runtime metadata, sandbox connector/toolchain state), and `config/` under `MAWAM_HOME` or the XDG paths reported by `mawam status`. Include `PROJECTS_DIR`, `PROJECT_DB_DIR`, `SANDBOX_STATE_DIR`, and `SANDBOX_TOOLCHAINS_DIR` when overridden. Keep permissions restricted (`0700` directories / `0600` files) and store a copy off-host if needed. For PostgreSQL/MySQL/MariaDB, use that database's native consistent dump/backup and separately copy `PROJECTS_DIR`, application DB, sandbox connection encryption keys, and configured secret/key material. External toolchain downloads and caches are regenerable; pairing/sessions and logs are ephemeral.
3. **Upgrade:** keep the previous binary and a pre-upgrade backup. Install the new binary, start it once against the restored/copied state, and verify `GET /healthz`, sign-in, project list/content, and existing encrypted GitHub connections. Database migrations are additive/idempotent (`AutoMigrate`); never delete data to force migration. Pairing/session state is intentionally re-created (re-pair) after restart.
4. **Rollback/failure recovery:** if startup or verification fails, stop the new process, restore the pre-upgrade state snapshot and the compatible previous binary, start it, and verify health and projects. Do not assume binary downgrade across irreversible future schema changes; keep the pre-upgrade snapshot until verified. Legacy ownerless projects fail closed after upgrade; adopt them explicitly with `mawam adopt-unowned-projects --owner <user-id>` after verifying the owner.

Focused tests cover quiescent SQLite copy/restore, idempotent migration, legacy row preservation, owner/project/GitHub/MCP state retention in [`backend/internal/store/backup_restore_test.go`](../backend/internal/store/backup_restore_test.go).

## Limits & Honest Notes

- Single replica only; no Redis/Kubernetes/distributed session infrastructure.
- Live Nexus provider smoke requires an authorized test environment/account; see [Production Readiness Evidence](agent-references/production-readiness-evidence.md) for the executed vs blocked matrix.
- Security reporting status is documented in [SECURITY.md](../SECURITY.md).
