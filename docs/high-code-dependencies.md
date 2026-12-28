# High-Code Dependencies, Security Audit & Agent Remediation

## 1. Overview & Data Flow

```mermaid
flowchart LR
  SRC["Immutable committed source revision + treeDigest"] --> SVC["internal/projectdeps service"]
  UI["IDE Dependencies sidebar"] -->|"same-origin authenticated REST"| SVC
  MCP["MCP graph / explain / audit / diff / evidence"] --> SVC
  SVC --> NPM["npm package-lock v2/v3 / shrinkwrap"]
  SVC --> CARGO["Cargo.lock + optional cargo metadata evidence"]
  SVC --> GO["go.mod/go.work inventory + agent go list/graph evidence"]
  SVC --> OSV["Explicit consent only: api.osv.dev"]
  OSV --> FIND["Findings, coverage & freshness"]
  FIND --> TASK["Copy agent task / existing source checkout + changeset + report"]
```

The Workspace application never installs project dependencies, runs project builds/tests, or calls `npm audit`, `cargo`, or `go` while loading Dependencies in the sidebar. Dependency reads use the same immutable canonical source snapshots and project authorization as the High-Code IDE.

In the Workspace UI, High-Code Dependencies is presented only in the existing IDE Dependencies sidebar. Scanning, consent review, and audit results live in that sidebar; there is no dedicated Dependencies workspace tab, visual graph canvas, list, findings, compare, or inspector view. The backend graph, explain, diff, evidence, audit, and MCP APIs remain available.

## 2. Supported Inputs & Truthful States

| Root | Canonical files | Behavior |
| --- | --- | --- |
| npm | `package.json` + `npm-shrinkwrap.json` (preferred) or `package-lock.json` v2/v3 | Resolved install-instance graph with workspaces, nested duplicate versions, aliases, dev/optional/peer scopes, and explicit unresolved/private diagnostics. v1, Yarn, pnpm and Bun lockfiles are reported unsupported. |
| Cargo | `Cargo.toml` + `Cargo.lock` | Lock inventory with source/version identity; workspace members and inherited deps; ambiguous references are diagnosed, not guessed. Optional `cargo metadata --format-version 1 --locked --offline` evidence narrows exact selection/features/targets. |
| Go | `go.mod`, `go.work`, `go.sum` | Declared requirement inventory only (`Declared`/`Unresolved`); checksum entries are supplemental evidence. Resolved graph comes only from revision-bound agent-owned `go list -m -json all` + `go mod graph` evidence. |
| Other | e.g. `requirements.txt`, `pom.xml`, `Gemfile`, `yarn.lock` | Reported as unsupported ecosystem/lock format with reason; never silently empty or clean. |
| None | no supported manifest | `No dependencies detected`; never a green audit result. |

## 3. OSV Consent, Coverage & Non-Attestation

- **Server-side disclosure consent (REST UI)**: `GET /api/v1/projects/:project/dependencies/audit-preview` returns a paginated complete preview (50 coordinates per page, accurate eligible/excluded counts, up to 100 exclusions plus accurate omission count) bound to the exact project/revision/tree digest/snapshot/evidence/root scope and an opaque `scopeDigest`. Page bounds are validated before offset arithmetic: page 1 is the only page for an empty scope, a page past the final page (including exact-full final pages or extreme positive integers) is rejected with `400 invalid_cursor` instead of an empty success or overflow. `POST /api/v1/projects/:project/dependencies/audit-consents` creates a short-lived (10 minute) server-side approval record bound to the authenticated actor, project, exact snapshot/evidence identity, root and approved coordinate set. `POST /api/v1/projects/:project/dependencies/audits` requires that `consentId` plus `confirm=true`; a bare boolean confirmation is rejected, coordinates cannot be added/changed at scan start, and stale/expired/actor/project/root/revision/evidence changes fail closed (`consent_required`, `consent_actor_mismatch`, `consent_project_mismatch`, `consent_expired`, `consent_scope_changed`).
- **MCP disclosure rule**: `source_dependency_audit(action="start")` is supported on the authenticated Streamable HTTP MCP endpoint, where `AuthScope` carries the authenticated user identity and shares the server-side consent store with the IDE Dependencies sidebar. It requires a user-approved `consentId` created for the same authenticated actor/project/snapshot/evidence/root/coordinate scope plus `confirm=true`; `confirm=true` alone is rejected, and agents cannot create consent or widen approved coordinates. Local stdio `mawam mcp` intentionally has no authenticated user identity or shared consent store, so `action="start"` fails closed with an explicit `consent_required` transport limitation; read-only `action="status"` remains available for persisted audits when project access is authorized. Approved agent-driven scans should use the authenticated HTTP MCP path rather than fabricating a stdio identity.
- Only exact approved public `ecosystem/name/version` coordinates are sent to fixed `api.osv.dev`; source files, paths and credentials are never sent.
- Statuses: `not_scanned`, `scanning`, `completed`, `partial`, `failed`, `stale`, `unsupported`. "No known vulnerabilities" appears only when the complete resolved scope was scanned successfully with no findings. Partial/failed/stale states list coverage/exclusions and retain last-known findings labeled as such.
- **Bounded scan execution**: active audit lookup, reusable-result check and registration are atomic per project/snapshot/scope, so concurrent approved starts singleflight to one operation. At most 2 scans execute concurrently and at most 4 admitted scans wait in the bounded queue; overflow returns typed retryable `429 scan_queue_full` without creating an operation or sending network traffic. Queue wait and scan deadlines fail cleanly with retryable `scan_timeout`, remove active/pending state, and allow the same approved consent scope to be retried only on explicit request.
- Results are cached by graph/evidence identity and coordinate set (24h TTL). Failed/partial reports are retried only on explicit request. Graph inspection and audits are informational; they are **not** SBOM validation, runtime reachability proof, or `TRUSTED_VERIFIED` attestation.

