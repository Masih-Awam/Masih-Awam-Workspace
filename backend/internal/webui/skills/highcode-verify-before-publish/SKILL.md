---
name: highcode-verify-before-publish
description: Mandatory High-Code pre-publish verification loop. Enforces clean Makefile typecheck, build, tests, and TRUSTED_VERIFIED source_verify gates before finishing or publishing.
---

# High-Code Verify Before Publish

Every **High-Code** (`authoringMode: "highcode"`) project MUST pass all applicable build, typecheck, test, and trusted verification checks **before** you report completion or promote/publish.

## Mandatory Pre-Publish Verification Loop

1. **Maintain a Self-Documenting `Makefile`**:
   - Define `.PHONY` targets with `##@` categories and `##` descriptions (e.g. `typecheck`, `build`, `test`, `clean`) so both humans and MCP `source_job_start` (`taskId: "make:<target>"`) can run them uniformly across Go, Node/TypeScript, Bun, pnpm, Rust, or Python.
   - For Vite + TypeScript projects running in the read-only sandbox `node_modules`, set `cacheDir: "/sandbox-rw/tmp/vite-cache"` in `vite.config.ts` and pass `--configLoader native` to `vite` so `make build` succeeds without writing into `node_modules/.vite-temp`.

2. **Run Every Applicable `make:*` Check After Editing**:
   - After every `source_apply_changeset`, invoke `source_job_start` with `executionMode: "workspace_sandbox"` for all applicable targets (`make:typecheck`, `make:build`, `make:test`), and poll `source_job_get` until `done: true`.
   - If any target fails (`status !== "succeeded"` or `exitCode !== 0`), fix **every** reported error in a new changeset and re-run until all targets exit `0`.

3. **Run `source_verify` on the Latest Revision**:
   - Call `source_verify` on the project's latest committed revision.
   - Confirm `status === "passed"` and `publishReady === true` with **zero** `failed` or `blocked` required checks.
   - If `source_verify` reports any `failed` or `blocked` check, diagnose and fix it, commit a new revision, and re-run both `make:*` and `source_verify`.

4. **Publish Gate (Zero Exceptions)**:
   - Never report a High-Code task as complete while `make:typecheck`, `make:build`, `make:test`, or `source_verify` fails on the current revision.
   - Never promote/publish an artifact unless the latest revision has a fresh, non-stale `TRUSTED_VERIFIED` receipt with `publishReady: true`.
