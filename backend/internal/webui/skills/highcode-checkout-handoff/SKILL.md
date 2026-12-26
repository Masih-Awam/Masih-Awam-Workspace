---
name: highcode-checkout-handoff
description: Revision-bound MCP bulk checkout, digest-validated idempotent checkpoints, persistent cross-agent handoff, and session resume.
---

# High-Code Checkout, Checkpoint & Handoff

## Session Lifecycle

1. **Resume / Discover**: Call `source_resume(projectId)` to inspect the current committed `revision`, `treeDigest`, persisted `handoff`, and recent `AGENT_REPORTED` reports.
2. **Bounded Bulk Checkout**: Call `source_checkout(projectId, revision?, cursor?, maxFiles?, maxBytes?)` and paginate until `hasMore` is `false`. Verify each file's `sha256`.
   - Excluded automatically: `.env`, `.env.*`, `.git/`, `node_modules/`, `target/`, `dist/`, `build/`, `.revisions/`, `.checkpoints/`, `.reports/`.
   - Preserved: manifests, lockfiles, and explicit `vendor/` source.
3. **Atomic Idempotent Checkpoint**: After meaningful edits or before ending a session, call `source_checkpoint`:
   - Supply a unique `idempotencyKey`, `expectedRevision`, optional `expectedBaseDigests`, `ops` (`upsert`/`delete`/`rename`), and optional `handoff` (`sessionId`, `goals`, `progress`, `tasks`, `blockers`, `nextSteps`, `reportRefs`).
   - Safe retries with the same `idempotencyKey` and identical payload return `replayed: true`. Reusing a key with different payload or stale revision is rejected.
4. **Submit Untrusted Report**: After running checks locally, call `source_report_submit` bound to the exact committed `revision` and `treeDigest`.
