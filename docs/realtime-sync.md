# Realtime Project Synchronization

## Overview

Workspace converges browser tabs, High-Code IDE panels, Low-Code Studio, and the project catalog automatically after a durable canonical commit. The authoritative state is always the committed model, source marker, resource store, or catalog marker; SSE carries invalidation metadata only and never source file contents, secrets, or another user's project identifiers.

```mermaid
flowchart LR
  A["HTTP / MCP HTTP / stdio MCP / UI mutations"] --> B["Atomic durable commit under project lock"]
  B --> C["Local EventBus publish"]
  B --> D["ProjectWatcher (subscribed projects, 250 ms)"]
  B --> E["Durable authority"]
  E --> H["Lightweight heads + resource fingerprints"]
  C --> F["Bounded SSE coordinator (epoch, cursor, 32-event queue)"]
  D --> F
  F --> G["Project SSE / Catalog SSE"]
  H --> I["Frontend shared sync coordinator"]
  G --> I
  I --> J["Authoritative reads at consistent revision/version"]
  J --> K["Apply only to visible resources; preserve drafts/conflicts"]
  K --> L["High-Code IDE · Low-Code Studio · Catalog · shared panels"]
```

**Observed is not applied:**

| Signal | What it proves | What it does not prove |
| --- | --- | --- |
| `EventSource.onopen`, `connected`, `heads` heartbeat (~20s) | Transport is alive and authoritative heads are advertised | That any visible panel has applied the current state |
| `project.updated`, `source.updated`, `resource.updated`, `catalog.updated` | A durable commit happened and invalidated a resource | That a read succeeded or that local state is fresh |
| Handler returns `synced` only after awaited authoritative read/apply | Visible consumer state matches the reconciled revision/version/fingerprint | Nothing about hidden/unmounted panels, which load lazily on open |
| `skipped` / absent resource result | Consumer intentionally did not apply this resource | Never treated as success or as clearing another consumer's state |

## Event Contract

`GET /api/v1/projects/{project}/events` and `GET /api/v1/catalog/events` use the existing same-origin authenticated SSE transport with `text/event-stream`, `Cache-Control: no-cache, no-transform`, `X-Accel-Buffering: no`, and per-frame flush. Every event carries a stable bus `epoch` and monotonically increasing `cursor` (`<epoch>:<seq>`) in both JSON and SSE `id:` metadata.

| Type | Purpose | Key fields |
| --- | --- | --- |
| `connected` | Initial or reconnected stream snapshot | `version`, `revision`, `treeDigest`, `resources`, `cursor`, `epoch`, optional `reset`/`reason` |
| `project.updated` | Low-Code/model/catalog metadata changed | `projectId`, `version`, `resource: "model"` |
| `source.updated` | High-Code canonical source revision committed/reverted | `projectId`, `revision`, `treeDigest`, bounded `changedPaths` hints (max 64 paths / 512 chars) |
| `resource.updated` | Independently stored project resource changed | `projectId`, `resource` (`dependencies`, `artifacts`, `reports`, `handoff`), durable `fingerprint` |
| `project.deleted` | Canonical project removed | `projectId` |
| `catalog.updated` | Authorized catalog membership/metadata may have changed | `resource: "catalog"`, `generation`; no project identifiers |
| `heads` | Visible watchdog/head heartbeat (default ~20s) | Current authoritative `version`, `revision`, `treeDigest`, `resources`, cursor/epoch; catalog generation |
| `resync_required` | `Last-Event-ID` invalid, old epoch, out-of-range, or gap | Authoritative head plus `resources`, `reset`, and `reason` |

`GET /api/v1/projects/{project}/head` returns a lightweight read-only snapshot: `{projectId, version, revision, treeDigest, resources, cursor, epoch}`. `resources` maps `dependencies`, `reports`, `handoff`, and `artifacts` to durable fingerprints derived from bounded metadata (`dependency-data/{evidence,audits}`, High-Code/Low-Code report directories, `source/.handoff.json`, `.execbroker/artifacts/<project>/registry.json`); it never walks the canonical source tree or reads artifact/report payloads. Clients reconcile on every initial connection, reconnect, reset, visibility/online resume, manual retry, and bounded safety head checks. Transport `open` is never treated as freshness.

