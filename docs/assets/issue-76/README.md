# Issue #76 Browser Evidence

> **Archive note:** Legacy PNG screenshot binaries referenced below were pruned during the Issue #77 documentation cleanup per owner direction. They remain accessible only through the immutable pre-redesign commit `18c6bb9851fd90653347122705ef56998f3be4bf`; exact links are indexed in [`docs/agent-references/historical-evidence-archive.md`](../../agent-references/historical-evidence-archive.md). The JSON verification records (`verification.json`, `native-verification.json`, `consent-ui-verification.json`, `sidebar/verification.json`) are preserved locally.
> **Final Issue #76 state (sidebar-only correction):** see [Final Sidebar-Only Acceptance (Sidebar-Only State)](#final-sidebar-only-acceptance-sidebar-only-state) and [`sidebar/verification.json`](sidebar/verification.json). The screenshot index under [`sidebar/`](https://github.com/Masih-Awam/Masih-Awam-Workspace/tree/18c6bb9851fd90653347122705ef56998f3be4bf/docs/assets/issue-76/sidebar) is archived at the pinned pre-redesign commit. The older `final/` dedicated-tab screenshots and the top-level `verification.json` / `consent-ui-verification.json` are **superseded historical pre-correction evidence** kept only for traceability. `native-verification.json` remains valid live native verification and is preserved unchanged.

## Final Sidebar-Only Acceptance (Sidebar-Only State)

### Scope

- High-Code Dependencies is now **sidebar-only** in the existing IDE shell: activity-rail `Dependencies` opens the revised sidebar; there is **no** `Open graph` action, **no** Dependencies workspace tab/button, and **no** standalone graph canvas, inspector, Graph/List/Findings/Compare views, or dedicated-tab mount.
- High-Code reuses the shared Low-Code presentation primitives (`DependencyPresentation.tsx`): compact summary card, search, `All` / `Direct` / `Findings` segmented filters, `Critical`/`High`/`Moderate`/`Low`/`Unknown` severity filters with actual counts, expandable package rows (duplicate instances keyed by `instanceId`), advisory cards, `Uses` / `Used by` relationship chips, and on-demand explain.
- Low-Code `DependencyGraphPanel` keeps its behavior, override editor (`Overrides` / `Add`), and truthful status states.

### Fixture & Environment

- **Environment:** agent-owned Linux x86_64; headless Chromium 1255 driven over CDP by `/tmp/opencode/issue76/cdp.mjs`; `1440x900` viewport at device scale 1; light + dark themes; no owner infrastructure or CI.
- **Servers/fixtures (own isolated copies, real Go backend + built React SPA):**
  - **A (`127.0.0.1:18881`)**: fresh copy of `/tmp/opencode/issue76/fixture/final-data` (`hc-atlas` r4, `hc-states` r2, `hc-empty` r1, `hc-clean` r2, `lc-atlas`); served `/tmp/opencode/issue76browser` against `apps/dist` built with `node node_modules/vite/bin/vite.js build`.
  - **B (`127.0.0.1:18882`)**: isolated copy of final-data with `hc-atlas` current source/tree and `.revision.json` switched to revision 3 so the persisted r3 mixed-severity audit (`aud_52bbb82ea4d61ed6787b731c`: 1 critical, 1 high, 1 moderate, 1 unknown) attaches to the sidebar.
  - **C (`127.0.0.1:18883`)**: isolated copy of `/tmp/opencode/issue76/fixture/consent-check-data` (`hc-clean` r3, 55 eligible coordinates) for the paginated consent dialog pages.
