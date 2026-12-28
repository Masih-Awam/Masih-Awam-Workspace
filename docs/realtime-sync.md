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
| `connected` | Initial or reconnected stream snapshot | `version`, `revision`, `treeDigest`, `cursor`, `epoch`, optional `reset`/`reason` |
| `project.updated` | Low-Code/model/catalog metadata changed | `projectId`, `version`, `resource: "model"` |
| `source.updated` | High-Code canonical source revision committed/reverted | `projectId`, `revision`, `treeDigest`, bounded `changedPaths` hints |
| `resource.updated` | Independently stored project resource changed | `projectId`, `resource` (`dependencies`, `artifacts`, `reports`, `handoff`) |
| `project.deleted` | Canonical project removed | `projectId` |
| `catalog.updated` | Authorized catalog membership/metadata may have changed | `resource: "catalog"`, `generation`; no project identifiers |
| `heads` | Visible watchdog/head heartbeat (~20s) | Current authoritative `version`, `revision`, `treeDigest`, cursor/epoch |
| `resync_required` | Last-Event-ID invalid, old epoch, out-of-range, or gap | Authoritative head plus `reset` and `reason` |

`GET /api/v1/projects/{project}/head` returns a lightweight authoritative read-only snapshot: `{projectId, version, revision, treeDigest, cursor, epoch}`. Clients reconcile on every initial connection, reconnect, reset, visibility/online resume, manual retry, and bounded safety head checks. Transport `open` is never treated as data freshness.

### Ordering, catch-up and backpressure

- Bus cursors order events within one bus epoch. The cursor is ordering/recovery metadata, never authorization.
- The stream subscribes before reading the authoritative head snapshot, so a commit racing snapshot capture is either included in `connected` or delivered as a queued event.
- Reconnect always re-reads authoritative heads. Replay is not required for correctness; `Last-Event-ID` gaps/old epochs emit `resync_required`.
- Each subscriber has a bounded queue. A slow subscriber is closed on overflow so EventSource reconnects and reconciles instead of silently losing a final update; canonical writers never block on a client.
- SSE streams revalidate session/access periodically and terminate on logout, revocation, deletion, or access loss. Initial authorization returns the normal 401/403 problem response.
- Reverse proxies must keep response buffering disabled for `/api/v1/projects/*/events` and `/api/v1/catalog/events` (`X-Accel-Buffering: no` is emitted by the server).

## Backend Producers and Cross-Process Observation

- `sourcefiles.Service` publishes `source.updated` after durable changeset, checkpoint, and revert commits; `SubmitReport` and handoff updates publish `resource.updated` after durable writes.
- `FileProjectStore` advances a durable catalog marker after successful project create/mutate/delete; rejected/conflicting writes publish nothing.
- `ProjectWatcher` polls only projects with active SSE subscribers and reads both committed model and source markers (through `sourcefiles.Service.Head`, not raw tree scans/mtimes). It also observes the catalog marker when a catalog stream is active, covering separate `mawam mcp` stdio processes and other process writers.
- `projectdeps.Service` publishes `resource.updated` (`dependencies`) after durable evidence/audit mutations and never triggers an OSV request from invalidation.
- Artifact deletion publishes `resource.updated` (`artifacts`); source changes invalidate revision-bound artifact/static-preview status, while the UI never auto-rebuilds, auto-restarts, or auto-scans.

## Frontend Sync Coordinator

- `apps/src/lib/project-sync.ts` owns at most one EventSource per project and one catalog EventSource per SPA document, refcounted across panels and StrictMode-safe.
- Events are hints: bursts are coalesced (~120ms debounce, bounded max wait), changed paths are unioned, and missing paths/gaps trigger broad open-resource reconciliation. Handlers fetch authoritative data and report `synced`, `conflict`, or `error`; only successfully applied data can produce `Up to date`.
- High-Code reconciliation fetches the tree and open files at an explicit consistent revision, preserves dirty buffers against base digest (`sha256`) with no false conflict on unchanged remote content, preserves conflicts on real remote change/delete/rename, and retries failed fetches at the same revision.
- Low-Code reconciliation uses the existing version-aware project store, preserves pending/saving drafts and OCC conflict workflow, suppresses remote updates from local undo history, and falls back safely when a selected element disappears.
- Hidden/unmounted panels unsubscribe and lazily reload on open; active jobs keep bounded polling while running. No automatic install, build, OSV scan, DB query, Git operation, or release action is triggered by sync.

## Domain / View Coverage Matrix

