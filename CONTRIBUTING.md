# Contributing to Masih Awam Workspace

Mandatory contribution policy for **every human contributor, AI coding agent, automated agent, and delegated subagent**.

**Scope:** `Masih-Awam-Workspace` only. `Masih-Awam-Nexus` is a separate private repository; its visibility and contribution rules must not be altered here.

## Required Contribution Flow

```mermaid
flowchart TD
    A["Read AGENTS.md and applicable repository rules"] --> B{"Workspace upstream and contribution remote verified public?"}
    B -- No or unverifiable --> X["STOP: report exact blocker to owner"]
    B -- Yes --> C["Create or select GitHub issue"]
    C --> D{"Owner?"}
    D -- Yes --> E1["Implement on dev (focused tests/typecheck only; no CI dispatch; keep release PR closed)"]
    E1 --> R1["CONTRIBUTOR handoff -> Independent implementation review"]
    R1 -- Changes requested --> E1
    R1 -- Approved --> PR1["Open/reopen PR dev -> main + independent REVIEWER — APPROVED for exact SHA"]
    PR1 --> L["Merge dev -> main without mandatory CI"]
    L --> W["Owner-authorized single manual CI & Release on main"]
    W --> G{"All checks and assets pass?"}
    G -- No --> X1["Stop: no tag or release"]
    G -- Yes --> P1["Publish next patch release"]
    P1 --> M["Update/close linked issue with verification evidence"]
    D -- No --> E2["Fork/branch from dev & implement (focused verification; no CI dispatch)"]
    E2 --> I["Push branch & open PR to dev"]
    I --> Q["CONTRIBUTOR handoff comment on linked issue"]
    Q --> R["Independent REVIEWER — APPROVED + formal approval (no mandatory pre-merge CI)"]
    R --> P2["Merge into dev & delete merged branch"]
    P2 --> M
```

---

## 1. Public Repository Preflight (Mandatory)

Canonical upstream: `https://github.com/Masih-Awam/Masih-Awam-Workspace` (`AGPL-3.0-only`).

Before modifying or pushing Workspace code:

- **Identify remotes**: Check the upstream repository and actual push destination (including any fork).
- **Verify public visibility via GitHub metadata** (local directory names or remote URLs alone are NOT proof):
  ```bash
  gh repo view Masih-Awam/Masih-Awam-Workspace --json nameWithOwner,visibility
  # If pushing to a fork, verify the fork as well:
  gh repo view <YOUR_USER>/Masih-Awam-Workspace --json nameWithOwner,visibility
  ```
- **Fail-closed gate**: Proceed **only** when visibility is confirmed `PUBLIC`. If `PRIVATE`, `INTERNAL`, unexpected, or unverifiable, **STOP** and report the exact repository and blocker to the owner.
- **Hard prohibitions**:
  - Never create, use, or push Workspace contributions to private remote repositories.
  - Never automatically change repository visibility or publish private material.
  - Never commit or expose secrets or credentials.
- **License & Attribution**:
  - Preserve [LICENSE](LICENSE) and [NOTICE](NOTICE) unchanged.
  - Local working copies are permitted. This public-remote gate is a Workspace contribution policy; AGPL-3.0-only obligations remain governed by [LICENSE](LICENSE) (including Sections 5, 6, and 13) without extra licensing restrictions.

---

## 2. Mandatory Repository Rule Compliance

[AGENTS.md](AGENTS.md) is the engineering source of truth. This guide references — and never replaces or weakens — its rules. All AI coding agents and delegated subagents MUST read [AGENTS.md](AGENTS.md) before planning or editing.