- **Deterministic mock OSV:** `querybatch` is a local deterministic mock; screenshots do **not** claim live vulnerability data. Mock data returns a generic `GHSA-xvch-5gv4-984h` finding for every eligible coordinate (the r4 mock scan yields 13 high findings; the `hc-clean` UI rescan yields 1 finding). The initial completed clean fixture audit (`aud_fabb...`, legacy `findings: null` normalized by the store fix) is the whole-scope clean evidence; stale state is produced by expiring persisted `hc-clean` audit `expiresAt` to `2026-12-27T00:00:00Z` and restarting own server A.
- **Failed-scan fixture limitation:** `/tmp/opencode/issue76browser` lacks the documented `issue76-fail-osv` hook (verified by inspection/behavior), and `/tmp/opencode/issue76fixture` self-generates a baseline fixture ignoring `DB_DSN`/`PROJECTS_DIR`. The failed state was therefore produced deterministically with CDP `Fetch` interception: the consent dialog and `POST /dependencies/audit-consents` are real, then `POST /dependencies/audits` is fulfilled with a failed audit record (`aud-failed-demo`, `OSV scan failed: osv_unavailable`); the store retains the prior partial findings as labeled last-known findings. `Fetch` is then disabled and `Retry scan` performs real recovery through the fixture server.
- **Low-Code fixture note:** the real `lc-atlas` API renders its truthful `Unavailable` state (`the sandbox is not configured`) with the `Overrides` editor intact. `lowcode-populated-fixture-{light,dark}.png` are deterministic CDP-Fetch UI-fixture captures supplied by the main agent to show shared rows/cards/Uses-Used-by/overrides presentation; they are labeled fixture data and are not backend data.

### Archived Screenshot Index (`sidebar/`, 42 PNGs, 1440x900; binaries at pinned commit `18c6bb9`, not local)

| Area | Files |
| --- | --- |
| Low-Code actual UI + populated fixture | `lowcode-dependency-panel-{light,dark}.png`, `lowcode-populated-fixture-{light,dark}.png` |
| High-Code initial unscanned r4 sidebar (no Open graph / no Dependencies tab) | `hc-initial-unscanned-{light,dark}.png` |
| Consent dialog + paginated 55-coordinate preview + scanning | `hc-consent-{light,dark}.png`, `hc-consent-paginated-{1,2}-light.png`, `hc-scanning-dark.png` |
| Findings, severity filters, cards, exclusions | `hc-findings-{dark,light}.png`, `hc-finding-card-dark.png`, `hc-exclusions-expanded-dark.png`, `hc-partial-findings-{light,dark}.png`, `hc-severity-findings-light.png`, `hc-moderate-selected-{light,dark}.png`, `hc-critical-selected-light.png`, `hc-finding-cards-dark.png` |
| On-demand explain + relationship chip navigation | `hc-relationship-expanded-light.png`, `hc-relationship-target-light.png` |
| Failed with labeled last-known findings, retry success, remount restore | `hc-failed-lastknown-dark.png`, `hc-retry-success-dark.png`, `hc-remount-restored-light.png` |
| Dirty buffer/tab/scroll preserved across sidebar open/close | `hc-dirty-sidebar-dark.png`, `hc-dirty-preserved.png` |
| Narrow 180px sidebar (actual pointer drag): normal, expanded, consent | `hc-narrow-{normal,expanded,consent}-{light,dark}.png` |
| Incomplete/unsupported/empty/clean/stale states | `hc-states-{light,dark}.png`, `hc-empty-light.png`, `hc-clean-completed-{light,dark}.png`, `hc-clean-rescanned-light.png`, `hc-stale-clean-light.png` |

### Verification Summary (`sidebar/verification.json`)

