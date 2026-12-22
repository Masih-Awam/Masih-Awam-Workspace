export const LOGO_CLOUD_STYLE_OPTIONS = [
  { id: "centered-row", label: "Style 1 — Centered Logo Strip (Avalonia / Linear)" },
  { id: "marquee", label: "Style 2 — Infinite Auto-Scrolling Marquee" },
  { id: "bordered-grid", label: "Style 3 — Hairline Bento Grid Tiles (Enterprise)" },
  { id: "split-grid", label: "Style 4 — Split Heading + Logo Cards (SaaS)" },
] as const;

export const LOGO_CLOUD_VARIANT_CSS = `
[data-logo-cloud="1"] {
  width: 100%;
}
[data-logo-cloud="1"] [data-logo-cloud-inner="1"] {
  width: 100%;
  padding: 2.5rem 2rem;
}
[data-logo-cloud="1"] [data-logo-cloud-inner="1"] > *:nth-child(2) > * {
  display: inline-flex;
  align-items: center;
  gap: 0.5rem;
  color: var(--muted-foreground);
  opacity: 0.72;
  transition: color 180ms ease, opacity 180ms ease, background-color 180ms ease;
}
[data-logo-cloud="1"] [data-logo-cloud-inner="1"] > *:nth-child(2) > *:hover {
  color: var(--foreground);
  opacity: 1;
}
[data-logo-cloud="1"][data-logo-cloud-style="centered-row"] [data-logo-cloud-inner="1"] {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1.5rem;
  text-align: center;
}
[data-logo-cloud="1"][data-logo-cloud-style="centered-row"] [data-logo-cloud-inner="1"] > *:nth-child(2) {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 1.5rem 2.75rem;
}
[data-logo-cloud="1"][data-logo-cloud-style="marquee"] {
  position: relative;
  overflow: hidden;
}
[data-logo-cloud="1"][data-logo-cloud-style="marquee"]::before,
[data-logo-cloud="1"][data-logo-cloud-style="marquee"]::after {
  content: "";
  position: absolute;
  top: 0;
  bottom: 0;
  width: 5rem;
  pointer-events: none;
  z-index: 2;
}
[data-logo-cloud="1"][data-logo-cloud-style="marquee"]::before {
  left: 0;
  background: linear-gradient(to right, var(--background), transparent);
}
[data-logo-cloud="1"][data-logo-cloud-style="marquee"]::after {
  right: 0;
  background: linear-gradient(to left, var(--background), transparent);
}
[data-logo-cloud="1"][data-logo-cloud-style="marquee"] [data-logo-cloud-inner="1"] {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1.5rem;
  overflow: hidden;
  padding-left: 0;
  padding-right: 0;
  text-align: center;
}
[data-logo-cloud="1"][data-logo-cloud-style="marquee"] [data-logo-cloud-inner="1"] > *:nth-child(1) {
  text-transform: uppercase;
  letter-spacing: 0.08em;
  font-size: 0.72rem;
  font-weight: 600;
}
[data-logo-cloud="1"][data-logo-cloud-style="marquee"] [data-logo-cloud-inner="1"] > *:nth-child(2) {
  display: flex !important;
  width: max-content !important;
  flex-wrap: nowrap;
  align-items: center;
  align-self: flex-start;
  gap: 3.5rem;
  padding: 0.5rem 0;
  animation: ma-logo-marquee 12s linear infinite;
}
[data-logo-cloud="1"][data-logo-cloud-style="marquee"]:hover [data-logo-cloud-inner="1"] > *:nth-child(2) {
  animation-play-state: paused;
}
[data-logo-cloud="1"][data-logo-cloud-style="marquee"] [data-logo-cloud-inner="1"] > *:nth-child(2) > * {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 0.5rem;
  color: var(--muted-foreground);
  opacity: 0.72;
  transition: color 180ms ease, opacity 180ms ease;
}
[data-logo-cloud="1"][data-logo-cloud-style="marquee"] [data-logo-cloud-inner="1"] > *:nth-child(2) > *:hover {
  color: var(--foreground);
  opacity: 1;
}
@keyframes ma-logo-marquee {
  from { transform: translateX(0); }
  to { transform: translateX(calc(-33.3333% - 1.1667rem)); }
}
[data-logo-cloud="1"][data-logo-cloud-style="bordered-grid"] [data-logo-cloud-inner="1"] {
  display: flex;
  flex-direction: column;
  gap: 1.5rem;
  text-align: center;
}
[data-logo-cloud="1"][data-logo-cloud-style="bordered-grid"] [data-logo-cloud-inner="1"] > *:nth-child(2) {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 1px;
  background: var(--border);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  overflow: hidden;
}
[data-logo-cloud="1"][data-logo-cloud-style="bordered-grid"] [data-logo-cloud-inner="1"] > *:nth-child(2) > * {
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--card);
  padding: 1.75rem 1.25rem;
}
[data-logo-cloud="1"][data-logo-cloud-style="bordered-grid"] [data-logo-cloud-inner="1"] > *:nth-child(2) > *:hover {
  background: color-mix(in srgb, var(--muted) 50%, var(--card));
}
[data-logo-cloud="1"][data-logo-cloud-style="split-grid"] [data-logo-cloud-inner="1"] {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1.75rem;
  align-items: center;
}
@media (min-width: 768px) {
  [data-logo-cloud="1"][data-logo-cloud-style="split-grid"] [data-logo-cloud-inner="1"] {
    grid-template-columns: minmax(0, 5fr) minmax(0, 7fr);
    gap: 2.5rem;
  }
}
[data-logo-cloud="1"][data-logo-cloud-style="split-grid"] [data-logo-cloud-inner="1"] > *:nth-child(1) {
  text-align: left;
  font-size: 1.35rem;
  line-height: 1.3;
  font-weight: 600;
  color: var(--foreground);
}
[data-logo-cloud="1"][data-logo-cloud-style="split-grid"] [data-logo-cloud-inner="1"] > *:nth-child(2) {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.75rem;
}
[data-logo-cloud="1"][data-logo-cloud-style="split-grid"] [data-logo-cloud-inner="1"] > *:nth-child(2) > * {
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  padding: 1.25rem 1rem;
}
@media (max-width: 639px) {
  [data-logo-cloud="1"][data-logo-cloud-style="bordered-grid"] [data-logo-cloud-inner="1"] > *:nth-child(2),
  [data-logo-cloud="1"][data-logo-cloud-style="split-grid"] [data-logo-cloud-inner="1"] > *:nth-child(2) {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
`;
