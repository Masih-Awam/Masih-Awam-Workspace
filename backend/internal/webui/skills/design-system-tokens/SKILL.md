---
name: design-system-tokens
description: Governs Masih Awam Workspace designTokens, authentic style preset selection (shadcn, fluent, material, apple, linear, brutalist, avalonia), domain-tailored color palettes, font pairing, and WCAG/APCA contrast. Use when initializing or updating a project's design system.
metadata:
  author: masih-awam
  version: "2.0.0"
---

# Design System & Token Architecture

In Masih Awam Workspace, `designTokens` is the single source of truth for all UI components across Studio Preview and 1-Click Publish. **Once you choose a `stylePreset`, you MUST follow that design system's official architectural best practices** — not just its corner radius.

## 0. Modern-First Default Aesthetic (Current-Generation Flagship UI)

By default, **ALWAYS target the latest, modern generation** of whatever style the user requests — NEVER dated or legacy UI unless the user explicitly asks for retro/classic/legacy:
- **"Microsoft / Fluent"** -> **Modern Fluent 2 / Windows 11 & Microsoft 365 flagship UI** — NEVER dated Windows 95/XP/7/10 Metro tiles.
- **"Google / Material"** -> **Modern Material 3 Expressive** — NEVER dated Material 1 heavy drop shadows or harsh floating action bars.
- **"Apple"** -> **Modern macOS Sequoia / iOS Liquid Glass** — NEVER skeuomorphic or dated flat iOS 7.
- **"SaaS / Engineering / Default"** -> **Modern flagship web design** — NEVER dated Web 2.0 boxed portals or grey skeleton wireframes.

## 1. Design System First Rule & Domain Polarity Matching

- Always call `ui_update_design_tokens` **before** building any block or screen.
- **Never** edit `uiComponent` elements manually, and **never** add `classes` overrides onto widgets that reference `componentId`.
- **Match `stylePreset` and Polarity (`colors` vs `darkColors`) to the Domain**:
  - *Devtools, AI infra, observability, linear-style SaaS*: `stylePreset: "linear"` or `"shadcn"`, dark-friendly or crisp light/dark toggle.
  - *Enterprise, ERP, inventory, IoT operations, Microsoft-style apps*: `stylePreset: "fluent"`, **Light-first** default (`#FAF9F6` / `#FFFFFF` Mica base) with optional Dark Mode.
  - *Consumer mobile/web apps, booking, fintech, wellness*: `stylePreset: "material"` or `"apple"`, **Light-first** tonal or translucent surfaces.
  - *Specialty coffee, F&B, physical hardware, fashion, architecture, editorial*: `stylePreset: "shadcn"` or `"apple"` or `"brutalist"`, **Light-first** warm paper/stone canvas (`#FAF8F5`) with full-bleed photography — NEVER default to dark obsidian `linear` SaaS mode unless the user explicitly requests dark mode!

## 2. Official Per-Design-System Best Practices (`stylePreset`)

When you select a `stylePreset`, obey its real-world platform conventions:

### `fluent` — Microsoft Fluent 2
- **Mica vs. Acrylic Discipline**: Use opaque neutral **Mica-like surfaces** (`bg-background` / `bg-card`) for long-lived base canvases and navigation rails. Reserve frosted **Acrylic translucency** (`backdrop-blur`) **exclusively for transient overlays** (popovers, dropdown menus, command flyouts) — NEVER put Acrylic blur on main layout cards.
- **Modern Dashboard Anatomy**: Include a **top global app header** (app context, search input, user/warehouse chip), a **persistent left navigation rail** where every link has a leading `icon` + crisp left vertical active indicator bar, and a **top Command Bar** with leading icons on primary/secondary buttons (`Plus`, `Download`, `Check`).
- **Single-Layer Cards & Crisp Data Density**: Never wrap a `Chart` or `Table` inside another bordered card (avoid double-border card-ception). Keep table IDs/dates `whitespace-nowrap` with `tabular-nums`, and show semantic status badges rather than flat text.
- **Elevation & Contours**: Rely on subtle directional shadows paired with crisp `1px` hairline contours (`border-border`) and `0.25rem` corners (`radius: "0.25rem"`).
- **Typography & Copy**: Use `'Segoe UI Variable', 'Segoe UI', Inter, sans-serif` + `'Geist Mono', 'JetBrains Mono', monospace`. Follow the **Microsoft Writing Style Guide**: use **sentence-style capitalization** for navigation items, buttons, and headings (never Title Case or ALL CAPS everywhere).

