# Production Readiness Evidence (#106–#111)

Sanitized engineering contracts, control matrices, focused verification evidence, and explicit limitations for the production-readiness initiative tracked in #106. Human operating instructions live in [Production Deployment & Recovery](../production-guide.md), [CLI & Environment](../cli-and-env.md), [CI & Releases](../ci-and-releases.md), and [SECURITY.md](../../SECURITY.md).

## 1. Persistent & Ephemeral State Inventory (#111)

| State | Default location | Durable? | Backup / recovery |
| --- | --- | --- | --- |
| Application DB + schema migrations | MAWAM_HOME/XDG data masihawam.db (SQLite WAL) or configured PostgreSQL/MySQL/MariaDB | Durable | Quiesce, SQLite consistent snapshot/backup or native DB dump; store.Migrate is idempotent |
| Users, OIDC clients/keys, MCP tokens, GitHub encrypted credentials, legacy projects table | Application DB | Durable | Included in app DB backup; encryption/keys must be retained |
| Canonical High-Code source revisions | PROJECTS_DIR/&lt;project&gt; (or app data path) | Durable | Part of stopped-state archive |
| Project model/layout revisions | PROJECTS_DIR/&lt;project&gt;/revs | Durable | Part of stopped-state archive |
| Published generations, verification/source receipts, annotations | PROJECTS_DIR/&lt;project&gt;/published, EXEC_ROOT | Durable (receipts have HMAC key) | Include receipt signing key material |
| Project assets/media uploads | project store/data | Durable | Include in archive |
| Project SQLite databases | PROJECT_DB_DIR/&lt;projectID&gt;/&lt;relative file&gt; | Durable | Include in archive; per-project scope enforced |
| Sandbox connector state, encrypted connection store + key | SANDBOX_STATE_DIR (connectors, connections, connections.key, grants) | Durable | Include in archive; keep connections.key with state |
| Managed SDK/toolchain downloads/caches | SANDBOX_TOOLCHAINS_DIR/caches | Regenerable (verified pins re-download); installed metadata in state | Optional; include if offline recovery requires |
| Runtime work directories, preview build dirs | temp/runtime work dirs | Ephemeral | Recreated on start |
| Sessions, desktop pairing/device registry, preview/runtime process registries | Process memory | Ephemeral | Restart requires re-pair/sign-in; user/project data persists |
| Logs | stderr / mawam logs | Ephemeral unless host captures | Redacted best-effort; never rely on logs for secrets |

### Backup / restore procedure

1. Stop the Workspace process (mawam stop) before copying a SQLite-backed state tree; never copy a live database with changing WAL/SHM files piecemeal. For PostgreSQL/MySQL/MariaDB use the database engine's snapshot/dump tooling and copy PROJECTS_DIR, sandbox connection encryption key, and secret material separately.
2. Archive the complete durable set listed above in one operation with restrictive permissions (0700 dirs, 0600 files). Never include secrets or database dumps in issue reports.
3. Restore into an empty directory or new host, verify GET /healthz, sign-in/re-pair, project count/content/revisions, assets, saved DB connection metadata (secrets are write-only), and encrypted GitHub credentials. Pairing/session state is intentionally not backed up.

Focused evidence: backend/internal/store/backup_restore_test.go exercises quiescent SQLite copy/restore, idempotent Migrate twice, preservation of user/project/owner/GitHub encrypted credentials/MCP tokens and legacy rows.

## 2. Upgrade, Rollback & Legacy Ownership (#111, #107)

- Migrations are additive/idempotent (store.Migrate); startup does not destructively reset state.
- Upgrade procedure: retain prior binary + stopped-state backup, start candidate against copied data, check health, sign-in, projects/revisions/assets/credentials/receipts; if any check fails, stop candidate, restore snapshot + compatible prior binary, and verify health.
- Binary downgrade is not promised across future irreversible schema changes; this workstream adds no destructive migration.
- Legacy projects with empty OwnerID now fail closed for HTTP/scoped MCP access (except explicit local stdio trust with no remote user). Recovery is explicit: mawam adopt-unowned-projects --owner &lt;user-id&gt; [--projects-dir DIR] [--id ID...] (idempotent, non-destructive; already-owned projects are never reassigned). Store method: AdoptUnownedProjects.
- Focused tests: test ownership store adoption, backup/restore tests, ownership cross-principal tests.

