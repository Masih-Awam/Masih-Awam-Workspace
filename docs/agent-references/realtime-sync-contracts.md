# Realtime Sync Contracts & Evidence (Agent Reference)

Detailed SSE event payload contract, ordering/backpressure invariants, cross-process observation mechanics, frontend coordinator rules, domain matrix, and historical browser fixture evidence relocated from `docs/realtime-sync.md`.

## 1. Observed vs Applied Semantics

| Signal | Proves | Does NOT prove |
| --- | --- | --- |
| `EventSource.onopen`, `connected`, `heads` (~20s) | Transport alive; authoritative heads advertised | Any visible panel applied current state |
| `project.updated`, `source.updated`, `resource.updated`, `catalog.updated` | Durable commit invalidated a resource | Read succeeded or local state is fresh |
| Handler returns `synced` | Awaited authoritative read/apply succeeded | Hidden/unmounted panels (load lazily) |
| `skipped` / absent key | Consumer intentionally skipped resource | Success or clearing another consumer |

## 2. SSE Event & Head Contract

Endpoints: `GET /api/v1/projects/{project}/events` and `GET /api/v1/catalog/events` (`text/event-stream`, `Cache-Control: no-cache, no-transform`, `X-Accel-Buffering: no`, per-frame flush). Every event includes bus `epoch` and monotonic `cursor` (`<epoch>:<seq>`) in JSON and SSE `id:`.

| Type | Purpose | Key fields |
| --- | --- | --- |
| `connected` | Initial/reconnected snapshot | `version`, `revision`, `treeDigest`, `resources`, `cursor`, `epoch`, optional `reset`/`reason` |
| `project.updated` | Model/catalog metadata changed | `projectId`, `version`, `resource: "model"` |
| `source.updated` | High-Code source committed/reverted | `projectId`, `revision`, `treeDigest`, bounded `changedPaths` (max 64 / 512 chars) |
| `resource.updated` | Independent resource changed | `projectId`, `resource` (`dependencies`, `artifacts`, `reports`, `handoff`), durable `fingerprint` |
| `project.deleted` | Canonical project removed | `projectId` |
| `catalog.updated` | Catalog membership/metadata changed | `resource: "catalog"`, `generation` (no project identifiers) |
| `heads` | Heartbeat/watchdog (~20s) | Authoritative `version`, `revision`, `treeDigest`, `resources`, cursor/epoch; catalog generation |
| `resync_required` | `Last-Event-ID` invalid/old/gap | Authoritative head + `resources`, `reset`, `reason` |

`GET /api/v1/projects/{project}/head` returns `{projectId, version, revision, treeDigest, resources, cursor, epoch}`. `resources` fingerprints are derived from bounded metadata (`dependency-data/{evidence,audits}`, report dirs, `source/.handoff.json`, `.execbroker/artifacts/<project>/registry.json`) without scanning the source tree.

### Ordering, Catch-up & Backpressure

- Bus cursors order events within one epoch (never authorization). Model `version` and source `revision`/`treeDigest` are independent authorities.
- Stream subscribes before reading the authoritative head snapshot so racing commits appear in `connected` or queued events.
- **No durable replay ring:** reconnect always re-reads authoritative heads; invalid/old-epoch `Last-Event-ID` emits `resync_required`.
- Bounded **32-event** subscriber buffer; slow subscribers close on overflow so EventSource reconnects and reconciles. Canonical writers never block.
- Periodic session/access revalidation (default 5s); initial auth failure returns 401/403 problem response.

## 3. Backend Producers & Cross-Process Observation

- `sourcefiles.Service` emits `source.updated` after durable `source_apply_changeset`, `source_checkpoint`, `source_revert`; reports and handoff writes emit `resource.updated` only after atomic persistence.
- `FileProjectStore` advances `.catalog.json` generation after successful project create/mutate/delete.
- `ProjectWatcher` polls only projects with active SSE subscribers (250ms default), checks `sourcefiles.Service.Head` under shared read lock (no tree scan), deduplicates against local bus values, and observes `.catalog.json` for separate `mawam mcp` stdio processes.
- `projectdeps.Service` emits `resource.updated` (`dependencies`) only after durable evidence/audit writes; never triggers OSV requests. Failed terminal persistence reports `audit_persist_failed`.
- Artifact collection/deletion updates the registry fingerprint (`resource.updated` `artifacts`); never auto-rebuilds, auto-restarts, or auto-scans.

## 4. Frontend Sync Coordinator (`apps/src/lib/project-sync.ts`)

- At most one EventSource per project and one catalog EventSource per document (refcounted, StrictMode-safe). Cleanup cancels timers/requests/subscriptions; scope/generation guards reject stale responses.
- Events coalesce (~120ms debounce with bounded max wait). Missing paths/gaps/resets trigger broad open-resource reconciliation.
- **Per-resource outcomes:** handlers return scalar or resource-keyed maps (`base`, `source`, `model`, `dependencies`, ...). Missing keys resolve `skipped`. Precedence: `error` → `conflict` → `pending` → `synced`.
- **IDE model head recovery:** `reconcileIdeProjectModel` compares `head.version` against applied model base and calls `reconcileRemoteProject(..., expectedVersion)` so model updates at unchanged source revision are never skipped.
- **Catalog sync:** tracks `generation` separately from transport. On EventSource error, probes `GET /api/v1/projects`; confirmed 401/403 marks `Signed out` and stops reconnect loops.
- **High-Code:** fetches tree + open files at explicit revision, preserves dirty buffers by `sha256` base digest, keeps conflict banner on real remote edits.
- **Low-Code:** version-aware store, preserves pending/saving drafts & OCC workflow, suppresses remote updates from undo history.

