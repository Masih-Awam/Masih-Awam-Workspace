# Architecture Module Map, Build Boundaries & Benchmark Evidence

Baseline for Issue #103: `d1168c21bfb412c34f8ffb5e2483d4406cb6532d` (post-#102 accepted foundation; #102 acceptance: <https://github.com/Masih-Awam/Masih-Awam-Workspace/issues/102#issuecomment-8224126396>).

## 1. Before / after dependency graph

Flowchart embedded in [architecture.md](../architecture.md) (`docs/assets/diagrams/modular-monolith.svg`). Baseline graph from `go list ./...` had 45 packages with `internal/http` and `internal/mcpserver` importing almost every package, `cmd/mawam` importing both transports plus all services, and feature-to-feature edges embedded in `sourcefiles -> studio/syncstate/workspace`, `projectdeps -> sourcefiles/studio/syncstate`, `github -> sourcefiles/store/studio`, `execbroker -> governance/sourcefiles/workspace/sandboxd`, `publish -> codegen/...`, and `skills -> governance`. After migration the graph retains one Go module and those cohesive packages, while forbidden directions are enforced by `scripts/check-boundaries.mjs` (45 packages, zero forbidden imports, zero cycles; one declared frontend feature edge `studio -> ide` through its public index).

| Layer | Owner | Packages / paths | Allowed imports |
| --- | --- | --- | --- |
| Composition | `cmd/mawam`, `cmd/server`, `cmd/sandbox`, `cmd/connector-*`, `internal/appserver`, `internal/http` composition, `backend/test` E2E | bootstrap/CLI/Daemon/fixtures | any layer |
| Transport | `internal/http` (`server.go`, `routes.go`, handlers), `internal/mcpserver` | HTTP/MCP adapters | any layer; features/platform/shared never import transport |
| Feature: projects/source | `internal/sourcefiles`, `internal/workspace` | canonical source, immutable revisions, workspace discovery, repo-first instructions | shared + platform + same-owner packages |
| Feature: high-code execution | `internal/execbroker`, `internal/execbroker/lsp_trust_identity.go`, `capabilities_metadata.go` | sandboxed jobs, managed SDK/LSP admission, grants, preview/media/verify | shared + platform; explicit edges to governance and projects-source |
| Feature: low-code codegen | `internal/codegen`, `codegen/ir`, `react`, `nodejs`, `nextjs` | Low-Code model -> generated apps | shared + platform + same-owner packages |
| Feature: source control | `internal/github` | GitHub API/sync/grants | shared + platform; explicit edge to projects-source |
| Feature: dependencies | `internal/projectdeps` | dependency graph/audit evidence | shared + platform; explicit edge to projects-source |
| Feature: publishing | `internal/publish` | publication/attestation boundaries | shared + platform; explicit edges to lowcode-codegen and governance |
| Feature: agent skills | `internal/skills` | agentskills.io catalog/installer | shared + platform; explicit edge to governance |
| Feature: governance / identity | `internal/governance`, `internal/oidc` | research policy, OIDC provider | shared + platform |
| Shared contracts | `internal/domain`, `internal/studio`, `internal/syncstate`, `internal/toolchain`, `internal/dependency`, `internal/buildinfo` | pure models, project schema, realtime contracts, lockfile/toolchain contracts, build identity | shared only (never feature/platform/transport) |
| Platform | `internal/config`, `internal/security`, `internal/launch`, `internal/webui`, `internal/sandbox`, `internal/sandboxd`, `internal/connector/*`, `internal/projectdb`, `internal/store`, `internal/oidcclient` | storage adapters, OS isolation (`bwrap`/Landlock/Seatbelt/Windows restricted), connector binaries/protocol, web embed, launch | shared + platform only; never feature/transport |

### Retained modules and rationale