## 3. Access Policy & Authorization Matrix (#107)

Central predicate: domain.CanAccessProject(ownerID, userID) requires non-empty equal IDs (fail closed on empty owner). Used by HTTP project handlers (canAccessProject/loadAuthorizedProject), MCP mcpserver.AuthorizeProject, and GitHub service operations.

| Resource family | Enforcement |
| --- | --- |
| Project CRUD, files/revisions, IDE, previews, annotations, artifacts, timeline, media | Owner predicate before side effects; scoped MCP project allowlist additionally intersected |
| Assets upload/download/delete (including chunked upload) | Authorized project loaded before filesystem read/write |
| Query execute/history/clear, migrations list/publish/rollback, DB connection/data/test | Authorized project checked before provider/database side effects |
| Codegen latest/download/run tests/generate | Fail closed on lookup error; owner predicate before codegen/tests |
| Runtime start/stop/status/proxy/list | Per-project owner check; list filters accessible projects and redacts logs |
| Workspace GitHub bindings/sync/reconcile/staging | Shared ownership predicate |
| SSE events/catalog and IDE job streams | Session/project revalidated periodically during open streams (EventRevalidate, default 5s) |
| MCP delegations | ValidateDelegation rejects expired/inactive; X-Mawam-Delegation-Id can only narrow project allowlist, task mismatch denied |
| MCP delegation status | Task-scoped callers always filtered to own task; cross-task query denied |
| Instance-global connector install/skip, managed toolchain install | Explicit INSTANCE_ADMINS allowlist (defaults to ADMIN_EMAIL); other authenticated users get 403 instance_admin_required |
| Local stdio MCP | Explicit local trust lane only when scope has no remote user/credential; stdio-created legacy projects are not exposed to remote scoped users |

Notes: component grants/receipt checks/optimistic concurrency remain additive. governance_delegate_status is restricted by caller task; global tools outside project-scoped operations are denied for restricted tokens where applicable; static classification is maintained in MCP contracts.

## 4. Transport, Browser & Proxy Controls (#108)

| Control | Implementation / evidence |
| --- | --- |
| Trusted proxy / real IP | TRUSTED_PROXIES IP/CIDR parsing; X-Forwarded-For/Proto/Host honored only when direct peer is trusted; rate limit key uses resolved client IP; spoof accepted only from trusted peer |
| Skills manifest origin/cache | Origin derived from trusted proxy or request host, forwarded headers rejected from untrusted peers; manifest is Cache-Control private, no-store with Vary; bundle/file/installer remain public |
| Workspace API security headers/CSP | Existing middleware; security headers set before asset file streaming; asset content type sniffed/validated |
| Landing nginx headers | CSP + HSTS added to server and per-location blocks (locations repeat headers because nginx add_header overrides parent) |
| Scalar docs dependency | Pinned @scalar/api-reference@1.89.0/dist/browser/standalone.min.js with SHA-384 SRI and crossorigin=anonymous; CSP restricts to jsDelivr/styles/fonts required by docs |
| Runtime proxy | Request body limit 16 MiB (413), streaming response capped at 64 MiB with Content-Length precheck and bounded reader, cancellation propagated on client close/error, headers allowlisted, Set-Cookie namespaced/path-clamped, Location kept inside project runtime path, Cache-Control no-store; sandboxd runtime proxy errors generic/redacted |
| Runtime bind / Landlock | Runtime preview always binds loopback (ignores non-loopback BIND_HOST/RUNTIME_BIND_HOST); generated Express/Fastify/Nest/Hapi servers default HOST=127.0.0.1; Landlock ABI v4+ advertises network isolation and runtime uses loopback-only bind/deny-connect policy on Landlock; bwrap shared-net limitation documented below |
| Preview proxy | Request/response &gt;2 MiB fails with 413/502 instead of silent truncation; preview responses set X-Frame-Options SAMEORIGIN, CSP sandbox without same-origin, COOP/CORP/referrer/nosniff/no-store; bridge accepts messages only from parent window and posts only to explicit parent origin (never wildcard); error paths generic |
| MCP HTTP boundary | SDK DNS-rebinding protection enabled (default); HTTP guard rejects foreign Origin and cross-site Sec-Fetch-Site; cookie-auth/browser contexts must match configured origin Host; non-browser Bearer with no browser headers allowed; /mcp rate-limited by resolved IP |
| Cookie SameSite | Device browser cookie, desktop instance cookie, GitHub OAuth tx cookie, SSO/session cookies all use shared sessionCookieSameSite() (None only when Secure + iframe embedding enabled, otherwise Lax) |
| Config validation | ISSUER rejects userinfo/path/query/fragment and non-loopback HTTP; broker URL requires HTTPS except loopback; malformed SESSION_SECRET fails startup; source proxy list validated; instance admins explicit |
| Error/log redaction | RFC 9457 instance uses path only (no query); default execution error detail generic; sandboxd runtime proxy errors generic; verification/runtime logs pass through dependency.SanitizeText; HTTP logs use user ID instead of email |
| Missing limiters | Added per-IP limits for /mcp, runtime status/proxy, IDE preview proxy, connector/toolchain installs, research fetch/evidence, MCP token mutations, dependency audit endpoints |

