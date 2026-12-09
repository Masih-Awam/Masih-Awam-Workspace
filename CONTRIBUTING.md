# Contributing to Masih Awam Workspace

Mandatory contribution policy for **every human contributor, AI coding agent, automated agent, and delegated subagent**.

**Scope:** `Masih-Awam-Workspace` only. `Masih-Awam-Nexus` is a separate private repository; its visibility and contribution rules must not be altered here.

## Required Contribution Flow

```mermaid
flowchart TD
    A["Read AGENTS.md and applicable repository rules"] --> B{"Workspace upstream and contribution remote verified public?"}
    B -- No or unverifiable --> X["STOP: report exact blocker to owner"]
    B -- Yes --> C["Create or select GitHub issue"]
    C --> D["Create dedicated branch from current main"]
    D --> E["Implement within issue scope and repository conventions"]
    E --> F["Document progress, decisions, diagrams and blockers in issue"]
    F --> G{"All mandatory quality gates pass?"}
    G -- No --> H["Fix findings or report blocker"]
    H --> G
    G -- Yes --> I["Push contribution branch only"]
    I --> J["Open PR to main and link issue"]
    J --> Q["CONTRIBUTOR handoff comment: diagram, details, evidence, standards"]
    Q --> R["Independent technical review and REVIEWER issue comment"]
    R --> K{"Required CI, gates, and review pass?"}
    K -- Changes requested or blocked --> E
    K -- Approved --> O{"Owner-authored PR?"}
    O -- Yes --> L["Owner-authorized PR merge without formal self-approval"]
    O -- No --> P["Independent formal GitHub approval + maintainer merge"]
    L --> D2["Delete merged branch"]
    P --> D2
    D2 --> M["Close linked issue with verification evidence"]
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
  - Never commit or expose secrets, credentials, or private Nexus harness/orchestration/routing logic.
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
| **Assets & UI** | Molab-only asset generation, image-first approval before video, visual bans & strict UI scope discipline |
| **AI Ownership Boundary** | Workspace remains a thin client; proprietary Nexus harness, prompts, routing, orchestration, credentials, and private code stay out of this public repo |
| **Pre-Push Quality Gates** | All `apps/`, `web/` (when modified), and `backend/` quality gates in [AGENTS.md](AGENTS.md) §3 and §6 |

- **No unrelated refactors**: Keep changes strictly within the linked issue's scope.
- **Conflict escalation**: If an existing rule conflicts with framework tooling or actual repository structure, document the conflict and ask the maintainer — never silently invent an exception.

---

## 3. Issue-First, Branch-Only, PR-Only Workflow

1. **Issue first**: Every contribution must link to a GitHub issue before implementation. Reuse an existing matching issue instead of duplicating it; keep one primary issue per coherent change.
2. **Dedicated branch**: Branch from current upstream `main`:
   - `feat/<issue>-short-description`
   - `fix/<issue>-short-description`
   - `docs/<issue>-short-description`
   - Contributors without upstream write access must use a **public fork** and a dedicated branch.
3. **Protected `main` rules**:
   - NEVER commit contribution changes directly on `main`.
   - NEVER push directly to `main`, force-push `main`, bypass branch protection/rulesets, or self-approve/self-merge without authorized maintainer review.
4. **Pre-push quality gates** (run on your branch and record commands + results):

| Scope | Required Commands |
| --- | --- |
| **`apps/`** | `npm audit`, `npm run lint` (`--max-warnings 0`), `npm run build` (`tsc -b && vite build`), `npm test` |
| **`web/`** *(if modified)* | `npm audit`, `npm run lint`, `npm run build` |
| **`backend/`** | `gofmt -l .` (empty), `go vet ./...`, `golangci-lint run`, `govulncheck ./...`, `go test -race ./...` |
| **All files** | Max 800 physical lines per source/test file; OWASP Top 10 security check on changed code |

   If any required check fails or cannot run locally, report the exact blocker rather than bypassing it.
5. **Open a Pull Request**:
   - Target upstream `main` using `.github/PULL_REQUEST_TEMPLATE.md`.
   - Include `Closes #<number>` (for completed work), concise summary, change scope, verification results, risks, and residual limitations.
   - **Owner-authorized merge policy**:
     - **Owner-authored PRs**: Do not require a second GitHub account or formal self-approval. Once `REVIEWER — APPROVED` is posted on the linked issue for the exact head SHA and all required CI/local gates pass, the owner may merge via the narrow approval-only PR-only bypass (`actor_id: 5`, `bypass_mode: "pull_request"`).
     - **External-contributor PRs**: Still require formal GitHub PR approval AND an independent `REVIEWER — APPROVED` issue comment for the exact head SHA, even when merged by the owner.
     - Never bypass non-bypassable PR, CI, direct-push, force-push, or deletion protections, and never waive mandatory quality gates.
   - **Post-merge branch cleanup**: Once `REVIEWER — APPROVED` is posted and the PR is merged into `main`, delete the merged remote head branch immediately (`delete_branch_on_merge` enabled on GitHub), delete the merged local branch (`git branch -d <branch>`), and prune stale remote-tracking refs (`git fetch --prune`). Never delete `main` or unmerged active branches.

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
    C --> D{"Meets scope and required checks?"}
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
- **Owner-authorized merge policy**: Owner-authored PRs do not require a second GitHub account for formal self-approval (using the narrow approval-only PR-only bypass after `REVIEWER — APPROVED` on the linked issue for the exact head SHA and passing CI/gates). External-contributor PRs still require formal GitHub PR approval in addition to `REVIEWER — APPROVED`.
- Approval does not authorize bypassing non-bypassable branch protection or closing an unmerged issue; close the issue only after the approved PR is merged and required verification is complete.
- Once `REVIEWER — APPROVED` is posted and the PR is merged, delete the merged head branch (`delete_branch_on_merge` + local `git branch -d <branch>` and `git fetch --prune`); never delete `main` or unmerged active branches.
- Keep public comments safe for disclosure (no secrets, private Nexus details, or exploitable security details).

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

## 7. CI & `main` Branch Enforcement

- **PR CI Workflows**:
  - [.github/workflows/ci-ghcr.yml](.github/workflows/ci-ghcr.yml): Runs `Frontend Fast Check` (`apps/` test, lint, build) and `Backend Fast Check` (`backend/` `go vet`, `go test -race`) on every PR to `main`.
  - [.github/workflows/db-integration.yml](.github/workflows/db-integration.yml): Path-filtered DB connector & E2E smoke checks when backend DB/connector files change.
- **`main` Branch Rulesets (Split Enforcement)**:
  - **Non-bypassable baseline** (`Protect main (non-bypassable)`, `id: 29077342`, `bypass_actors: []`): Requires pull requests targeting `main`, required PR CI checks (`Frontend Fast Check`, `Backend Fast Check`), and blocks direct/force pushes and deletions for everyone (including admins/bots).
  - **Approval-only with narrow owner PR-only bypass** (`Require PR approval (owner PR-only bypass)`, `id: 29078727`): Requires 1 approving review (`required_approving_review_count: 1`), with `bypass_actors` scoped strictly to Repository Admin (`actor_id: 5`, `actor_type: "RepositoryRole"`, `bypass_mode: "pull_request"`) so owner-authored PRs can merge after independent `REVIEWER — APPROVED` + passing CI without requiring a second GitHub account. External-contributor PRs still require formal approval.
  - Verify active rulesets anytime with:
    ```bash
    gh api repos/Masih-Awam/Masih-Awam-Workspace/rulesets
    gh api repos/Masih-Awam/Masih-Awam-Workspace/rules/branches/main
    ```
