---
name: ux-copywriting-microcopy
description: Crafts clear, human-centered UI copy, verb-first CTAs, contextual error messages, and actionable empty states while eliminating AI buzzwords. Use when writing headlines, buttons, labels, form errors, empty states, or onboarding copy.
metadata:
  author: masih-awam
  version: "2.0.0"
---

# UX Copywriting & Anti-Cliché Microcopy

Sharp microcopy makes software feel trustworthy and effortless; AI buzzwords and bloated paragraphs make even polished UIs feel fake. **Every word on screen must earn its pixel.**

## 1. Ruthless Conciseness & Word-Count Budgets

- **Hero H1**: **3–7 words max**. Punchy, concrete, single thought — never a 2-sentence headline.
- **Hero Subheading**: **1 crisp sentence (`<= 16–18 words`)**, or omit completely if the headline and visual already say enough.
- **Feature / Card Body**: **1 short sentence (`<= 14 words`)** — never 3–4 line essays inside cards.
- **CTA / Button Labels**: **1–3 words**, verb-first (`"Reserve Kuro-01"`, `"Create session"`, `"Export CSV"`).
- **Delete Redundant & Filler Copy**:
  - Never rephrase the H1 in the subheading.
  - Never add decorative metadata footers, fake serial numbers/coordinates, unnecessary eyebrow tags above headings, or explanatory paragraphs beneath visuals that already speak for themselves.
- **Delete Unnecessary Sections**:
  - Every section must serve the user's core goal. Never pad a page with fake testimonials, generic logo strips, or filler "How it works" steps just to stretch page height.
- **50% Cut Pass**: Before finalizing any screen, re-read every text widget and cut 30–50% of filler words.

## 2. Banned AI Buzzwords & Clichés

Never use:
- *"Unlock the power of..."*, *"Elevate your..."*, *"Revolutionize"*, *"Supercharge"*, *"Game-changer"*, *"Delve into"*, *"Seamless workflow"*, *"Next-gen AI-powered..."*, *"In today's fast-paced world..."*.
- Replace vague hype with concrete outcomes:
  - **Bad**: *"Unlock seamless inventory synergy today."*
  - **Good**: *"Reconcile warehouse stock in minutes."*

## 3. Verb-First, Outcome-Driven CTAs

- Tell the user exactly what happens on click:
  - `"Create project"`, `"Save session"`, `"Upload image"`, `"Export CSV"`, `"Run validation"`
  - Avoid generic `"Submit"`, `"Click here"`, `"OK"`, `"Proceed"`.

## 4. Contextual Error Messages & Actionable Empty States

- **Errors**: Explain **what went wrong** and **how to fix it** while preserving entered values (*"Stock count cannot be negative. Enter 0 or higher."*).
- **Empty States**: Never leave a table or list blank with `"No data"` — state what is missing + offer the single next action (*"No stock sessions yet."* + `"New session"` button).

## 5. Tone & Formatting

- Match capitalization to the active Design System (e.g., **sentence case** for Fluent 2 and clean modern UI: `"New stock session"`, not `"New Stock Session"`).
- Put units and constraints directly in helper text or labels (`"Max 15 MB (PNG, JPEG, WebP)"`).