| Rule Area | Required Compliance |
| --- | --- |
| **Architecture** | Clean Architecture (`components -> store/hooks -> domain`), SOLID, DRY, YAGNI, inward dependencies, registries, scoped changes |
| **Foldering & Generated Code** | Feature-based / framework-standard layout ([docs/generated-code-layout.md](docs/generated-code-layout.md)), barrel exports (`index.ts`), strict separation of `apps/`, `backend/`, `web/`, and `docs/` |
| **Tests & File Size** | Application-root `test/` directories (`apps/test/`), discoverable & typechecked; max **800 physical lines** per source/test file |
| **Frontend / Backend** | `apps/`: shadcn/ui (`new-york`) + Tailwind v4 + lucide + Zustand, English UI, single origin (`:8787`); `backend/`: Go + Fiber + GORM, SQLite WAL, `HttpOnly` session cookie + `sameOriginJSON`, sandbox connectors |
| **Infrastructure / Security** | RFC 9457 (`application/problem+json`), W3C Trace Context (`traceparent`), ISO 8601 UTC logs, OWASP security headers, OpenAPI 3.1.0 + Scalar `/docs` |
| **Assets & UI** | Clean visual assets, visual bans & strict UI scope discipline |
| **Verification Gates** | Development: focused tests/typecheck only; no automatic full suites/coverage; full `apps/`, `web/`, and `backend/` quality gates in [AGENTS.md](AGENTS.md) §3 and §6 only on explicit owner request; never trigger CI without explicit owner request. Merge after independent review does not require mandatory CI; the owner-authorized manual `main` workflow gates release publication |

- **No unrelated refactors**: Keep changes strictly within the linked issue's scope.
- **Conflict escalation**: If an existing rule conflicts with framework tooling or actual repository structure, document the conflict and ask the maintainer — never silently invent an exception.

---

## 3. Two-Branch Workflow (`main` + `dev`)

1. **Issue first**: Record meaningful features, changes, and bugs in a GitHub issue (one primary issue per coherent change).
2. **Owner vs External Contributor**:
   - **Owner**: works, commits, and pushes **directly on `dev`** (no per-task feature branch or PR required) using **focused tests/typecheck only**, keeping release PRs closed until independent implementation review, and **never triggering/rerunning CI, dispatching Actions, enabling automatic triggers, or running full suites/numeric coverage** unless the owner explicitly asks for that specific run. Independent implementation approval does **not** authorize CI. After explicit implementation approval (`REVIEWER — APPROVED` for the exact head SHA), open/reopen the `dev` → `main` release PR and merge through required PR protection without mandatory CI or duplicate full local gates. After merge, only an explicit owner-authorized manual `main` CI & Release dispatch runs all checks and publishes only if every check and asset passes.
   - **External / non-owner contributors**: MUST use a **public fork** and a dedicated branch from `dev` (`feat/<issue>-short-description`, `fix/<issue>-short-description`, `docs/<issue>-short-description`) and open a PR targeting **`dev`**. During development run focused tests/typecheck only and do not dispatch CI; CI is executed only when the owner explicitly requests it. Merge requires focused verification, handoff, formal approval, and independent `REVIEWER — APPROVED`; CI/full gates are optional, not mandatory merge blockers.
3. **Protected `main` rules**:
   - NEVER commit directly on `main`, push/force-push `main`, or bypass non-bypassable `main` rulesets (`id: 29077342`).
   - Ruleset `29077342` keeps PR-only merging, review-thread resolution, and deletion/non-fast-forward protection, with no `required_status_checks` (removed by owner policy). Owner release PRs (`dev` → `main`) may use the narrow approval-only PR-only bypass (`actor_id: 5`, `bypass_mode: "pull_request"`) after independent `REVIEWER — APPROVED` for the exact head SHA. Releases remain gated by the owner-authorized manual `main` workflow.
4. **Quality gates — focused during development, full only on explicit owner request**:
   - During development, run only targeted tests and typecheck directly covering the change, and record those commands/results in the handoff. Do **not** run full suites, numeric coverage, `npm audit`, full lint/build, or full Go race suites automatically; there is no mandatory percentage coverage gate and no mandatory duplicate full local suite.
   - When the owner explicitly requests full local verification (not mandatory for merge), run and record:

