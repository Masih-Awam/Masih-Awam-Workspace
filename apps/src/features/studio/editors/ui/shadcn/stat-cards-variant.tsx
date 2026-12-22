import type { ReactNode } from "react";

const STAT_CARDS_CSS = `
[data-stat-cards] > div > :nth-child(2) {
  font-variant-numeric: tabular-nums;
}
[data-stat-cards-style="classic"] > div {
  transition: border-color 150ms ease, box-shadow 150ms ease;
}
[data-stat-cards-style="classic"] > div:hover {
  border-color: color-mix(in srgb, var(--foreground) 22%, transparent);
}

/* Style 2: Divided Strip (Linear / Vercel) */
[data-stat-cards-style="divided-strip"] {
  gap: 0 !important;
  border: 1px solid var(--border) !important;
  border-radius: var(--ds-radius, 0.75rem) !important;
  background: var(--card) !important;
  overflow: hidden;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.04);
}
[data-stat-cards-style="divided-strip"] > div {
  border: 0 !important;
  border-radius: 0 !important;
  box-shadow: none !important;
  background: transparent !important;
}
[data-stat-cards-style="divided-strip"] > div + div {
  border-top: 1px solid var(--border) !important;
}
@media (min-width: 768px) {
  [data-stat-cards-style="divided-strip"] > div + div {
    border-top: 0 !important;
    border-left: 1px solid var(--border) !important;
  }
}

/* Style 3: Trend Sparkline (Stripe) */
[data-stat-cards-style="sparkline"] > div {
  position: relative;
  overflow: hidden;
  padding-bottom: 5.25rem !important;
  transition: border-color 150ms ease, box-shadow 150ms ease;
}
[data-stat-cards-style="sparkline"] > div:hover {
  border-color: color-mix(in srgb, var(--foreground) 20%, transparent);
}
[data-stat-cards-style="sparkline"] > div > :nth-child(3) {
  display: inline-flex;
  width: fit-content;
  border-radius: 9999px;
  background: color-mix(in srgb, var(--success, #16a34a) 12%, transparent);
  color: var(--success, #15803d) !important;
  padding: 0.125rem 0.5rem;
  font-size: 0.6875rem;
  font-weight: 600;
}
[data-stat-cards-style="sparkline"] > div::before,
[data-stat-cards-style="sparkline"] > div::after {
  content: "";
  position: absolute;
  left: 1.25rem;
  right: 1.25rem;
  bottom: 0.875rem;
  height: 3.5rem;
  pointer-events: none;
  -webkit-mask-size: 100% 100%;
  mask-size: 100% 100%;
}
[data-stat-cards-style="sparkline"] > div::before {
  background: linear-gradient(to bottom, color-mix(in srgb, var(--primary) 24%, transparent) 0%, transparent 100%);
  border-bottom: 1px dashed color-mix(in srgb, var(--border) 90%, transparent);
  -webkit-mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 200 44' preserveAspectRatio='none'%3E%3Cpath d='M0,38 C16,38 22,22 38,24 C54,26 64,34 82,19 C100,4 114,26 132,18 C150,10 166,14 200,4 L200,44 L0,44 Z' fill='black'/%3E%3C/svg%3E");
  mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 200 44' preserveAspectRatio='none'%3E%3Cpath d='M0,38 C16,38 22,22 38,24 C54,26 64,34 82,19 C100,4 114,26 132,18 C150,10 166,14 200,4 L200,44 L0,44 Z' fill='black'/%3E%3C/svg%3E");
}
[data-stat-cards-style="sparkline"] > div::after {
  background-color: var(--primary);
  -webkit-mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 200 44' preserveAspectRatio='none'%3E%3Cpath d='M0,38 C16,38 22,22 38,24 C54,26 64,34 82,19 C100,4 114,26 132,18 C150,10 166,14 200,4' fill='none' stroke='black' stroke-width='1.75' vector-effect='non-scaling-stroke' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E");
  mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 200 44' preserveAspectRatio='none'%3E%3Cpath d='M0,38 C16,38 22,22 38,24 C54,26 64,34 82,19 C100,4 114,26 132,18 C150,10 166,14 200,4' fill='none' stroke='black' stroke-width='1.75' vector-effect='non-scaling-stroke' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E");
}
[data-stat-cards-style="sparkline"] > div:nth-child(3n+2)::before {
  -webkit-mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 200 44' preserveAspectRatio='none'%3E%3Cpath d='M0,40 C22,38 32,28 50,18 C68,8 82,28 104,22 C126,16 144,6 164,12 C180,16 190,10 200,5 L200,44 L0,44 Z' fill='black'/%3E%3C/svg%3E");
  mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 200 44' preserveAspectRatio='none'%3E%3Cpath d='M0,40 C22,38 32,28 50,18 C68,8 82,28 104,22 C126,16 144,6 164,12 C180,16 190,10 200,5 L200,44 L0,44 Z' fill='black'/%3E%3C/svg%3E");
}
[data-stat-cards-style="sparkline"] > div:nth-child(3n+2)::after {
  -webkit-mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 200 44' preserveAspectRatio='none'%3E%3Cpath d='M0,40 C22,38 32,28 50,18 C68,8 82,28 104,22 C126,16 144,6 164,12 C180,16 190,10 200,5' fill='none' stroke='black' stroke-width='1.75' vector-effect='non-scaling-stroke' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E");
  mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 200 44' preserveAspectRatio='none'%3E%3Cpath d='M0,40 C22,38 32,28 50,18 C68,8 82,28 104,22 C126,16 144,6 164,12 C180,16 190,10 200,5' fill='none' stroke='black' stroke-width='1.75' vector-effect='non-scaling-stroke' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E");
}
[data-stat-cards-style="sparkline"] > div:nth-child(3n+3)::before {
  -webkit-mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 200 44' preserveAspectRatio='none'%3E%3Cpath d='M0,32 C20,30 34,38 54,24 C74,10 90,26 112,20 C134,14 152,4 172,11 C186,15 194,9 200,6 L200,44 L0,44 Z' fill='black'/%3E%3C/svg%3E");
  mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 200 44' preserveAspectRatio='none'%3E%3Cpath d='M0,32 C20,30 34,38 54,24 C74,10 90,26 112,20 C134,14 152,4 172,11 C186,15 194,9 200,6 L200,44 L0,44 Z' fill='black'/%3E%3C/svg%3E");
}
[data-stat-cards-style="sparkline"] > div:nth-child(3n+3)::after {
  -webkit-mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 200 44' preserveAspectRatio='none'%3E%3Cpath d='M0,32 C20,30 34,38 54,24 C74,10 90,26 112,20 C134,14 152,4 172,11 C186,15 194,9 200,6' fill='none' stroke='black' stroke-width='1.75' vector-effect='non-scaling-stroke' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E");
  mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 200 44' preserveAspectRatio='none'%3E%3Cpath d='M0,32 C20,30 34,38 54,24 C74,10 90,26 112,20 C134,14 152,4 172,11 C186,15 194,9 200,6' fill='none' stroke='black' stroke-width='1.75' vector-effect='non-scaling-stroke' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E");
}

/* Style 4: Goal Progress Bar (Tremor) */
[data-stat-cards-style="progress-bar"] > div {
  position: relative;
  padding-bottom: 2.25rem !important;
}
[data-stat-cards-style="progress-bar"] > div::after {
  content: "";
  position: absolute;
  left: 1.25rem;
  right: 1.25rem;
  bottom: 1rem;
  height: 0.375rem;
  border-radius: 9999px;
  background: linear-gradient(to right, var(--primary) 72%, color-mix(in srgb, var(--muted) 90%, transparent) 72%);
}
[data-stat-cards-style="progress-bar"] > div:nth-child(3n+2)::after {
  background: linear-gradient(to right, var(--primary) 86%, color-mix(in srgb, var(--muted) 90%, transparent) 86%);
}
[data-stat-cards-style="progress-bar"] > div:nth-child(3n+3)::after {
  background: linear-gradient(to right, var(--primary) 54%, color-mix(in srgb, var(--muted) 90%, transparent) 54%);
}

/* Style 5: Icon Badge + Accent (ERP) */
[data-stat-cards-style="icon-badge"] > div {
  position: relative;
  border-left: 3px solid var(--primary) !important;
  padding-right: 3.5rem !important;
}
[data-stat-cards-style="icon-badge"] > div::before {
  content: "";
  position: absolute;
  top: 1.125rem;
  right: 1.125rem;
  width: 2rem;
  height: 2rem;
  border-radius: calc(var(--ds-radius, 0.5rem) * 0.75);
  background: color-mix(in srgb, var(--primary) 12%, transparent);
}
[data-stat-cards-style="icon-badge"] > div::after {
  content: "";
  position: absolute;
  top: 1.5625rem;
  right: 1.5625rem;
  width: 1.125rem;
  height: 1.125rem;
  background-color: var(--primary);
  -webkit-mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='black' stroke-width='2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='M3 3v18h18'/%3E%3Cpath d='m19 9-5 5-4-4-3 3'/%3E%3C/svg%3E");
  mask-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='black' stroke-width='2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='M3 3v18h18'/%3E%3Cpath d='m19 9-5 5-4-4-3 3'/%3E%3C/svg%3E");
  -webkit-mask-size: contain;
  mask-size: contain;
}

/* Style 6: Primary Spotlight (Bento) */
[data-stat-cards-style="spotlight"] > div:first-child {
  background: var(--primary) !important;
  color: var(--primary-foreground) !important;
  border-color: transparent !important;
  box-shadow: 0 10px 24px -10px color-mix(in srgb, var(--primary) 45%, transparent) !important;
}
[data-stat-cards-style="spotlight"] > div:first-child > :nth-child(2) {
  color: var(--primary-foreground) !important;
}
[data-stat-cards-style="spotlight"] > div:first-child > :nth-child(1),
[data-stat-cards-style="spotlight"] > div:first-child > :nth-child(3) {
  color: color-mix(in srgb, var(--primary-foreground) 80%, transparent) !important;
}
`;

export function StudioStatCardsView({
  domId,
  className,
  domEditProps,
  statCardStyle = "classic",
  children,
}: {
  domId?: string;
  className: string;
  domEditProps?: Record<string, unknown>;
  statCardStyle?: string;
  children: ReactNode;
}) {
  const style = statCardStyle || "classic";
  return (
    <div
      {...domEditProps}
      id={domId}
      data-stat-cards="1"
      data-stat-cards-style={style}
      className={className}
    >
      <style data-ma-stat-cards-css="1">{STAT_CARDS_CSS}</style>
      {children}
    </div>
  );
}
