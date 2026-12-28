# High-Code Dependencies, Security Audit & Agent Remediation

## Overview & Data Flow

High-Code Dependencies is presented **only in the existing IDE Dependencies sidebar** (activity-rail `Dependencies`) and shares the Low-Code presentation primitives (`DependencyPresentation.tsx`): compact summary card, search, `All`/`Direct`/`Findings` segmented filters, `Critical`/`High`/`Moderate`/`Low`/`Unknown` severity filters with actual counts, expandable package rows (duplicate instances keyed by `instanceId`), advisory cards, `Uses`/`Used by` relationship chips, and on-demand explain. There is no dedicated Dependencies workspace tab, graph canvas, list, findings, compare, or inspector view. Low-Code `DependencyGraphPanel` retains its own overrides/`Add` editor and truthful status states.

```mermaid
flowchart LR
  SRC["Immutable committed source revision + treeDigest"] --> SVC["internal/projectdeps service"]
  UI["IDE Dependencies sidebar"] -->|"authenticated same-origin REST"| SVC
  MCP["HTTP / stdio MCP dependency tools"] --> SVC
  SVC --> NPM["npm package.json + lock v2/v3 / shrinkwrap"]
  SVC --> CARGO["Cargo.toml + Cargo.lock + optional metadata evidence"]
  SVC --> GO["go.mod/go.work/go.sum inventory + agent go list/graph evidence"]
  SVC -->|"explicit user-approved consentId only"| OSV["api.osv.dev fixed endpoints"]
  OSV --> FIND["Findings, coverage status & freshness"]
  FIND --> TASK["Copy agent task / checkout + changeset + AGENT_REPORTED report"]
```

Opening the sidebar performs no install, build, test, shell, package-manager, or network scan: reads use the same immutable canonical source snapshots and project authorization as the High-Code IDE, with bounded reads and `syncstate` invalidation for dependency evidence/audits.

## Supported Inputs & Truthful States

| Root | Canonical files | Behavior |
| --- | --- | --- |
| npm | `package.json` + `npm-shrinkwrap.json` (preferred) or `package-lock.json` v2/v3 | Resolved install-instance graph with workspaces, nested duplicate versions, aliases, dev/optional/peer scopes, and explicit unresolved/private diagnostics. v1, Yarn, pnpm, and Bun lockfiles are reported unsupported. |
| Cargo | `Cargo.toml` + `Cargo.lock` | Lock inventory with source/version identity; workspace members and inherited deps; ambiguous references are diagnosed, not guessed. Optional revision-bound `cargo metadata --format-version 1 --locked --offline` evidence narrows exact selection/features/targets. |
| Go | `go.mod`, `go.work`, `go.sum` | Declared requirement inventory only (`Declared`/`Unresolved`); checksums are supplemental. Resolved graph comes only from revision-bound agent-owned `go list -m -json all` + `go mod graph` evidence. |
| Other | e.g. `requirements.txt`, `pom.xml`, `Gemfile`, `yarn.lock` | Reported as unsupported ecosystem/lock format with reason; never silently empty or clean. |
| None | no supported manifest | `No dependencies detected`; never a green audit result. |

| Audit status | Meaning | UI treatment |
| --- | --- | --- |
| `not_scanned` | No audit exists for this snapshot/scope | Neutral “Not scanned”; explicit scan action |
| `scanning` | Persisted active scan; UI resumes polling/`GET /audits/:id` after remount | Scanning state; last-known findings retained and labeled |
| `completed` | All eligible coordinates queried and parsed; coverage scope may still include exclusions | “No known vulnerabilities” **only** when complete coverage of the resolved scope has zero findings |
| `partial` | Some batches/scopes unresolved, excluded, paginated, or advisory details incomplete | Findings plus explicit partial-coverage label; explicit retry only |
| `failed` | Scan failed or timed out; no complete result | Failure reason; prior findings labeled last-known; explicit retry only |
| `stale` | Stored result passed its 24h `expiresAt` or is for another revision/scope | Stale label with revision; explicit rescan |
| `unsupported` | Ecosystem/lockfile cannot be audited | Explicit unsupported reason; never clean |

## OSV Consent Flow (Sequence)