| Scope | Final Gate Commands (explicit owner request only; not mandatory for merge) |
| --- | --- |
| **`apps/`** | `npm audit`, `npm run lint` (`--max-warnings 0`), `npm run build` (`tsc -b && vite build`), `npm test` |
| **`web/`** *(if modified)* | `npm audit`, `npm run lint`, `npm run build`, `npm test` |
| **`backend/`** | `gofmt -l .` (empty), `go vet ./...`, `golangci-lint run`, `govulncheck ./...`, `go test -race ./...` |
| **All files** | Max 800 physical lines per source/test file; OWASP Top 10 security check on changed code |

   If a requested check fails or cannot run locally, report the exact blocker rather than bypassing it. Owner-authorized unified CI runs the complete check set on GitHub-hosted runners, not in a Workspace project sandbox or on owner infrastructure, and gates automatic release publication. A `dev` validation dispatch and full local gates are optional and never mandatory pre-merge blockers.
5. **Pull Requests**:
   - **External PRs** target upstream `dev` using `.github/PULL_REQUEST_TEMPLATE.md` (`Closes #<number>`), require a `CONTRIBUTOR` handoff comment, formal GitHub PR approval, and an independent `REVIEWER — APPROVED` issue comment for the exact head SHA before merge. Owner-requested CI/final gates are optional, not mandatory merge blockers.
   - **Owner release PRs** target `main` from `dev` and may use the narrow approval-only PR-only bypass (`actor_id: 5`, `bypass_mode: "pull_request"`) after independent `REVIEWER — APPROVED` for the exact head SHA; pre-merge CI and full local gates are not mandatory. After merge, releases are gated by an explicit owner-authorized manual `main` CI & Release run that publishes only if all checks and assets pass.
   - **Post-merge branch cleanup**: Once an external PR is merged into `dev`, delete the merged head branch immediately (`delete_branch_on_merge` + `git branch -d <branch>` + `git fetch --prune`). Keep only `main` and `dev` long-lived.

---

## 4. GitHub Issue Documentation Standard (General to Details, Diagram First)

Write issues in concise English. Prefer **Mermaid diagrams and directory trees**, then short tables/checklists; use prose only for necessary context.

```mermaid
flowchart LR
    A["Overview / impact"] --> B["Dependencies / order"]
    B --> C["Diagram"]
    C --> D["Technical details"]
    D --> E["Acceptance criteria"]
    E --> F["Progress / evidence"]
```

| Order | Section | Required Information |
| --- | --- | --- |
| **1** | **Overview** | Problem/objective and user/system impact |
| **2** | **Execution order — read first** | Dependencies, prerequisites, blockers, and execution order (`None` if independent) |
| **3** | **Diagram** | Current vs expected behavior, flow, sequence, architecture, or directory tree |
| **4** | **Scope and technical details** | Affected modules, source permalinks, root cause, proposed change, and non-goals |
| **5** | **Acceptance criteria** | Observable behavior and regression checks |
| **6** | **Progress and verification** | Branch, meaningful steps, commits, test evidence, exact blockers, decisions, and PR link |

**Public issue hygiene & security:**
- Do NOT dump raw agent reasoning, long logs, credentials, or sensitive information into public issues. Summarize actionable steps and results with safe links.
- Do NOT publish exploitable security vulnerability details in public issues; use the repository's private security reporting route (or contact the maintainer privately) first.

---

## 5. Mandatory Contributor Handoff Comment

Every contributor (human, agent, bot, or delegated subagent) MUST post a completion/handoff comment on the **original linked GitHub issue** after implementation and verification, before requesting review. A PR description, commit message, checklist tick, or chat report alone is NOT sufficient. Post another handoff comment after each material revision submitted for re-review; retain the history. If work is incomplete, explicitly report the blocker instead of declaring completion.

- **First line**: `CONTRIBUTOR — READY FOR REVIEW` or `CONTRIBUTOR — BLOCKED`.
- **Format**: Diagram-first (meaningful Mermaid diagram or directory tree before detailed explanation), general to details, concise English.
- **Standards citations**: Cite relevant official standards and primary documentation (e.g., RFC sections, OWASP guidance, official framework/tool docs, or repository rules) with exact document/section/version and why each applies. Never invent sources; if no external standard applies, explain why and cite the relevant repository rule or tool docs.

