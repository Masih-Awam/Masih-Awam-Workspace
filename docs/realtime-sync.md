# Realtime Project Synchronization

## Overview

Workspace converges browser tabs, High-Code IDE panels, Low-Code Studio, and the project catalog automatically after a durable canonical commit. The authoritative state is always the committed project model and the committed High-Code source marker on disk. SSE carries invalidation metadata only; it is not the source of truth and never carries source file contents, credentials, or another user's project identifiers.

```mermaid
flowchart LR
  A[HTTP / MCP HTTP / stdio MCP mutations] --> B[Atomic canonical commit]
  B --> C[Local EventBus publish]
  B --> D[Cross-process committed marker observer]
  C --> E[Bounded SSE coordinator]
  D --> E
  E --> F[Project SSE / Catalog SSE]
  F --> G[Frontend shared sync coordinator]
  G --> H[Authoritative head / resource refetch]
  H --> I[High-Code IDE]
  H --> J[Low-Code Studio]
  H --> K[Catalog and shared panels]
```

## Event Contract

`GET /api/v1/projects/{project}/events` and `GET /api/v1/catalog/events` use the existing same-origin authenticated SSE transport with `text/event-stream`, `Cache-Control: no-cache, no-transform`, `X-Accel-Buffering: no`, and per-frame flush. Every event carries a stable bus `epoch` and monotonically increasing `cursor` (`<epoch>:<seq>`) in both JSON and SSE `id:` metadata.

| Type | Purpose | Key fields |
| --- | --- | --- |
| `connected` | Initial or reconnected stream snapshot | `version`, `revision`, `treeDigest`, `resources`, `cursor`, `epoch`, optional `reset`/`reason` |
| `project.updated` | Low-Code/model/catalog metadata changed | `projectId`, `version`, `resource: "model"` |
| `source.updated` | High-Code canonical source revision committed/reverted | `projectId`, `revision`, `treeDigest`, bounded `changedPaths` hints |
| `resource.updated` | Independently stored project resource changed | `projectId`, `resource` (`dependencies`, `artifacts`, `reports`, `handoff`), durable `fingerprint` |
| `project.deleted` | Canonical project removed | `projectId` |
| `catalog.updated` | Authorized catalog membership/metadata may have changed | `resource: "catalog"`, `generation`; no project identifiers |
| `heads` | Visible watchdog/head heartbeat (~20s) | Current authoritative `version`, `revision`, `treeDigest`, `resources`, cursor/epoch |
| `resync_required` | Last-Event-ID invalid, old epoch, out-of-range, or gap | Authoritative head plus `resources`, `reset`, and `reason` |

`GET /api/v1/projects/{project}/head` returns a lightweight authoritative read-only snapshot: `{projectId, version, revision, treeDigest, resources, cursor, epoch}`. `resources` maps `dependencies`, `reports`, `handoff`, and `artifacts` to durable fingerprints derived from their persisted metadata (`dependency-data/{evidence,audits}`, High-Code/Low-Code report directories, `source/.handoff.json`, and `.execbroker/artifacts/<project>/registry.json`); it never walks the canonical source tree or reads artifact/report payloads. Clients reconcile on every initial connection, reconnect, reset, visibility/online resume, manual retry, and bounded safety head checks (including model version and resource fingerprint changes). Transport `open` is never treated as data freshness.

### Ordering, catch-up and backpressure

- Bus cursors order events within one bus epoch. The cursor is ordering/recovery metadata, never authorization.
- The stream subscribes before reading the authoritative head snapshot, so a commit racing snapshot capture is either included in `connected` or delivered as a queued event.
- Reconnect always re-reads authoritative heads. Replay is not required for correctness; `Last-Event-ID` gaps/old epochs emit `resync_required`.
- Each subscriber has a bounded queue. A slow subscriber is closed on overflow so EventSource reconnects and reconciles instead of silently losing a final update; canonical writers never block on a client.
- SSE streams revalidate session/access periodically and terminate on logout, revocation, deletion, or access loss. Initial authorization returns the normal 401/403 problem response.
- Reverse proxies must keep response buffering disabled for `/api/v1/projects/*/events` and `/api/v1/catalog/events` (`X-Accel-Buffering: no` is emitted by the server).

## Backend Producers and Cross-Process Observation

