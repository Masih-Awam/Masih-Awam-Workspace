---
name: highcode-core
description: Core High-Code Workspace workflow: project discovery, canonical source rules, agent-first hybrid development, and truthful capability reporting.
---

# High-Code Core Workflow

Use this skill for all **High-Code** (`authoringMode: "highcode"`) Workspace projects.

## Core Principles

1. **Canonical Source Authority**: The project's canonical source tree in Workspace is the single source of truth. Never force Low-Code visual models, widgets, or flow graphs onto High-Code projects.
2. **Agent-First Hybrid Compute**: Run local formatting, linting, typechecking, unit tests, and builds in your own compute environment against a checked-out revision when capable.
3. **Truthful Capability Status**: Inspect `source_resume` capabilities before assuming Workspace-managed execution. In Milestone 3:
   - **Available**: `source_checkout`, `source_checkpoint`, `source_handoff_update`, `source_resume`, `source_report_submit`, `source_reports_list`, `source_list`, `source_read`, `source_search`, `source_apply_changeset`, `source_history`, `source_revert`.
   - **Deferred (M4+)**: Workspace-managed sandbox toolchain jobs, LSP servers, isolated dev runtime, SQL migration execution, and trusted publish verification.
4. **Provenance Discipline**: All external agent test/build reports submitted via `source_report_submit` are stamped `AGENT_REPORTED` (`trustedForPublish: false`) and never satisfy final trusted publish gates.
