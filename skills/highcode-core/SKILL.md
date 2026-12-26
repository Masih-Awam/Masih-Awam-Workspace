---
name: highcode-core
description: "Core High-Code Workspace workflow: project discovery, canonical source rules, agent-first hybrid development, and mandatory pre-publish verification."
---

# High-Code Core Workflow

Use this skill for all **High-Code** (`authoringMode: "highcode"`) Workspace projects.

## Core Principles

1. **Canonical Source Authority**: The project's canonical source tree in Workspace is the single source of truth. Never force Low-Code visual models, widgets, or flow graphs onto High-Code projects.
2. **Agent-First Hybrid Compute**: Run local formatting, linting, typechecking, unit tests, and builds in your own compute environment or via sandboxed `Makefile` tasks (`source_job_start` with `taskId: "make:<target>"`).
3. **Mandatory Verify-Before-Publish**: Follow `highcode-verify-before-publish` strictly—every `make:typecheck`, `make:build`, `make:test` target and `source_verify` (`status: "passed"`, `publishReady: true`) MUST succeed on the latest revision before reporting done or publishing.
4. **Provenance Discipline**: All external agent test/build reports submitted via `source_report_submit` are stamped `AGENT_REPORTED` (`trustedForPublish: false`) and never substitute for `source_verify` (`TRUSTED_VERIFIED`).
5. **Direct-Code Companion Skills**: All companion design, UX, dashboard, `gsap-motion`, `threejs-3d-scenes`, `svg-design-mastery`, and `accessibility-responsive-audit` standards apply directly in High-Code source files (TSX, CSS/Tailwind, GSAP, Three.js) rather than Low-Code JSON models.
