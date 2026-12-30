# Masih Awam Workspace — Built-in Agent Skills

This directory is the **single canonical source** of **24 open-standard (`agentskills.io`) skills** bundled with Masih Awam Workspace (`2` universal/shared + `17` Low-Code companion skills + `5` High-Code skills). The embedded copy under `backend/internal/webui/skills/` must stay byte-identical (mirrored by `node scripts/sync-webui.mjs`; CI checks parity).

**Canonical policy lane:** skills are task-specific instructions for agents using Workspace and follow current owner policy (`gov-v3`): focused development checks by default, risk-based critical tests, numerical coverage as optional diagnostic metadata only, publication/verification as an explicit manual user request, and repository CI/release only on explicit owner authorization. Repository contribution rules live in the repository-root `AGENTS.md`; do not duplicate conflicting policy blocks in skills.

## Universal & Core Workspace Operations

| Skill | Mode | Purpose |
| --- | --- | --- |
| [`engineering-constitution`](./engineering-constitution/SKILL.md) | `universal` | Always-on engineering principles, mandatory live research, zero-defect & 800-line gate. |
| [`masih-awam-workspace`](./masih-awam-workspace/SKILL.md) | `shared` | Primary MCP playbook (`Design Tokens -> Data -> Logic -> Interface`, OCC, validation, and safety gates). |

## Design & Visual Craft

| Skill | Purpose |
| --- | --- |
| [`anti-ai-slop`](./anti-ai-slop/SKILL.md) | Bans generic AI templates, purple-pink gradients, emoji cards, and hardcoded colors. |
| [`frontend-design-craft`](./frontend-design-craft/SKILL.md) | Aesthetic archetypes, typography scale, 60/30/10 color restraint, and micro-interaction polish. |
| [`ui-layout-composition`](./ui-layout-composition/SKILL.md) | 4pt/8pt grids, 12/8/4 responsive columns, asymmetric Bento grids, and Gestalt grouping. |
| [`design-system-tokens`](./design-system-tokens/SKILL.md) | `designTokens` governance, 7 style presets (Shadcn, Fluent 2, Material 3, Apple HIG, Linear, Brutalist, Avalonia). |
| [`ux-copywriting-microcopy`](./ux-copywriting-microcopy/SKILL.md) | Verb-first CTAs, contextual errors, actionable empty states, and anti-cliché microcopy. |
| [`ux-usability-flow-architecture`](./ux-usability-flow-architecture/SKILL.md) | Task-first ERP/SaaS usability: 5-second rule, zero-memorization context, progressive disclosure, and role-aware actions. |
| [`data-visualization-dashboards`](./data-visualization-dashboards/SKILL.md) | Chart selection, KPI card hierarchy with `tabular-nums`, and dense table UX. |

## Motion, Vector, 3D & Media

| Skill | Purpose |
| --- | --- |
| [`svg-design-mastery`](./svg-design-mastery/SKILL.md) | `viewBox`, cubic Bézier optimization, SVGO cleanup, `currentColor`, a11y, and stroke animations. |
| [`gsap-motion`](./gsap-motion/SKILL.md) | React `useGSAP`, `contextSafe`, `ScrollTrigger`, `Flip`, and `SplitText` for custom/exported code. |
| [`threejs-3d-scenes`](./threejs-3d-scenes/SKILL.md) | Modern Three.js (`WebGPURenderer`, `three/tsl`, PBR lighting, and strict GPU `dispose()`). |
| [`remotion-programmatic-video`](./remotion-programmatic-video/SKILL.md) | Remotion v4 deterministic `useCurrentFrame()`, `interpolate()`, `spring()`, `Sequence`, and `OffthreadVideo`. |
| [`art-direction-image-prompting`](./art-direction-image-prompting/SKILL.md) | Unified visual bible, zero-text/logo rules, aspect ratios, and MCP `asset_upsert_image` binding. |

## Research, Scoping, Architecture & QA

| Skill | Purpose |
| --- | --- |
| [`competitive-research-teardown`](./competitive-research-teardown/SKILL.md) | Mandatory web research & lightweight reverse-engineering of reference apps (design, flows, features, Three.js/GSAP/SVG). |
| [`product-scoping-requirements`](./product-scoping-requirements/SKILL.md) | Turns vague prompts into MVP scopes, feature-to-layer maps, and clarifying questions. |
| [`data-logic-architecture`](./data-logic-architecture/SKILL.md) | Normalized entities, DTO structures, exposed services, client actions, and loading/empty/error states. |
| [`accessibility-responsive-audit`](./accessibility-responsive-audit/SKILL.md) | WCAG 2.2, APCA contrast, keyboard navigation, target sizing, and zero horizontal overflow. |
| [`visual-qa-self-review`](./visual-qa-self-review/SKILL.md) | Mandatory pre-delivery QA checklist (`project_validate`, assets, responsiveness, and flow wiring). |

## High-Code Skills

High-Code skills encode repository-first instruction precedence, non-destructive instruction preservation, modular monorepo + feature-based generation, workspace component discovery (`source_workspace_discover`), and managed Go/Rust SDK + LSP dependency order.

| Skill | Purpose |
| --- | --- |
| [`highcode-core`](./highcode-core/SKILL.md) | Canonical source-first High-Code workflow, OCC checkpoints, and handoff discipline. |
| [`highcode-checkout-handoff`](./highcode-checkout-handoff/SKILL.md) | Paginated `source_checkout`, idempotent `source_checkpoint`, and `source_resume`. |
| [`highcode-languages`](./highcode-languages/SKILL.md) | Go, TypeScript/Node.js, and Rust conventions and sandboxed toolchain checks. |
| [`highcode-media-neutral`](./highcode-media-neutral/SKILL.md) | Engine-neutral media rendering and verification in High-Code projects. |
| [`highcode-verify-before-publish`](./highcode-verify-before-publish/SKILL.md) | Server-owned `source_verify` and revision-bound promotion gates. |
