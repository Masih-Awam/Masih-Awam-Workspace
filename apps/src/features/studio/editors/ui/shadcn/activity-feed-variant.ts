export const ACTIVITY_STYLE_OPTIONS = [
  { id: "classic", label: "Style 1 — Classic List (Default)" },
  { id: "timeline", label: "Style 2 — Vertical Timeline (GitHub)" },
  { id: "cards", label: "Style 3 — Floating Event Cards (Stripe)" },
  { id: "compact-log", label: "Style 4 — Compact Audit Log (Linear)" },
] as const;

export const ACTIVITY_VARIANT_CSS = `
/* Style 2: Vertical Timeline (GitHub) */
[data-activity-feed="1"][data-activity-style="timeline"] {
  gap: 0 !important;
}
[data-activity-feed="1"][data-activity-style="timeline"] > div:nth-of-type(1) {
  padding-bottom: 0.75rem !important;
}
[data-activity-feed="1"][data-activity-style="timeline"] > div:nth-of-type(n+2) {
  position: relative !important;
  border-radius: 0 !important;
  padding: 0.75rem 0.5rem 0.75rem 0 !important;
  align-items: flex-start !important;
}
[data-activity-feed="1"][data-activity-style="timeline"] > div:nth-of-type(n+2)::before {
  content: "";
  position: absolute;
  left: 0.9375rem;
  top: 0;
  bottom: 0;
  width: 2px;
  background: var(--border);
  pointer-events: none;
}
[data-activity-feed="1"][data-activity-style="timeline"] > div:nth-of-type(2)::before {
  top: 1.5rem;
}
[data-activity-feed="1"][data-activity-style="timeline"] > div:last-of-type::before {
  bottom: calc(100% - 1.5rem);
}
[data-activity-feed="1"][data-activity-style="timeline"] > div:nth-of-type(n+2) > div:first-child {
  position: relative;
  z-index: 1;
  box-shadow: 0 0 0 4px var(--card);
  border: 1px solid color-mix(in srgb, var(--primary) 25%, transparent);
}

/* Style 3: Floating Event Cards (Stripe) */
[data-activity-feed="1"][data-activity-style="cards"] {
  background: color-mix(in srgb, var(--muted) 35%, transparent) !important;
  border: 1px solid color-mix(in srgb, var(--border) 65%, transparent) !important;
  box-shadow: none !important;
  gap: 0.625rem !important;
  padding: 1rem !important;
}
[data-activity-feed="1"][data-activity-style="cards"] > div:nth-of-type(1) {
  padding: 0 0.25rem 0.25rem !important;
}
[data-activity-feed="1"][data-activity-style="cards"] > div:nth-of-type(n+2) {
  background: var(--card) !important;
  border: 1px solid var(--border) !important;
  border-radius: var(--ds-radius, 0.75rem) !important;
  padding: 0.75rem 0.875rem !important;
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.04) !important;
  transition: transform 150ms ease, box-shadow 150ms ease, border-color 150ms ease !important;
}
[data-activity-feed="1"][data-activity-style="cards"] > div:nth-of-type(n+2):hover {
  transform: translateY(-1px);
  box-shadow: 0 4px 12px rgb(0 0 0 / 0.07) !important;
  border-color: color-mix(in srgb, var(--primary) 30%, var(--border)) !important;
}
[data-activity-feed="1"][data-activity-style="cards"] > div:nth-of-type(n+2) > div:first-child {
  border-radius: 0.5rem !important;
  border: 1px solid color-mix(in srgb, var(--primary) 20%, transparent);
}

/* Style 4: Compact Audit Log (Linear) */
[data-activity-feed="1"][data-activity-style="compact-log"] {
  gap: 0 !important;
}
[data-activity-feed="1"][data-activity-style="compact-log"] > div:nth-of-type(1) {
  padding-bottom: 0.625rem !important;
  margin-bottom: 0.25rem !important;
  border-bottom: 1px solid var(--border) !important;
}
[data-activity-feed="1"][data-activity-style="compact-log"] > div:nth-of-type(n+2) {
  border-radius: 0 !important;
  padding: 0.5rem 0.375rem !important;
  gap: 0.625rem !important;
  border-bottom: 1px solid color-mix(in srgb, var(--border) 60%, transparent) !important;
}
[data-activity-feed="1"][data-activity-style="compact-log"] > div:last-of-type {
  border-bottom: 0 !important;
}
[data-activity-feed="1"][data-activity-style="compact-log"] > div:nth-of-type(n+2) > div:first-child {
  width: 0.5rem !important;
  height: 0.5rem !important;
  min-width: 0.5rem !important;
  padding: 0 !important;
  background: var(--primary) !important;
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--primary) 16%, transparent) !important;
  overflow: hidden !important;
}
[data-activity-feed="1"][data-activity-style="compact-log"] > div:nth-of-type(n+2) > div:first-child > * {
  display: none !important;
}
[data-activity-feed="1"][data-activity-style="compact-log"] > div:nth-of-type(n+2) > div:last-child {
  flex-direction: row !important;
  align-items: center !important;
  justify-content: space-between !important;
  gap: 1rem !important;
}
[data-activity-feed="1"][data-activity-style="compact-log"] > div:nth-of-type(n+2) > div:last-child > *:last-child {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace !important;
  font-size: 0.7rem !important;
  font-variant-numeric: tabular-nums !important;
  white-space: nowrap !important;
  flex-shrink: 0 !important;
}
`;