```mermaid
flowchart LR
    A["Problem / objective"] --> B["Before and after diagram"]
    B --> C["Implementation details"]
    C --> D["Verification and traceability"]
    D --> E["Applicable standards and sources"]
```

| Order | Required Content |
| --- | --- |
| **1** | **Overview and diagram**: What changed, why, and before/after behavior or implementation flow |
| **2** | **Implementation details**: Affected modules, root cause, changes, decisions, and execution order |
| **3** | **Verification**: Actual commands, results, regression tests, CI links, acceptance criteria, and unresolved limitations/blockers |
| **4** | **Traceability**: Branch, exact commit SHA, source permalinks, and linked PR |
| **5** | **Standards and references**: Authoritative sources supporting the implementation and how each applies |

<details>
<summary>Copy-paste CONTRIBUTOR handoff template</summary>

````markdown
CONTRIBUTOR — READY FOR REVIEW

Brief objective statement (1-2 sentences).

```mermaid
flowchart LR
    A["Before"] --> B["After"]
```

### 1. Overview & Implementation Details
- Affected modules / files:
- Decisions & execution order:

### 2. Verification & Acceptance Criteria
- Commands & results:
- CI & acceptance checklist status:
- Residual limitations / blockers:

### 3. Traceability
- Branch: `<branch>`
- Commit SHA: `<sha>`
- Source permalinks:
- PR: `#<number>`

### 4. Standards & References
- `<Standard / Doc (Section/Version)>` — why it applies to this change.
````

</details>

---

## 6. Mandatory Independent Reviewer Comment

Every reviewer (human or agent) MUST independently verify the linked issue's original scope and acceptance criteria against the submitted PR/commit, read all relevant changed code and affected execution paths/tests, check applicable repository rules, recheck repository visibility and authorization, and compare the implementation with relevant authoritative standards. Never rely solely on the contributor's summary or reported test results.

Post a review comment on the **same original GitHub issue** for each review submission, even when a formal PR review is also submitted. Use **exact** first-line headings without round numbers:

- `REVIEWER — APPROVED`
- `REVIEWER — CHANGES REQUESTED`
- `REVIEWER — BLOCKED` (when required evidence/access is unavailable)

```mermaid
flowchart TD
    A["Contributor handoff on linked issue"] --> B["Independently inspect code and acceptance criteria"]
    B --> C["Compare against applicable standards and verify evidence"]
    C --> D{"Meets scope and acceptance criteria?"}
    D -- Yes --> E["REVIEWER — APPROVED: diagram + rationale + references"]
    D -- No --> F["REVIEWER — CHANGES REQUESTED: diagram + blockers + references"]
    D -- Evidence unavailable --> G["REVIEWER — BLOCKED: exact missing evidence"]
    F --> H["Contributor fixes and posts updated handoff"]
    G --> H
    H --> B
    E --> O{"Owner-authored PR?"}
    O -- Yes --> I1["Owner-authorized PR merge without formal self-approval"]
    O -- No --> I2["Formal GitHub approval + authorized merge"]
    I1 --> D2["Delete merged branch"]
    I2 --> D2
    D2 --> J["Close issue with final evidence"]
```

| Order | Required Content |
| --- | --- |
| **1** | **Verdict and diagram**: Reviewed behavior, accepted flow, or current vs expected fix flow |
| **2** | **Findings**: Concrete accepted/rejected criteria, affected source permalinks, root causes, and impact |
| **3** | **Verification**: Independently observed CI/test evidence, checks performed, and limitations (distinguish contributor-reported vs independently verified) |
| **4** | **Required action**: For rejected/blocked work, exact blockers, prerequisites, execution order, proposed correction, and checklist; for approved work, concise approval rationale |
| **5** | **Standards and references**: Authoritative source links with specific section/requirement supporting each material conclusion, plus reviewed PR and exact commit SHA |