- **Result:** 112/112 browser checks passed, 42 screenshots (all `1440x900`), **0 console errors** across all scripted flows.
- **Network/state assertions:** no `/dependencies` request before clicking the Dependencies activity button; sidebar open is read-only summary GET (+ persisted audit GET when present); refresh/filter/search perform no OSV/audit POST; explain GET occurs only on row expansion; root selector keeps all 3 roots via catalog, refetches `rootId=npm:.`, and returns to All roots with full `13 direct / 19 total pkgs` summary; consent dialog shows 13 eligible / 6 exclusions (or 1–50 / 51–55 of 55 on fixture C), `POST audit-consents` binds revision/scope/eligibleCount/scopeDigest, `POST audits` sends `consentId` + `confirm:true` and no `coordinates`; failed retry uses same approved scope with no re-preview, shows labeled last-known findings, then real retry recovers; remount/refresh restores partial findings via `GET /audits/:id` and stays labeled `Partial scan`; scope/states never claim `No known vulnerabilities`; stale hc-clean shows `Stale result · r2` + `Last known result for r2. Rescan to refresh.`
- **Mixed-severity fixture B:** severity counts `All (4) | Critical (1) | High (1) | Moderate (1) | Low (0) | Unknown (1)`; highest severity first (`minimist` -> `lodash` -> `tiny-pkg`); `Moderate` includes `lodash` (which also has a High advisory) with its Moderate card; `Critical`/`High` differ; duplicate `pkg-c` rows expand independently; `Uses`/`Used by` chip navigation clears filter/query and expands target.
- **Dirty/scroll:** unsaved `LONG.md` text, dirty tab, and `scrollTop` (~520) preserved after opening/interacting/closing the Dependencies sidebar; sidebar shows `Unsaved changes are not included. Save then refresh.`
- **Narrow geometry:** actual pointer drag of the resize handle to `180px`; in light/dark normal, expanded, and consent states every measured geometry reports `docScrollWidth == innerWidth` (1440), aside `width 180` (`clientWidth 179`, `scrollWidth 179`), and `outOfViewport: []` for all aside + dialog controls.
- **Focused checks (subagent):** `test/features/ide/dependency-graph-ui.test.tsx` + `test/features/ide/high-code-dependencies-sidebar.test.tsx` -> 2 files, 10 tests passed; `tsc -b --pretty false` passed; `vite build` passed; `git diff --check` clean on owned files. **Final main-agent focused verification:** 7 files, 34 tests passed (`dependency-graph`, adapter/store lifecycle, revised UI/sidebar, Low-Code `DependencyGraphPanel` overrides/relationships, existing IDE UI/store); targeted ESLint `--max-warnings 0` passed; `tsc -b` passed; `check-max-lines` passed. Exact commands/results are recorded in `sidebar/verification.json`.
- **Additional post-fix confirmation:** `hc-clean-completed-dark.png` and `hc-states-dark.png` were captured after the `findings: null` normalization fix; `verification.json` includes `postFixNullFindingsHandled: true` and 0 console errors.
- **Limitations/blockers noted:** deterministic mock OSV (no live vulnerability claim, generic mock findings); fail hook absent so failed audit POST is CDP-Fetch deterministic; 55-coordinate pagination uses isolated consent-check-data copy; Low-Code actual API has no sandbox configured; production fixes (null findings normalization, root catalog/refetch, retained-finding label during scanning) were applied by the main agent during this run, not by this subagent.

## Historical Pre-Correction Evidence (Superseded)

The following sections describe the earlier dedicated Dependencies tab/graph/inspector implementation and desktop/mobile captures. Those `final/` screenshots (archived at the pinned pre-redesign commit via [`historical-evidence-archive.md`](../../agent-references/historical-evidence-archive.md)) and the top-level `verification.json` / `consent-ui-verification.json` are **superseded historical evidence** for the prior dedicated-tab design and must not be used as current sidebar-only acceptance evidence. `native-verification.json` (live native toolchain/OSV resolution & remediation run) is not superseded and remains intact and local.


## Historical Fixture & Environment (Superseded)

- **Agent-owned environment**: Linux x86_64, headless Chromium 1255 (Playwright cache) driven over CDP by a local Node script; no owner infrastructure or GitHub Actions.
- **Baseline**: actual Workspace SPA at the recorded starting dev commit `761ddc8` (the local `dev` head when work began; the issue text referenced `d9b2d42` as an earlier baseline), run before any frontend edit. Screenshots under `baseline/` use a seeded High-Code project (`hc-baseline`, 3 revisions with npm manifest/lockfile) and Low-Code project (`lc-baseline`, frontend React with a client action).
  - Baseline limitation: the Source Control panel shows the real unlinked state (`GitHub App integration is not configured`) because no GitHub repository binding/credentials were present in the agent environment. The pinned `GitHubSourceControlPanel`/`GitHubGraphSection` sources were inspected; the expandable commit graph requires a linked GitHub repository and was not fabricated. The same view is captured after the change for comparison.
