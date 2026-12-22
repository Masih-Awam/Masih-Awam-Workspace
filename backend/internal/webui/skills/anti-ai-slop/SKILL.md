---
name: anti-ai-slop
description: Rejects generic AI-generated UI aesthetics, template layouts, and cliché visual defaults. Use when designing, generating, reviewing, or refactoring any screen, landing page, dashboard, or component layout.
metadata:
  author: masih-awam
  version: "2.1.0"
---

# Anti-AI Slop Guardrail

Never ship generic, templated "AI-looking" interfaces. Every screen must look intentionally art-directed for its real-world domain and follow the chosen Design System's official architecture.

## Banned Visual Clichés (Classic & 2025–2026 AI Tells)

1. **Card-Ception & Boxed-Everything ("You Might Not Need a Card")**:
   - NEVER wrap every section, paragraph, or sub-metric in `rounded-xl border bg-card`, and NEVER nest cards inside cards with 1px semi-transparent borders (`border-white/10`).
   - Separate sections using generous whitespace, typography scale, full-bleed imagery, or subtle background polarity shifts instead of enclosing everything in rounded boxes.
2. **Mandatory Symmetric Bento Grids & Numbered `01 / 02 / 03 / 04` Cards**:
   - Do NOT default every landing page to a 2×2 or 3×3 bento grid, and NEVER number feature cards with `01 — ...`, `02 — ...`, `03 — ...` unless presenting a genuine sequential process.
   - Reserve bento grids strictly for multi-metric operational dashboards or asymmetric product showcases.
3. **Repetitive Uppercase Monospace Eyebrows**:
   - NEVER float tiny tracked-out uppercase `font-mono` eyebrow tags above every section heading (`[ 01 // OVERVIEW ]`, `BATCH 014 · ...`, `SYSTEM_STATUS: ONLINE`, `FEATURE ARCHITECTURE`). Vary section openings naturally; consumer, editorial, and hospitality brands should use clean editorial typography, not developer telemetry labels.
4. **Forced Dark Mode + Unmotivated Ambient Glow Orbs**:
   - NEVER force pitch-black/obsidian dark mode (`#09090b`) with corner radial glow orbs onto non-devtool domains (coffee, food, retail, hospitality, healthcare, finance, education). Match polarity to the domain: physical craft, editorial, and consumer brands should default to warm Light/paper surfaces or crisp editorial contrast unless the user explicitly requests dark mode or a dark-first devtool style.
5. **Uniform 3-Column Initial-Avatar Testimonial Boxes**:
   - NEVER emit 3 identical bordered quote cards with circular 2-letter initial avatars (`KT`, `FL`, `MC`). Replace with a single high-impact editorial pull-quote, an asymmetric 2-column case study, or a media-backed customer story.
6. **Cookie-Cutter SaaS Page Formula**:
   - NEVER blindly repeat the exact same skeleton (*centered pill -> centered H1 -> 2 buttons -> logo strip -> 2x2 bento -> 3 testimonial boxes -> boxed email CTA -> 4-col footer*) across unrelated domains. Let the domain's real-world reference sites dictate the page rhythm.
7. **Classic AI Slop**:
   - **Purple-to-Pink Gradients**: No `from-purple-500 to-pink-500` or neon indigo text/glows.
   - **Emoji Bullets**: No `🚀`, `✨`, `⚡` next to headings or feature titles.
   - **Blanket Hover Lift**: No `hover:scale-105` on every card.
   - **Unmotivated Glassmorphism**: Never slap `backdrop-blur` on arbitrary dark boxes; reserve blur strictly for systems that define it (Fluent Acrylic transient flyouts or Apple Liquid Glass floating controls).
   - **Hardcoded Colors**: Never use raw hex (`bg-[#...]`), `bg-white`, `text-black`, or `bg-slate-900`. Always use semantic tokens (`bg-background`, `bg-card`, `text-foreground`, `text-muted-foreground`, `border-border`, `bg-primary`).
   - **Inter + Mono Echo Chamber**: Do not pair Inter + JetBrains Mono on every site regardless of domain; pick editorial serifs, geometric grotesks, or `Segoe UI Variable` as appropriate.
8. **Copy & Section Bloat (Filler Text & Unnecessary Sections)**:
   - NEVER write multi-sentence paragraphs inside feature cards, redundant subheadings that merely rephrase the H1, or gratuitous telemetry/coordinate captions on non-technical sites.
   - NEVER add filler sections (generic logo strips, 3-card testimonials, redundant "How it works" steps) unless they genuinely serve the user's goal. Cut ruthlessly so copy is short, dense, and clear.

## Required Replacements

- **Establish an Archetype & Follow Its Design System**: Commit to a domain-authentic archetype (*Editorial Print*, *Warm Craft Commerce*, *Fluent 2 Operations*, *Material 3 Expressive*, *Apple Liquid Glass*, *Precision Devtool*) and follow that system's official rules in `design-system-tokens/SKILL.md`.
- **Open Editorial Composition**: Use split heroes, full-bleed photography, open 2-column specifications with hairline dividers, and deliberate negative space (`py-24` / `gap-12`).
- **Use Real Domain Content**: Populate tables, charts, and metrics with authentic domain entities and units — never `"Feature 1"` or `"Lorem ipsum"`.
- **Typography Contrast**: Pair tight display headings (`tracking-tight`) with calm, readable body copy (`15px–18px`, `leading-relaxed`, `max-w-prose`).

## Pre-Delivery Slop Audit

Before finishing any UI task, verify:
- Zero card-ception, zero `01/02/03/04` numbered bento clichés, zero repetitive mono eyebrows above every H2, zero 3-card initial-avatar testimonial grids.
- Domain polarity & `stylePreset` genuinely fit the industry (not forced dark `linear` on a non-devtool site).
- Zero banned gradients, zero decorative emoji bullets, zero hardcoded colors.
- Copy is concrete and verb-driven (no *"Seamless"*, *"Unlock"*, *"Elevate"*, *"Next-generation"*).