```mermaid
sequenceDiagram
  participant UI as IDE Dependencies sidebar
  participant PD as Go projectdeps
  participant OSV as api.osv.dev
  UI->>PD: GET /dependencies + /audits/:id (read-only; no OSV traffic)
  UI->>PD: GET /dependencies/audit-preview?page=N
  PD-->>UI: Paginated eligible public coordinates (50/page) + exclusions + scopeDigest
  Note over UI: User reviews exact scope, eligible/excluded counts, destination api.osv.dev
  UI->>PD: POST /dependencies/audit-consents {revision, rootId, scope: all_eligible, eligibleCount, scopeDigest}
  PD-->>UI: consentId bound to actor/project/snapshot/evidence/root/coordinates (10 min TTL)
  UI->>PD: POST /dependencies/audits {consentId, confirm: true}
  PD->>PD: Verify consent scope/actor/expiry, atomic singleflight per exact cache key
  alt capacity available or queued
    PD-->>UI: 202 scanning audit
    PD->>OSV: POST /v1/querybatch (approved exact public coords only) + bounded /v1/vulns/{id}
    UI->>PD: poll GET /dependencies/audits/:id (bounded; pauses on hidden document)
  else 2 running + 4 queued already full
    PD-->>UI: 429 scan_queue_full (retryable; no network call)
  end
  PD-->>UI: completed / partial / failed / stale record persisted atomically
```

- **MCP boundary:** authenticated Streamable HTTP MCP `source_dependency_audit(action="start")` shares the same server-side consent store and `AuthScope` actor, so it requires a user-approved `consentId` for the same actor/project/snapshot/evidence/root/coordinates plus `confirm=true`; `confirm=true` alone is rejected and agents cannot create consent or widen coordinates. Local stdio `mawam mcp` has no authenticated user identity or shared consent store and fails closed with `consent_required`; read-only `action="status"` remains available for persisted audits when authorized.
- **Non-attestation:** graph inspection and OSV audits are informational; they are **not** SBOM validation, runtime reachability proof, or `TRUSTED_VERIFIED` attestation. Evidence submitted via `source_dependency_evidence_submit` is validated metadata only, stamped `AGENT_REPORTED`, and never elevated to trusted status.

## Cache Identity, Expiry & Active Recovery

- **Exact cache/consent identity:** `consentSnapshotKey` binds project, `SnapshotID`, revision, `treeDigest`, evidence identity (IDs + digests + revisions, sorted), and root; `scopeDigest` adds the sorted exact public coordinate set. The in-memory audit reuse key additionally includes `scopeResolved`, evidence identity, scope digest, and coordinate digest — so changed evidence/revision/root/coordinates never reuse an old scan. Evidence writes invalidate the in-memory graph cache and emit a dependency fingerprint change.
- **Expiry & reuse:** consent records expire after 10 minutes (pruned, bounded to 256 records); audit records carry a 24h `expiresAt`. Only an unexpired `completed` record with the exact same cache key is reused without an explicit scan. Expired `completed`/`partial`/`failed` records are reported as `stale`; failed/partial/stale results are retried only on explicit request, and retries reuse the same approved scope only while its consent remains valid (otherwise re-review/re-approve).
- **Active scan recovery:** the sidebar resumes polling `GET /dependencies/audits/:id` after remounting when an active scanning record exists; polling is bounded and visibility-aware. Concurrent approved starts for the same scope singleflight to the existing active scan. A failed/unavailable terminal persistence is reported as `audit_persist_failed`, not completed.

## Limits, Error Codes & Recovery

| Limit / behavior | Value |
| --- | --- |
| Roots / manifest budget / graph bounds | 64 roots · 16 MiB manifest budget · 20k nodes / 80k edges |
| Page bounds | 200 interactive nodes / 800 edges per page · 200 list records per page · preview 50 coordinates/page · up to 100 exclusions shown (plus accurate truncation count) |
| Evidence & OSV bounds | 4 MiB evidence request · 100 OSV coordinates per batch · ≤500 advisory detail lookups |
| Scan admission | Max 2 concurrent + 4 queued; atomic singleflight per exact scope; 30s deadline including queue wait; retryable overflow/timeout |
| TTLs | Consent 10 minutes · audit result 24 hours · stale/failed/partial retry only on explicit request |
| Explanation bounds | 10 paths / 20 hops |