- `sourcefiles.Service` publishes `source.updated` after durable `source_apply_changeset`, `source_checkpoint`, and `source_revert` commits; reports (`source_report_submit` and `project_report_submit`) and handoff writes (`source_handoff_update`, or `source_checkpoint` with a handoff) publish `resource.updated` only after atomic persistence succeeds. Rejected/stale writes and failed persistence publish no event.
- `FileProjectStore` advances a durable catalog marker after successful project create/mutate/delete; rejected/conflicting writes publish nothing.
- `ProjectWatcher` polls only projects with active SSE subscribers and reads authoritative model/source heads plus lightweight independent-resource fingerprints (no tree walk, no payload reads). Fingerprint changes publish `resource.updated` for the changed resource(s), matching the bus's last local fingerprint to avoid duplicate local events. It also observes the catalog marker when a catalog stream is active, covering separate `mawam mcp` stdio processes and other process writers at unchanged model/source revisions.
- `projectdeps.Service` publishes `resource.updated` (`dependencies`) only after durable evidence/audit writes complete and never triggers an OSV request from invalidation. Persistence failures do not publish a durable-success event; failed terminal persistence is reported as `audit_persist_failed` rather than completed, and failed scan start does not start an OSV query. External evidence writes invalidate the server's graph cache through the durable dependency fingerprint.
- Artifact collection (`source_job_start`/IDE jobs) and deletion (`source_artifact_delete`, REST delete) are observed through the registry fingerprint (`resource.updated` `artifacts` after successful local deletion, watcher for collection/external writers); source changes invalidate revision-bound artifact/static-preview status, while the UI never auto-rebuilds, auto-restarts, or auto-scans.

## Frontend Sync Coordinator

- `apps/src/lib/project-sync.ts` owns at most one EventSource per project and one catalog EventSource per SPA document, refcounted across panels and StrictMode-safe.
- Events are hints: bursts are coalesced (~120ms debounce, bounded max wait), changed paths are unioned, and missing paths/gaps trigger broad open-resource reconciliation. Handlers fetch authoritative data and explicitly report `synced`, `conflict`, or `skipped` (`void`/absent is treated as `skipped`, never success); only actually applied data can produce `Up to date`. Built-in resource consumers declare owned resources (IDE source/model callbacks are scoped per callback, Low-Code owns model, dependency sidebar owns dependencies, artifacts owns artifacts), await the applied read, keep pending/error/conflict until matching success, and coalesce connected/reconcile duplicate reads. Per-resource request generations and per-consumer applied outcomes keep a newer pending/error/conflict intact when an older read completes, prevent unrelated late subscribers or optional panels from clearing another consumer's failure, and drop unmounted optional consumers from required state. Head resource-fingerprint changes and same-head retries reconcile the owning consumer without duplicate final-event work; stale/out-of-order/scope-changed responses return `skipped`.
- Catalog sync tracks `observedGeneration` versus `appliedGeneration`/applied state separately from stream transport. Delayed or failed reads remain `Syncing...`/`Sync failed` until an awaited reconcile succeeds; same-generation failures retry via bounded heartbeat/manual reconciliation and duplicate in-flight/same-generation work is coalesced. `heads` generation changes recover missed final `catalog.updated` events. EventSource errors probe the existing authorized `GET /api/v1/projects` read; confirmed 401/403 marks catalog `Signed out`, closes the stream, and does not schedule reconnect loops (manual retry can re-establish it).
- High-Code reconciliation fetches the tree and open files at an explicit consistent revision, preserves dirty buffers against base digest (`sha256`) with no false conflict on unchanged remote content, preserves conflicts on real remote change/delete/rename, and retries failed fetches at the same revision.
- Low-Code reconciliation uses the existing version-aware project store, preserves pending/saving drafts and OCC conflict workflow, suppresses remote updates from local undo history, and falls back safely when a selected element disappears.
- Hidden/unmounted panels unsubscribe and lazily reload on open; active jobs keep bounded polling while running. No automatic install, build, OSV scan, DB query, Git operation, or release action is triggered by sync.

## Domain / View Coverage Matrix