Focused tests added: runtime proxy policy/limits/streaming tests, preview bounds/bridge/header tests, MCP origin guard/rate-limit tests, skills origin spoof test, config validation tests, trusted proxy test.

## 5. Sandbox, Filesystem & Verification Integrity (#109)

| Area | Fix / regression |
| --- | --- |
| Generated Node auth roles | Removed all trust of client x-roles; handlers verify Bearer JWT signature/algorithm/issuer/audience/typ/required claims server-side with project JWT env (JWT_SECRET or auth action verifyjwt config), derive roles only from verified payload, reject missing/invalid with 401, then run configured auth action + business action. Generated auth config/helper src/infra/auth.ts. Express/Fastify/Hapi/NestJS integration tests prove forged x-roles ignored, wrong role 403, valid signed Admin 200. |
| Next.js protected routes | Route handlers now fail closed: verify Bearer JWT via same generated verifier, return 401/403 problem JSON, require roles from op.AuthRole and auth-action checkRole nodes; anonymous explicit ops unchanged. Regression test added. |
| Archive extraction | Tar/zip reject symlink path components in destination (pre-existing or archive-created), final non-regular targets, hardlink sources must be regular and confined, destination root symlink rejected, no write through archive symlink; tests cover pre-existing symlink parent and write-through archive symlink. |
| SQLite connector | Final-file symlink and any path-component symlink rejected; PROJECT_DB_PROJECT scopes each project to PROJECT_DB_DIR/&lt;projectID&gt;; sandboxd passes project for data operations, prevents cross-project access; tests final symlink escape, cross-project traversal/isolation, symlink project dir. |
| Runtime/network | Loopback-only runtime bind; generated servers default loopback; Landlock ABI&gt;=4 network isolation advertised; runtime uses bind-port-only Landlock ruleset (no outbound connect) on Landlock; runtime proxy upstream failure generic; network canary regression covered by existing isolation tests; bwrap shared-net runtime caveat below. |
| GitHub grants | Durable append-only tombstones (fsync) for consume/revoke, atomic file fsync + dir sync, dirty sentinel + corrupt load fail closed, loadErr blocks issue/consume/revoke/list, rollback on issue persistence failure; tests forced persist failure and reopen denial, corrupt store refusal, revoke persist failure. |
| Cargo.lock | Parsed with TOML decoder (not line prefix scan); any source key in any table/array/quoted form denied; malformed TOML fails closed; tests quoted keys, inline tables, sparse source, malformed. |
| Verification receipts/revisions | InspectOpenAPI/InspectSQLWorkspace pinned to explicit revision via DescribeWorkloadAtRevision/TreeAtRevision; gate passes receipt revision; receipt digest is persistent server-side HMAC-SHA256 (EXEC_ROOT/verify/receipt.key, 0600 atomic), survives restart, rejects unkeyed SHA-256 forgery and tampering; tests. |
| Secret redaction | Verification output and runtime logs sanitized via dependency.SanitizeText; sandboxd runtime proxy error generic; generated env templates remove weak defaults and leave secrets empty. |
| Skills installer | Extraction bounds raw decompressed bytes (~24 MiB) as well as per-entry/total payloads (gzip bomb test); commit uses os.Root for all writes/renames/backups/rollbacks so symlink swap TOCTOU cannot write outside target (hook swap test); JS installer caps gunzipSync output and rechecks symlink parents. |

