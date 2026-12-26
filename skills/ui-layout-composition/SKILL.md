---
name: ui-layout-composition
description: Structures responsive page layouts, 8pt spacing grids, asymmetric Bento grids, visual hierarchy, and Workspace container composition. Use when planning screen structure, placing sections, or fixing cramped/unbalanced UI layouts.
metadata:
  author: masih-awam
  version: "2.0.0"
---

# UI Layout & Spatial Composition

Great UIs feel effortless because spatial rhythm, grouping, and focal hierarchy are solved before styling — and unnecessary clutter is left out.

## 1. Spacing & Grid Discipline

- **4pt / 8pt Rhythm**: Use consistent Tailwind spacing steps (`gap-2`, `gap-4`, `gap-6`, `gap-8`, `py-12`, `py-16`, `py-24`) — avoid arbitrary pixel gaps.
- **12 / 8 / 4 Column Responsive Grids**: Use `grid-cols-1 md:grid-cols-12` (or `lg:grid-cols-12`) so mobile stacks cleanly (`1 col`) while desktop supports asymmetric splits (`7+5`, `6+6`, `8+4`).
- **Max Container Widths**: Constrain reading/hero content (`max-w-5xl` or `max-w-6xl mx-auto px-6`) so ultra-wide monitors keep balanced margins.

## 2. Template-First & Domain-Driven Composition

- **Template-First Rule**: Always check `workspace://catalogs/patterns` and start with built-in Studio templates via `ui_mutate_widget_tree(action: "insert_pattern", patternId: ...)` (`dashboard-page`, `login-screen`, `stat-cards`, `page-header`, `data-table-card`, `activity-feed`) when building dashboards, ERPs, or auth screens—only build custom shells from scratch when cloning a user-supplied URL/screenshot 1:1.
- **No Mandatory Page Formula**: Never force every site into the same *Hero -> Logo Strip -> 2x2 Bento -> 3 Testimonials -> CTA Box -> Footer* template. Let the domain and active `stylePreset` dictate the structure:
  - *Editorial / Physical Craft / Brand*: Split or full-bleed hero, open 2-column specifications separated by whitespace or hairline dividers (no cards everywhere), single focal showcase, concise footer.
  - *Fluent 2 Operations / Dashboard*: Left navigation rail + top Command Bar + compact KPI strip + `DataTable`/`Chart` workspace canvas.
  - *Multi-Metric SaaS*: Asymmetric `7+5` split only where genuine metrics/previews coexist.
- **Delete What Doesn't Earn Its Place**: Fewer, higher-craft sections always beat long padded pages filled with filler boxes.
- **Avoid Monotonous Equal Cards**: Never repeat 3–4 identical bordered cards vertically down an entire page.

## 3. Gestalt Grouping & Visual Hierarchy

- **Proximity**: Related items (label + value, heading + CTA) sit close (`gap-1.5` or `gap-3`); distinct sections breathe (`py-16` to `py-24`).
- **One Primary Action per Viewport**: Never place two competing solid `default` buttons side by side; pair 1 `default` primary button with 1 `outline` or `ghost` secondary button.
- **Readable Measure**: Cap paragraph containers at `max-w-xl` or `max-w-2xl` (`45–75ch`).

## 4. Masih Awam Workspace Layout Rules

- Put Tailwind layout classes (`mx-auto grid max-w-6xl ...`) **only on layout `container` and `image` widgets** (`no componentId`).
- Keep `uiComponent` widgets (`Card`, `Button`, `Badge`, `DataTable`, `Tabs`, `Typography`) free of `classes` overrides so `designTokens` controls padding, borders, and radius consistently.
- Extract repeated headers, sidebars, and footers into `block`s (`ui_upsert_block`) mounted via `blockInstance`.

## 5. Footer & Link Column Craft (Mandatory)

- **Left-Aligned Link Columns**: Always set `flex flex-col items-start text-left gap-2.5` on every footer link column container, and `text-left` on `link` widgets inside columns so `<button>` elements never center-align under left-aligned uppercase headings.
- **Newsletter / Form Inputs**: Always pair `input` widgets in footers or inline bars with explicit horizontal padding (`px-3.5` or `px-4`), visible hairline border (`border border-input`), surface background (`bg-background`), and matched height (`h-10` or `h-11`) alongside their submit button (`shrink-0`).
- **Grid Proportions & Separation**: Use asymmetric desktop splits (`grid-cols-1 md:grid-cols-12` with `md:col-span-4` newsletter/brand + `md:col-span-8` holding a `grid-cols-2 sm:grid-cols-4 gap-8` link grid), separated from the bottom copyright/legal bar by `border-t border-border pt-6 mt-10`.