| Domain / view | Producer tool or handler | Durable authority | Event / head signal | Frontend consumer |
| --- | --- | --- | --- | --- |
| Project catalog / picker | REST project create/update/delete, MCP `project_create`/`project_update_settings`/`project_delete`, GitHub import | `project.dir/model.yaml` + catalog marker | `catalog.updated`, `project.updated`, `project.deleted` | `subscribeCatalogSync` + `useProjectsStore.reconcileCatalog` |
| Low-Code model / navigator / canvas | MCP `data_*`, `logic_*`, `api_*`, `ui_*`, `project_manage_*`, REST project PUT/migrations/overrides | `model.yaml`, `layout.json`, `.revision.json` | `project.updated` + watcher cross-process model head | `subscribeProjectSync` + `projects-store.handleRemoteProjectEvent` |
| Low-Code schema/ERD/logic/API editors | same model mutators | same canonical model | `project.updated` | shared projects store, selection-safe Studio reconciliation |
| High-Code explorer/editor/search/Quick Open | MCP `source_apply_changeset`, `source_checkpoint`, `source_revert`, REST files changeset/revert, GitHub pull/checkpoint | committed source `.revision.json`/revisions | `source.updated` + `treeDigest` + watcher `source.Head` | `ide-store` sync queue, explicit revision file reads, tree/history invalidation |
| High-Code history/diff | source commits/reverts/checkpoints | committed source revisions | `source.updated` | `ide-store` refreshes history only while visible; open diffs remain pinned |
| High-Code artifacts/reports | REST IDE jobs (`POST /api/v1/projects/:project/ide/jobs`) / MCP `source_job_start` artifact collection, `source_artifact_delete`, `source_report_submit`, `project_report_submit` | artifact registry / High-Code and Low-Code `.reports` dirs | `source.updated`, `resource.updated` (`artifacts`/`reports`) + watcher/head fingerprints | `IdeArtifactsTab` shared project sync (artifacts); active jobs poll while running; report readers (`source_reports_list`, `project_development_status`) read durable files |
| High-Code dependency sidebar | `source_apply_changeset` manifests, `source_dependency_evidence_submit`, `source_dependency_audit` (HTTP MCP start; read-only status on HTTP/stdio), REST changeset/evidence/audit endpoints | source snapshot + dependency evidence/audit records | `source.updated`, `resource.updated` (`dependencies`) + watcher/head fingerprints | `HighCodeDependenciesSidebar` awaits summary refresh; no automatic OSV POST; Low-Code overrides remain model settings |
| Source Control / Git status | canonical source changes, supported Git apply/checkpoint | canonical source + GitHub service | `source.updated` | existing GitHub status refresh (debounced) |
| Preview / runtime status | source/model changes | preview process status + latest canonical revision | `source.updated`, `project.updated`, `heads`/reconcile | `IdePreviewPanel` read-only status refresh; stale badge; explicit restart only |
| Shared project settings / publish governance | REST project PUT, MCP `project_update_settings`; report submission via `project_report_submit` | project model + report directories | `project.updated`, `resource.updated` (`reports`) | projects store/settings; explicit publish/verify action responses (verification receipts and published artifacts are not background-synced resources) |

## Real Browser Verification

Agent-owned isolated fixture: built Go backend + built SPA, real login session, fresh canonical project directory, real HTTP MCP client and a separate `mawam mcp` stdio process against the same directory. Full check data: [`docs/assets/issue-77/verification.json`](assets/issue-77/verification.json).