## 5. Domain / View Coverage Matrix

| Domain / view | Producer | Authority | Signal | Consumer |
| --- | --- | --- | --- | --- |
| Project catalog / picker | REST / MCP `project_*` / GitHub import | `model.yaml` + `.catalog.json` | `catalog.updated`, `project.updated`, `project.deleted` | `subscribeCatalogSync` + `useProjectsStore.reconcileCatalog` |
| Low-Code model / canvas / ERD / logic / API | MCP `data_*`, `logic_*`, `api_*`, `ui_*`, REST PUT | `model.yaml`, `layout.json`, `.revision.json` | `project.updated` + watcher head | `subscribeProjectSync` + `handleRemoteProjectEvent` |
| High-Code explorer / editor / search | MCP `source_apply_changeset`, `source_checkpoint`, `source_revert`, REST | `source/.revision.json` | `source.updated` + `treeDigest` | `ide-store` sync queue |
| High-Code history / diff | source commits/reverts | committed source revisions | `source.updated` | `ide-store` (when visible) |
| High-Code artifacts / reports | IDE jobs / `source_job_start` / `*_report_submit` | artifact registry / `.reports` | `source.updated`, `resource.updated` | `IdeArtifactsTab` |
| High-Code dependency sidebar | manifests, `source_dependency_evidence_submit`, `source_dependency_audit` | snapshot + evidence/audit records | `source.updated`, `resource.updated` (`dependencies`) | `HighCodeDependenciesSidebar` |
| Source Control / Git status | canonical source / Git ops | source + GitHub service | `source.updated` | GitHub status refresh |
| Preview / runtime status | source/model changes | preview status + latest revision | `source.updated`, `project.updated`, `heads` | `IdePreviewPanel` (stale badge only) |
| Settings / publish governance | REST PUT, `project_update_settings`, `project_report_submit` | model + report dirs | `project.updated`, `resource.updated` (`reports`) | projects store / explicit action responses |

## 6. Historical Browser Fixture Evidence (Issue #77)

Captured during Issue #77 implementation prior to the final `c6d9ef12d255ec1a1e7edbc63150a8033e23f9fc` correction. Full JSON: [`../assets/issue-77/verification.json`](../assets/issue-77/verification.json). The legacy PNG captures listed in that JSON were pruned; exact immutable links are indexed in [`historical-evidence-archive.md`](historical-evidence-archive.md).

| Flow | Measured result | Evidence |
| --- | --- | --- |
| Catalog created by stdio MCP | **306 ms**; 1 catalog EventSource | `verification.json` (legacy PNG archived at pinned 18c6bb9; see archive) |
| High-Code changeset by HTTP MCP | **153 ms**; r1 → r2 | `verification.json` (legacy PNG archived at pinned 18c6bb9; see archive) |
| High-Code changeset by stdio MCP | **304 ms** (`STDIO.md`) | `verification.json` |
| Low-Code screen title by stdio MCP | **304 ms** | `verification.json` (legacy PNG archived at pinned 18c6bb9; see archive) |
| Offline commit then reconnect | **154 ms** after online event | `verification.json` |
| Dirty buffer + remote edit conflict | local text preserved, conflict banner shown | `verification.json` (legacy PNG archived at pinned 18c6bb9; see archive) |
| Stdio dependency evidence submit | **306 ms**; 1 GET, 1 EventSource, 0 OSV POSTs | `verification.json` (legacy PNG archived at pinned 18c6bb9; see archive) |
| Stdio report submit while sidebar mounted | **0** sidebar refetches | `verification.json` |
| Hidden sidebar during evidence mutation | **0** GETs while unmounted; remount **167 ms** | `verification.json` (legacy PNG archived at pinned 18c6bb9; see archive) |
| Offline missed evidence event | converged in **154 ms** | `verification.json` |
| Delayed visible dependency fetch | stayed `Syncing...`; applied **463 ms** (1 GET) | `verification.json` |
| Failed dependency fetch + retry | `Sync failed` on 503; retry **156 ms** | `verification.json` (legacy PNG archived at pinned 18c6bb9; see archive) |
| Catalog delayed read | held `Syncing...`; applied **373 ms** | `verification.json` (legacy PNG archived at pinned 18c6bb9; see archive) |
| Catalog failed read + retry | `Sync failed` on 503; retry **158 ms** | `verification.json` (legacy PNG archived at pinned 18c6bb9; see archive) |
| Catalog confirmed auth failure | 401 → `Signed out`; **0** reconnect loops in 1.8 s | `verification.json` (legacy PNG archived at pinned 18c6bb9; see archive) |

Focused automated checks recorded in Issue #77 handoff: Go event bus/source head/watcher/syncstate/projectdeps/http/mcpserver focused tests; frontend 21 files / 120 tests during fixture work; final `c6d9ef1` correction reported 65 focused tests across 8 files (not rerun by independent reviewer).

### Honest Boundaries

- DB row mutations, external Git remote-only changes, live third-party services, and toolchain install progress are not canonical project model/source events.
- Uncommitted files in agent checkouts are invisible until committed via checkpoint/changeset/mutation.
- Verification receipts and published artifacts are explicit action results, not background-synced resources.
