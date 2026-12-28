# Contributing to Masih Awam Workspace

Mandatory workflow for **every human contributor, AI coding agent, automated agent, and delegated subagent**. Scope: `Masih-Awam-Workspace` only; never alter `Masih-Awam-Nexus` visibility, files, or rules. [`AGENTS.md`](AGENTS.md) is the canonical engineering policy — this guide summarizes the human workflow and never weakens it.

## Contribution Flow at a Glance

```mermaid
flowchart TD
    A["Read AGENTS.md + linked issue"] --> B{"Canonical upstream and push destination PUBLIC?"}
    B -- No or unverifiable --> X["STOP: report exact blocker to owner"]
    B -- Yes --> C{"Owner or external contributor?"}
    C -- Owner --> D["Work on canonical dev; focused tests/typecheck only"]
    D --> H["CONTRIBUTOR handoff on linked issue with exact SHA"]
    H --> R["Independent REVIEWER — APPROVED for exact SHA"]
    R -- Changes requested --> D
    R -- Approved --> P["Open/reopen release PR dev -> main; merge with review protection"]
    P --> W{"Owner explicitly authorizes manual main workflow_dispatch?"}
    W -- No --> S["Stop: no dispatch or release"]
    W -- Yes --> G{"All checks and six AMD64 assets pass?"}
    G -- No --> X1["No tag or release"]
    G -- Yes --> Rel["Publish next patch release"]
    C -- External --> E["Fork/branch from dev: feat|fix|docs/<issue>-slug"]
    E --> F["Focused verification; push branch; open PR to dev with Closes #issue"]
    F --> H2["CONTRIBUTOR handoff + formal PR approval + independent REVIEWER — APPROVED"]
    H2 --> M["Merge into dev; delete merged branch"]
    M --> I["Stays on dev for integration / owner review; no automatic release"]
    I --> S
```

| Role | Branch / PR | Verification during development | Merge requirement |
| --- | --- | --- | --- |
| **Owner** | Commit/push directly to `dev`; no feature branch required. Open `dev` → `main` release PR only after review approval. | Targeted tests/typecheck for the change; never dispatch/rerun CI or run full suites/coverage automatically. | Independent `REVIEWER — APPROVED` comment on the linked issue for the exact head SHA; protected PR merge. |
| **External / non-owner** | Public fork + branch from `dev` (`feat/<issue>-slug`, `fix/<issue>-slug`, `docs/<issue>-slug`); PR targets `dev` with `Closes #<number>`. | Focused tests/typecheck; no CI dispatch; owner-requested full gates are optional. | Contributor handoff, formal GitHub PR approval, and independent `REVIEWER — APPROVED` issue comment for the exact head SHA; delete merged branch. |
| **Reviewer (human or agent)** | Reviews the linked issue, changed code/paths/tests, rules, visibility and standards independently. | Rechecks evidence independently; never approves incomplete work or self-reviews. | Posts `REVIEWER — APPROVED`, `REVIEWER — CHANGES REQUESTED`, or `REVIEWER — BLOCKED` on the original issue. |

## 1. Public Repository Preflight (Fail-Closed)

Canonical upstream: `https://github.com/Masih-Awam/Masih-Awam-Workspace` (`AGPL-3.0-only`). Before modifying or pushing:

```bash
gh repo view Masih-Awam/Masih-Awam-Workspace --json nameWithOwner,visibility
# If pushing to a fork, verify the fork too:
gh repo view <YOUR_USER>/Masih-Awam-Workspace --json nameWithOwner,visibility
```

Proceed only when every push destination is confirmed `PUBLIC`. If `PRIVATE`, `INTERNAL`, unexpected, or unverifiable, stop and report the exact remote/blocker to the owner. Never create or push to private contribution remotes, change visibility automatically, or commit secrets/credentials. Keep [`LICENSE`](LICENSE) and [`NOTICE`](NOTICE) unchanged.

## 2. Two-Branch Workflow & Protected `main`