- **`internal/http`** remains the single HTTP transport/composition adapter but route registration was moved out of the central `server.go` into `routes.go`; middleware, CSRF/same-origin guard, RFC 9457 error handling, SSE/preview proxy, OpenAPI and route ordering are untouched. Splitting handler files by domain would be file churn without package-boundary benefit.
- **`internal/mcpserver`** remains a transport adapter with one file per tool domain (`source_tools.go`, `exec_tools.go`, `github_*`, `dependency_*`, `publish_tool.go`, etc.); `server.go` only aggregates resources/tools and uses the same services as HTTP.
- **`internal/sandboxd`** remains the platform owner for native OS isolation, installer trust pins, process/ACL/WFP/Job Object mechanics and Windows/macOS/Linux tags. Security primitives were deliberately not moved or refactored.
- **`internal/execbroker`** remains the high-code execution feature (jobs, grants, LSP, preview, media, verify, metadata status). #102's persisted identity/pairing/trust logic is preserved; the only additive path is metadata-only status discovery (`DiscoverCapabilitiesStatus`) while execution admission continues to call full `DiscoverCapabilities`.
- **`internal/sourcefiles` + `internal/workspace`** remain projects/source owners; #102 revision/digest/instruction discovery contracts are preserved.
- **`apps/src/domain`** retains shared pure model/catalog modules (Low-Code and High-Code both consume project, database, validation, flow and widget contracts) rather than moving 120 files for foldering; IDE-specific `ide.ts`/`artifacts.ts` and `table-variant.ts` moved to their actual owners/shared domain. No React/Zustand imports exist in `apps/src/domain` (checked by boundary guard for moved pure domain modules).
- **`apps/src/features/studio`** remains the cohesive Low-Code Studio feature (editor shells, canvas, widgets, codegen/publish UI); its public entrypoint is `features/studio/index.ts` (lazy pages). **`apps/src/features/ide`** owns the High-Code IDE; **`features/projects`** owns project catalog/wizard UI; **`features/auth`** owns login/session gate.

## 2. Migration map (old -> new / retained)

| Area | Before | After |
| --- | --- | --- |
| Frontend composition root | `apps/src/App.tsx` | `apps/src/app/App.tsx`; route lazy imports come from feature public indexes |
| Feature public entrypoints | absent (deep imports across features) | `features/{auth,ide,projects,studio}/index.ts` lazy components; `studio -> ide` only cross-feature edge via public index |
| Shared panel resize | `features/studio/frontend/{PanelResizeHandle,use-resizable-panels}` | `apps/src/shared/components/panel/*` (used by studio + ide) |
| Shared database UI | `features/projects/{DatabaseForm,CertInput,ConnectorPanel,BrandLogo,OptionCard}` and `features/studio/shell/DatabaseDialog` | `apps/src/shared/components/database/*` |
| Feature state | `store/{ide-store,ide-store-helpers,ide-sync}.ts`; `store/studio-store.ts` | `features/ide/state/*`; `features/studio/state/*` |
| Shared authoritative catalog state | `store/{projects-store,projects-sync}.ts` | `shared/state/*` (used by app shell, projects, ide, studio) |
| Feature API clients | `adapters/{ide-api,ide-workloads-api,ide-artifacts-api,ide-timeline-api}.ts` | `features/ide/api/*`; `features/ide/index.ts` exports public grant/source functions |
| Shared API clients/helper | `adapters/{projects-api,codegen-api}.ts` + duplicated `fetchJSON` in `ide-api.ts` | `adapters/{projects-api,codegen-api,http}.ts`; `ApiResult`/`fetchJSON`/problem parsing centralized |
| IDE domain | `domain/{ide,artifacts}.ts` | `features/ide/domain/*` (pure) |
| Shared widget table contract | `features/studio/editors/ui/shadcn/table-variant.ts` | `domain/table-variant.ts` (pure shared contract) |
| Backend HTTP routes | 230+ route lines inline in `internal/http/server.go` | `internal/http/routes.go` method `registerRoutes` called in original order by `New` |
| Backend metadata status | `DiscoverCapabilities()` full probes/hashes called by `getIDECapabilities`, `LSPManager.Status` | `DiscoverCapabilitiesStatus()` metadata + presence only, Trusted=false + `Evidence` labels; full `DiscoverCapabilities()` remains execution admission |
| Backend packages | monolithic import edges undocumented | classified/owner-mapped in `scripts/check-boundaries.mjs`; no package directory moves required where already cohesive |
| Temporary compatibility shims | none added | none remaining; all imports/tests updated to moved paths |

