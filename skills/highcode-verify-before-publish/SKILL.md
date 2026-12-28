---
name: highcode-verify-before-publish
description: High-Code quality gates for agent-owned development acceptance and separate explicit TRUSTED_VERIFIED publication.
---

# High-Code Quality Gates & Explicit Publication

Every **High-Code** (`authoringMode: "highcode"`) project separates **agent-owned development acceptance** from **explicit `TRUSTED_VERIFIED` publication**.

## 1. Agent-Owned Development Loop (Default WIP vs Explicit Final Verification)

1. **Maintain a Self-Documenting `Makefile`**:
   - Define `.PHONY` targets (`typecheck`, `lint`, `test`, `build`, `clean`) so both humans and external cloud/local agents can run reproducible checks.
2. **Default Mode Is `DEVELOPMENT/WIP` (Targeted Checks Only)**:
   - During routine edits, `source_checkout`, `source_checkpoint`, Git pushes to `dev/<username>`, or resumes, run **only proportionate targeted checks** relevant to the changed files/packages.
   - Do **NOT** automatically run full test suites, coverage instrumentation, complete lint/typecheck/build pipelines, security scans, Docker/ARM64 cross-builds, or CI after every edit or checkpoint. Report WIP status and deferred checks honestly (`verificationMode: "wip_pending"`).
   - Do **NOT** schedule `source_job_start(executionMode: "workspace_sandbox")` for routine development checks.
3. **Explicit On-Demand Full Verification & `AGENT_REPORTED` Acceptance**:
   - Full verification runs **ONLY** when explicitly requested by the user/owner (e.g., finalization, release readiness, or explicit full-check instruction), executing in agent-owned compute with meaningful risk-based critical unit tests and `0 warnings / 0 errors` (numerical coverage is optional diagnostic tooling only on explicit request, never a mandatory percentage gate).
   - Reuse valid unchanged evidence for the same revision/environment; invalidate stale evidence after edits.
   - Submit revision-bound `AGENT_REPORTED` evidence via `project_report_submit` (or `source_report_submit`) bound to the exact committed `revision`, `treeDigest`, and pushed `gitSha`, then verify `project_development_status` returns `developmentAcceptance: "ready_for_leader_review"`.
   - Post the verified remote SHA, exact commands run (and any deferred checks during WIP), exit codes, coverage by metric/scope, and blockers to the linked GitHub issue.

## 2. Explicit Trusted Publication (Separate User-Requested Operation)

- `source_verify` (`TRUSTED_VERIFIED`, `publishReady: true`) is a separate, explicitly invoked server-side operation with fail-closed security, SBOM, and attestation boundaries. Never claim `AGENT_REPORTED` equals `TRUSTED_VERIFIED`, and never invoke `source_verify` automatically as a development prerequisite when unprovisioned.
- Dependency graph inspection, OSV audit results and `source_dependency_evidence_submit` metadata are informational evidence only; they do not constitute SBOM validation, reachability proof, or `TRUSTED_VERIFIED` attestation. Re-scan only with explicit consent after a new revision and never claim a clean result from partial/failed/stale coverage.
