---
name: visual-qa-self-review
description: Runs a mandatory pre-delivery quality assurance checklist covering project_validate, asset verification, responsive overflow, contrast, copy quality, and interactive wiring. Use before reporting any Workspace task as complete.
metadata:
  author: masih-awam
  version: "1.7.0"
---

# Visual QA & Self-Review Checklist

Never declare a UI or Workspace build finished until every item below passes.

## 1. Structural & MCP Validation

- [ ] Create **AAA** unit/integration test suites via `tests_upsert_suite` for critical screens and actions with **meaningful assertions** (`variableField`, `feedbackContains`, `outputField`, `errorContains`, or `interface` `expectText`/`expectVisible`/`expectUrl` — NO `succeeded: true`-only or assertion-free tests) covering important branches/edge cases. All exercised tests must pass; numerical coverage is optional diagnostic metadata (no mandatory percentage gate). During routine development run focused checks; explicit publication verification runs only when the user requests it.
- [ ] **HARD STOP (0 Errors, 0 Warnings)**: Run `project_validate` for development handoff — **MUST return `valid: true`, `errors: 0`, and `warnings: 0`** with zero missing assets and zero `browserErrors`. Never report development completion if any error or warning remains. **Publishing is manual-only**: do NOT call `project_verify_publish` automatically; run it only when the user explicitly requests publication, and then require `publishReady: true`, `verified: true`, `validationErrors: 0`, `validationWarnings: 0`, every step `ok: true` with no `warning: true`, zero vulnerabilities, and zero `browserErrors`.
- [ ] Confirm all generated images, SVGs, 3D models, and JS/CSS modules are organized into `Assets` folders (`Images`, `Vectors`, `Models`, `Scripts`, `Styles`).
- [ ] Confirm all referenced `componentId`s, `blockId`s, `clientAction`s, and `asset` IDs exist in the project model.
- [ ] Confirm **zero `classes` overrides** on widgets with `componentId` and **zero hardcoded hex/white/black** colors in layout containers.

## 2. Asset & Media Check

- [ ] Run `asset_list` to verify every `image` widget's `asset` ID is registered and non-empty.
- [ ] Confirm every `image` widget has meaningful `alt` text and an explicit aspect ratio (`aspect-video`, `aspect-[4/3]`, `object-cover`), and **side-by-side images in a grid match height/aspect ratio cleanly** (zero lopsided "gede sebelah" layouts).

## 3. Layout, Contrast & Copy Audit

- [ ] Check mobile (`390px`), tablet (`834px`), and desktop (`1440px`) layouts for horizontal overflow, right-edge mockup clipping, or crushed columns (always use `overflow-x-hidden` + `w-full max-w-[...]`).
- [ ] Verify Light and Dark mode readability (no low-contrast muted text on tinted surfaces).
- [ ] **Input Padding & Dark-Surface Contrast Audit**: Every `input` and `textarea` MUST have explicit horizontal/vertical padding (`px-2.5 py-2` or `px-3 py-2`, never jammed at `px-0` against a filled box). Inputs placed inside dark/inverted sections (`bg-primary text-primary-foreground`, `bg-foreground text-background`) MUST explicitly pair `bg-transparent border-0 border-b border-primary-foreground/45 px-2 py-2 text-primary-foreground placeholder:text-primary-foreground/75` (underlined editorial) or `bg-background text-foreground px-3 py-2` (light surface) so text & placeholders achieve `>= 4.5:1` contrast.
- [ ] **Footer & Fixed-Overlay Visibility Audit**: Inspect the footer carefully — every link column MUST be left-aligned (`flex flex-col items-start text-left gap-2.5`), newsletter inputs MUST have explicit horizontal padding (`px-3.5`) + visible border (`border border-input`), and fixed overlays (cookie banners, chat widgets) MUST NOT obscure the footer during visual QA.
- [ ] **Hover-State Contrast Audit**: Since `ui_preview_screenshot` captures the non-hover state, audit every `:hover` rule in `prototypeCss` to ensure inverted/light/primary cards (`bg-foreground text-background`, `bg-primary`) never flip to dark `var(--card)` backgrounds while keeping dark text.
- [ ] Inspect **every button, pill, badge, and link** in `ui_preview_screenshot` to confirm high-contrast readable labels and distinct `variant` parity (primary vs secondary/outline/ghost — zero identical purple buttons when reference uses white/ghost pills).
- [ ] **Zero empty cards or crude wireframe-only SVG placeholders** below the fold — every bento/feature card has real detailed UI/artwork matching the reference.
- [ ] **Logo / sponsor strips use real `type: "svg"` emblems + wordmarks** (`currentColor`), never plain `type: "text"` labels.
- [ ] **Post-Final-Edit Re-Verification**: After your LAST edit, re-run `ui_preview_screenshot(fullPage: true, viewport: "desktop")` AND `ui_preview_screenshot(fullPage: true, viewport: "mobile")` (never deliver unverified edits).
- [ ] Scan all headlines, buttons, and empty states for banned AI clichés (*"Seamless"*, *"Unlock"*, *"Elevate"*, *"Submit"*).
- [ ] **Copy Conciseness & Filler Cut**: Verify H1 (`<= 7 words`), subheads (`<= 18 words`), and card copy (`<= 14 words`); delete any filler paragraphs, redundant eyebrows, or unnecessary sections.
- [ ] **Design System Authenticity**: Verify the UI follows the selected `stylePreset`'s official architecture (e.g., Fluent 2 Command Bar + Mica/Acrylic + sentence case, Material 3 tonal surfaces, Apple Liquid Glass control-only blur) and domain-appropriate polarity.