**Reviewer rules:**
- Never invent test results, approve incomplete work, self-review a contribution as independent, or add unrelated scope to prevent acceptance.
- **Owner-authorized merge policy**: Owner-authored PRs do not require a second GitHub account for formal self-approval (using the narrow approval-only PR-only bypass after `REVIEWER — APPROVED` on the linked issue for the exact head SHA). Pre-merge CI and full local gates are not mandatory; release publication remains gated by an owner-authorized manual `main` workflow. External-contributor PRs still require formal GitHub PR approval in addition to `REVIEWER — APPROVED`.
- Approval does not authorize bypassing non-bypassable branch protection or closing an unmerged issue; close the issue only after the approved PR is merged and required verification is complete.
- Once `REVIEWER — APPROVED` is posted and the PR is merged, delete the merged head branch (`delete_branch_on_merge` + local `git branch -d <branch>` and `git fetch --prune`); never delete `main` or unmerged active branches.
- Keep public comments safe for disclosure (no secrets or exploitable security details).

<details>
<summary>Copy-paste REVIEWER comment template</summary>

````markdown
REVIEWER — APPROVED

Concise verdict statement (or use `REVIEWER — CHANGES REQUESTED` / `REVIEWER — BLOCKED`).

```mermaid
flowchart LR
    A["Reviewed scope"] --> B["Verified evidence & standards"] --> C["Verdict"]
```

### Findings and verification
- **Passed:**
- **Findings / blockers (if any):**
- **Independent verification:** Distinguish contributor-reported results from independently verified checks.

### Required action
- For approved work: concise approval rationale.
- For changes requested / blocked: ordered checklist of exact blockers and required fixes.

### References
- `<Standard / Doc (Section/Version)>` — why it supports the conclusion.
Reviewed PR `#<number>`, commit `<sha>`.
````

</details>

---

## 7. CI, Native CLI Releases & `main` Branch Enforcement

- **Agent CI Prohibition**: Never dispatch, rerun, or enable automatic CI unless the owner explicitly requests that specific run. Independent implementation approval does **not** authorize CI. Never run CI-equivalent full suites or numeric coverage automatically during development.
- **Single Manual CI Entry Point (`workflow_dispatch` only)**:
  - [.github/workflows/ci.yml](.github/workflows/ci.yml) is the only active workflow. Pushes, pull requests, merges, tags, schedules, `repository_dispatch`, and indirect automated dispatch do **not** trigger it.
  - It preserves every actual validation job and release dependency: **`Frontend Fast Check`** (apps/web/CLI tests, lint/build, skill sync, max-lines), **`Backend Fast Check`** (Go fmt/vet/lint/race, unified binary build, version/doctor smoke), dependency/security checks (`npm audit`, `govulncheck`), SQLite/PostgreSQL/MySQL/MariaDB live connector tests, E2E app → sandbox → DB smoke, and AMD64 build/smoke jobs. `Frontend Fast Check` and `Backend Fast Check` remain job names only; they are not required branch status checks.
  - **Review-first merge, no mandatory pre-merge CI**: merge to `main` requires independent `REVIEWER — APPROVED` for the exact head SHA with focused development verification; it does not require mandatory CI, a `dev` validation dispatch, or a duplicate full local suite. After merge, only an explicit owner-authorized manual `main` dispatch runs all checks and publication gates.
  - **Validation-only `dev` dispatch**: optional owner-authorized run that executes all checks on GitHub-hosted runners for a candidate and never publishes a release. **`main` dispatch**: runs all checks and publishes the next patch release only after every validation job plus all three AMD64 assets pass verification; any failure stops without a tag or release.
  - **No required-status reporter**: the workflow does not post commit statuses, does not request `statuses: write`, and has no `Report Required Commit Status` job or helper. Top-level permissions are `contents: read`; only `Publish AMD64 CLI Release` has `contents: write`.
  - **Attempt-safe artifacts**: artifact uploads use `overwrite: true` under static run-scoped names so whole/partial retries replace rather than collide or mix artifacts; publication downloads exact named artifacts with digest verification.
  - CI runs exclusively on GitHub-hosted runners — never in a Workspace project sandbox or owner infrastructure.
  - Owner dispatch commands (only on explicit owner request, see [docs/ci-and-releases.md](docs/ci-and-releases.md)):
    ```bash
    gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref dev   # optional validation only, no release
    gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref main  # all checks + automatic patch release
    ```