- **Issue first**: record each coherent feature, bug, or documentation change in a GitHub issue with a diagram and acceptance criteria.
- **Development branch**: owner uses `dev`; external contributors use a fork branch from `dev` and open a PR to `dev`.
- **Review-first merge, CI-last**: implementation review is independent of CI authorization. Approval never authorizes a CI run. Keep release PRs closed while reworking.
- **Protected `main` rulesets** (never weaken or bypass):
  - `Protect main (non-bypassable)` (`id: 29077342`): PR-only merging, resolved review threads, no deletion/force-push; no `required_status_checks`.
  - `Require PR approval (owner PR-only bypass)` (`id: 29078727`): 1 approving review; narrow Repository Admin (`actor_id: 5`) bypass with `bypass_mode: "pull_request"` so owner-authored PRs can merge after independent exact-SHA approval without a second GitHub account. External-contributor PRs still require formal PR approval.
- **After merge**: delete the merged head branch (`delete_branch_on_merge` + `git branch -d <branch>` + `git fetch --prune`). Keep only `main` and `dev` long-lived. Close an issue only after the merged work and any authorized follow-through are complete.

```bash
gh api repos/Masih-Awam/Masih-Awam-Workspace/rulesets          # inspect protection
gh api repos/Masih-Awam/Masih-Awam-Workspace/rules/branches/main
```

## 3. Verification Lanes

Keep these three lanes separate; background sync and routine edits never trigger publication or CI.

| Lane | When | Where checks run | What is required |
| --- | --- | --- | --- |
| **Ordinary focused development** | Every edit, checkpoint, push, PR | Agent-owned compute or local workspace | Risk-based targeted tests/typecheck directly covering the change plus 800-line/OWASP review; no automatic full suite, numeric coverage, OSV scan, install, build, or CI. |
| **Explicit project publication / verification** | User explicitly requests publish/verify for a Workspace project | Existing Workspace project sandbox verifier or server-side trusted verification | Existing project gates only: validation 0 errors/warnings, codegen/build/lint, critical tests with meaningful assertions, security/browser/attestation gates as applicable. Numerical coverage is diagnostic only. Low-Code HTTP MCP/Studio share the verifier; stdio MCP is `codegen_only`; High-Code trusted promotion stays fail-closed until an external attestation verifier exists. |
| **Owner-authorized repository CI & Release** | Owner explicitly authorizes that specific manual `workflow_dispatch` | GitHub-hosted runners | Single `.github/workflows/ci.yml` runs full repository checks, DB/E2E smoke, and six AMD64 CLI/desktop assets only after the owner dispatches it. |

**Full local final gates** (explicit owner request only; never mandatory pre-merge):

| Scope | Commands |
| --- | --- |
| `apps/` | `npm audit`, `npm run lint` (`--max-warnings 0`), `npm run build`, `npm test` |
| `web/` (if changed) | `npm audit`, `npm run lint`, `npm run build`, `npm test` |
| `backend/` | `gofmt -l .` (empty), `go vet ./...`, `golangci-lint run`, `govulncheck ./...`, `go test -race ./...` |
| All files | Max 800 physical lines per source/test file; OWASP Top 10 review on changed code |

If a requested check fails or cannot run, report the exact result/blocker; never bypass it. See [`AGENTS.md`](AGENTS.md) §3 and §6 for the canonical gate rules and [docs/ci-and-releases.md](docs/ci-and-releases.md) for the release workflow.

## 4. Issues, Handoff & Review Comments

Write concise English, **general to details, diagram first**:

| Order | Issue section | Required content |
| --- | --- | --- |
| 1 | **Overview** | Problem/objective and user/system impact |
| 2 | **Execution order — read first** | Dependencies, prerequisites, blockers, ordering |
| 3 | **Diagram** | Current vs expected behavior, flow, sequence, architecture, or tree (Mermaid preferred) |
| 4 | **Scope and technical details** | Affected modules, source permalinks, root cause/reproduction, proposed change, non-goals |
| 5 | **Acceptance criteria** | Observable behavior and regression checks |
| 6 | **Progress and verification** | Branch, commits, focused test evidence, blockers, decisions, PR link |