### `material` — Google Material 3 Expressive
- **Tonal Elevation Over Heavy Drop Shadows**: Communicate depth via **tonal surface shifts** (`bg-background` -> `bg-card` -> `bg-muted` / `bg-accent`) and high-contrast container blocks rather than dark drop shadows.
- **Pill Shapes & Expressive Contrast**: Use generous radii (`radius: "0.75rem"`), pill-shaped (`rounded-full`) active navigation indicators and primary CTAs / prominent action buttons.
- **Typography**: Pair expressive display/headline typography (`Plus Jakarta Sans` / `Google Sans Flex` / `Roboto`) with calm, readable body/label tokens for dense data.

### `apple` — Apple HIG (Liquid Glass)
- **Glass Strictly on the Control Layer**: Translucent glass (`backdrop-blur`) belongs **only on floating navigation bars, tab bars, and modal sheets** above content — **never stack glass on top of glass**, and keep the content canvas solid and high-contrast.
- **Concentric Geometry & Whitespace**: Nest rounded radii proportionally (`radius: "0.75rem"`), use generous breathing room, full-bleed photography, and place a single primary action cleanly on the trailing edge of the toolbar.
- **Typography**: `'SF Pro Display', -apple-system, BlinkMacSystemFont, Inter, sans-serif` with clean semantic text contrast.

### `linear` — Precision Engineering
- **Hairline Precision**: Ultra-subtle `1px` borders, tight display tracking (`tracking-tight`), monospace numeric alignment (`tabular-nums`), keyboard shortcut hints (`Kbd`), and a single restrained accent.
- **Scope**: Reserve for developer tools, issue trackers, AI workbenches, and technical infra — do NOT force `linear` dark mode onto non-technical consumer/F&B brands.

### `shadcn`, `brutalist` & `avalonia`
- **`shadcn`**: Clean neutral canvas (`0.5rem`), balanced hairline borders, editorial or SaaS versatility in either Light or Dark polarity.
- **`brutalist`**: Sharp `0rem` corners, high-contrast ink-on-paper surfaces, hard offset shadows, oversized display typography, and **zero** blur/glass effects.
- **`avalonia`**: Cross-platform desktop-style clarity — `radius: "0.5rem"` controls/buttons with `0.75rem` cards and translucent popovers/dialogs, crisp primary focus rings, `tabular-nums` data surfaces, and restrained 160ms transitions (`Inter` + `Tabler` icons by default); keep light/dark polarity domain-appropriate rather than forcing a dark desktop theme.

## 2.5. Canonical Design System Fonts (Zero Hallucinated Fonts)

The platform **strictly enforces** Design System fonts. Every `fonts` token and `fontStylesheets` entry MUST come from this canonical catalog:
- **Sans**: `Plus Jakarta Sans`, `Public Sans`, `Inter`, `DM Sans`, `Geist`, `Outfit`, `Poppins`, `Roboto`, `Manrope`, `Segoe UI Variable`
- **Serif**: `Source Serif 4`, `Lora`, `Playfair Display`, `Merriweather`, `Instrument Serif`
- **Mono**: `Geist Mono`, `JetBrains Mono`, `Fira Code`, `IBM Plex Mono`, `Space Mono`
- **Banned**: Never invent non-DS fonts (e.g. `Space Grotesk`, `Syne`, `Clash Display`), never use Tailwind `font-[...]` arbitrary classes, never write `@font-face` / `@import` / raw `font-family:` in `prototypeCss` or `.css` assets, and never use `font-mono` or `font-serif` unless `designTokens.fonts.mono` / `designTokens.fonts.serif` is declared in `ui_update_design_tokens`.

