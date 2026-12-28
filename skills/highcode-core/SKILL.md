---
name: highcode-core
description: "Core High-Code Workspace workflow: project discovery, canonical source rules, agent-first hybrid development, and mandatory pre-publish verification."
---

# High-Code Core Workflow

Use this skill for all **High-Code** (`authoringMode: "highcode"`) Workspace projects.

## Core Principles

1. **Canonical Source Authority**: The project's canonical source tree in Workspace is the single source of truth. Never force Low-Code visual models, widgets, or flow graphs onto High-Code projects.
2. **Fast WIP Loop & On-Demand Agent-Owned Full Verification**: Default mode is `DEVELOPMENT/WIP`—run proportionate targeted checks during edits/checkpoints/pushes/resumes without automatically triggering full test suites, coverage, complete builds, or CI. When full verification is explicitly requested by the user/owner, run formatting, linting, typechecking, critical unit tests, and builds in your own authorized compute environment (`source_checkout` / Git sync; numerical coverage is optional diagnostic only) and submit revision-bound `AGENT_REPORTED` evidence via `project_report_submit` / `source_report_submit` + `project_development_status`. Workspace sandbox (`source_job_start`) is explicit opt-in only.
3. **Separate Explicit Trusted Publication**: Follow `highcode-verify-before-publish`—`source_verify` (`TRUSTED_VERIFIED`, `publishReady: true`) is a separate explicitly requested publication operation, not a routine development handoff prerequisite.
4. **Provenance Discipline**: All external agent test/build reports submitted via `source_report_submit` are stamped `AGENT_REPORTED` (`trustedForPublish: false`) and never substitute for `source_verify` (`TRUSTED_VERIFIED`).
5. **Single-Depth Delegation & GitHub Issue SSoT**: Launch direct leaf sub-agents only (`governance_delegate_start`, depth 1; nested delegation is forbidden fail-closed in Workspace runtime and must be complied with in external harnesses). Read the linked issue and latest leader comments (`github_get_issue`) before starting/resuming, work on per-user `dev/<username>` (`github_ensure_dev_branch`), push milestone checkpoints with remote SHA receipts, and never close or merge before leader acceptance.
6. **Direct-Code Companion Skills**: All companion design, UX, dashboard, `gsap-motion`, `threejs-3d-scenes`, `svg-design-mastery`, and `accessibility-responsive-audit` standards apply directly in High-Code source files (TSX, CSS/Tailwind, GSAP, Three.js) rather than Low-Code JSON models.
7. **Canonical Commit Before UI Sync**: Open browser views reconcile automatically from committed canonical state (`model.yaml`/`.revision.json` and source revisions). Uncommitted local agent checkout edits remain invisible until an authorized checkpoint, changeset, or mutation succeeds; never ask the user to refresh the browser as a substitute for committing.
8. **Project Dependencies (Not Workspace Toolchains)**: Project manifests/lockfiles are canonical source; inspect them with the revision-bound dependency tools (`project_dependency_graph`, `source_dependency_explain`, `source_dependency_audit`, `source_dependency_diff`, `source_dependency_evidence_submit`), never the Workspace-managed toolchain or Low-Code overrides. Follow `highcode-languages` for repair, evidence and explicit OSV consent; OSV/agent evidence is not `TRUSTED_VERIFIED`.