| Symptom / code | Cause | Action |
| --- | --- | --- |
| `consent_required` | Missing/expired/unknown `consentId` or `confirm` not true, or stdio MCP start | Open the authenticated sidebar dialog, review/approve scope, retry with returned `consentId`; stdio use read-only status or authenticated HTTP MCP |
| `consent_expired` / `consent_scope_changed` | Consent TTL elapsed or snapshot/evidence/root/coordinates changed | Re-open disclosure preview and approve the current scope; never widen coordinates at scan start |
| `consent_actor_mismatch` / `consent_project_mismatch` | Consent belongs to another user/project | Approve under the current authenticated actor/project |
| `invalid_cursor` | Preview page is non-positive or past the final page | Request a valid page (empty scope has only page 1) |
| `scan_queue_full` (429, retryable) | 2 scans running and 4 queued | Wait for in-flight scans, then retry the approved scope explicitly |
| `scan_timeout` (retryable) | Queue wait or scan exceeded 30s | Retry explicitly after in-flight scans complete |
| `scan_unavailable` / `audit_persist_failed` | OSV/network failure or terminal persistence failure | Keep last-known findings labeled; retry explicitly; never claim a fix from a failed scan |
| `stale_evidence` / `invalid_evidence` | Evidence not bound to requested revision/digest or malformed | Collect evidence at the exact checked-out revision and resubmit metadata |
| `highcode_use_changeset` | Attempted Low-Code dependency overrides on High-Code project | Edit `package.json`/lockfile in source and apply via `source_apply_changeset` |

## Agent Remediation Workflow

1. Use `project_dependency_graph` (read-only) and `source_dependency_explain` to inspect the exact revision and bounded paths/impact.
2. Request an explicit OSV audit when needed; use `source_dependency_diff` to compare revisions (compare audits only when coverage is comparable).
3. Collect resolution evidence in agent-owned compute when required (Go selected list + graph; optional Cargo metadata) and submit with `source_dependency_evidence_submit` bound to revision/digest.
4. Use existing `source_checkout`/`source_read`; edit manifest and lockfile together with the native package manager in your own environment; prefer the smallest compatible supported upgrade. Apply via `source_apply_changeset(expectedRevision=...)`, handle conflicts by refreshing/rebasing, never overwrite concurrent edits.
5. Run focused risk-based checks, submit real commands/results via `source_report_submit`, rebuild graph/diff, and explicitly re-scan the new revision. Numerical coverage is diagnostic only. Evidence remains `AGENT_REPORTED`.

## API Surface

- **REST:** `GET /api/v1/projects/:project/dependencies` (Low-Code legacy shape preserved; High-Code normalized summary), `/dependencies/graph`, `/dependencies/explain`, `/dependencies/diff`, `/dependencies/audit-preview`, `POST /dependencies/audit-consents`, `POST /dependencies/audits` (actor-bound `consentId` + `confirm=true`), `GET /dependencies/audits/:id`, `POST /dependencies/evidence`; `PUT /dependencies/overrides` is Low-Code only (`highcode_use_changeset` for High-Code).
- **MCP:** `project_dependency_graph`, `source_dependency_explain`, `source_dependency_audit`, `source_dependency_diff`, `source_dependency_evidence_submit`. HTTP and stdio share authorization checks and read-only tools; approved `source_dependency_audit(action="start")` requires the authenticated HTTP identity and shared consent store; stdio fails closed on start and reads persisted audits on status.

## Focused Verification & Evidence

```sh
cd backend
go test ./internal/projectdeps -count=1
go test ./internal/sandboxd -run 'TestAuditNodeJS|TestBuildAudit|TestVerifyNodeJSUsesNextProductionBuildAndPreview' -count=1
go test ./internal/http -run 'TestOpenAPIAndScalarContract|TestIDEAndHighCodeHTTPRoutes' -count=1
cd ../apps
node node_modules/typescript/bin/tsc -b
node node_modules/eslint/bin/eslint.js src/features/ide src/domain/dependency-graph.ts src/store/dependency-store.ts src/adapters/dependencies-graph-api.ts --max-warnings 0
```

Browser evidence for the sidebar-only presentation lives in [`docs/assets/issue-76/README.md`](assets/issue-76/README.md) (current sidebar acceptance plus clearly labeled historical pre-correction graph/tab evidence). Mock OSV fixtures used for UI checks are labeled deterministic test data, not live vulnerability results.
