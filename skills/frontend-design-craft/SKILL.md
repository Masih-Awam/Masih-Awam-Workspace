---
name: frontend-design-craft
description: Guides high-craft frontend visual design, aesthetic direction, typography pairing, color restraint, and micro-interaction polish. Use when building new pages, redesigning screens, or elevating bland interfaces.
metadata:
  author: masih-awam
  version: "1.0.0"
---

# Frontend Design Craft

Treat every interface as an intentional product artifact, not a generic component dump.

## 1. Choose a Clear Aesthetic Archetype

Commit to one cohesive direction before assembling widgets:
- **Editorial / Publishing**: Generous whitespace, strong serif or crisp grotesk display headings, hairline dividers, high-contrast ink on paper.
- **Precision SaaS / Engineering**: Tight tracking, monospace metadata (`tabular-nums`), subtle hairline borders, keyboard shortcut hints (`Kbd`), restrained accent color.
- **Operational / Enterprise**: High-clarity data tables, clear status badges, scannable KPI strips, predictable action placement.
- **Tactile / Expressive**: Bold geometric radii or brutalist 0px edges, deliberate surface layering, purposeful focal imagery.

## 2. Typography Scale & Pairing

- Establish a modular scale (`1.25` Major Third for apps, `1.333` Perfect Fourth for landing pages).
- Limit font families to at most 2: one primary sans/serif for display + body, and one monospace (`font-mono`) for IDs, timestamps, metrics, and keyboard shortcuts.
- Use `tabular-nums` on all counters, prices, percentages, and table numeric columns so digits align vertically.
- Keep body copy between `45ch` and `75ch` (`max-w-prose` / `max-w-2xl`) so lines never span edge-to-edge.

## 3. Color Restraint (60 / 30 / 10 Rule)

- **60% Canvas**: Neutral `bg-background` and `bg-card` surfaces for calm reading.
- **30% Structure**: Subtle `border-border`, `bg-muted`, and `text-muted-foreground` to separate regions without visual noise.
- **10% Accent**: Reserve `bg-primary` and status colors (`success`, `warning`, `destructive`) strictly for primary CTAs, active states, and genuine alerts.
- Design for **both Light and Dark mode** by using semantic CSS/Tailwind tokens exclusively.

## 4. Micro-Interactions & Surface Depth

- Differentiate interactive elements from static containers: buttons and links must have clear hover/focus-visible/active feedback.
- Keep transitions crisp (`150ms–220ms`, `ease-out`) and animate only compositor-friendly properties (`opacity`, `transform`).
- Frame generated product imagery cleanly (`rounded-lg border border-border object-cover`) with consistent aspect ratios (`aspect-video`, `aspect-[16/10]`).
