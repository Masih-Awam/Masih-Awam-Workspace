# High-Code Dependencies, Security Audit & Agent Remediation

## 1. Overview & Data Flow

```mermaid
flowchart LR
  SRC["Immutable committed source revision + treeDigest"] --> SVC["internal/projectdeps service"]
  UI["IDE Dependencies sidebar / tab"] -->|"same-origin authenticated REST"| SVC
  MCP["MCP graph / explain / audit / diff / evidence"] --> SVC
  SVC --> NPM["npm package-lock v2/v3 / shrinkwrap"]
  SVC --> CARGO["Cargo.lock + optional cargo metadata evidence"]
  SVC --> GO["go.mod/go.work inventory + agent go list/graph evidence"]
  SVC --> OSV["Explicit consent only: api.osv.dev"]
  OSV --> FIND["Findings, coverage & freshness"]
  FIND --> TASK["Copy agent task / existing source checkout + changeset + report"]
```

The Workspace application never installs project dependencies, runs project builds/tests, or calls `npm audit`, `cargo`, or `go` while opening the graph. Dependency reads use the same immutable canonical source snapshots and project authorization as the High-Code IDE.

## 2. Supported Inputs & Truthful States

| Root | Canonical files | Behavior |
| --- | --- | --- |
| npm | `package.json` + `npm-shrinkwrap.json` (preferred) or `package-lock.json` v2/v3 | Resolved install-instance graph with workspaces, nested duplicate versions, aliases, dev/optional/peer scopes, and explicit unresolved/private diagnostics. v1, Yarn, pnpm and Bun lockfiles are reported unsupported. |
| Cargo | `Cargo.toml` + `Cargo.lock` | Lock inventory with source/version identity; workspace members and inherited deps; ambiguous references are diagnosed, not guessed. Optional `cargo metadata --format-version 1 --locked --offline` evidence narrows exact selection/features/targets. |
| Go | `go.mod`, `go.work`, `go.sum` | Declared requirement inventory only (`Declared`/`Unresolved`); checksum entries are supplemental evidence. Resolved graph comes only from revision-bound agent-owned `go list -m -json all` + `go mod graph` evidence. |
| Other | e.g. `requirements.txt`, `pom.xml`, `Gemfile`, `yarn.lock` | Reported as unsupported ecosystem/lock format with reason; never silently empty or clean. |
| None | no supported manifest | `No dependencies detected`; never a green audit result. |

## 3. OSV Consent, Coverage & Non-Attestation

- **Server-side disclosure consent (REST UI)**: `GET /api/v1/projects/:project/dependencies/audit-preview` returns a paginated complete preview (50 coordinates per page, accurate eligible/excluded counts, up to 100 exclusions plus accurate omission count) bound to the exact project/revision/tree digest/snapshot/evidence/root scope and an opaque `scopeDigest`. `POST /api/v1/projects/:project/dependencies/audit-consents` creates a short-lived (10 minute) server-side approval record bound to the authenticated actor, project, exact snapshot/evidence identity, root and approved coordinate set. `POST /api/v1/projects/:project/dependencies/audits` requires that `consentId` plus `confirm=true`; a bare boolean confirmation is rejected, coordinates cannot be added/changed at scan start, and stale/expired/actor/project/root/revision/evidence changes fail closed (`consent_required`, `consent_actor_mismatch`, `consent_project_mismatch`, `consent_expired`, `consent_scope_changed`).
- **MCP disclosure rule**: `source_dependency_audit(action="start")` requires a user-approved `consentId` created through the authenticated Workspace Dependencies dialog for the same actor/project/snapshot/scope. `confirm=true` alone is insufficient and rejected; `action="status"` remains read-only without consent. Agents cannot create consent or widen approved coordinates themselves.
- Only exact approved public `ecosystem/name/version` coordinates are sent to fixed `api.osv.dev`; source files, paths and credentials are never sent.
- Statuses: `not_scanned`, `scanning`, `completed`, `partial`, `failed`, `stale`, `unsupported`. "No known vulnerabilities" appears only when the complete resolved scope was scanned successfully with no findings. Partial/failed/stale states list coverage/exclusions and retain last-known findings labeled as such.
- Results are cached by graph/evidence identity and coordinate set (24h TTL). Failed/partial reports are retried only on explicit request. Graph inspection and audits are informational; they are **not** SBOM validation, runtime reachability proof, or `TRUSTED_VERIFIED` attestation.

## 4. Agent Remediation Workflow

1. Use `project_dependency_graph` (read-only) and `source_dependency_explain` to inspect the exact revision and bounded paths/impact.
2. Request an explicit OSV audit when needed; use `source_dependency_diff` to compare revisions (and audits only when coverage is comparable).
3. Collect resolution evidence in agent-owned compute when required (Go selected list + graph; optional Cargo metadata) and submit with `source_dependency_evidence_submit` bound to revision/digest.
4. Use existing `source_checkout` / `source_read`; edit manifest and lockfile together with the native package manager in your own environment; prefer the smallest compatible supported upgrade. Apply via `source_apply_changeset(expectedRevision=...)`, handle conflicts by refreshing/rebasing, never overwrite concurrent edits.
5. Run focused risk-based checks, submit real commands/results via `source_report_submit`, rebuild graph/diff, and explicitly re-scan the new revision. Never claim a fix from a vanished/failed scan; evidence remains `AGENT_REPORTED`.

## 5. Limits & API Surface

- Limits: 64 roots, 16 MiB manifest budget, 20k nodes/80k edges, 200 interactive nodes/800 edges per page, 200 list rows per page, 4 MiB evidence request, 100 OSV coordinates per batch, max 2 concurrent OSV requests, 30s deadline, 24h audit TTL, explanation bounded to 10 paths / 20 hops.
- REST: `GET /api/v1/projects/:project/dependencies` (Low-Code legacy shape preserved; High-Code normalized summary), `/dependencies/graph`, `/dependencies/explain`, `/dependencies/diff`, `/dependencies/audit-preview`, `POST /dependencies/audit-consents`, `POST /dependencies/audits` (requires actor-bound `consentId`), `GET /dependencies/audits/:id`, `POST /dependencies/evidence`; `PUT /dependencies/overrides` is Low-Code only (High-Code returns `highcode_use_changeset`).
- MCP: `project_dependency_graph`, `source_dependency_explain`, `source_dependency_audit`, `source_dependency_diff`, `source_dependency_evidence_submit` (HTTP and stdio share the same service/authorization checks).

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
