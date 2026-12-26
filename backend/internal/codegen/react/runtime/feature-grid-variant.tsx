import { useEffect, useRef, useState, type ReactNode } from "react";
import { RuntimeIcon } from "./icon-renderer";

const DEFAULT_DASHBOARD_IMG = "https://images.unsplash.com/photo-1551288049-bebda4e38f71?auto=format&fit=crop&w=1400&q=80";
const DEFAULT_CODE_IMG = "https://images.unsplash.com/photo-1555066931-4365d14bab8c?auto=format&fit=crop&w=1400&q=80";
const DEFAULT_WORKSPACE_IMG = "https://images.unsplash.com/photo-1460925895917-afdab827c52f?auto=format&fit=crop&w=1400&q=80";
const DEFAULT_OFFICE_IMG = "https://images.unsplash.com/photo-1497366811353-6870744d04b2?auto=format&fit=crop&w=1400&q=80";

const TAB_PHOTOS = [DEFAULT_DASHBOARD_IMG, DEFAULT_CODE_IMG, DEFAULT_WORKSPACE_IMG];

export const FEATURE_VARIANT_CSS = `
[data-feature-grid="1"] { width: 100%; max-width: 100%; box-sizing: border-box; overflow-x: clip; }
[data-fg-browser="1"] { display: flex; flex-direction: column; width: 100%; overflow: hidden; border-radius: calc(var(--radius) + 0.25rem); border: 1px solid color-mix(in srgb, var(--border) 95%, transparent); background: var(--card); box-shadow: 0 24px 48px -18px color-mix(in srgb, var(--foreground) 16%, transparent); }
[data-fg-browser-bar="1"] { display: flex; align-items: center; justify-content: space-between; gap: 0.75rem; border-bottom: 1px solid var(--border); background: color-mix(in srgb, var(--muted) 70%, var(--background)); padding: 0.6rem 0.875rem; }
[data-fg-browser-dots="1"] { display: flex; align-items: center; gap: 0.375rem; flex-shrink: 0; }
[data-fg-browser-dots="1"] span { width: 0.55rem; height: 0.55rem; border-radius: 9999px; background: color-mix(in srgb, var(--muted-foreground) 32%, transparent); }
[data-fg-browser-url="1"] { display: inline-flex; align-items: center; justify-content: center; height: 1.35rem; min-width: 0; max-width: 16rem; flex: 1; border-radius: 9999px; border: 1px solid var(--border); background: var(--background); color: var(--muted-foreground); font-size: 0.68rem; font-weight: 500; padding: 0 0.75rem; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
[data-fg-browser-media="1"] { position: relative; width: 100%; aspect-ratio: 16 / 10; background: var(--muted); overflow: hidden; }
[data-fg-browser-media="1"] img { display: block; width: 100%; height: 100%; object-fit: cover; }
[data-fg-browser-wide="1"] [data-fg-browser-media="1"] { aspect-ratio: 16 / 9; }
[data-fg-photo-mat="1"] { border-radius: calc(var(--radius) + 0.5rem); border: 1px solid var(--border); background: color-mix(in srgb, var(--muted) 55%, var(--background)); padding: 0.625rem; box-shadow: 0 20px 42px -18px color-mix(in srgb, var(--foreground) 14%, transparent); }
[data-fg-photo-mat="1"] img { display: block; width: 100%; aspect-ratio: 4 / 3; object-fit: cover; border-radius: var(--radius); border: 1px solid color-mix(in srgb, var(--border) 70%, transparent); }
[data-fg-eyebrow="1"] { display: inline-flex; align-items: center; gap: 0.45rem; border-radius: 9999px; border: 1px solid color-mix(in srgb, var(--primary) 24%, var(--border)); background: color-mix(in srgb, var(--primary) 8%, var(--background)); color: var(--primary); font-size: 0.72rem; font-weight: 600; letter-spacing: 0.02em; padding: 0.2rem 0.75rem; }
[data-fg-eyebrow-dot="1"] { width: 0.375rem; height: 0.375rem; border-radius: 9999px; background: var(--primary); flex-shrink: 0; }
[data-spotlight-cta="1"] { display: inline-flex; height: 2.5rem; cursor: pointer; align-items: center; justify-content: center; gap: 0.375rem; border-radius: 9999px; background: var(--primary); color: var(--primary-foreground); padding: 0 1.25rem; font-size: 0.875rem; font-weight: 500; border: none; box-shadow: 0 1px 3px 0 color-mix(in srgb, var(--foreground) 14%, transparent); transition: opacity 150ms ease; }
[data-spotlight-cta="1"]:hover { opacity: 0.9; }
[data-feature-grid="1"][data-feature-style="cards-grid"] [data-feature-grid-inner="1"] { display: flex; flex-direction: column; align-items: center; gap: 2.5rem; width: 100%; max-width: 72rem; margin: 0 auto; }
[data-feature-grid="1"][data-feature-style="cards-grid"] [data-feature-grid-inner="1"] > *:nth-child(1) { display: flex; flex-direction: column; align-items: center; text-align: center; max-width: 42rem; gap: 0.625rem; }
[data-feature-grid="1"][data-feature-style="cards-grid"] [data-feature-grid-inner="1"] > *:nth-child(2) { display: grid; width: 100%; max-width: none; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 1.5rem; }
[data-feature-grid="1"][data-feature-style="cards-grid"] [data-feature-grid-inner="1"] > *:nth-child(2) > * { display: flex; flex-direction: column; align-items: flex-start; text-align: left; gap: 0.75rem; border: 1px solid var(--border); background: var(--card); color: var(--card-foreground); border-radius: calc(var(--radius) + 0.125rem); padding: 1.75rem; transition: border-color 180ms ease, box-shadow 180ms ease; }
[data-feature-grid="1"][data-feature-style="cards-grid"] [data-feature-grid-inner="1"] > *:nth-child(2) > *:hover { border-color: color-mix(in srgb, var(--primary) 38%, var(--border)); box-shadow: 0 12px 28px -18px color-mix(in srgb, var(--foreground) 18%, transparent); }
[data-feature-grid="1"][data-feature-style="split-spotlight"] { padding: 2rem 1.5rem; background: transparent; }
[data-feature-grid="1"][data-feature-style="split-spotlight"] [data-feature-spotlight-card="1"] { position: relative; display: grid; grid-template-columns: minmax(0, 5fr) minmax(0, 7fr); align-items: stretch; gap: 3rem; width: 100%; max-width: 80rem; min-height: 35rem; margin: 0 auto; overflow: hidden; border: 1px solid color-mix(in srgb, var(--border) 65%, transparent); border-radius: calc(var(--radius) + 0.85rem); padding: 2.5rem 3.5rem 3.25rem 3.5rem; background: var(--card); color: var(--card-foreground); box-shadow: 0 24px 60px -32px color-mix(in srgb, var(--foreground) 12%, transparent); }
[data-spotlight-wave="1"] { position: absolute; top: 0; right: 0; bottom: 0; width: 64%; pointer-events: none; z-index: 0; overflow: hidden; -webkit-mask-image: linear-gradient(to right, transparent 0%, rgba(0, 0, 0, 0.08) 14%, rgba(0, 0, 0, 0.65) 36%, black 56%); mask-image: linear-gradient(to right, transparent 0%, rgba(0, 0, 0, 0.08) 14%, rgba(0, 0, 0, 0.65) 36%, black 56%); }
[data-spotlight-wave="1"] svg { display: block; width: 100%; height: 100%; }
[data-spotlight-copy="1"] { position: relative; z-index: 10; display: flex; min-width: 0; min-height: 100%; flex-direction: column; align-items: flex-start; justify-content: space-between; padding: 0; background: transparent; }
[data-spotlight-eyebrow-plain="1"] { font-size: 0.9rem; font-weight: 500; letter-spacing: -0.01em; color: var(--foreground); }
[data-spotlight-main="1"] { display: flex; flex-direction: column; align-items: flex-start; gap: 1.75rem; width: 100%; margin: auto 0; padding: 2.5rem 0 1.5rem 0; }
[data-spotlight-stage="1"] { position: relative; z-index: 10; display: flex; align-items: center; justify-content: center; min-width: 0; padding: 1.5rem 0; }
[data-feature-grid="1"][data-feature-style="split-spotlight"] [data-spotlight-cta="1"] { height: 2.85rem; padding: 0 1.5rem; font-size: 0.925rem; font-weight: 500; box-shadow: 0 8px 22px -10px color-mix(in srgb, var(--primary) 55%, transparent); }
[data-feature-grid="1"][data-feature-style="split-spotlight"] [data-fg-browser="1"] { border-radius: calc(var(--radius) + 0.25rem); border: 1px solid color-mix(in srgb, var(--border) 75%, transparent); box-shadow: 0 24px 64px -16px color-mix(in srgb, var(--foreground) 26%, transparent), 0 0 0 1px color-mix(in srgb, var(--card) 50%, transparent); }
[data-feature-grid="1"][data-feature-style="split-spotlight"] [data-feature-grid-inner="1"] { display: flex; flex-direction: column; align-items: flex-start; gap: 1.5rem; width: 100%; text-align: left; }
[data-feature-grid="1"][data-feature-style="split-spotlight"] [data-feature-grid-inner="1"] > *:nth-child(1) { display: flex; flex-direction: column; align-items: flex-start; text-align: left; gap: 0.75rem; max-width: 28rem; margin: 0; }
[data-feature-grid="1"][data-feature-style="split-spotlight"] [data-feature-grid-inner="1"] > *:nth-child(1) > *:nth-child(1) { font-size: clamp(1.85rem, 2.7vw, 2.45rem); line-height: 1.16; font-weight: 500; letter-spacing: -0.03em; color: var(--foreground); }
[data-feature-grid="1"][data-feature-style="split-spotlight"] [data-feature-grid-inner="1"] > *:nth-child(1) > *:nth-child(2) { font-size: 1rem; line-height: 1.55; color: var(--muted-foreground); }
[data-feature-grid="1"][data-feature-style="split-spotlight"] [data-feature-grid-inner="1"] > *:nth-child(2) { display: flex !important; flex-direction: column !important; width: 100%; max-width: none; gap: 0.85rem; margin: 0; padding-top: 0; border-top: none; }
[data-feature-grid="1"][data-feature-style="split-spotlight"] [data-feature-grid-inner="1"] > *:nth-child(2) > * { display: flex; flex-direction: row; align-items: center; gap: 0.7rem; border: none !important; background: transparent !important; box-shadow: none !important; padding: 0 !important; border-radius: 0 !important; }
[data-feature-grid="1"][data-feature-style="split-spotlight"] [data-feature-grid-inner="1"] > *:nth-child(2) > * > *:nth-child(1) { width: 1.125rem; height: 1.125rem; border-radius: 0; background: transparent; color: var(--foreground); display: inline-flex; align-items: center; justify-content: center; flex-shrink: 0; }
[data-feature-grid="1"][data-feature-style="split-spotlight"] [data-feature-grid-inner="1"] > *:nth-child(2) > * > *:nth-child(1) svg { width: 1rem; height: 1rem; }
[data-feature-grid="1"][data-feature-style="split-spotlight"] [data-feature-grid-inner="1"] > *:nth-child(2) > * > *:nth-child(2) { font-size: 0.95rem; font-weight: 400; color: var(--foreground); }
[data-feature-grid="1"][data-feature-style="split-spotlight"] [data-feature-grid-inner="1"] > *:nth-child(2) > * > *:nth-child(3) { display: none; }
[data-fg-centered-grid="1"] { display: flex; flex-direction: column; align-items: center; gap: 2.5rem; width: 100%; max-width: 72rem; margin: 0 auto; }
[data-fg-centered-grid="1"] [data-feature-grid-inner="1"] { display: contents; }
[data-fg-centered-grid="1"] [data-fg-eyebrow-wrap="1"] { order: 0; }
[data-fg-centered-grid="1"] [data-feature-grid-inner="1"] > *:nth-child(1) { order: 1; display: flex; flex-direction: column; align-items: center; text-align: center; max-width: 44rem; gap: 0.625rem; margin-top: -1.5rem; }
[data-fg-centered-grid="1"] [data-fg-browser-wide="1"] { order: 2; max-width: 64rem; border-radius: calc(var(--radius) + 0.5rem); }
[data-fg-centered-grid="1"] [data-feature-grid-inner="1"] > *:nth-child(2) { order: 3; display: grid; width: 100%; max-width: 64rem; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 2rem; padding-top: 0.5rem; }
[data-fg-centered-grid="1"] [data-feature-grid-inner="1"] > *:nth-child(2) > * { display: flex; flex-direction: column; align-items: flex-start; text-align: left; gap: 0.625rem; border: none !important; background: transparent !important; box-shadow: none !important; padding: 0 !important; }
[data-fg-split-shell="1"] { display: grid; grid-template-columns: minmax(0, 6fr) minmax(0, 6fr); align-items: center; gap: 3.5rem; width: 100%; max-width: 74rem; margin: 0 auto; }
[data-fg-split-shell="1"] [data-feature-grid-inner="1"] { display: flex; flex-direction: column; align-items: flex-start; gap: 1.75rem; width: 100%; }
[data-fg-split-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(1) { display: flex; flex-direction: column; align-items: flex-start; text-align: left; margin: 0; gap: 0.625rem; }
[data-fg-split-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(2) { display: flex !important; flex-direction: column !important; width: 100%; max-width: none; gap: 0 !important; margin: 0; border-top: 1px solid var(--border); }
[data-fg-split-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(2) > * { display: grid; grid-template-columns: 2.75rem minmax(0, 1fr); column-gap: 1rem; row-gap: 0.25rem; align-items: start; justify-items: start !important; text-align: left !important; border: none !important; border-bottom: 1px solid var(--border) !important; border-radius: 0 !important; background: transparent !important; box-shadow: none !important; padding: 1.25rem 0 !important; }
[data-fg-split-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(2) > * > *:nth-child(1) { grid-row: 1 / span 2; grid-column: 1; }
[data-fg-split-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(2) > * > *:nth-child(2), [data-fg-split-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(2) > * > *:nth-child(3) { grid-column: 2; width: 100%; justify-self: start; text-align: left !important; }
[data-fg-tabs-shell="1"] { display: grid; grid-template-columns: repeat(12, minmax(0, 1fr)); align-items: center; gap: 2.5rem; width: 100%; max-width: 74rem; margin: 0 auto; }
[data-fg-tabs-shell="1"] [data-feature-grid-inner="1"] { display: contents; }
[data-fg-tabs-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(1) { grid-column: 1 / -1; order: 1; display: flex; flex-direction: column; align-items: flex-start; text-align: left !important; max-width: 42rem; margin: 0; gap: 0.625rem; }
[data-fg-tabs-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(2) { grid-column: span 5 / span 5; order: 2; display: flex !important; flex-direction: column !important; width: 100%; max-width: none; gap: 0.5rem !important; margin: 0; }
[data-fg-tabs-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(2) > * { display: grid; grid-template-columns: 2.5rem minmax(0, 1fr); column-gap: 0.875rem; row-gap: 0.2rem; align-items: start; justify-items: start !important; text-align: left !important; cursor: pointer; border: 1px solid transparent !important; border-left: 3px solid var(--border) !important; border-radius: var(--radius) !important; background: transparent !important; box-shadow: none !important; padding: 1rem 1.125rem !important; transition: background-color 160ms ease, border-color 160ms ease; }
[data-fg-tabs-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(2) > *:hover { background: color-mix(in srgb, var(--muted) 55%, transparent) !important; }
[data-fg-tabs-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(2) > *[data-fg-active="1"] { border-color: var(--border) !important; border-left-color: var(--primary) !important; background: var(--card) !important; box-shadow: 0 10px 24px -18px color-mix(in srgb, var(--foreground) 18%, transparent) !important; }
[data-fg-tabs-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(2) > * > *:nth-child(1) { grid-row: 1 / span 2; grid-column: 1; }
[data-fg-tabs-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(2) > * > *:nth-child(2), [data-fg-tabs-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(2) > * > *:nth-child(3) { grid-column: 2; width: 100%; justify-self: start; text-align: left !important; }
[data-fg-tabs-preview="1"] { grid-column: span 7 / span 7; order: 3; display: flex; flex-direction: column; gap: 0.75rem; min-width: 0; }
[data-fg-tabs-footer="1"] { display: flex; align-items: center; justify-content: space-between; padding: 0 0.25rem; font-size: 0.72rem; color: var(--muted-foreground); }
[data-fg-dots="1"] { display: flex; align-items: center; gap: 0.375rem; }
[data-fg-dot="1"] { width: 0.5rem; height: 0.5rem; border-radius: 9999px; border: none; padding: 0; cursor: pointer; background: color-mix(in srgb, var(--muted-foreground) 32%, transparent); transition: width 180ms ease, background-color 180ms ease; }
[data-fg-dot="1"][data-active="1"] { width: 1.5rem; background: var(--primary); }
@media (max-width: 1024px) {
  [data-feature-grid="1"][data-feature-style="split-spotlight"] [data-feature-spotlight-card="1"], [data-fg-split-shell="1"] { grid-template-columns: minmax(0, 1fr); gap: 2rem; }
  [data-feature-grid="1"][data-feature-style="split-spotlight"] [data-feature-spotlight-card="1"] { min-height: auto; padding: 2rem 1.5rem 2.25rem 1.5rem; gap: 2rem; }
  [data-spotlight-wave="1"] { top: auto; left: 0; right: 0; bottom: 0; width: 100%; height: 46%; -webkit-mask-image: linear-gradient(to bottom, transparent 0%, rgba(0, 0, 0, 0.25) 28%, black 60%); mask-image: linear-gradient(to bottom, transparent 0%, rgba(0, 0, 0, 0.25) 28%, black 60%); }
  [data-spotlight-main="1"] { padding: 1.75rem 0 0.25rem 0; margin: 0; }
  [data-spotlight-stage="1"] { padding: 0; }
  [data-fg-tabs-shell="1"] { display: flex; flex-direction: column; align-items: stretch; gap: 1.5rem; min-width: 0; width: 100%; }
  [data-fg-tabs-shell="1"] [data-feature-grid-inner="1"] > *:nth-child(2), [data-fg-tabs-preview="1"] { width: 100%; min-width: 0; max-width: 100%; }
}
@media (max-width: 768px) {
  [data-feature-grid="1"][data-feature-style="cards-grid"] [data-feature-grid-inner="1"] > *:nth-child(2), [data-fg-centered-grid="1"] [data-feature-grid-inner="1"] > *:nth-child(2) { grid-template-columns: minmax(0, 1fr); }
  [data-feature-grid="1"][data-feature-style="split-spotlight"] { padding: 1.25rem 0.75rem; }
}
`;