- **Final**: deterministic local fixture server (`hc-atlas` r1..r4 with npm monorepo/workspaces, `Cargo.lock` + agent metadata evidence, `go.mod` + agent `go list`/`go mod graph` evidence; `hc-clean`, `hc-states`, `hc-empty`, `lc-atlas`) and a deterministic local mock of the two fixed `api.osv.dev` endpoints. Mock advisory data is explicitly labeled deterministic test data; no live vulnerability result is claimed. All screenshots come from the real backend API and built React SPA.
- **Targeted consent UI rerun after server-side consent change**: the consent dialog screenshots and `consent-ui-verification.json` were re-captured on a deterministic local fixture copy with 55 public coordinates (pagination) and an exclusions fixture. Verified: server `audit-preview` page 1 (`1–50 of 55`) and page 2 (`51–55 of 55`), no consent/audit/OSV request until approval, `POST audit-consents` binds the reviewed `all_eligible` scope/55/digest, `POST audits` uses the returned `consentId` plus `confirm=true` with no coordinates, accurate exclusions (`13` eligible, `6` excluded) and no overflow at `390x844`; 0 console errors. The fixture OSV endpoints remain deterministic mocks; the live native verification below is separate.
- **Live native resolution & remediation run**: `native-verification.json` records actual agent-owned toolchains (`npm 12.2.1` / Node `v24.22.1`, `go1.27.5`, `cargo 1.99.1`) against live public `api.osv.dev` and npm registry. This run used real source-checkout/changeset/evidence/report MCP tools and is summarized below.
- **Themes/viewports**: dark + light at `1440x900`; `1024x768`; `390x844` mobile emulation. Device scale factor 1.

### Historical Screenshot Index (Superseded; binaries at pinned commit `18c6bb9`, not local)

| State | Files |
| --- | --- |
| Baseline before UI changes | `baseline/baseline-*` |
| Side-by-side baseline vs final | `comparison/*` |
| High-Code Explorer, Source Control, Revision History (preserved shell) | `final/final-highcode-*-{dark,light}.png` |
| Low-Code FlowCanvas + DependencyGraphPanel (preserved shell / truthful status) | `final/final-lowcode-*-{dark,light}.png` |
| Dependencies sidebar inventory | `final/final-sidebar-dark.png`, `final/final-graph-light.png` |
| Graph, inspector beside canvas, selected path + findings | `final/final-graph-inspector-{dark,light}.png`, `final/final-graph-{dark,light}.png` |
| Consent dialog (exact eligible/exclusion preview), paginated preview pages, active scanning, partial findings, failed + retained last known | `final/final-consent-dark.png`, `final/final-consent-paginated-{1,2}-dark.png`, `final/final-scanning-dark.png`, `final/final-findings-{dark,light}.png`, `final/final-failed-dark.png` |
| Consent dialog at mobile 390 | `final/final-390-consent-light.png` |
| Findings path expansion | `final/final-findings-path-dark.png` |
| Compare revisions (A→B) | `final/final-compare-{dark,light}.png` |
| Dirty and stale states; preserved dirty buffer + editor scroll | `final/final-dirty-dark.png`, `final/final-dirty-preserved.png`, `final/final-stale-dark.png` |
| Inspector dialog at `1024x768` and `390x844`; initial List and explicit Graph at 390 | `final/final-1024-*.png`, `final/final-390-list-light.png`, `final/final-390-detail-light.png`, `final/final-390-graph-light.png` |
| Loading skeletons (sidebar + central tab) | `final/final-loading-sidebar-light.png`, `final/final-loading-tab-light.png` |
| Clean completed scope; empty/unsupported/missing states | `final/final-clean-findings-light.png`, `final/final-states-light.png`, `final/final-empty-light.png` |