Never post secrets, credentials, raw agent reasoning, long logs, or exploitable security details in public issues. Use the private security route for vulnerabilities.

**Mandatory contributor handoff** — post on the **original linked issue** after verification (and after each material revision) before requesting review. First line exactly `CONTRIBUTOR — READY FOR REVIEW` or `CONTRIBUTOR — BLOCKED`; structure: (1) Overview + diagram, (2) Implementation details, (3) Verification commands/results/CI/acceptance/limitations, (4) Traceability (branch, exact commit SHA, source permalinks, linked PR), (5) Standards & references with exact section/version and why each applies.

**Mandatory independent reviewer comment** — post on the **same original issue**, first line exactly `REVIEWER — APPROVED`, `REVIEWER — CHANGES REQUESTED`, or `REVIEWER — BLOCKED`; structure: (1) Verdict + diagram, (2) Findings, (3) Verification distinguishing contributor-reported vs independently verified, (4) Required action (or approval rationale), (5) Standards/references + reviewed PR and exact SHA. Reviewers must inspect code/tests/rules/visibility themselves, never invent results, self-review, or add unrelated scope.

<details>
<summary>Copy-paste templates</summary>

````markdown
CONTRIBUTOR — READY FOR REVIEW

Concise objective (1–2 sentences).

```mermaid
flowchart LR
  A["Before"] --> B["After"]
```

### 1. Overview & Implementation Details
- Affected modules/files:
- Decisions & execution order:

### 2. Verification
- Commands & observed results:
- Focused tests/typecheck; residual limitations/blockers:

### 3. Traceability
- Branch / exact commit SHA / source permalinks / PR:

### 4. Standards & References
- `<Standard/Doc (section/version)>` — why it applies.
````

````markdown
REVIEWER — APPROVED

Concise verdict.

```mermaid
flowchart LR
  A["Reviewed scope"] --> B["Verified evidence & standards"] --> C["Verdict"]
```

### Findings & Verification
- Passed / findings / blockers:
- Independently verified vs contributor-reported:

### Required Action
- Approval rationale or ordered blockers/fixes:

### References
- `<Standard/Doc (section/version)>` — why it supports the conclusion.
Reviewed PR `#<number>`, commit `<sha>`.
````

</details>

## 5. Manual CI & Release (Owner-Authorized Only)

- **Only workflow:** [`.github/workflows/ci.yml`](.github/workflows/ci.yml) with **only trigger** `workflow_dispatch`. Pushes, PRs, merges, tags, schedules, and other workflows never trigger CI.
- **No required status reporter:** no commit-status posting, no `statuses: write`; top-level permissions are `contents: read` (only the publish job adds `contents: write`). Runs only on GitHub-hosted runners.
- **Owner dispatch commands** (never run by agents without that specific owner request):
  ```bash
  gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref dev   # optional validation only; never publishes
  gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref main  # all checks + patch release only if every gate passes
  ```
- **Release contract:** a fresh successful `main` dispatch publishes the next patch tag (`v0.1.0`, `v0.1.1`, …), six AMD64 assets (three CLI binaries + three desktop packages) and `checksums.txt`, with attempt-safe artifacts, immutable published releases, stale-`main` rechecks, and fail-closed publication. The only currently published release, `v0.1.0`, contains three CLI binaries plus `checksums.txt`; desktop packages are planned for a future release that satisfies the six-asset contract.
- **Current workflow jobs** (`Frontend Fast Check` and `Backend Fast Check` are job names only, not required status checks): frontend tests/lint/build + web checks + skill sync/max-lines, backend fmt/vet/lint/race + nested Wails checks, security audits, live DB connector tests, E2E app → sandbox → DB smoke, AMD64 CLI/desktop build + native smoke per OS, and main-only publish. See [docs/ci-and-releases.md](docs/ci-and-releases.md#preserved-check-set--release-gates).