function unquote(value?: string): string {
  return (value ?? "").trim().replace(/^"(.*)"$/, "$1");
}

function SpotlightWaveBackdrop({ idPrefix }: { idPrefix: string }) {
  const baseId = `${idPrefix}-wave-base`;
  const r1Id = `${idPrefix}-wave-r1`;
  const r2Id = `${idPrefix}-wave-r2`;
  const r3Id = `${idPrefix}-wave-r3`;
  const blurId = `${idPrefix}-wave-blur`;
  return (
    <div aria-hidden="true" data-spotlight-wave="1">
      <svg viewBox="0 0 900 700" preserveAspectRatio="none" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id={baseId} x1="0%" y1="0%" x2="100%" y2="100%">
            <stop offset="0%" style={{ stopColor: "color-mix(in srgb, var(--primary) 16%, var(--card))" }} />
            <stop offset="48%" style={{ stopColor: "color-mix(in srgb, var(--primary) 54%, var(--card))" }} />
            <stop offset="100%" style={{ stopColor: "color-mix(in srgb, var(--primary) 88%, var(--card))" }} />
          </linearGradient>
          <linearGradient id={r1Id} x1="0%" y1="15%" x2="95%" y2="80%">
            <stop offset="0%" style={{ stopColor: "var(--card)", stopOpacity: 0.72 }} />
            <stop offset="45%" style={{ stopColor: "color-mix(in srgb, var(--primary) 72%, var(--card))", stopOpacity: 0.52 }} />
            <stop offset="100%" style={{ stopColor: "var(--primary)", stopOpacity: 0.92 }} />
          </linearGradient>
          <linearGradient id={r2Id} x1="15%" y1="100%" x2="92%" y2="8%">
            <stop offset="0%" style={{ stopColor: "var(--card)", stopOpacity: 0.88 }} />
            <stop offset="38%" style={{ stopColor: "color-mix(in srgb, var(--primary) 38%, var(--card))", stopOpacity: 0.65 }} />
            <stop offset="100%" style={{ stopColor: "var(--primary)", stopOpacity: 0.95 }} />
          </linearGradient>
          <linearGradient id={r3Id} x1="0%" y1="80%" x2="100%" y2="20%">
            <stop offset="0%" style={{ stopColor: "var(--card)", stopOpacity: 0.92 }} />
            <stop offset="50%" style={{ stopColor: "var(--card)", stopOpacity: 0.16 }} />
            <stop offset="100%" style={{ stopColor: "color-mix(in srgb, var(--primary) 92%, var(--foreground))", stopOpacity: 0.35 }} />
          </linearGradient>
          <filter id={blurId} x="-15%" y="-15%" width="130%" height="130%">
            <feGaussianBlur stdDeviation="20" />
          </filter>
        </defs>
        <rect width="900" height="700" fill={`url(#${baseId})`} />
        <g filter={`url(#${blurId})`}>
          <path d="M-60,640 C160,540 280,190 540,120 C720,72 820,40 960,-20 L960,760 L-60,760 Z" fill={`url(#${r1Id})`} />
          <path d="M80,740 C260,580 440,340 690,210 C800,152 880,115 960,80 L960,760 L80,760 Z" fill={`url(#${r2Id})`} />
          <path d="M-40,180 C180,110 380,-10 620,60 C770,104 860,220 960,280 L960,-40 L-40,-40 Z" fill={`url(#${r3Id})`} />
          <path d="M220,760 C410,610 560,480 960,360 L960,520 C700,600 540,680 420,760 Z" fill={`url(#${r3Id})`} />
        </g>
        <path d="M-40,680 C210,560 400,260 950,60" fill="none" stroke="var(--card)" strokeOpacity="0.45" strokeWidth="18" filter={`url(#${blurId})`} />
        <path d="M180,740 C420,560 620,390 960,265" fill="none" stroke="var(--card)" strokeOpacity="0.52" strokeWidth="26" filter={`url(#${blurId})`} />
      </svg>
    </div>
  );
}