## 4. End-to-End Flow Wiring & Interactive Verification

- [ ] Verify **Data & Logic layers are populated** (`data_upsert_structure`/`data_upsert_variable` + `logic_upsert_flow`) — frontend screens with zero Data or zero Logic fail validation.
- [ ] Verify **strict unidirectional flow (`Data => Logic => Interface`) & Schema/Data separation**:
  - Variables (`clientVariable`, `sessionVariable`, `serverVariable`) are data-only (no inline `attributes`) and reference `layer: "data"` structures.
  - Structures are schema-only (no `value`/`records`) and never depend on upper layers.
  - If `project_validate` flags `invalid_variable_type`, `invalid_structure_layer`, `structure_has_data`, `variable_has_inline_schema`, or `reverse_layer_dependency`, **auto-fix immediately** before reporting.
- [ ] Verify **OutSystems Reactive Scoping**:
  - Every interactive Screen/Block has `locals`/`inputs` (`screen_missing_parameters`) for transient UI/form state and owned Screen/Block Actions (`ownerId`, `screen_missing_owned_actions`) for widget `onClick`/`onSubmit` and lifecycle `handlers` (never leave `Screens -> <Name>` with `No parameters.`).
  - Stateful/branching Client Actions declare explicit `inputs`/`outputs`/`locals` (`action_no_parameters`), global `clientVariable` is used only for persistent cross-session preferences, and widget events never bind directly to a shared `clientAction`.
  - Owned Screen/Block Actions also have AAA unit tests via `tests_upsert_suite` (`layer: "logic"`).
- [ ] Verify **every** `button` has a real `onClick` `clientAction` (even when `props.domId` also drives a 3D canvas!), `screenId`, or `href`, and **every** form input binds `props.variable`.
- [ ] Verify **zero non-Design-System fonts**: no `font-[...]`, no raw `font-family:` in `prototypeCss`, and `font-mono`/`font-serif` only when declared in `designTokens.fonts`.
- [ ] Verify **no image flicker**: zero `animate-pulse` or looping opacity animations on photos.
- [ ] Verify loading, empty, and error states are handled on data-driven screens.

## 5. Mandatory 1:1 Industry-Standard Craft Critique

After capturing `ui_preview_screenshot` (`desktop` fullPage + `mobile`), inspect the rendered PNG critically against your gathered `web_reference_screenshot` and fix EVERY defect before reporting:

- [ ] **Navigation Chrome**: Sidebar/nav links MUST have crisp icons (`type: "icon"`), a visibly highlighted active-state background tint + accent indicator bar for the current route (never unhighlighted), and a **top global app bar** with a visible pill/bordered search container (never floating bare placeholder text).
- [ ] **Zero Double-Border Card-Ception**: Never wrap `Chart` or `Table` (`componentId` already renders a bordered card!) inside another bordered `bg-card border` container.
- [ ] **Form Input Labels**: Every form `input`, `textarea`, and `select` MUST render a readable `<label>` above the control (never bare unlabeled boxes).
- [ ] **Table Readability & Semantic Status Pills**: Pass a concise `props.columns` subset where appropriate, render human-readable column headers (never raw camelCase keys like `stokSistem`), keep IDs/dates/numbers on single lines (`whitespace-nowrap` + `tabular-nums`), and render operational statuses (`Berjalan`, `Menunggu`, `Disetujui`, `Selisih`, `Cocok`) as color-coded pills with status dots rather than flat plain black text.
- [ ] **Modern Surface Depth & Radius**: Card corner radius and elevation MUST match modern Fluent 2 (`8px`–`12px` rounded cards with subtle layered shadow on `#F3F3F3` Mica canvas, never stiff flat `4px` wireframe boxes).
- [ ] **Mandatory Login Gate & Visual Imagery (Dashboards / ERPs)**: Confirm a dedicated **Login Screen (`/login`)** + Logout action exists for every dashboard/ERP app, and confirm generated editorial/product photography (`image-generator` + `asset_upsert_image`) is rendered cleanly on Login/workspace banners rather than sterile text-only boxes.
- [ ] **Usability Flow Gate (5-Second Rule & Zero-Memorization)**: Confirm a new user can spot their **next action within 5 seconds** (Action Queue / Lifecycle Stepper), never has to manually type SKU/system quantities already present in a list (click-to-auto-populate), and sees role-appropriate primary actions.
- [ ] **Balanced Density & Zero Dead Whitespace**: Confirm desktop (`1440×900`) and mobile (`390×844`) have balanced vertical rhythm with no giant empty half-cards or barren page bodies.
- [ ] **1:1 Reference Parity**: Compare side-by-side with `web_reference_screenshot`. If the output looks like a plain wireframe instead of an industry-standard app, refine and re-shoot before finishing.