## 3. Frontend ownership & dependency contract

Allowed dependency direction: `features/* -> shared (components/lib/domain/adapters/state)`, `features/studio -> features/ide (public index only)`, `app -> feature public indexes`. Features must not import app shell or another feature's internals; feature pure-domain modules must not import React/Zustand. `scripts/check-boundaries.mjs --self-test` proves negative cases (deep feature import, feature->app, shell deep import, pure domain React import, undeclared/cyclic feature edge) and positive cases (public index, shared usage); the real run passes with zero violations.

## 4. Build/dev invalidation matrix (implemented in `scripts/build-plan.mjs` + watchers)

- UI edit (`apps/src/**` non-test) -> dev: Vite HMR only; production plan: app typecheck, related tests, SPA build; **never** Go build/sync. Changed `features/ide` affect `ide` and dependent `studio`; `global config/lock/unknown` triggers conservative full fallback.
- Go source/test edit -> dev: non-test Go watcher rebuilds/restarts backend only (test files ignored); production plan: backend build for non-test, tests only for `_test.go`.
- Skills edit -> dev: `sync-webui --skills-only` then backend refresh; production plan: `sync:skills` + backend build; never SPA build. SPA sync is not touched.
- Test-only edit -> plan: `test:web`/`typecheck:test` or `test:backend` only; no production bundle/binary.
- Shared contract/lock/config/unknown path -> conservative full fallback stages.

## 5. Before/after representative benchmarks

Environment: Linux `6.18.60-instabox` x86_64, 4 vCPU, 8 GB RAM, Go 1.27.5, Node 22.23.5, npm 10.9.9, package-lock SHA-256 `a20b0f848ed8e2ac6064cec5a9cd01b3c02b9462b8ca80019423835b2b5f62de`; same SSH agent sandbox, same repo `node_modules` and Go module cache; warm Go build cache unless noted; baseline `d1168c2`, after current working tree. Times are wall-clock ms from `date +%s%3N`; runs shown as sample list, median in parentheses.

| Scenario / command | Baseline d1168c2 | After Issue #103 | Notes |
| --- | --- | --- | --- |
| Go warm no-op `go -C backend build -o ../bin/mawam ./cmd/mawam` | 6974, 134, 115 (median 134) | 101, 111, 109 (median 109) | Go cache already effective; no speedup claimed beyond noise |
| Go cold build fresh disposable `GOCACHE` | 36343, 24793, 21962 (median 24793) | 21981 (1 sample; 336 MB cache; disposable cache removed) | Single sample after run because sandbox `/data` had ~1.1 GB free; variation is normal; no package-splitting speedup claimed |
| Frontend production no-op `npm run build --workspace=...` | 16602, 15785, 15631 (median 15785) | 1197, 1170, 1133 (median 1170) | Baseline ran one global non-incremental `tsc -b` + Vite every time; after incremental app project cache + app-only typecheck |
| UI-only production build (edit `IdeJobsPanel.tsx` + frontend build) | 17846, 14992, 14631 (median 14992) | 3327, 3240, 3353 (median 3327) | After still includes real production Vite bundle; dev path is HMR instead |
| Root production no-op `npm run build` | 20523, 15178, 15414 (median 15414) | 1513, 1576, 1492 (median 1513) | After stage breakdown: web 1214 ms, sync 55 ms no writes, Go 108 ms |
| Root production after UI edit | 15215 | 3674 | After: typecheck+SPA + changed asset sync + Go relink as expected |
| Go leaf edit + `go build` | 819, 832, 803 (median 819) | 857, 812, 806 (median 812) | Essentially unchanged, expected |
| Go build immediately after UI edit without sync | 136 | 122 | UI source edit does not touch Go inputs |
| Sync no-op `node scripts/sync-webui.mjs` | 52, 35, 36 (median 36); rewrote 187 destination files every time | 56, 55, 53 (median 55); **0 files written, 0 mtime changes** | Content hashing costs ~20 ms but removes all unnecessary writes; baseline destructive copy was not no-op safe |
| Skills-only edit sync | 33 ms; **187 destination files had changed mtime** (SPA + all skills recopied) | 44 ms; **1 destination file changed** (only edited skill; SPA untouched, manifest outside dist/skills) | After `--skills-only` never touches SPA destination; Go backend refresh occurs only because skills are embedded |
| UI edit in development | No HMR (baseline `dev` = production `serve-go` sync/build/start; HMR unavailable) | Vite HMR WebSocket update for `/src/features/ide/IdeJobsPanel.tsx` in **152 ms**, 0 backend rebuilds, 0 production builds | Real Vite WS client `vite-hmr` trace; same-origin `/healthz` proxied ok |
| No-op production start `npm start` | Always ran sync + Go build on startup | 330 ms to `/healthz`; binary mtime unchanged (`BIN_REBUILT=0`); sync no writes | `serve-go.mjs` freshness check |
| IDE status/capability metadata (20 calls, fake managed Go SDK+gopls fixture) | `DiscoverCapabilities`: 20 runs 4.6245 s, avg **231.2 ms** (hashes components + executes probes) | `DiscoverCapabilitiesStatus`: 20 runs 5.493 ms, avg **274.6 µs**; 0 marker executions; full admission still probes | Both `/ide/capabilities` and `LSPManager.Status` use metadata path; `DiscoverCapabilities` unchanged at execution admission |