### Ordering, catch-up and backpressure

- Bus cursors order events within one bus epoch; the cursor is ordering/recovery metadata, never authorization. Source `revision`/`treeDigest` and model `version` are independent authorities — never compare model version to source revision, and never order content digests numerically (use generation/epoch or authoritative re-read).
- The stream subscribes before reading the authoritative head snapshot, so a commit racing snapshot capture is either included in `connected` or delivered as a queued event.
- There is **no durable replay ring**: reconnect always re-reads authoritative heads. Missing/out-of-range/old-epoch `Last-Event-ID` emits `resync_required`; correctness never depends on browser-remembered IDs across page reloads.
- Each subscriber has a bounded 32-event buffer; a slow subscriber is closed on overflow so EventSource reconnects and reconciles instead of silently losing a final update. Canonical writers never block on a client.
- SSE streams revalidate session/access periodically (default 5s) and terminate on logout, revocation, deletion, or access loss. Initial authorization returns the normal 401/403 problem response.
- Reverse proxies must keep response buffering disabled for `/api/v1/projects/*/events` and `/api/v1/catalog/events` (`X-Accel-Buffering: no` is emitted by the server).

## Backend Producers and Cross-Process Observation

- `sourcefiles.Service` publishes `source.updated` after durable `source_apply_changeset`, `source_checkpoint`, and `source_revert` commits; reports (`source_report_submit` and `project_report_submit`) and handoff writes (`source_handoff_update`, or `source_checkpoint` with a handoff) publish `resource.updated` only after atomic persistence succeeds. Rejected/stale writes and failed persistence publish no event.
- `FileProjectStore` advances the durable `.catalog.json` generation marker after successful project create/mutate/delete; rejected/conflicting writes publish nothing.
- `ProjectWatcher` polls only projects with active SSE subscribers (250ms default) and reads authoritative model/source heads plus lightweight independent-resource fingerprints. `sourcefiles.Service.Head` validates the committed/prepared marker under the shared read lock without scanning the tree. Fingerprint changes publish `resource.updated` for changed resources, deduplicated against the bus's last local value. When a catalog stream is active it observes `.catalog.json`, covering separate `mawam mcp` stdio processes and other writers at unchanged model/source revisions.
- `projectdeps.Service` publishes `resource.updated` (`dependencies`) only after durable evidence/audit writes complete and never triggers an OSV request from invalidation. Persistence failures do not publish a durable-success event; failed terminal persistence is reported as `audit_persist_failed` rather than completed, and a failed scan start does not start an OSV query. External evidence writes invalidate the server's graph cache through the durable dependency fingerprint.
- Artifact collection (`source_job_start` / IDE jobs) and deletion (`source_artifact_delete`, REST delete) are observed through the registry fingerprint (`resource.updated` `artifacts` after successful local deletion, watcher for collection/external writers); source changes invalidate revision-bound artifact/static-preview status, while the UI never auto-rebuilds, auto-restarts, or auto-scans.

## Frontend Sync Coordinator

