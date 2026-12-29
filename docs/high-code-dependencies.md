# High-Code Dependencies

Inspect lockfile dependencies and run explicit consent-gated OSV vulnerability scans directly in the **IDE Dependencies sidebar**.

> There is no dedicated Dependencies workspace tab or graph canvas. All High-Code dependency inspection lives in the activity-rail sidebar.

![High-Code dependency flow from committed revision to read-only IDE sidebar, explicit user consent for public package coordinates, api.osv.dev, and findings for remediation](assets/diagrams/highcode-dependencies-flow.svg)

## IDE Sidebar UI

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/showcase/dependencies-sidebar-dark.png">
  <img src="assets/showcase/dependencies-sidebar-light.png" alt="High-Code IDE Dependencies sidebar showing the Atlas Commerce npm manifest with 7 direct packages, search and filters, and an explicit Not scanned status" width="320">
</picture>

The sidebar reads the committed lockfile; the demonstration fixture shows 7 direct packages (`dayjs`, `lodash`, `nanoid`, `tsx`, `typescript`, `vitest`, `zod`). No vulnerability result is claimed until the user explicitly consents to an OSV scan.

Opening the sidebar runs **zero** installs, builds, shells, or network scans.

## Supported Manifests

| Ecosystem | Files | Notes |
| --- | --- | --- |
| **npm** | `package.json` + `npm-shrinkwrap.json` or lock v2/v3 | Workspaces, duplicates, aliases |
| **Cargo** | `Cargo.toml` + `Cargo.lock` | Optional `cargo metadata` evidence |
| **Go** | `go.mod`, `go.work`, `go.sum` | Agent `go list`/`mod graph` evidence resolves graph |
| **Other** | e.g. `yarn.lock`, `pnpm-lock.yaml`, `requirements.txt` | Reported truthfully as unsupported |

## Truthful Audit States

| State | Meaning |
| --- | --- |
| `not_scanned` | No scan run for this revision |
| `scanning` | Active scan in progress |
| `completed` | Full resolved scope queried (`No known vulnerabilities` only here with 0 findings) |
| `partial` | Incomplete coverage or exclusions |
| `failed` / `stale` | Error/timeout or past 24h TTL; explicit retry only |
| `unsupported` | Ecosystem/lockfile cannot be audited |

## Workflow

1. Open the **Dependencies** sidebar to inspect packages and filters.
2. Click **Scan for vulnerabilities**, review the exact public coordinates sent to `api.osv.dev`, and approve.
3. Remediate findings via `source_checkout` / `source_apply_changeset`, then re-scan the new revision.

Cache identity, rate limits, error codes, and API surface live in [`docs/agent-references/verification-and-platform-evidence.md`](agent-references/verification-and-platform-evidence.md).