### Skipped-stage evidence

- UI-only HMR trace: Vite WS `{type:"update", updates:[{path:"/src/features/ide/IdeJobsPanel.tsx"}]}`; log contained no backend rebuild and no `vite build`.
- Go-only watcher trace: edit `backend/internal/execbroker/discovery.go` produced second `backend listening` log line; no `vite build`; dev server stayed up.
- Skills-only sync trace: `--skills-only` changed only skill destination; dist mtime preserved (unit test + real skill benchmark).
- No-op sync trace: `webui sync: up to date (no writes)`.
- Production artifact smoke: `npm run build` succeeds; `npm start` serves `HEALTH=ok`, `INDEX_HTTP=200`, `<div id="root">`, index asset, no `@vite/client` dev script; `bin/mawam` embeds SPA/skills; Vite/Node not required at runtime.

## 6. Carryover #102 status/capability optimization

- `backend/internal/http/exec_handlers.go` `getIDECapabilities` and `backend/internal/execbroker/lsp.go` `Status` now call `DiscoverCapabilitiesStatus()` (metadata + cheap presence; no executable probes, no SDK/LSP hashing). `DiscoverCapabilities()` remains the full integrity/pair/probe path called by job start, LSP start, verify and execution admission (`VerifyTrustedAdmission` rejects metadata probes because `Trusted=false`).
- Metadata probes include `evidence` (`last_verified_metadata`, `host_presence_only`, `owner_pinned_metadata_pending_admission`) and clear invalidation: state changes (revision/binding/removal) are read from persisted `toolchains.json` each call; cheap presence checks reject missing/symlink components; `DiscoverCapabilitiesStatus` test proves marker scripts are not executed while full discovery still executes verified tools.
- Regression tests: `backend/internal/execbroker/capabilities_metadata_test.go` (`TestDiscoverCapabilitiesStatusUsesMetadataWithoutProbesOrHashes`, `TestDiscoverCapabilitiesStatusInvalidatesOnPairingChange`) plus existing `TestDiscoverCapabilitiesTruthful`/managed admission tests unchanged.

## 7. Security, compatibility & limitations

- Auth/session/OIDC/CSRF/RFC 9457/OpenAPI/SSE/preview/grants/source revisions/verification/publish contracts unchanged; boundary checker + focused tests cover moved paths and route registration.
- Vite dev proxy is loopback-only by default, allowlists hosts only via explicit `MAWAM_DEV_ALLOWED_HOSTS`, preserves Origin/Host for same-origin checks, and is never present in production build/embed.
- Native Windows/macOS/Linux release packaging paths and workflow triggers were not altered; no CI dispatch, PR, merge, release or issue close performed.
- Native Windows/macOS build/dev scripts were not executed on native runners here (Linux AMD64 only); commands now spawn `process.execPath` with resolved npm CLI JS argv instead of `npm.cmd`, normalize `mawam.exe` paths, and guard spawn/signal errors; Windows/macOS remain NOT RUN. Real managed SDK/LSP strict smoke remains deferred per #102 acceptance. Full repository test suite/coverage was not run (owner-authorized gate remains for later explicit request).


