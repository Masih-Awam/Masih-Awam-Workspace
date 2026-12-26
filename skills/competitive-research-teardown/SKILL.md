---
name: competitive-research-teardown
description: Mandatory pre-build web research and lightweight reverse-engineering teardown of real-world reference apps. Searches the internet for domain best practices, comparable apps, UI/UX design patterns, user flows, core features, and interactive visual/motion stacks (Three.js/WebGL, GSAP, SVG, charts, photography) before scoping or building. Use before designing any new app, landing page, dashboard, or major feature.
metadata:
  author: masih-awam
  version: "1.1.0"
---

# Competitive Research & Lightweight Reverse-Engineering ("Mini-REA")

Never design or build from memory alone. Before touching `designTokens`, Data, Logic, or Screens, search the web, inspect 2–3 real-world reference apps, and extract what makes top products in that domain clear, modern, and effective.

## Core Mandate — Zero Blind Guessing (EVERY Prompt)

- **Mandatory Visual Resource Gathering on EVERY new project or major feature prompt (including greenfield prompts with NO user-supplied URL)**:
  1. Search the web for current domain UX best practices, compliance/workflow standards, and **2–3 comparable live reference apps** (at least one category leader + one modern vertical/niche app or official Design System showcase).
  2. **Real-World App / Dashboard Reference Mandate**: For dashboards, ERPs, and operational admin apps, NEVER stop at component-library marketing pages or Storybook docs—search for real-world product dashboard patterns (e.g. Microsoft 365 Admin, Dynamics 365 Supply Chain, SAP Fiori, Odoo Inventory, Linear, Stripe) and record concrete surface layering, corner radius scale, elevation shadow tokens, active nav indicator style, and status pill conventions.
  3. **ERP / Operational Dashboard Anatomy Mandate**: When building ERP, WMS, or inventory/ops dashboards, research and implement authentic ERP structure: 3-tier layout (macro KPIs + operational toolbar + dense workspace), explicit **System vs. Physical vs. Variance** columns, document/batch/bin/UOM/valuation context, reason codes, and two-step supervisor approval.
  3. **ALWAYS call `web_reference_screenshot` (and `web_reference_inspect` when applicable)** on 1–2 discovered public reference URLs (or the user's target URL) so you see the real-world layout, navigation chrome, colors, table/card density, and typography — never design from text summaries or memory alone.
- **If the current environment has no web access**, state that limitation explicitly in your pre-build summary rather than inventing URLs, benchmarks, or reference features.

## 5-Step Lightweight Reverse-Engineering Teardown

### 1. Domain Best Practices & Reference Discovery
- Identify the user's domain, target persona, and entry surface (marketing landing page vs. operational dashboard vs. hybrid).
- Search for how top apps solve this exact job-to-be-done today (layout conventions, terminology, KPIs, and trust signals).

### 2. Visual & Design System Teardown
Inspect the visual grammar of the reference apps and translate it into `ui_update_design_tokens`:
- **Surface Polarity & Hierarchy**: Light-first editorial, warm industrial, or precision dark-mode; card elevation vs. hairline borders.
- **Domain Accent Palette**: Pick colors that fit the real industry and brand (never default to generic blue or purple-pink gradients).
- **Typography, Radius & Density**: Display vs. body font pairing, `tabular-nums` for metrics, corner radius (`0.25rem`–`0.75rem`), and whitespace rhythm.

### 3. User Flow & Information Architecture (IA) Teardown
Map the end-to-end journey of the reference apps before creating screens:
- **Entry -> Primary Task -> Detail/Form -> Approval/Review -> Reporting**: Trace how many clicks it takes to complete the core action.
- **Navigation Structure**: Top navbar + hero/CTA for landing pages; left-aligned sidebar rail + top header bar for dashboards/ERPs.
- **Screen & CTA Inventory**: List exact screen names and the single primary CTA per screen.

### 4. Feature & Data Model Teardown
Distill what real apps in this category ship out of the box:
- **Table-Stakes MVP Features**: Search/filter, status badges, bulk or quick actions, audit/approval trails, and export/summary views.
- **Domain Entities & KPIs**: Real business nouns (not generic `Item`/`Record`) and 3–4 decision-driving KPIs with deltas.
- **Mandatory Edge States**: Empty states with primary CTA, loading skeletons, validation errors, and discrepancy/threshold alerts.

### 5. Visual, Motion & 3D Tech Stack Teardown (Three.js, GSAP, SVG, Media)
Actively examine how the reference apps create depth, clarity, and polish—and map each opportunity to Workspace tools and sibling skills:
- **Three.js / WebGL (`../threejs-3d-scenes/SKILL.md`)**: Spot where 3D elevates comprehension or wow-factor (interactive product/hardware hero, IoT/warehouse spatial twin, ambient shader/particle backdrop). Bind via `asset_upsert_model` or custom Three.js canvas in exported code, always with `prefers-reduced-motion` and a static fallback.
- **GSAP & Motion Choreography (`../gsap-motion/SKILL.md`)**: Spot scroll-linked storytelling, staggered KPI/bento reveals, and state transitions. Use `props.motion` (`fade-up`, `fade-in`, `scale-in`) inside Studio and GSAP `useGSAP`/`ScrollTrigger` in custom/exported code.
- **Custom Vector / SVG (`../svg-design-mastery/SKILL.md`)**: Spot custom brand marks, architecture/flow diagrams, sparklines, and status indicators (`type: "svg"` with `currentColor`).
- **Art-Directed Imagery (`../art-direction-image-prompting/SKILL.md`)**: Spot hero artwork, product mockups, or domain photography (`asset_upsert_image`).
- **Data Visualization (`../data-visualization-dashboards/SKILL.md`)**: Spot trend charts, distribution bars, and dense tables (`Chart` `componentId` + `tabular-nums`).
- **Purpose Gate**: Only adopt 3D, motion, or media where it clarifies data, guides attention, or strengthens product storytelling—never as clutter.

## Gate: Pre-Build Research Brief (10–15 Lines)

Before calling `ui_update_design_tokens` or any mutation tool, synthesize a concise **Research & Teardown Brief** covering:
1. **References Inspected** (2–3 real apps/sources + key takeaways).
2. **Design Token Direction** (`stylePreset`, domain palette, font, radius).
3. **Core User Flows & Screens** (entry -> task -> detail/reporting).
4. **MVP Feature & Data Scope** (entities, KPIs, edge states).
5. **Interactive Visual Plan** (where Three.js/WebGL, GSAP/motion, SVG, Charts, or Images will be used and why).

## Ethical Boundary

- Inspect only public pages, documentation, UI patterns, and front-end behavior.
- Never bypass authentication, paywalls, CAPTCHAs, or access private/proprietary user data.