## 4. Agent Remediation Workflow

1. Use `project_dependency_graph` (read-only) and `source_dependency_explain` to inspect the exact revision and bounded paths/impact.
2. Request an explicit OSV audit when needed; use `source_dependency_diff` to compare revisions (and audits only when coverage is comparable).
3. Collect resolution evidence in agent-owned compute when required (Go selected list + graph; optional Cargo metadata) and submit with `source_dependency_evidence_submit` bound to revision/digest.
4. Use existing `source_checkout` / `source_read`; edit manifest and lockfile together with the native package manager in your own environment; prefer the smallest compatible supported upgrade. Apply via `source_apply_changeset(expectedRevision=...)`, handle conflicts by refreshing/rebasing, never overwrite concurrent edits.
5. Run focused risk-based checks, submit real commands/results via `source_report_submit`, rebuild graph/diff, and explicitly re-scan the new revision. Never claim a fix from a vanished/failed scan; evidence remains `AGENT_REPORTED`.

## 5. Limits & API Surface

- Limits: 64 roots, 16 MiB manifest budget, 20k nodes/80k edges, 200 interactive nodes/800 edges per page, 200 list rows per page, 4 MiB evidence request, 100 OSV coordinates per batch, max 2 concurrent OSV scans, max 4 queued scans with retryable `scan_queue_full` backpressure, 30s scan deadline, 24h audit TTL, explanation bounded to 10 paths / 20 hops.
- REST: `GET /api/v1/projects/:project/dependencies` (Low-Code legacy shape preserved; High-Code normalized summary), `/dependencies/graph`, `/dependencies/explain`, `/dependencies/diff`, `/dependencies/audit-preview`, `POST /dependencies/audit-consents`, `POST /dependencies/audits` (requires actor-bound `consentId`), `GET /dependencies/audits/:id`, `POST /dependencies/evidence`; `PUT /dependencies/overrides` is Low-Code only (High-Code returns `highcode_use_changeset`).
- MCP: `project_dependency_graph`, `source_dependency_explain`, `source_dependency_audit`, `source_dependency_diff`, `source_dependency_evidence_submit` (HTTP and stdio share the same service/authorization checks and read-only tools; approved `source_dependency_audit(action="start")` requires the authenticated HTTP MCP identity and shared consent store, while local stdio start fails closed and status reads persisted audits).

## 6. Verification Commands (focused)

```sh
cd backend
go test ./internal/projectdeps -count=1
go test ./internal/sandboxd -run 'TestAuditNodeJS|TestBuildAudit|TestVerifyNodeJSUsesNextProductionBuildAndPreview' -count=1
go test ./internal/http -run 'TestOpenAPIAndScalarContract|TestIDEAndHighCodeHTTPRoutes' -count=1
cd ../apps
node node_modules/typescript/bin/tsc -b
node node_modules/eslint/bin/eslint.js src/features/ide src/domain/dependency-graph.ts src/store/dependency-store.ts src/adapters/dependencies-graph-api.ts --max-warnings 0
```

UI verification uses deterministic fixture data and a local mock OSV endpoint; baseline and final Chromium screenshots are recorded during contributor verification (see issue #76 handoff).