`verification.json` records the actual browser checks, console error count (0), network assertions (no dependencies request/OSV request when opening the IDE or graph; lazy chunks on demand), dirty/scroll values, and viewport overflow checks.

## Historical Baseline vs Final Comparison Notes (Superseded)

- Existing 44px activity rail, 260px sidebar, card/background/ring/success/warning/destructive tokens, system fonts, header, workspace strip and footer are unchanged; final adds only the Network icon/sidebar/tab when High-Code.
- Source Control baseline unlinked state and Revision History layout are preserved; the Low-Code FlowCanvas and DependencyGraphPanel keep their established layout. The Low-Code panel now shows truthful scan status (`Loading dependencies...`, `Scan failed`, `Not scanned`, or `No known vulnerabilities` only when the report is actually clean) and retains its Low-Code override form.
- At `390x844` the Dependencies tab hides the aside so the central List/Graph uses the viewport (activity rail + main); the recorded page scroll width never exceeds the viewport.

## Live Native Resolution & Remediation Verification (`native-verification.json`)

- **Fixture**: agent-owned compute outside Workspace sandbox; committed High-Code revisions `r2 → r3` through canonical MCP `source_apply_changeset`. Original `r2` has npm `lodash@4.17.20`, a Go module requiring `github.com/google/uuid v1.6.0`, and a Cargo path workspace (`agent-fix-cargo` + `localdep`).
- **Native tool results**: `npm install --package-lock-only --ignore-scripts --no-audit --no-fund` produced a real lockfile; `go list -m -json all` + `go mod graph` produced module evidence (resolved `github.com/google/uuid v1.6.0`, main module resolved, synthetic Go toolchain pseudo-edges ignored); `cargo generate-lockfile --offline` + `cargo metadata --format-version 1 --locked --offline` produced workspace resolution evidence and lockfile.
- **Live OSV before**: consented preview + `consentId` scoped to `npm:.` at `r2`; live OSV scan completed (`queried=1, succeeded=1, failed=0, auditComplete=true`) with 4 advisories for `lodash@4.17.20` (`GHSA-35jh-r3h4-6jhm`, `GHSA-r5fr-rjxr-66jc`, `GHSA-29mw-wpgm-hmr9`, `GHSA-xxjr-mmjv-4gpg`; 2 high, 2 moderate).
- **Remediation**: canonical `source_checkout` of `r2` (10 files, verified digests) into agent-owned compute; real `npm install --package-lock-only --ignore-scripts --no-audit --no-fund` after updating `lodash` to `4.18.1`; `npm ls lodash --all --package-lock-only` reports `lodash@4.18.1`; canonical `source_apply_changeset` commits `r3`; `source_report_submit` persists revision-bound `AGENT_REPORTED` (`trustedForPublish=false`) report. A canonical `r3` checkout independently re-ran native Go/Cargo resolution and re-submitted revision-bound evidence.
- **Graph/diff**: before/after graph shows `npm:lodash` `4.17.20 → 4.18.1`; `source_dependency_diff` r2→r3 reports changed `npm:lodash` `4.17.20 → 4.18.1` (0 added/removed/unknown); Go/Cargo roots remain resolved at both revisions.
- **Live OSV after**: new consented preview + `consentId` at `r3`; live OSV scan completed (`queried=1, succeeded=1, failed=0, auditComplete=true`) with `findingCount=0`, `distinctAdvisories=0`.
- **Observed timings**: initial changeset 2 ms, initial live audit 1254 ms, remediation changeset 2 ms, after live audit 501 ms.
- **Limitations**: the standalone Cargo path crate root `cargo:services/cargo/localdep` is reported partial (`declared_manifest`) because it has no lockfile/dependencies; the overall graph completeness is therefore partial even though npm/Go/Cargo workspace roots resolve. Reports remain untrusted `AGENT_REPORTED`; no GitHub push/merge or trusted verification is claimed.
