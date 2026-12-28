# Issue #76 Browser Evidence

## Fixture & Environment

- **Agent-owned environment**: Linux x86_64, headless Chromium 1255 (Playwright cache) driven over CDP by a local Node script; no owner infrastructure or GitHub Actions.
- **Baseline**: actual Workspace SPA at the recorded starting dev commit `761ddc8` (the local `dev` head when work began; the issue text referenced `d9b2d42` as an earlier baseline), run before any frontend edit. Screenshots under `baseline/` use a seeded High-Code project (`hc-baseline`, 3 revisions with npm manifest/lockfile) and Low-Code project (`lc-baseline`, frontend React with a client action).
  - Baseline limitation: the Source Control panel shows the real unlinked state (`GitHub App integration is not configured`) because no GitHub repository binding/credentials were present in the agent environment. The pinned `GitHubSourceControlPanel`/`GitHubGraphSection` sources were inspected; the expandable commit graph requires a linked GitHub repository and was not fabricated. The same view is captured after the change for comparison.
- **Final**: deterministic local fixture server (`hc-atlas` r1..r4 with npm monorepo/workspaces, `Cargo.lock` + agent metadata evidence, `go.mod` + agent `go list`/`go mod graph` evidence; `hc-clean`, `hc-states`, `hc-empty`, `lc-atlas`) and a deterministic local mock of the two fixed `api.osv.dev` endpoints. Mock advisory data is explicitly labeled deterministic test data; no live vulnerability result is claimed. All screenshots come from the real backend API and built React SPA.
- **Targeted consent UI rerun after server-side consent change**: the consent dialog screenshots and `consent-ui-verification.json` were re-captured on a deterministic local fixture copy with 55 public coordinates (pagination) and an exclusions fixture. Verified: server `audit-preview` page 1 (`1–50 of 55`) and page 2 (`51–55 of 55`), no consent/audit/OSV request until approval, `POST audit-consents` binds the reviewed `all_eligible` scope/55/digest, `POST audits` uses the returned `consentId` plus `confirm=true` with no coordinates, accurate exclusions (`13` eligible, `6` excluded) and no overflow at `390x844`; 0 console errors. The fixture OSV endpoints remain deterministic mocks; the live native verification below is separate.
- **Live native resolution & remediation run**: `native-verification.json` records actual agent-owned toolchains (`npm 12.2.1` / Node `v24.22.1`, `go1.27.5`, `cargo 1.99.1`) against live public `api.osv.dev` and npm registry. This run used real source-checkout/changeset/evidence/report MCP tools and is summarized below.
- **Themes/viewports**: dark + light at `1440x900`; `1024x768`; `390x844` mobile emulation. Device scale factor 1.

## Screenshot Index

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

## Baseline vs Final Comparison Notes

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