function BrowserFrame({ src, alt, urlLabel = "app.workspace.dev", wide = false }: { src: string; alt: string; urlLabel?: string; wide?: boolean }) {
  return (
    <div data-fg-browser="1" data-fg-browser-wide={wide ? "1" : undefined}>
      <div data-fg-browser-bar="1">
        <div data-fg-browser-dots="1">
          <span />
          <span />
          <span />
        </div>
        <div data-fg-browser-url="1">{urlLabel}</div>
        <div style={{ width: "2.4rem", flexShrink: 0 }} />
      </div>
      <div data-fg-browser-media="1">
        <img src={src} alt={alt} loading="lazy" decoding="async" />
      </div>
    </div>
  );
}

export function RuntimeFeatureGridView({
  domId,
  className,
  featureStyle = "cards-grid",
  eyebrow,
  ctaLabel,
  imageUrl,
  alt,
  iconLibrary,
  iconWeight,
  children,
}: {
  domId?: string;
  className: string;
  featureStyle?: string;
  eyebrow?: string;
  ctaLabel?: string;
  imageUrl?: string;
  alt?: string;
  iconLibrary?: string;
  iconWeight?: string;
  children: ReactNode;
}) {
  const style = featureStyle || "cards-grid";
  const eyebrowText = unquote(eyebrow);
  const altText = unquote(alt) || "Product showcase";
  const [activeTab, setActiveTab] = useState(0);
  const innerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const inner = innerRef.current;
    if (!inner || style !== "interactive-tabs") return;
    const listEl = inner.children[1] as HTMLElement | undefined;
    if (!listEl) return;
    const items = Array.from(listEl.children) as HTMLElement[];
    items.forEach((el, idx) => {
      if (idx === activeTab) el.setAttribute("data-fg-active", "1");
      else el.removeAttribute("data-fg-active");
    });
    const handleClick = (event: MouseEvent) => {
      const target = event.target as HTMLElement | null;
      if (!target) return;
      const idx = items.findIndex((item) => item === target || item.contains(target));
      if (idx >= 0) setActiveTab(idx);
    };
    listEl.addEventListener("click", handleClick);
    return () => listEl.removeEventListener("click", handleClick);
  }, [style, activeTab, children]);

  if (style === "split-spotlight") {
    const label = unquote(ctaLabel) || "See pricing";
    return (
      <div id={domId} data-feature-grid="1" data-feature-style="split-spotlight" className={className}>
        <style data-ma-feature-grid-css="1">{FEATURE_VARIANT_CSS}</style>
        <div data-feature-spotlight-card="1">
          <SpotlightWaveBackdrop idPrefix={`rt-${domId || "fg"}`} />
          <div data-spotlight-copy="1">
            <span data-spotlight-eyebrow-plain="1">{eyebrowText || "Plus and Pro"}</span>
            <div data-spotlight-main="1">
              <div data-feature-grid-inner="1">{children}</div>
              <button type="button" data-slot="button" data-spotlight-cta="1">
                <span>{label}</span>
                <RuntimeIcon name="chevron-right" library={iconLibrary} weight={iconWeight} className="size-4" />
              </button>
            </div>
            <div aria-hidden="true" style={{ height: "0.25rem" }} />
          </div>
          <div data-spotlight-stage="1">
            <BrowserFrame src={imageUrl || DEFAULT_DASHBOARD_IMG} alt={altText} urlLabel="studio.workspace.dev" />
          </div>
        </div>
      </div>
    );
  }

  if (style === "centered-screenshot") {
    return (
      <div id={domId} data-feature-grid="1" data-feature-style="centered-screenshot" className={className}>
        <style data-ma-feature-grid-css="1">{FEATURE_VARIANT_CSS}</style>
        <div data-fg-centered-grid="1">
          {eyebrowText ? (
            <div data-fg-eyebrow-wrap="1">
              <span data-fg-eyebrow="1">{eyebrowText}</span>
            </div>
          ) : null}
          <div data-feature-grid-inner="1">{children}</div>
          <BrowserFrame src={imageUrl || DEFAULT_WORKSPACE_IMG} alt={altText} urlLabel="overview.workspace.dev" wide />
        </div>
      </div>
    );
  }

  if (style === "split-checklist") {
    return (
      <div id={domId} data-feature-grid="1" data-feature-style="split-checklist" className={className}>
        <style data-ma-feature-grid-css="1">{FEATURE_VARIANT_CSS}</style>
        <div data-fg-split-shell="1">
          <div data-fg-photo-mat="1">
            <img src={imageUrl || DEFAULT_OFFICE_IMG} alt={altText} loading="lazy" decoding="async" />
          </div>
          <div data-feature-grid-inner="1">{children}</div>
        </div>
      </div>
    );
  }

  if (style === "interactive-tabs") {
    const activePhoto = imageUrl || TAB_PHOTOS[activeTab % TAB_PHOTOS.length];
    return (
      <div id={domId} data-feature-grid="1" data-feature-style="interactive-tabs" className={className}>
        <style data-ma-feature-grid-css="1">{FEATURE_VARIANT_CSS}</style>
        <div data-fg-tabs-shell="1">
          <div ref={innerRef} data-feature-grid-inner="1">{children}</div>
          <div data-fg-tabs-preview="1">
            <BrowserFrame src={activePhoto} alt={altText} urlLabel={`feature-0${(activeTab % 3) + 1}.workspace.dev`} />
            <div data-fg-tabs-footer="1">
              <span>Preview 0{(activeTab % 3) + 1} / 03</span>
              <div data-fg-dots="1">
                {TAB_PHOTOS.map((_, idx) => (
                  <button
                    key={idx}
                    type="button"
                    aria-label={`Show feature preview ${idx + 1}`}
                    data-fg-dot="1"
                    data-active={activeTab % 3 === idx ? "1" : undefined}
                    onClick={() => setActiveTab(idx)}
                  />
                ))}
              </div>
            </div>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div id={domId} data-feature-grid="1" data-feature-style={style} className={className}>
      <style data-ma-feature-grid-css="1">{FEATURE_VARIANT_CSS}</style>
      <div data-feature-grid-inner="1">{children}</div>
    </div>
  );
}