## 8. Review remediation follow-up (narrow build correctness)

- **Clean checkout / embed split:** `backend/internal/webui/embed_prod.go` (`!mawam_dev`, requires real `dist/index.html` at compile time and validates non-empty index) vs `embed_dev.go` (`mawam_dev`, no embedded production SPA; `DistFS=false`). `scripts/dev.mjs` builds backend with `-tags mawam_dev` and runs initial `sync-webui --skills-only`; clean source snapshot (no `node_modules`, `apps/dist`, or `backend/internal/webui/dist`) verified `npm --prefix apps ci --workspaces=false` -> `npm run dev` (Vite proxy healthy), `npm run dev:backend` (direct backend healthy), default production `go build` failing closed without `dist`, and `npm run build` producing real SPA/embedded/binary.
- **Windows npm/command safety:** `scripts/lib/commands.mjs` resolves npm CLI JavaScript (`npm_execpath`/Node install paths) and spawns via `process.execPath` with argv array; no `npm.cmd` direct shell spawn, no shell interpolation. `build.mjs`, `serve-go.mjs`, `dev.mjs`, package `build:backend` normalize platform binary paths (`mawam.exe` on win32); spawn errors checked. Native Windows not run here (Linux AMD64 only).
- **Freshness:** `scripts/lib/spa-freshness.mjs` records complete SPA source-content fingerprint + actual output digest under `node_modules/.cache/mawam/spa-build.json`; `serve-go` rebuilds on stale SPA (edit/deletion/preserved mtime/output corruption), runs content-aware sync, and always invokes cached Go build (no incomplete mtime shortcut). `build.mjs --backend-only` (root `build:backend`) requires existing production SPA and syncs/validates it. Dev watcher shares `scripts/lib/backend-inputs.mjs` covering all non-Go go:embed inputs (templates, codegen runtime/runtime_tests, sandboxd manifests, toolchain lockfiles, agent_installer) plus Go/mod files; ignores tests/testdata/desktop/generated UI outputs; edit/add/delete/rename triggers rebuild, test-only does not. Unit tests cover preserved mtime, deletion, output corruption, test-only, no-op, and embed classifier; actual remote watcher test verified embedded add/delete rebuild and test-only no-rebuild; actual `npm start` test verified no-op skip and stale UI rebuild.
- **Boundary self-test:** `scripts/check-boundaries.mjs --self-test` materializes real `features/ide/index.ts` and asserts exactly one declared edge, undeclared public edge, cycle, unresolved public entrypoint (missing index), deep-import, shell deep-import, and pure-domain React violations. Real graph still passes (45 packages, 1 edge, zero violations); checker fails unresolved internal imports.
- **Metadata evidence honesty:** `capabilities_metadata.go` checks actual Node runtime/npm/TypeScript entrypoints and Node.js prerequisite for `ts-lsp`/`tsc` without hashes/probes; host PATH presence is `StatusBlocked` with `evidence=host_presence_only` (never supported/trusted), managed status uses `last_verified_metadata` only when persisted presence checks pass, missing files use `metadata_presence_failed`, pins remain `owner_pinned_metadata_pending_admission`, metadata probes always `Trusted=false`. LSP status response and IDE footer expose evidence labels. Regression `TestDiscoverCapabilitiesStatusRequiresNodeTSFilesAndPrereq` plus existing metadata tests pass; metadata benchmark stays sub-ms (~0.327 ms avg in updated test).
- No performance benchmark campaign was repeated for this narrow review; prior baseline/after table remains accepted context. Native Windows/macOS and real strict/auth preview flows remain NOT RUN as stated.
