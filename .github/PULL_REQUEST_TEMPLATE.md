## Linked Issue

<!-- Use a GitHub closing keyword directly before the issue reference (e.g. Closes #25). -->
Closes #

## Summary & Diagram

<!-- Concise summary of what changed and why. Include a Mermaid diagram or directory tree if architecture/flow changed. -->

## Change Scope & Non-Goals

- **Affected areas**: <!-- e.g. apps/, backend/, web/, docs/, .github/ -->
- **Non-goals / out of scope**:

## Verification & Quality Gates

Record the exact commands run on this branch and their observed results (do not omit failures or unrun checks). Development uses focused tests/typecheck only; full suites, numeric coverage, and CI are run only when the owner explicitly requests them (no automatic percentage coverage gate, no mandatory pre-merge CI):

| Scope | Check | Result |
| --- | --- | --- |
| Focused development | Targeted tests/typecheck for changed behavior | |
| Final local gates — explicit owner request only (not mandatory for merge) | `apps/`: `npm audit` / `npm run lint` / `npm run build` / `npm test`; `web/` if modified: `npm audit` / `npm run lint` / `npm run build` / `npm test` | |
| Final local gates — explicit owner request only (not mandatory for merge) | `backend/`: `gofmt -l .` / `go vet ./...` / `golangci-lint run` / `govulncheck ./...` / `go test -race ./...` | |
| Files | Max 800 physical lines per source/test file; OWASP Top 10 review | |
| CI | Owner-authorized manual `workflow_dispatch` only: optional `dev` validation or `main` release (never dispatched/rerun by agents without explicit owner request; release publishes only if all checks/assets pass) | |

## Risks & Residual Limitations

<!-- Note any deployment impact, admin-only steps, or residual limitations. -->

## Mandatory Compliance Checklist

- [ ] Verified upstream (`Masih-Awam/Masih-Awam-Workspace`) and push remote/fork are `PUBLIC` via GitHub metadata.
- [ ] Read and followed `AGENTS.md` and `CONTRIBUTING.md` (architecture, foldering, `test/` placement, security standards, 800-line limit).
- [ ] No secrets, credentials, or unrelated refactors included.
- [ ] `LICENSE` and `NOTICE` preserved unchanged.
- [ ] Developed on the correct branch per `CONTRIBUTING.md` (`dev` for owners; dedicated branch from `dev` for external contributors); no direct pushes to `main` or self-merge.
- [ ] Did **not** trigger, rerun, or enable automatic CI/Actions unless the owner explicitly requested that specific run; independent implementation approval alone does not authorize CI.
- [ ] Ran focused tests/typecheck only during development; full suites/numeric coverage were run only on explicit owner request (no mandatory coverage percentage gate).
- [ ] Posted mandatory `CONTRIBUTOR — READY FOR REVIEW` (or `CONTRIBUTOR — BLOCKED`) handoff comment on the linked issue (diagram-first, evidence, commit SHA, standards references).

> Merge requires an independent `REVIEWER — APPROVED` comment on the linked issue for the exact head SHA (focused development verification + review); pre-merge CI and full local quality gates are **not** mandatory. External-contributor PRs also require formal GitHub PR approval; owner-authored PRs may use the narrow approval-only PR-only bypass (`owner-authorized merge policy`). After merge, an explicit owner-authorized manual `main` CI & Release dispatch (`.github/workflows/ci.yml`, `workflow_dispatch` only) runs all checks and publishes only if every check and AMD64 asset verification passes. On merge, delete the merged head branch (`delete_branch_on_merge`) and prune the local branch (`git branch -d <branch>` + `git fetch --prune`).
