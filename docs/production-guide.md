# Production Deployment & Recovery

Single-instance operations guide for Masih Awam Workspace. Exact authorization, transport, sandbox, receipt and release contracts plus executed evidence live in [Production Readiness Evidence](agent-references/production-readiness-evidence.md).

![Single-instance production deployment with HTTPS reverse proxy, loopback Workspace binary, local state, and outbound Nexus pairing](assets/diagrams/production-deployment.svg)

## Supported Topology

| Mode | Public origin | Notes |
| --- | --- | --- |
| Local CLI / desktop | `http://localhost:<port>` or `http://127.0.0.1:<port>` | Loopback only; no reverse proxy required |
| Custom public deployment | `ISSUER=https://workspace.example.com` behind TLS reverse proxy | One Workspace replica; non-loopback plain HTTP fails closed |
| Unsupported | Multiple replicas / shared session store | Single-instance SQLite/state and in-memory pairing/session registry |

- Bind Workspace to loopback (`BIND_HOST=127.0.0.1`) and terminate TLS at a reverse proxy you control. Set `ISSUER` to the canonical public HTTPS origin.
- `Forwarded`/`X-Forwarded-*` headers are honored only from peers listed in `TRUSTED_PROXIES` (proxy IP/CIDR). Public links, preview bridges, and origin checks use the configured `ISSUER`, never an untrusted Host/forwarded header.
- Allow outbound HTTPS to `https://masihawam.com` for Nexus device pairing. GitHub/OSV egress is needed only for those features.
- Keep proxy request limits at least as large as Workspace handler limits, disable response buffering for `/api/v1/projects/*/events`, `/api/v1/catalog/events`, and `/api/v1/projects/*/ide/jobs/*/stream`, and preserve `Host`/cookies for the canonical origin.
- Set `SESSION_SECRET` (32-byte hex/base64) in production. Malformed values fail startup; an unset secret uses an ephemeral key and invalidates sealed cookies on restart. Pairing and live-session registries are in memory: restart requires re-pairing, while users, projects, and GitHub credentials persist.
- Restrict connector/toolchain installation and dependency-operation start/retry to `INSTANCE_ADMINS` (defaults to `ADMIN_EMAIL`). Instance-global mutations fail closed for other authenticated users.
- Run `mawam sandbox-setup` only on supported Windows hosts; see [Native Windows Sandbox](windows-native-sandbox.md). Preview runtimes enforce bind-port-only egress on Linux with Landlock ABI v4+ and a UDP/raw-socket seccomp filter. macOS capability detection runs a native `sandbox-exec` behavior probe (allocated loopback bind allowed; another port bind and outbound TCP denied); Windows capability is enabled only after native readiness verifies the roleLocal firewall rules and WFP filters (outbound TCP/loopback blocked, host loopback listener allowed). Native AMD64 runtime gates (`TestNativeDarwinRuntimeEgressGate` on the existing macOS Intel runner and `TestNativeWindowsRuntimeEgressGate` on the existing provisioned Windows runner with `MAWAM_NATIVE_SANDBOX_REQUIRED=1`) are wired into the existing manual `ci.yml` build-release matrix and fail rather than skip when required native prerequisites are missing; they run only on owner-authorized manual CI dispatch and have not been executed here; other unsupported drivers fail closed.

## State Layout & Responsibilities

Under `MAWAM_HOME`, or the XDG `data`/`state`/`config` directories when unset, with overrides applied from the environment:

