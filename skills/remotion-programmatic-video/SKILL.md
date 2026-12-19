---
name: remotion-programmatic-video
description: Creates deterministic, studio-compatible programmatic videos in React using Remotion v4 primitives (interpolate, spring, Sequence, AbsoluteFill, calculateMetadata, OffthreadVideo). Use when building JS/React video compositions or motion graphics renders.
metadata:
  author: masih-awam
  version: "1.0.0"
---

# Remotion v4 Programmatic Video Engineering

Remotion renders React components frame-by-frame in a headless browser. Every visual state must be a pure function of `useCurrentFrame()`.

## 1. Frame-Driven Motion (Zero CSS Transitions)

- **Never** use CSS `transition`, `@keyframes`, or Tailwind `animate-*` classes — they drift out of sync during headless frame capture.
- Drive every property from `useCurrentFrame()` + `interpolate()` with explicit clamping:

```tsx
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";

const frame = useCurrentFrame();
const { fps } = useVideoConfig();

const opacity = interpolate(frame, [0, 20], [0, 1], {
  extrapolateLeft: "clamp",
  extrapolateRight: "clamp",
});
const progress = spring({ frame, fps, config: { damping: 14, stiffness: 120 } });
const translateY = interpolate(progress, [0, 1], [32, 0]);
```

- Prefer individual style transform properties (`scale`, `rotate`, `translate`) or simple inline transforms so Remotion Studio inspection stays clean.

## 2. Composition Architecture (`AbsoluteFill` & `Sequence`)

- Use `<AbsoluteFill>` for full-frame layered scenes instead of manual `position: absolute; inset: 0`.
- Use `<Sequence from={startFrame} durationInFrames={len}>` to modularize scenes; inside a `Sequence`, `useCurrentFrame()` resets to `0` locally, making scenes reusable.
- Pass `layout="none"` on `<Sequence>` when you do not want an extra wrapper `<div>`.

## 3. Dynamic Data & Async Assets

- Use `calculateMetadata` on `<Composition>` to compute dynamic `durationInFrames`, `width`/`height`, or fetch props before bundling/rendering starts.
- Wrap remote font/image/API loading in `delayRender()` and `continueRender(handle)` so Remotion never captures blank or half-loaded frames.

## 4. Media & Rendering Performance

- Always use `<OffthreadVideo>` instead of HTML `<video>` for smooth, multi-threaded FFmpeg C-API frame extraction.
- Keep `staticFile()` for bundled local assets (`public/`).
- Set `fps` (`30` or `60`), `width` (`1920`), and `height` (`1080`) consistently across compositions.
