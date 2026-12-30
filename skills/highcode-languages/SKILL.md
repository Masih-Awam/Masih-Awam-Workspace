---
name: highcode-languages
description: High-Code language guidance for Go, Rust, and Node.js/TypeScript projects, manifests, lockfiles, and test discipline.
---

# High-Code Language Guidance (Go, Rust, Node.js/TS)

## Modular Monorepo & Feature-Based Layout (New Generations)

- Newly generated High-Code repositories are language-native modular monorepos with feature-based boundaries, even when starting with one application. Use the language's native workspace/member mechanism (npm workspaces with a root lockfile; Cargo workspace with a shared root lockfile; Go modules with `cmd/` entrypoints and `internal/features/<feature>/`, using `go.work` only when multiple real modules need coordination) rather than forcing one layout onto every ecosystem.
- Keep thin composition roots/entrypoints, real shared packages only when needed, and no fake empty packages, needless microservices, or duplicate dependencies. SQL/media/CLI/worker repositories use meaningful feature/module structure without unrelated runtime tooling.
- Existing or imported repositories retain their structure and rules; do not migrate them unless the owner explicitly requests migration. Low-Code generators/models are unchanged.
- Discover components statically with `source_workspace_discover` (`root`, `language`, `manifest`, `lockfile`/`lockRoot`, `entrypoint`, workspace membership). Run tasks from the selected component's `taskWorkDir`; root workspace lockfiles apply to member components. Multiple eligible components require explicit selection.
- Go workspace policy: reviewed provisioning always uses `GOWORK=off`; a project-controlled `go.work` is honored only when every local `use` path is validated inside the repository. Rust/npm lifecycle and build-script boundaries remain enforced.

## Manifests & Lockfiles

- **Go**: Preserve `go.mod`, `go.sum`, and explicit `vendor/` if present. Keep packages cohesive and run focused risk-based tests plus `go vet ./...` in your agent environment when Go is available.
- **Rust**: Preserve `Cargo.toml` and `Cargo.lock`. Exclude `target/` from canonical source. Run focused `cargo test` / `cargo check` checks in your agent environment when Cargo is available.
- **Node.js / TypeScript**: Preserve `package.json` and `package-lock.json` (or `npm-shrinkwrap.json`). Exclude `node_modules/` and `dist/` from canonical source.
- **General / Blank**: Arbitrary text/source files are supported for inspection, editing, checkout, and checkpointing even without a runtime profile.

## Dependency Graph, Security Audit & MCP Remediation

- Inspect the exact revision first with `project_dependency_graph` (read-only, no network) and `source_dependency_explain` for root-to-instance paths and reverse impact. Opening the graph never installs, builds, tests, or scans.
- For a real finding, the user must review the paginated Workspace disclosure preview and approve a server-side consent record; approved `source_dependency_audit(action="start")` requires the authenticated Streamable HTTP MCP caller plus that user-approved `consentId` and `confirm=true`. Local stdio `mawam mcp` has no authenticated user identity or shared consent store and fails closed on start; read-only `action="status"` remains available for persisted audits. Never self-approve, pass only `confirm=true`, widen/change coordinates, or reuse consent across a different revision/evidence/root/actor; status inspection remains read-only without consent. Only approved exact public ecosystem/name/version coordinates are sent to `api.osv.dev` (never source files, paths or credentials). Use `source_dependency_diff` for revision before/after changes.
- Verify the advisory source/affected range and actual resolved instance in your own authorized compute. Prefer the smallest compatible supported upgrade via manifest + lockfile together in a `source_checkout` worktree; never blank latest, forced major upgrade, vulnerability suppression, fake version string, or Low-Code `dependencyOverrides` for High-Code.
- Go resolved graphs require revision-bound agent evidence: run `go list -m -json all` and `go mod graph` at the checked-out revision (with trusted toolchain, `GOTOOLCHAIN=local`, controlled `GOWORK`, readonly/offline cache where applicable; no hidden manifest edits), then submit via `source_dependency_evidence_submit`. Go `go.sum` is checksum evidence only, never a selected graph. Cargo metadata (`cargo metadata --format-version 1 --locked --offline`) may be submitted as exact-selection evidence.
- Apply reviewed manifest/lockfile edits with `source_apply_changeset(expectedRevision=...)` or `source_checkpoint` (stale revision must be refreshed/rebased, never overwritten), run only focused risk-based checks in agent-owned compute, submit actual commands/results via `source_report_submit`, then rebuild the graph/diff and request an explicit new audit. Prior scans never transfer clean status across changed revisions. Evidence stays `AGENT_REPORTED`, never `TRUSTED_VERIFIED`; do not auto-publish.

## Agent-Owned Compute Boundary

- Routine dependency installation, lint, typecheck, focused risk-based tests, and optional builds run in your own authorized compute environment (not Workspace sandbox). Full suites or numeric coverage run only on explicit user request. Report your actual environment, exact commands, and results via `project_report_submit` / `source_report_submit`.
