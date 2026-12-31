# Agent References

Detailed engineering contracts, tool inventories, parity matrices, branch-protection rulesets, and historical verification evidence relocated from human-facing docs so `README.md` and `docs/*.md` stay visual-first and concise.

[`AGENTS.md`](../../AGENTS.md) remains the **canonical operational rulebook** for coding agents.

| Reference | Contents | Primary human guide |
| --- | --- | --- |
| [architecture-module-map.md](architecture-module-map.md) | Feature-based modular monolith ownership/layer matrix, allowed dependency directions, old->new migration map, build/dev invalidation matrix, before/after Issue #103 benchmark evidence, carryover IDE capability metadata status | [architecture.md](../architecture.md) · [development-build.md](../development-build.md) |
| [contribution-and-release-policy.md](contribution-and-release-policy.md) | Ruleset IDs, issue/handoff/review templates, full local gates, artifact retry internals, installer trust boundary, reconciliation | [CONTRIBUTING.md](../../CONTRIBUTING.md) · [ci-and-releases.md](../ci-and-releases.md) |
| [mcp-contracts-and-inventory.md](mcp-contracts-and-inventory.md) | 15 MCP resources, 118 registered tools (84 core + 34 GitHub), transport-separated parity matrix, LC-B01–LC-B12 findings, 24 Agent Skills | [mcp-architecture.md](../mcp-architecture.md) |
| [realtime-sync-contracts.md](realtime-sync-contracts.md) | SSE event payload contract, ordering/backpressure invariants, cross-process watcher, coordinator state machine, domain matrix, Issue #77 browser evidence | [realtime-sync.md](../realtime-sync.md) |
| [verification-and-platform-evidence.md](verification-and-platform-evidence.md) | Dependency provisioning catalog/API/recovery, High-Code dependency cache/API/limits/evidence, Linux native desktop smoke details, trusted verification deferred ledger | [dependency-provisioning.md](../dependency-provisioning.md) · [high-code-dependencies.md](../high-code-dependencies.md) · [desktop.md](../desktop.md) · [trusted-verification-provisioning.md](../trusted-verification-provisioning.md) |
| [production-readiness-evidence.md](production-readiness-evidence.md) | Production readiness workstreams (#106–#111): persistent-store inventory, backup/restore and upgrade evidence, access/transport/sandbox/supply-chain control matrix, sanitized test evidence and explicit limitations/blocked scenarios | [production-guide.md](../production-guide.md) · [SECURITY.md](../../SECURITY.md) |
| [historical-evidence-archive.md](historical-evidence-archive.md) | Immutable pinned links for pruned #74/#76/#77/desktop/landing screenshots and pre-redesign guide details; distinctions from locally preserved JSON records | [issue-76 index](../assets/issue-76/README.md) · [issue-77 archive note](../assets/issue-77/README.md) |
| [standards-traceability.md](../standards-traceability.md) | External standards-to-controls-to-evidence matrix, MCP OAuth 2.1 gap, mutation entry-point inventory | [architecture.md](../architecture.md) |
| [issue-76/README.md](../assets/issue-76/README.md) | Archived sidebar-only acceptance index and superseded pre-correction evidence labels; PNG binaries live at the pinned pre-redesign commit, JSON records remain local | [high-code-dependencies.md](../high-code-dependencies.md) |
