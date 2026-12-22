---
name: gsap-motion
description: Implements performant React animations with GSAP v3.13+, useGSAP, ScrollTrigger, Flip, and SplitText. Use when writing custom React motion choreography, scroll-driven reveals, or layout transitions in exported/custom code.
metadata:
  author: masih-awam
  version: "1.0.0"
---

# GSAP Motion Engineering (React)

> **Workspace Native Support**:
> - For simple entrance reveals (`fade-up`, `fade-in`, `scale-in`, `slide-left`, `slide-right`), prefer declarative `props.motion` (+ optional `motionDelay`, `motionDuration`) on `container`, `image`, or `svg` widgets — zero JS required.
> - For GSAP choreography in Studio Motion Preview & 1-Click Publish, pass `motionScript` via `project_update_settings`. Workspace injects `libs` (`gsap@3.15.1`, `ScrollTrigger`, `Flip`, `SplitText`) inside `gsap.context(..., root)`, and supports returning a cleanup function.
> - Apply the `@gsap/react` `useGSAP()` patterns below when writing custom or exported React components.

## 1. Mandatory `useGSAP()` Hook & Scoping

Never use raw `useEffect` for GSAP. Always use `@gsap/react`'s `useGSAP()` so animations, `ScrollTrigger`s, and `SplitText` instances revert cleanly under React StrictMode and unmount:

```tsx
import { useRef } from "react";
import gsap from "gsap";
import { useGSAP } from "@gsap/react";
import { ScrollTrigger } from "gsap/ScrollTrigger";

gsap.registerPlugin(useGSAP, ScrollTrigger);

export function FeatureSection() {
  const containerRef = useRef<HTMLDivElement>(null);

  useGSAP(() => {
    gsap.from(".reveal-item", {
      y: 24,
      opacity: 0,
      duration: 0.7,
      stagger: 0.08,
      ease: "power3.out",
      scrollTrigger: { trigger: ".reveal-grid", start: "top 80%", once: true },
    });
  }, { scope: containerRef });

  return <section ref={containerRef}>...</section>;
}
```

## 2. Event-Driven Animations (`contextSafe`)

Wrap click/hover/drag handlers in `contextSafe` returned from `useGSAP` so dynamically created tweens are still tracked and cleaned up on unmount:

```tsx
const { contextSafe } = useGSAP({ scope: containerRef });
const onToggle = contextSafe(() => {
  gsap.to(".panel", { opacity: 1, y: 0, duration: 0.25, ease: "power2.out" });
});
```

## 3. `ScrollTrigger` Rules

- **Never nest `scrollTrigger` inside individual tweens of a master `gsap.timeline()`**. Attach `scrollTrigger` only to the parent timeline or standalone tweens.
- Keep `dependencies` minimal so frequently changing React state does not tear down and rebuild scroll measurements.
- Call `ScrollTrigger.refresh()` after late-loading images or dynamic height changes settle.

## 4. `SplitText` & `Flip` Patterns

- **SplitText (free in GSAP v3.13+)**: Split headlines only when needed (avoid splitting huge body paragraphs on initial mount). Because `SplitText` mutates DOM nodes, always create it inside `useGSAP()` so `.revert()` restores original markup automatically.
- **Flip**: Capture state before React state/layout mutation (`const state = Flip.getState(".card")`), update state, then animate with `Flip.from(state, { duration: 0.4, ease: "power2.inOut", absolute: true })` in `useGSAP` / `useLayoutEffect`.

## 5. Image Animation Best Practices (Anti-Flicker)

- **NEVER** put `animate-pulse`, looping opacity keyframes, or continuous breathing pulses on photographs or `<img>` widgets.
- For scroll-triggered image reveals, use a single-pass `once: true` reveal with `force3D: true` and `immediateRender: false` (or CSS initial hidden state paired with `autoAlpha: 1`) so images never flash on load or flicker while scrolling.
- **Never** apply CSS `transition` to the exact same property (`opacity`, `transform`, `clip-path`) that GSAP is animating on the same element — CSS transitions fight GSAP's per-frame updates and cause visible pulsing/flicker.

## 6. Accessibility (`prefers-reduced-motion`)

Always wrap non-essential motion in `gsap.matchMedia()`:
```ts
const mm = gsap.matchMedia();
mm.add("(prefers-reduced-motion: no-preference)", () => { /* motion here */ });
```
