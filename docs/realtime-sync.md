# Realtime Project Synchronization

Visible Studio, High-Code IDE, and project catalog views update automatically after a durable commit — **no page reload needed**.

![Realtime sync flow from agent commit to canonical storage, metadata-only sync signal, and updated UI without reload, keeping hidden tabs lazy and drafts preserved with zero auto-execution](assets/diagrams/realtime-sync-flow.svg)

## Core Rules

| Behavior | Guarantee |
| --- | --- |
| **Observed ≠ applied** | `Up to date` appears only after an awaited authoritative read succeeds |
| **Metadata only** | SSE carries revision/fingerprint hints, never source contents or secrets |
| **Lazy hidden panels** | Unmounted/hidden tabs unsubscribe and load only when opened |
| **Draft & conflict safety** | Dirty local buffers are preserved with a conflict banner on overlap |
| **Zero auto-execution** | Sync never triggers builds, installs, OSV scans, DB queries, or CI |

## Honest Boundaries

- Uncommitted files in an agent checkout stay invisible until committed via checkpoint/changeset.
- Database row mutations, external Git-only changes, and toolchain install logs use their own refresh/polling views.

Full SSE event contract, cross-process watcher mechanics, coordinator state machine, domain matrix, and Issue #77 browser measurements live in [`docs/agent-references/realtime-sync-contracts.md`](agent-references/realtime-sync-contracts.md).