- **Native CLI Release Policy** (details in [docs/ci-and-releases.md](docs/ci-and-releases.md)):
  - Publishes native Go `backend/cmd/mawam` binaries for AMD64 only: `mawam_linux_amd64`, `mawam_windows_amd64.exe`, `mawam_darwin_amd64`, plus a real `checksums.txt` SHA-256 manifest and release notes. No ARM64 builds, emulation, signing/notarization, or npm registry publication.
  - Version tags are `v0.1.0`, `v0.1.1`, ... derived from the highest existing valid stable tag (first release `v0.1.0`) only for fresh dispatches; no version-bump commits to `main`. Resolver checks run-ID + revision release markers first, so whole-workflow reruns keep the original version, immutable published releases are verified rather than republished, older-release reruns never move `latest` backward, and a second tag for the same run is refused. Release binaries embed the version and exact tested source SHA.
  - Publication is globally serialized, verifies the tested SHA is still the tip of `main` before staging and again immediately before the public PATCH, stages a draft release, verifies all assets/checksums before publishing, marks the numbered release GitHub latest, and safely handles reruns/partial failures without overwriting immutable published tags. Pre-publication failures leave only a draft; uncertain PATCH responses are reconciled against actual release state; post-PATCH verification failures are reported as public (never as draft) and reruns verify the existing release without incrementing or overwriting. Failed checks/builds never create or advance a version.
  - `cli/release-checksums.json` and the npm wrapper ship no placeholder digests; the installer trust boundary (bundled trusted metadata, explicit caller override only) is never weakened.
- **`main` Branch Rulesets (Split Enforcement)**:
  - **Non-bypassable baseline** (`Protect main (non-bypassable)`, `id: 29077342`, `bypass_actors: []`): Requires pull requests targeting `main`, review-thread resolution, and blocks direct/force pushes and deletions for everyone (including admins/bots). Owner policy removed the `required_status_checks` rule (`Frontend Fast Check`, `Backend Fast Check` and strict required-check policy); there is no mandatory CI or strict up-to-date required-check gate for merge. Keep the ruleset active and unchanged by contributors.
  - **Approval-only with narrow owner PR-only bypass** (`Require PR approval (owner PR-only bypass)`, `id: 29078727`): Requires 1 approving review (`required_approving_review_count: 1`), with `bypass_actors` scoped strictly to Repository Admin (`actor_id: 5`, `actor_type: "RepositoryRole"`, `bypass_mode: "pull_request"`) so owner-authored PRs can merge after independent `REVIEWER — APPROVED` for the exact head SHA without requiring a second GitHub account. External-contributor PRs still require formal approval. Pre-merge CI and full local gates are not mandatory.
  - **Owner-authorized release flow**: focused development verification + independent `REVIEWER — APPROVED` for the exact head SHA → merge to `main` through required PR protection without mandatory CI → owner explicitly authorizes the single manual `workflow_dispatch` on `main` → workflow runs all checks/builds/asset verification and publishes only if every gate passes. A `dev` validation dispatch or full local gates are optional, never mandatory merge blockers. Do not enable automatic triggers, fake passing statuses, add required status checks, weaken rulesets, or bypass reviews; report any blocker to the owner.
  - Verify active rulesets anytime with:
    ```bash
    gh api repos/Masih-Awam/Masih-Awam-Workspace/rulesets
    gh api repos/Masih-Awam/Masih-Awam-Workspace/rules/branches/main
    ```