| Location (default under `MAWAM_HOME`) | Contents | Backup |
| --- | --- | --- |
| `data/masihawam.db` (`DB_DSN`) | Application DB: users, sessions, OIDC signing keys (also derive GitHub/MCP seal keys), project metadata, query history, MCP tokens, GitHub encrypted connections | Consistent SQLite snapshot while stopped, or native dump for `DB_DRIVER=postgres/mysql/mariadb` |
| `data/workspace-projects/` (`PROJECTS_DIR`) | Canonical project `model.yaml`/layout, assets, source revisions, published generations, `.execbroker/verify` receipts and **`verify/receipt.key`** | Required; losing `receipt.key` makes existing receipts non-publishable |
| `data/project-dbs/` (`PROJECT_DB_DIR`) | Project SQLite databases under `.mawam-projects/<projectID>/` | Required; quiesce Workspace before copying |
| `state/sandbox/` (`SANDBOX_STATE_DIR`) | `connections.key`, encrypted `connections/<projectID>.enc`, frozen `sqlite-legacy-ownership.enc` inventory, `sqlite-migrations/` recovery journals, `sqlite-migration.lock`, connector state | Required; ownership inventory, journals/lock must be restored with project DBs for crash recovery |
| `<SANDBOX_STATE_DIR>` or `SANDBOX_TOOLCHAINS_DIR` | Downloaded managed toolchains, connectors | Regenerable; exclude from critical backup if space is tight |
| `state/` runtime/PID/locks/logs, `config/` | Daemon metadata and local configuration | Include config; runtime/PID/log files are ephemeral |

External PostgreSQL/MySQL/MariaDB holds application tables only; project SQLite files and sandbox connection keys remain local and must be backed up separately. Exact paths and detected sandbox capabilities are printed by `mawam doctor --json` (`paths`, `sandbox`); `mawam status` shows daemon state, URL, and data directory.

## Health, Readiness & Operations

- `GET /healthz` is the liveness/readiness HTTP probe used by `mawam healthcheck` and the container/proxy check. It returns `ok` without secrets. It does not assert sandbox driver readiness; use `mawam doctor --json` (`strictReady`, `sandbox`) for operator diagnostics.
- Logs go to stderr / `mawam logs`; request bodies and credentials are not logged.
- Stop cleanly with `mawam stop` and confirm the process exited before copying SQLite files. Never copy a live SQLite database plus WAL/SHM piecemeal.
- Sandbox strict mode requires an OS driver (`bwrap`, Landlock, Seatbelt, or native Windows). See `mawam doctor --json` and the evidence matrix for platform status.

## Backup & Restore

1. **Quiesce:** run `mawam stop`; for external databases also stop writes or take a consistent engine snapshot/dump.
2. **Archive:** one operation covering `data/masihawam.db` (and any `-wal`/`-shm` after clean stop), `data/workspace-projects/` including `verify/receipt.key`, `data/project-dbs/` including `.mawam-projects/`, `state/sandbox/connections.key` + `connections/` + `sqlite-legacy-ownership.enc` + `sqlite-migrations/` + `sqlite-migration.lock`, and `config/` — plus any overridden `DB_DSN`, `PROJECTS_DIR`, `PROJECT_DB_DIR`, `SANDBOX_STATE_DIR` roots. Use `0700` directories / `0600` secrets and keep an off-host copy.
3. **Restore:** stop Workspace, replace the complete tree from the backup (including `connections.key`, OIDC keys in the application DB, and `receipt.key`), then start and verify `GET /healthz`, sign-in, project/source/asset access, database connectivity, and MCP token/GitHub connection status.

## Upgrade, Rollback & Legacy Data