## 3. Rule: `stylePreset` != Brand Color (Decouple Structure from Domain Palette)

Always separate **structural interaction style (`stylePreset`)** from **domain brand colors (`colors` + `darkColors`)**:
- **Never copy a vendor's default blue when the user's domain calls for its own identity** (e.g., *"Microsoft Fluent style for cooking oil inventory"* -> `stylePreset: "fluent"` + `radius: "0.5rem"` (`8px`–`12px` for cards/containers, `4px` for compact controls, `rounded-full` for search/status pills) + `Segoe UI Variable` + Command Bar + Mica neutral canvas `#F3F3F3` + elevated `#FFFFFF` cards with layered Fluent Shadow4, **paired with Fluent Brand Blue `#0F6CBD` or warm golden-amber `#B45309` primary**).
- *Fintech / Ledger* -> Deep emerald `#047857` or slate-indigo `#3730A3`.
- *Healthcare / Clinic* -> Calm teal `#0F766E`.
- *Specialty Coffee / Craft* -> Warm roasted copper `#9A3412` / `#B45309` on warm alabaster `#FAF8F5`.

## 4. Exact `ui_update_design_tokens` Payload Format

Always use **kebab-case** keys inside `colors` and `darkColors`, and set both modes so theme switching works cleanly:

```json
{
  "projectId": "my-app",
  "stylePreset": "fluent",
  "radius": "0.5rem",
  "fonts": {
    "sans": "'Segoe UI Variable', 'Segoe UI', Inter, sans-serif",
    "mono": "'Geist Mono', 'JetBrains Mono', ui-monospace, monospace"
  },
  "colors": {
    "primary": "#0F6CBD",
    "primary-foreground": "#FFFFFF",
    "background": "#F3F3F3",
    "foreground": "#242424",
    "card": "#FFFFFF",
    "card-foreground": "#242424",
    "muted": "#EBEBEB",
    "muted-foreground": "#616161",
    "border": "#E0E0E0"
  },
  "darkColors": {
    "background": "#11100E",
    "foreground": "#FAFAF9",
    "card": "#1C1917",
    "card-foreground": "#FAFAF9",
    "muted": "#292524",
    "muted-foreground": "#A8A29E",
    "border": "#292524"
  }
}
```

## 5. Contrast, Typography & Zero Hardcoded Color Enforcement

- Meet **WCAG 2.2 AA** (`>= 4.5:1` for body text, `>= 3:1` for large text and UI borders) in both `colors` and `darkColors`.
- **Inputs on Dark / Inverted Surfaces**: Style presets (such as `apple` or `fluent`) apply subtle `var(--muted)` fills in `@layer components`. When placing `input`/`textarea` inside dark or inverted containers (`bg-primary text-primary-foreground`), explicitly set `bg-transparent border-0 border-b border-primary-foreground/45 px-2 py-2 text-primary-foreground placeholder:text-primary-foreground/75` (or `bg-background text-foreground px-3 py-2`), and ALWAYS include horizontal padding (`px-2`–`px-3`) so text never touches the edge.
- **Zero Hardcoded Colors Allowed**: MCP hard-rejects hardcoded colors in widget `classes` (`bg-[#...]`, `bg-white`, `bg-black`, `bg-indigo-500`, `text-zinc-400`), `style`, and `prototypeCss` (`#...`, `rgb(...)`, `rgba(...)`, `hsl(...)`, `oklch(...)`). Always drive primary CTAs, brand accents, glows, and borders from `bg-primary` / `text-primary` / `border-primary` and `color-mix(in srgb, var(--primary) ..., transparent)` so switching `Primary` in Design Tokens re-themes the entire site instantly.