- `apps/src/lib/project-sync.ts` owns at most one EventSource per project and one catalog EventSource per SPA document, refcounted across panels and StrictMode-safe. Unmount/route/project/mode/logout cleanup cancels timers, requests, and subscriptions; late old-project/account responses are rejected by scope/generation guards.
- Events are hints: bursts coalesce (~120ms debounce with bounded max wait), changed paths are unioned, and missing paths/gaps/resets trigger broad open-resource reconciliation. Only actually applied data can produce `Up to date`.
- **Per-resource outcomes:** handlers return scalar results or resource-keyed maps (`base`, `source`, `model`, `dependencies`, ...). Missing keys resolve as `skipped`, never success; a source success is never copied onto a skipped/failed model, and the IDE marks base synced only when both required model and source outcomes are synced. Per-resource request tokens and per-consumer outcomes prevent stale completions from overwriting newer state.
- **Aggregation and late subscribers:** aggregation precedence is `error` → `conflict` → `pending` → `synced`. A newly mounted consumer marks only its own required resources `pending` immediately when its late reconcile starts; another consumer's error remains visible. Unmount removes that consumer's pending contribution without clearing unrelated state, and unmounted/stale completions are ignored.
- **IDE model head recovery:** when a project/connected/reconcile head arrives, `reconcileIdeProjectModel` compares the authoritative `head.version` with the applied model base (including pending base edits, unknown/reset heads, existing conflicts/errors, and `remoteVersion` markers). If behind or unresolved it fetches through `reconcileRemoteProject(..., expectedVersion)` so a stale/behind read fails instead of being reported as synced, preserves dirty model edits on the conflict path, and retries a failed read at the same head. A newer model version at an unchanged source revision therefore cannot be skipped as "Up to date".
- **Catalog sync:** observes catalog `generation` separately from stream transport. Delayed/failed reads stay `Syncing...`/`Sync failed` until an awaited reconcile succeeds; same-generation failures retry via bounded heartbeat/manual reconciliation and duplicate in-flight/same-generation work coalesces. `heads` generation changes recover missed final `catalog.updated` events. EventSource errors probe the authorized `GET /api/v1/projects` read; confirmed 401/403 marks catalog `Signed out`, closes the stream, and stops automatic reconnect loops (manual retry can re-establish it).
- **High-Code reconciliation:** fetches tree and open files at one explicit consistent revision, preserves dirty buffers against base digest (`sha256`) with no false conflict on unchanged remote content, preserves conflicts on real remote change/delete/rename, and retries failed fetches at the same revision.
- **Low-Code reconciliation:** uses the existing version-aware project store, preserves pending/saving drafts and OCC conflict workflow, suppresses remote updates from local undo history, and falls back safely when a selected element disappears.
- Hidden/unmounted panels unsubscribe and lazily reload on open; active jobs keep bounded polling while running. No automatic install, build, OSV scan, DB query, Git operation, preview, or release action is triggered by sync.

## Domain / View Coverage Matrix

| Domain / view | Producer tool or handler | Durable authority | Event / head signal | Frontend consumer |
| --- | --- | --- | --- | --- |
| Project catalog / picker | REST project create/update/delete, MCP `project_create`/`project_update_settings`/`project_delete`, GitHub import | `project.dir/model.yaml` + `.catalog.json` | `catalog.updated`, `project.updated`, `project.deleted` | `subscribeCatalogSync` + `useProjectsStore.reconcileCatalog` |
| Low-Code model / navigator / canvas | MCP `data_*`, `logic_*`, `api_*`, `ui_*`, `project_manage_*`, REST project PUT/migrations/overrides | `model.yaml`, `layout.json`, `.revision.json` | `project.updated` + watcher cross-process model head | `subscribeProjectSync` + `projects-store.handleRemoteProjectEvent` |
| Low-Code schema/ERD/logic/API editors | same model mutators | same canonical model | `project.updated` | shared projects store, selection-safe Studio reconciliation |
| High-Code explorer/editor/search/Quick Open | MCP `source_apply_changeset`, `source_checkpoint`, `source_revert`, REST files changeset/revert, GitHub pull/checkpoint | committed source `.revision.json`/revisions | `source.updated` + `treeDigest` + watcher `source.Head` | `ide-store` sync queue, explicit revision file reads, tree/history invalidation |
| High-Code history/diff | source commits/reverts/checkpoints | committed source revisions | `source.updated` | `ide-store` refreshes history only while visible; open diffs remain pinned |
| High-Code artifacts/reports | REST IDE jobs (`POST /api/v1/projects/:project/ide/jobs`) / MCP `source_job_start` artifact collection, `source_artifact_delete`, `source_report_submit`, `project_report_submit` | artifact registry / High-Code and Low-Code `.reports` dirs | `source.updated`, `resource.updated` (`artifacts`/`reports`) + watcher/head fingerprints | `IdeArtifactsTab` shared project sync (artifacts); active jobs poll while running; report readers (`source_reports_list`, `project_development_status`) read durable files |
| High-Code dependency sidebar | `source_apply_changeset` manifests, `source_dependency_evidence_submit`, `source_dependency_audit` (HTTP MCP start; read-only status on HTTP/stdio), REST changeset/evidence/audit endpoints | source snapshot + dependency evidence/audit records | `source.updated`, `resource.updated` (`dependencies`) + watcher/head fingerprints | `HighCodeDependenciesSidebar` awaits summary refresh; no automatic OSV POST; Low-Code overrides remain model settings |
| Source Control / Git status | canonical source changes, supported Git apply/checkpoint | canonical source + GitHub service | `source.updated` | existing GitHub status refresh (debounced) |
| Preview / runtime status | source/model changes | preview process status + latest canonical revision | `source.updated`, `project.updated`, `heads`/reconcile | `IdePreviewPanel` read-only status refresh; stale badge; explicit restart only |
| Shared project settings / publish governance | REST project PUT, MCP `project_update_settings`; report submission via `project_report_submit` | project model + report directories | `project.updated`, `resource.updated` (`reports`) | projects store/settings; explicit publish/verify action responses (verification receipts and published artifacts are not background-synced resources) |

