# Issue #76 Browser Evidence

## Fixture & Environment

- **Agent-owned environment**: Linux x86_64, headless Chromium 1255 (Playwright cache) driven over CDP by a local Node script; no owner infrastructure or GitHub Actions.
- **Baseline**: actual Workspace SPA at the recorded starting dev commit `761ddc8` (the local `dev` head when work began; the issue text referenced `d9b2d42` as an earlier baseline), run before any frontend edit. Screenshots under `baseline/` use a seeded High-Code project (`hc-baseline`, 3 revisions with npm manifest/lockfile) and Low-Code project (`lc-baseline`, frontend React with a client action).
  - Baseline limitation: the Source Control panel shows the real unlinked state (`GitHub App integration is not configured`) because no GitHub repository binding/credentials were present in the agent environment. The pinned `GitHubSourceControlPanel`/`GitHubGraphSection` sources were inspected; the expandable commit graph requires a linked GitHub repository and was not fabricated. The same view is captured after the change for comparison.
- **Final**: deterministic local fixture server (`hc-atlas` r1..r4 with npm monorepo/workspaces, `Cargo.lock` + agent metadata evidence, `go.mod` + agent `go list`/`go mod graph` evidence; `hc-clean`, `hc-states`, `hc-empty`, `lc-atlas`) and a deterministic local mock of the two fixed `api.osv.dev` endpoints. Mock advisory data is explicitly labeled deterministic test data; no live vulnerability result is claimed. All screenshots come from the real backend API and built React SPA.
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
| Consent dialog, active scanning, partial findings, failed + retained last known | `final/final-consent-dark.png`, `final/final-scanning-dark.png`, `final/final-findings-{dark,light}.png`, `final/final-failed-dark.png` |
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
