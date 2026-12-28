# Contributing to Masih Awam Workspace

Mandatory workflow for humans and agents. [`AGENTS.md`](AGENTS.md) is the canonical rulebook; deep policy, ruleset IDs, and comment templates live in [`docs/agent-references/contribution-and-release-policy.md`](docs/agent-references/contribution-and-release-policy.md).

![Contribution and release pipeline from public check through review, merge to main, and owner-authorized manual CI](docs/assets/diagrams/contributing-flow.svg)

## Roles

| Role | Branch / PR | Development checks | Merge gate |
| --- | --- | --- | --- |
| **Owner** | Direct commits on `dev` | Focused tests/typecheck | Exact-SHA `REVIEWER — APPROVED` + protected PR |
| **External** | Fork branch → PR to `dev` | Focused tests/typecheck | Handoff + PR approval + `REVIEWER — APPROVED` |
| **Reviewer** | Linked issue + PR | Independent inspection | Posts `REVIEWER — APPROVED / CHANGES REQUESTED / BLOCKED` |

Delete merged external branches immediately. Keep only `main` and `dev` long-lived.

## Public Preflight

Confirm every push destination is `PUBLIC` before editing or pushing:

```bash
gh repo view Masih-Awam/Masih-Awam-Workspace --json nameWithOwner,visibility
```

Stop immediately if any target is `PRIVATE`, `INTERNAL`, or unverifiable. Keep [`LICENSE`](LICENSE) and [`NOTICE`](NOTICE) unchanged.

## Essential Commands

```bash
# Focused checks during development (no full suite required)
cd backend && go test ./internal/<pkg> -run '<TestName>' -count=1
npm --prefix apps test -- test/<path>.test.ts

# Owner-only manual CI (never triggered by agents without explicit request)
gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref dev
gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref main
```

See [CI & Releases](docs/ci-and-releases.md) for the release contract and [agent references](docs/agent-references/contribution-and-release-policy.md) for full local gates and comment templates.