## Real Browser Verification (Historical Fixture Evidence)

This browser evidence was captured during Issue #77 implementation before the final `c6d9ef12d255ec1a1e7edbc63150a8033e23f9fc` correction. It remains historical measurement evidence for the fixture, not a claim that the final head re-ran the browser matrix. Full check data: [`docs/assets/issue-77/verification.json`](assets/issue-77/verification.json).

Agent-owned isolated fixture: built Go backend + built SPA, real login session, fresh canonical project directory, real HTTP MCP client and a separate `mawam mcp` stdio process against the same directory.

| Flow | Measured result | Evidence |
| --- | --- | --- |
| Catalog created by stdio MCP while Projects page mounted | visible without reload in **306 ms** after acknowledgement; page marker preserved; 1 catalog EventSource | [before](assets/issue-77/catalog-before.png) · [after](assets/issue-77/catalog-after.png) |
| High-Code source changeset by HTTP MCP | README updated + `SYNC.md` appeared without reload in **153 ms** after acknowledgement; r1 → r2 | [before](assets/issue-77/highcode-before.png) · [after](assets/issue-77/highcode-after-http.png) |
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

Focused automated verification reported during the fixture work: Go event bus/source head/watcher/syncstate/projectdeps/http/mcpserver focused tests; frontend **21 focused files, 120 tests**; TypeScript build, targeted ESLint `--max-warnings 0`, max-lines gate, and Vite/Go builds. For the final `c6d9ef1` IDE/late-subscriber correction, the contributor handoff reports **65 focused tests across 8 files** (including `project-sync`, `project-sync-outcomes`, `ide-sync-page`, `consumer-sync-outcomes`, `studio-sync`, `projects-store`, dependency reviewer, artifacts/preview) plus typecheck, targeted lint, max-lines, and diff checks; the independent reviewer did not rerun tests/browser.

### Honest boundaries

- Database row mutations, external Git remote-only changes, live third-party services, and toolchain installation progress are not canonical project model/source events. They keep their existing explicit observation/polling contracts or require an explicit user refresh.
- A local uncommitted file in an agent checkout is invisible until an authorized checkpoint/changeset/mutation commits it to canonical Workspace storage.
- Verification receipts and published artifacts remain explicit verify/publish action results read directly by their action surfaces; the background-synced independent resources are dependency evidence/audits, reports, handoff, and job artifacts.
- Realtime sync is invalidation-driven convergence, not live collaborative text editing or exactly-once delivery. No automatic execution (install, build, OSV scan, DB query, Git operation, preview, publish, or release) is triggered by sync.