1. Keep the previous binary and a pre-upgrade archive made as above.
2. Start the new binary against the copied state once. Schema migration is additive/idempotent; never delete data to force it.
3. Verify projects and revisions, assets, database connectivity, MCP tokens, GitHub connection status, legacy published artifacts, and receipts. Legacy unkeyed receipts remain visible for audit but are marked non-publishable (`publishReady:false`); existing published generations remain accessible. First new verification creates `PROJECTS_DIR/.execbroker/verify/receipt.key`.
4. **SQLite layout migration:** project SQLite files move from the legacy flat path `PROJECT_DB_DIR/<relative>` to `PROJECT_DB_DIR/.mawam-projects/<projectID>/<relative>` on first **execution** access. Preflight (`/db/test`, including an explicit `projectId`) is read-only and never creates directories, writes journals, or moves/claims legacy files; an authorized preflight may inspect the old file read-only. At startup, before the server admits any authenticated connection mutation, encrypted saved connections are frozen once into an authenticated immutable `state/sandbox/sqlite-legacy-ownership.enc` inventory (`source=pre-upgrade-connection-freeze`). Ordinary post-upgrade connection create/edit/delete never changes that inventory. Migration is allowed only when the frozen inventory has **exactly one** owner equal to the requesting project; absent, shared/ambiguous, corrupt, or other-project ownership is denied before any mutation. Absent or ambiguous legacy ownership requires explicit offline operator adoption with Workspace stopped: `mawam adopt-legacy-sqlite --project <id> --database <relative> [--force] [--operator <id>] [--reason <text>]` (lifecycle lock held, existing project and legacy main+sidecars verified, `--force` required to replace a unique/adopted owner, audit metadata recorded, saved connection untouched). The main SQLite file plus `-journal`, `-wal`, and `-shm` state are validated (regular files, no symlinks, no orphans/conflicts), hashed, and recorded in a durable journal under `state/sandbox/sqlite-migrations/` before renames; a cross-process sandbox lock serializes decisions and moves. An in-process failure rolls back to the original legacy files; an interrupted/crashed migration is rolled forward or refused on next execution after hash/path verification, and never silently opens an empty replacement database. New preflights without a `projectId` use isolated `_probe` scope and never read/claim legacy files.
   **SQL execution isolation:** arbitrary SQL is single-statement; `ATTACH`/`DETACH`, `VACUUM [INTO]`, virtual tables, extension loading, file functions, write PRAGMAs, and `pragma_*` table functions are rejected in read-only and writable modes at the connector boundary. SQLite's engine-level `sqlite3_set_authorizer` callback is installed on every connector connection through the shared `sqlite.RunConnector` used by both the standalone `connector-sqlite` binary and the packaged `mawam _connector sqlite` entrypoint; it authoritatively denies `ATTACH`/`DETACH`, virtual-table creation/reads for file modules, forbidden functions (`load_extension`, file/extension functions), unsafe PRAGMAs, and file-oriented virtual tables even if the lexical filter or OS confinement is bypassed/unavailable. On Linux the same shared runner additionally applies Landlock confinement to the project database directory before opening SQLite (read-only system/runtime paths, no host/other-project access), and SQLite temp storage is memory-only. This blocks host and cross-project file read/write canaries including during read-only queries.
5. **Rollback / failed upgrade:** stop the failed process, restore the pre-upgrade archive, and start the previous binary. Restoring the pre-upgrade tree returns the legacy flat SQLite layout and previous artifacts. Re-verify `/healthz`, projects, legacy queries, and credentials. Do not downgrade after schema changes beyond this release without a backup; keep the snapshot until verification passes.
6. **Legacy owners:** ownerless projects fail closed for authenticated HTTP/scoped MCP access. Adopt explicitly after verifying the owner and effective data directory: `mawam adopt-unowned-projects --owner-email <email> --id <project-id> [--id ...]` or `--owner-id <id>` / `--all`. The command takes the profile lifecycle lock and refuses while Workspace is running or another adoption process holds the lock; stop Workspace first. Unspecified/unknown/invalid targets cause no project file or metadata mutation; already-owned projects are never reassigned.

Focused evidence: [`backend/internal/store/backup_restore_test.go`](../backend/internal/store/backup_restore_test.go), [`backend/internal/connector/sqlite/sqlite.go`](../backend/internal/connector/sqlite/sqlite.go), and [`Production Readiness Evidence`](agent-references/production-readiness-evidence.md) (real `v0.1.2` binary upgrade/rollback run).

## Limits & Honest Notes

- Single replica only; no Redis/Kubernetes/distributed session infrastructure.
- Live Nexus pairing smoke and repository owner settings (immutable releases, private vulnerability reporting) require owner/external prerequisites tracked in [Production Readiness Evidence](agent-references/production-readiness-evidence.md). Security reporting status is in [SECURITY.md](../SECURITY.md).