| Flow | Measured result | Evidence |
| --- | --- | --- |
| Catalog created by stdio MCP while Projects page mounted | visible without reload in **306 ms** after acknowledgement; page marker preserved; 1 catalog EventSource | [before](assets/issue-77/catalog-before.png) · [after](assets/issue-77/catalog-after.png) |
| High-Code source changeset by HTTP MCP | README updated + `SYNC.md` appeared without reload in **153 ms** after acknowledgement; r1 -> r2 | [before](assets/issue-77/highcode-before.png) · [after](assets/issue-77/highcode-after-http.png) |
| High-Code source changeset by separate stdio MCP process | `STDIO.md` appeared without reload in **304 ms** after acknowledgement | included in verification JSON |
| Low-Code screen title changed by stdio MCP | visible in selected Studio screen + header without reload in **304 ms** after acknowledgement | [before](assets/issue-77/lowcode-before.png) · [after](assets/issue-77/lowcode-after.png) |
| Browser offline during remote commit, then reconnects | offline commit not rendered while disconnected; converged automatically after online event in **154 ms** | verification JSON |
| Dirty local buffer + remote edit to same file | local text remained in editor, conflict banner + existing action controls preserved, no overwrite | [conflict](assets/issue-77/highcode-conflict.png) |
| Separate stdio MCP dependency evidence submit while Dependencies sidebar mounted at unchanged model/source | `1 evidence record` visible without reload in **306 ms**; dependency fingerprint changed; **1** summary GET, **1** EventSource total, **0** audit/OSV/job POSTs | [before](assets/issue-77/dependencies-before.png) · [after](assets/issue-77/dependencies-after-evidence-stdio.png) |
| Separate stdio MCP report submit while sidebar mounted | report fingerprint changed at unchanged model/source; **0** sidebar refetches; no automatic execution | verification JSON |
| Hidden/unmounted dependency sidebar during evidence mutation | **0** summary GETs while unmounted; remount fetched once and showed `2 evidence records` in **167 ms** | [remount](assets/issue-77/dependencies-lazy-remount.png) |
| Offline missed evidence event, then online recovery | stale UI while offline; converged to `3 evidence records` in **154 ms** via authoritative head/fingerprint reconciliation | verification JSON |
| Delayed visible dependency fetch | stayed `Syncing...` with old visible data until released; applied in **463 ms**; **1** bounded GET | verification JSON |
| Failed visible dependency fetch + same-head retry | showed `Sync: Sync failed` (never `Up to date`) after 503; Retry applied `5 evidence records` in **156 ms** at identical version/revision/digest; **1** GET on failure + **1** on retry | [failed](assets/issue-77/dependencies-fetch-failed.png) · [retry](assets/issue-77/dependencies-after-retry.png) |
| Catalog sync delayed read | held `Sync: Syncing...` (never `Up to date`) and hid the unapplied project until release; applied in **373 ms** with **1** catalog GET | [pending](assets/issue-77/catalog-status-pending.png) · [applied](assets/issue-77/catalog-status-initial.png) |
| Catalog sync failed read + same-generation retry | 503 showed `Sync: Sync failed` (never `Up to date`); Retry applied in **158 ms** with **1** GET on failure + **1** on retry | [failed](assets/issue-77/catalog-status-failed.png) · [recovered](assets/issue-77/catalog-status-recovered.png) |
| Catalog confirmed auth failure | logout closed the catalog stream; authorized probe returned 401; UI showed `Signed out`; **0** new EventSource attempts during a 1.8 s idle window | [signed out](assets/issue-77/catalog-status-signed-out.png) |

Recorded request/subscription counts: dependency initial **1**, evidence mutation **1**, report while mounted **0**, hidden/unmounted **0**, lazy remount **1**, offline recovery **2**, delayed fetch **1**, failed fetch **1**, retry **1**, total project EventSource requests **1** (bounded), forbidden OSV/audit/job requests **0**; catalog initial EventSource **1**, delayed read **1**, failed read **1**, retry **1**, auth-failure probe **1**, post-auth reconnect attempts **0**.

Focused automated verification (all pass): Go event bus/source head/watcher/syncstate/projectdeps/http/mcpserver focused tests; frontend **21 focused files, 120 tests** covering coordinator outcomes, queued generation-safe source/resource updates, scoped IDE source/model retries, optional-consumer unmount/remount, catalog deferred/failed/retry/heartbeat/auth outcomes, delayed/failed/retried fetches, safety fingerprint/version checks, High-Code sync, Low-Code/artifacts/preview, dependency reviewer findings, and preserved UI; TypeScript build, targeted ESLint `--max-warnings 0`, max-lines gate, and Vite/Go builds.

### Honest boundaries

- Database row mutations, external Git remote-only changes, live third-party services, and toolchain installation progress are not canonical project model/source events. They keep their existing explicit observation/polling contracts or require an explicit user refresh.
- A local uncommitted file in an agent checkout is invisible until an authorized checkpoint/changeset/mutation commits it to canonical Workspace storage.
- Verification receipts and published artifacts remain explicit verify/publish action results read directly by their action surfaces; the background-synced independent resources are dependency evidence/audits, reports, handoff, and job artifacts.
- Realtime sync is invalidation-driven convergence, not live collaborative text editing or exactly-once delivery.
