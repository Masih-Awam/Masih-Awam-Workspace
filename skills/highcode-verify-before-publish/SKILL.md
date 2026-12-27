---
name: highcode-verify-before-publish
description: High-Code quality gates for agent-owned development acceptance and separate explicit TRUSTED_VERIFIED publication.
---

# High-Code Quality Gates & Explicit Publication

Every **High-Code** (`authoringMode: "highcode"`) project separates **agent-owned development acceptance** from **explicit `TRUSTED_VERIFIED` publication**.

## 1. Agent-Owned Development Handoff (Default, Zero Workspace Sandbox)

1. **Maintain a Self-Documenting `Makefile`**:
   - Define `.PHONY` targets (`typecheck`, `lint`, `test`, `build`, `clean`) so both humans and external cloud/local agents can run reproducible checks.
2. **Run All Checks in Agent-Owned Compute**:
   - After `source_checkout` / `source_checkpoint` / Git push to `dev/<username>`, run formatting, strict lint, `go vet`/typecheck, unit tests with strictly `>90%` measured coverage (`90.00%` fails) per package/file, and build in your own environment.
   - Do **NOT** schedule `source_job_start(executionMode: "workspace_sandbox")` for routine development checks.
3. **Submit Revision-Bound `AGENT_REPORTED` Evidence**:
   - Call `project_report_submit` (or `source_report_submit`) bound to the exact committed `revision`, `treeDigest`, and pushed `gitSha`, then verify `project_development_status` returns `developmentAcceptance: "ready_for_leader_review"`.
   - Post the verified remote SHA, exact commands, exit codes, coverage by metric/scope, and any blockers to the linked GitHub issue before requesting leader review.

## 2. Explicit Trusted Publication (Separate User-Requested Operation)

- `source_verify` (`TRUSTED_VERIFIED`, `publishReady: true`) is a separate, explicitly invoked server-side operation with fail-closed security, SBOM, and attestation boundaries. Never claim `AGENT_REPORTED` equals `TRUSTED_VERIFIED`, and never invoke `source_verify` automatically as a development prerequisite when unprovisioned.
