---
name: svg-design-mastery
description: Teaches production-grade SVG authoring, viewBox scaling, cubic Bézier path optimization, SVGO cleanup, accessibility, and stroke animations. Use when creating custom vector icons, illustrations, logos, diagrams, or animated SVG paths.
metadata:
  author: masih-awam
  version: "2.1.0"
---

# SVG Design Mastery

Treat SVGs as clean, scalable, accessible code — never raw bloated exports from vector editors.

> **Workspace Native Support**:
> - For static vector illustrations/logos, upload `.svg` via `asset_upsert_image` and render with `type: "image"` (sandboxed by `<img>`).
> - For theme-aware `currentColor` icons or animated `<path>` graphics (`stroke-dashoffset`, GSAP), use the native `type: "svg"` widget (`props.markup`, optional `props.ariaLabel`, `props.domId`, `props.motion`). Workspace automatically sanitizes inline SVG markup (stripping `<script>`, `<foreignObject>`, and `on*` handlers) in both Studio Preview and 1-Click Publish.

## 0. High-Craft Visual Standards (Zero Lazy Wireframes)

- **Never ship lazy 2–3 primitive SVGs**: Three concentric circles or an empty box with two horizontal lines looks like a broken placeholder. Every feature/bento/hero SVG illustration MUST look like a real product schematic or bespoke vector artwork.
- **3+ Visual Layers on Feature/Hero SVGs**:
  1. **Backdrop layer**: Subtle dot-matrix `<pattern>`, concentric/perspective grid lines, or a soft `<radialGradient>` glow (`stop-color="var(--primary)"` at `0.18` -> `0` opacity).
  2. **Midground schematic layer**: Nested rounded UI panels (`rx="6"`), crisp icon nodes, connected Bézier pipeline paths (`pathLength="1"`), mini bar charts, or syntax-highlighted code lines (`opacity="0.35"`–`0.75"`).
  3. **Foreground focal layer**: Active node ring, glowing primary connector (`stroke="var(--primary)"`), or crisp status pill/badge.
- **100% Design-Token Driven SVG Colors (Zero Hardcoded Hex)**:
  - ALWAYS use `currentColor`, `var(--primary)`, `var(--primary-foreground)`, `var(--card)`, `var(--muted-foreground)`, `var(--border)`, `var(--foreground)`, and `stop-color="var(--primary)"` inside `<linearGradient>` / `<radialGradient>` so changing `Primary` or Light/Dark mode in Design Tokens automatically re-themes every SVG!
- **Logo Strips & Sponsor/Customer Bars**:
  - Every company/partner in a logo strip or marquee MUST be authored as a bespoke `type: "svg"` widget combining a distinct geometric emblem/glyph + typographic wordmark (`currentColor`, crisp `viewBox="0 0 140 28"`) — NEVER plain `type: "text"` words (even when using neutral placeholder brand names).

## 1. `viewBox` & Coordinate Discipline

- Always define an explicit integer `viewBox="0 0 W H"` (e.g., `viewBox="0 0 24 24"` for UI icons, `viewBox="0 0 800 450"` for illustrations).
- Standardize icon artboards (`24x24` with `2px` safe padding) so icons swap cleanly without layout shift.
- Control scaling with `preserveAspectRatio`:
  - `xMidYMid meet` (default): scales uniformly without cropping.
  - `xMidYMid slice`: fills container edge-to-edge like `object-fit: cover`.
  - `none`: stretches to container (only for fluid waves/dividers).

## 2. Cubic Bézier & Path Optimization

- Prefer smooth cubic shorthand `S x2 y2, x y` (or relative `s`) when chaining tangent curves instead of repeating redundant control points with `C`.
- Round coordinates to **1–2 decimal places** (`12.35`, never `12.3489123`).
- Use relative lowercase commands (`m`, `l`, `c`, `s`, `z`) for compact paths and better gzip compression.
- Merge paths that share identical `fill`/`stroke` attributes into one `<path d="..." />` with multiple `M` subpaths.

## 3. Clean Markup & Theming

- Strip editor metadata (`sketch:*`, `inkscape:*`, `data-name`), empty `<g>` wrappers, and unused `<defs>`.
- Replace hardcoded colors (`#000`, `#111827`) with `currentColor` on UI icons so they inherit `text-foreground`, `text-muted-foreground`, or `text-primary` automatically in Light/Dark mode.
- Avoid inline `<style>` tag ID collisions across multiple SVGs on the same page; use attributes or scoped classes.

## 4. Accessibility (a11y)

- **Decorative SVGs** (next to visible text labels): set `aria-hidden="true"` and `focusable="false"`.
- **Informational SVGs** (standalone icon buttons, diagrams, status badges): set `role="img"` and wire `aria-labelledby="title-id"` with a concise `<title id="title-id">...</title>` (and `<desc>` for complex charts).

## 5. High-Performance Stroke Animations

- Animate line drawing using `stroke-dasharray` and `stroke-dashoffset`:
  1. Compute exact path length dynamically (`path.getTotalLength()`) or use `pathLength="1"` on `<path>` so `stroke-dasharray: 1` and `stroke-dashoffset: 1 -> 0` works cleanly without JS measurement.
- Only animate `stroke-dashoffset`, `opacity`, and `transform` (`transform-box: fill-box; transform-origin: center;`). Never animate `width`, `height`, or raw `d` in tight loops.