| Domain / view | Producer tool or handler | Durable authority | Event / head signal | Frontend consumer |
| --- | --- | --- | --- | --- |
| Project catalog / picker | REST project create/update/delete, MCP `project_create`/`project_update_settings`/`project_delete`, GitHub import | `project.dir/model.yaml` + catalog marker | `catalog.updated`, `project.updated`, `project.deleted` | `subscribeCatalogSync` + `useProjectsStore.reconcileCatalog` |
| Low-Code model / navigator / canvas | MCP `data_*`, `logic_*`, `api_*`, `ui_*`, `project_manage_*`, REST project PUT/migrations/overrides | `model.yaml`, `layout.json`, `.revision.json` | `project.updated` + watcher cross-process model head | `subscribeProjectSync` + `projects-store.handleRemoteProjectEvent` |
| Low-Code schema/ERD/logic/API editors | same model mutators | same canonical model | `project.updated` | shared projects store, selection-safe Studio reconciliation |
| High-Code explorer/editor/search/Quick Open | MCP `source_apply_changeset`/`source_checkpoint`? (`source_apply_changeset`, `source_revert`, `source_checkpoint`), REST files changeset/revert, GitHub pull/checkpoint | committed source `.revision.json`/revisions | `source.updated` + `treeDigest` + watcher `source.Head` | `ide-store` sync queue, explicit revision file reads, tree/history invalidation |
| High-Code history/diff | source commits/reverts/checkpoints | committed source revisions | `source.updated` | `ide-store` refreshes history only while visible; open diffs remain pinned |
| High-Code artifacts/reports | job/artifact collection, `source_artifact_delete`, `source_report_submit`, `project_report_submit` | artifact registry / source reports dir | `source.updated`, `resource.updated` (`artifacts`/`reports`) | `IdeArtifactsTab` shared project sync; active jobs poll while running |
| High-Code dependency sidebar | `source_apply_changeset` manifests, `source_dependency_evidence_submit`, `source_dependency_audit`, REST evidence/overrides | source snapshot + dependency evidence/audit records | `source.updated`, `resource.updated` (`dependencies`) | `HighCodeDependenciesSidebar` force-read summary; no automatic OSV POST |
| Source Control / Git status | canonical source changes, supported Git apply/checkpoint | canonical source + GitHub service | `source.updated` | existing GitHub status refresh (debounced) |
| Preview / runtime status | source/model changes | preview process status + latest canonical revision | `source.updated`, `project.updated`, `heads`/reconcile | `IdePreviewPanel` read-only status refresh; stale badge; explicit restart only |
| Shared project settings / publish governance | project PUT, `project_update_settings`, verification/report handlers | project model + verification/report stores | `project.updated`, `resource.updated` (`reports`, `artifacts`) | projects store + existing settings/report panels |

## Real Browser Verification

Agent-owned isolated fixture: built Go backend + built SPA, real login session, fresh canonical project directory, real HTTP MCP client and a separate `mawam mcp` stdio process against the same directory. Full check data: [`docs/assets/issue-77/verification.json`](assets/issue-77/verification.json).

| Flow | Measured result | Evidence |
| --- | --- | --- |
| Catalog created by stdio MCP while Projects page mounted | visible without reload in **153 ms** after acknowledgement; page marker preserved | [before](assets/issue-77/catalog-before.png) · [after](assets/issue-77/catalog-after.png) |
| High-Code source changeset by HTTP MCP | README updated + `SYNC.md` appeared without reload in **152 ms** after acknowledgement; r1 -> r2 | [before](assets/issue-77/highcode-before.png) · [after](assets/issue-77/highcode-after-http.png) |
| High-Code source changeset by separate stdio MCP process | `STDIO.md` appeared without reload in **304 ms** after acknowledgement | included in verification JSON |
| Low-Code screen title changed by stdio MCP | visible in selected Studio screen + header without reload in **305 ms** after acknowledgement | [before](assets/issue-77/lowcode-before.png) · [after](assets/issue-77/lowcode-after.png) |
| Browser offline during remote commit, then reconnects | offline commit not rendered while disconnected; converged automatically after online event in **153 ms** | verification JSON |
| Dirty local buffer + remote edit to same file | local text remained in editor, conflict banner + existing action controls preserved, no overwrite | [conflict](assets/issue-77/highcode-conflict.png) |

Focused automated verification (all pass): Go event bus/source head/watcher/projectdeps/http focused tests; frontend **21 files, 119 tests** covering coordinator lifecycle, High-Code sync, Low-Code/catalog/artifacts/preview, dependency reviewer findings, and preserved UI; TypeScript build, targeted ESLint `--max-warnings 0`, max-lines gate, and Vite/Go builds.

### Honest boundaries

- Database row mutations, external Git remote-only changes, live third-party services, and toolchain installation progress are not canonical project model/source events. They keep their existing explicit observation/polling contracts or require an explicit user refresh.
- A local uncommitted file in an agent checkout is invisible until an authorized checkpoint/changeset/mutation commits it to canonical Workspace storage.
- Realtime sync is invalidation-driven convergence, not live collaborative text editing or exactly-once delivery.