## 6. Supply Chain & Release Integrity (#110)

| Control | State |
| --- | --- |
| Actions pinning | All uses pinned to verified full 40-hex commit SHAs with readable version comments (checkout v7, setup-node v7, setup-go v7, upload/download artifact v7/v8, golangci-lint-action v9, dtolnay/rust-toolchain v1, attest-build-provenance v2) |
| Toolchains | Node 26.15.1 exact (7 workflow steps), Go 1.27.5 exact (8 steps), Rust 1.101.0 via pinned action + rust-src (removed curl/rustup mutable installers), Wails v3.2.0 pinned, govulncheck v1.11.0 pinned |
| Container services | postgres 17-alpine digest, mysql 8.4 digest, mariadb 11 digest (full registry digests in workflow) |
| npm hygiene | npm ci --workspaces=false replaces npm install; audits use npm ci + npm audit; lock reviews retain package-lock-only audit for bundled manifests |
| Checkout credentials | All 11 checkout steps persist-credentials: false; publish job removed unnecessary fetch-depth: 0 |
| Immutable release policy | publishRelease calls /repos/{repo}/immutable-releases and fails closed unless enabled=true; verifyPublishedRelease requires release.immutable===true for non-legacy releases, preserves v0.1.0 legacy inventory; tests for disabled policy and non-immutable release |
| Tag race | Target tag checked immediately before public PATCH; aborts if tag appeared at another commit after uploads; test |
| Foreign drafts | Draft cleanup restricted to matching run marker + revision; markerless/foreign drafts produce conflict and are preserved; tests |
| SBOM & provenance | scripts/release/sbom.mjs emits deterministic CycloneDX 1.6 JSON from npm lockfiles + Go module manifests; publish job generates SBOM + checksum subject and uses actions/attest-build-provenance with job permissions id-token: write, attestations: write; tests |
| Actual repository setting gap | GitHub immutable-releases.enabled=false verified 2026-12-31. Publication is intentionally fail-closed until the owner enables Immutable Releases in repository settings. This workstream did not change repository settings. |
| Residual mutable inputs | Ubuntu runner OS packages (apt-get for GTK/WebKit/Xvfb), GitHub-hosted runner image, Windows choco install nsis --version=3.10 installer transport, and release signing certificates are not SHA-pinned here; verified provider artifact hashes are relied on for managed SDK downloads; owner-approved change should pin these separately. |

## 7. Security Reporting & Documentation (#111)

- SECURITY.md states verified facts: private vulnerability reporting disabled on 2026-12-31; no approved confidential email/route recorded; minimal public issue route without technical details pending maintainer decision. No email or false claim invented.
- Visual docs: docs/assets/diagrams/production-deployment.svg custom accessible SVG (title/desc, light/dark CSS, viewBox, no scripts/external fonts/rasters); XML parsed in sandbox.
- Drift fixed: Scalar docs pinned/versioned; MCP alt text 116 to 118; CLI checksum examples v0.1.1 to v0.1.2; removed unsupported go install production instructions from docs and CLI recovery messages; immutable wording distinguishes requested policy from actual disabled GitHub setting; Nexus device pairing vs downstream Workspace OIDC terminology clarified in human docs/SVGs; nginx landing CSP/HSTS.
- Documentation layout: detailed contracts/evidence here; human guides concise and visual-first. Reference links/anchors checked by focused lint script.

