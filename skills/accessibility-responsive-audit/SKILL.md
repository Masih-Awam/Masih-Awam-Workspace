---
name: accessibility-responsive-audit
description: Audits WCAG 2.2 compliance, APCA contrast, keyboard navigation, touch target sizing, ARIA semantics, and responsive breakpoints without horizontal overflow. Use when reviewing or hardening any screen or component.
metadata:
  author: masih-awam
  version: "1.0.0"
---

# Accessibility (WCAG 2.2) & Responsive Audit

Every screen must work cleanly with keyboard navigation, screen readers, and mobile viewports before it is considered done.

## 1. WCAG 2.2 Core Requirements

- **Contrast**: Body text `>= 4.5:1`; large text (`>= 18pt` / `14pt` bold), icons, and input borders `>= 3:1` (verify perceptual contrast in both Light and Dark mode).
- **Focus Appearance (2.4.11)**: Every interactive element (`Button`, `Input`, `Select`, `Tabs`, `Link`) must keep a visible `:focus-visible` ring and must never be obscured by sticky headers.
- **Target Size Minimum (2.5.8)**: Interactive controls must be at least `24x24` CSS px (`44x44px` recommended on mobile touch targets) with comfortable spacing (`gap-2` / `gap-3`).
- **Single-Pointer Alternatives (2.5.7)**: Never rely solely on drag-and-drop or hover; always provide click/keyboard buttons.

## 2. Semantic Structure & Forms

- Maintain a single logical `h1` per screen followed by sequential `h2` -> `h3` headings (never skip heading levels just for visual size).
- Every `Input`, `Select`, `Textarea`, and `Switch` must have an explicit visible label or `ariaLabel`.
- Pair `Dialog` / `AlertDialog` / `Sheet` with clear titles and keyboard `Escape` dismissal.
- Respect `prefers-reduced-motion` on custom animations.

## 3. Responsive Breakpoint Audit

Verify layout at **375px (mobile)**, **768px (tablet)**, and **1280px+ (desktop)**:
- **Zero Horizontal Overflow**: Never rely on `overflow-x-hidden` on `body` to hide broken grids; use responsive grid classes (`grid-cols-1 md:grid-cols-12`), `flex-wrap`, and `min-w-0` on flex children.
- **Tables & Dense Lists**: Wrap wide tables in scrollable containers or keep column counts focused (`4–6` high-value columns).
- **Readable Text**: Ensure mobile headlines scale cleanly without clipping or awkward single-word wrapping.