## 8. Executed Verification Evidence (sanitized)

Environment: SSH sandbox Linux x86_64 (kernel 6.18), Go 1.27.5, Node 26.15.1 extracted to /data/home/n26 because system Node 22 lacks crypto.argon2Sync required by generated runtime; Go build cache cleaned to restore sandbox disk headroom for tests. All commands run in /data/workspace/mawam; no local laptop builds/tests.

| Area | Command | Result |
| --- | --- | --- |
| Generated Node auth/handlers | PATH=/data/home/n26/bin:$PATH go test ./internal/codegen/nodejs -count=1 | PASS (Express/Fastify/NestJS/Hapi; generated Next.js source regression PASS) |
| Next.js generator | go test ./internal/codegen/nextjs | PASS |
| Archive containment | go test ./internal/sandboxd -count=1 (full package) | PASS |
| SQLite connector isolation | go test ./internal/connector/sqlite ./internal/projectdb ./internal/execbroker ./internal/mcpserver ./internal/oidc ./internal/oidcclient -count=1 | PASS |
| Skills installer | go test ./internal/skills -count=1 | PASS |
| GitHub grants durability | go test ./internal/execbroker focused grant tests | PASS |
| Cargo.lock / receipts / revisions | go test ./internal/execbroker focused tests | PASS |
| Store backup/restore + adoption | go test ./internal/store -run TestAdopt.. -count=1 | PASS |
| Config validation | go test ./internal/config ./internal/governance ./cmd/mawam -count=1 | PASS |
| Release/SBOM/workflow contracts | node --test cli/test/release-publish.test.mjs cli/test/sbom.test.mjs cli/test/workflow-contract.test.mjs | PASS |
| HTTP transport/auth/MCP/preview | go test ./internal/http -count=1 (full package) | PASS |
| XML validation | python3 xml.etree.ElementTree parse for all docs SVGs | PASS |

## 9. Explicit Limitations & Blocked Scenarios (#106–#111)

- **Live Nexus production smoke:** BLOCKED — no authorized production/disposable test account or approved isolated test domain/credentials were available to this agent; no production Nexus changes were made. Required to unblock: authorized test account and explicit approval for non-destructive pairing smoke against Nexus in an isolated test environment; mock/HTTP tests only are not live-provider evidence.
- **Windows/macOS native isolation tests:** not run on this Linux sandbox. Existing platform-specific tests remain in repo; platform matrix distinguishes Linux-focused execution from pending authorized CI/native runs. No unsupported OS claims.
- **bwrap shared-network runtime preview:** bwrap network namespace cannot be reached by host loopback proxy, so runtime previews under bwrap keep shared-net and rely on loopback-only bind + proxy header isolation; Landlock ABI&gt;=4 enforces bind-port allow/deny-connect. A full bwrap loopback-only preview (e.g. Unix socket forwarding) remains a documented hardening opportunity.
- **Online provisioning host allowlist:** offline installer stages deny network; online provisioning allows reviewed registry egress through verified clients. Full per-host OS-level egress allowlist for arbitrary child tool processes is not implemented on Linux without approved proxy/firewall component; download integrity remains SHA-256 pinned/verified by existing provisioning code. Record as residual risk for independent review.
- **GitHub immutable releases:** feature disabled in repository settings (verified); publisher fails closed until owner enables it. Owner action required before next release.
- **Visual browser rendering review:** no browser/display on this sandbox was used for docs; responsive light/dark visual review at 1280-1440/768/375-430px was NOT executed here. XML/accessibility structure, links/anchors and source checks were reviewed; independent reviewer/owner visual check remains pending. Existing UI was not redesigned/screenshots unaffected.
- **Release/SBOM:** SBOM generator covers shipped npm lockfiles and Go module manifests; it is structural inventory (not a full license/vulnerability attestation), and gh attestation verify requires GitHub-hosted CI run after owner dispatch; CI was not triggered per instruction.
- **No CI/PR/merge/deploy/release/issue closure** was performed; changes remain on dev for independent review.
