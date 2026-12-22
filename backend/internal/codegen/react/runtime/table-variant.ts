export const TABLE_STYLE_OPTIONS = [
  { id: "classic", label: "Style 1 — Classic Card (Default)" },
  { id: "spreadsheet", label: "Style 2 — Full Grid / Spreadsheet (Airtable)" },
  { id: "floating-rows", label: "Style 3 — Floating Card Rows (CRM)" },
  { id: "striped", label: "Style 4 — Accent Header + Zebra (Enterprise)" },
] as const;

export const TABLE_VARIANT_CSS = `
/* Sticky Header */
[data-slot="table-wrapper"][data-sticky-header="true"] > div:has(> table) {
  max-height: 24rem;
  overflow-y: auto;
}
[data-slot="table-wrapper"][data-sticky-header="true"] thead th {
  position: sticky;
  top: 0;
  z-index: 2;
  background-color: var(--card);
}

/* Style 2: Full Grid / Spreadsheet (Airtable / Excel) */
[data-slot="table-wrapper"][data-table-style="spreadsheet"],
[data-table-card="1"][data-table-style="spreadsheet"] {
  border-radius: 0.25rem !important;
  box-shadow: none !important;
}
[data-slot="table-wrapper"][data-table-style="spreadsheet"] thead,
[data-table-card="1"][data-table-style="spreadsheet"] > div:nth-of-type(2) {
  background: color-mix(in srgb, var(--muted) 75%, transparent) !important;
}
[data-slot="table-wrapper"][data-table-style="spreadsheet"] :is(th, td) {
  border-right: 1px solid var(--border);
  border-bottom: 1px solid var(--border);
  font-variant-numeric: tabular-nums;
}
[data-slot="table-wrapper"][data-table-style="spreadsheet"] :is(th, td):last-child {
  border-right: 0;
}
[data-slot="table-wrapper"][data-table-style="spreadsheet"] tbody tr:last-child td {
  border-bottom: 0;
}
[data-table-card="1"][data-table-style="spreadsheet"] > div.grid {
  gap: 0 !important;
  padding: 0 !important;
}
[data-table-card="1"][data-table-style="spreadsheet"] > div.grid > * {
  padding: 0.625rem 0.875rem !important;
  border-right: 1px solid var(--border);
  font-variant-numeric: tabular-nums;
}
[data-table-card="1"][data-table-style="spreadsheet"] > div.grid > *:last-child {
  border-right: 0;
}

/* Style 3: Floating Card Rows (Modern CRM) */
[data-slot="table-wrapper"][data-table-style="floating-rows"],
[data-table-card="1"][data-table-style="floating-rows"] {
  border: 1px solid color-mix(in srgb, var(--border) 65%, transparent) !important;
  border-radius: var(--ds-radius, 0.75rem) !important;
  background: color-mix(in srgb, var(--muted) 35%, transparent) !important;
  box-shadow: none !important;
}
[data-slot="table-wrapper"][data-table-style="floating-rows"] {
  padding: 0.75rem !important;
}
[data-slot="table-wrapper"][data-table-style="floating-rows"] table {
  border-collapse: separate !important;
  border-spacing: 0 0.5rem !important;
}
[data-slot="table-wrapper"][data-table-style="floating-rows"] thead {
  background: transparent !important;
  border-bottom: 0 !important;
}
[data-slot="table-wrapper"][data-table-style="floating-rows"] thead th {
  font-size: 0.75rem;
  color: var(--muted-foreground);
}
[data-slot="table-wrapper"][data-table-style="floating-rows"] tbody {
  border-top: 0 !important;
}
[data-slot="table-wrapper"][data-table-style="floating-rows"] tbody tr {
  background: var(--card);
  transition: transform 150ms ease, box-shadow 150ms ease;
}
[data-slot="table-wrapper"][data-table-style="floating-rows"] tbody tr:hover {
  transform: translateY(-1px);
  box-shadow: 0 4px 12px rgb(0 0 0 / 0.06);
}
[data-slot="table-wrapper"][data-table-style="floating-rows"] tbody td {
  background: var(--card);
  border-top: 1px solid var(--border);
  border-bottom: 1px solid var(--border);
}
[data-slot="table-wrapper"][data-table-style="floating-rows"] tbody td:first-child {
  border-left: 1px solid var(--border);
  border-top-left-radius: var(--ds-radius, 0.5rem);
  border-bottom-left-radius: var(--ds-radius, 0.5rem);
}
[data-slot="table-wrapper"][data-table-style="floating-rows"] tbody td:last-child {
  border-right: 1px solid var(--border);
  border-top-right-radius: var(--ds-radius, 0.5rem);
  border-bottom-right-radius: var(--ds-radius, 0.5rem);
}
[data-table-card="1"][data-table-style="floating-rows"] {
  padding: 1rem !important;
  gap: 0.5rem !important;
}
[data-table-card="1"][data-table-style="floating-rows"] > div:nth-of-type(1) {
  border-bottom-width: 0 !important;
  padding: 0.25rem 0.25rem 0.5rem !important;
}
[data-table-card="1"][data-table-style="floating-rows"] > div:nth-of-type(2) {
  background: transparent !important;
  border-bottom-width: 0 !important;
  padding: 0.25rem 1.25rem !important;
}
[data-table-card="1"][data-table-style="floating-rows"] > div.grid:nth-of-type(n+3) {
  background: var(--card) !important;
  border: 1px solid var(--border) !important;
  border-radius: var(--ds-radius, 0.625rem) !important;
  padding: 0.875rem 1.25rem !important;
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.04);
  transition: transform 150ms ease, box-shadow 150ms ease;
}
[data-table-card="1"][data-table-style="floating-rows"] > div.grid:nth-of-type(n+3):hover {
  transform: translateY(-1px);
  box-shadow: 0 4px 12px rgb(0 0 0 / 0.07);
}
[data-table-card="1"][data-table-style="floating-rows"] > div.flex:not(:nth-of-type(1)) {
  padding: 0.5rem 0.25rem 0.25rem !important;
}

/* Style 4: Accent Header + Zebra (Enterprise) */
[data-slot="table-wrapper"][data-table-style="striped"] thead,
[data-table-card="1"][data-table-style="striped"] > div:nth-of-type(2) {
  background: color-mix(in srgb, var(--primary) 14%, var(--card)) !important;
  border-bottom: 1px solid color-mix(in srgb, var(--primary) 28%, transparent) !important;
}
[data-slot="table-wrapper"][data-table-style="striped"] thead th,
[data-slot="table-wrapper"][data-table-style="striped"] thead th button,
[data-table-card="1"][data-table-style="striped"] > div:nth-of-type(2) > * {
  color: var(--primary) !important;
  font-weight: 600 !important;
}
[data-slot="table-wrapper"][data-table-style="striped"] tbody tr:nth-child(even),
[data-table-card="1"][data-table-style="striped"] [data-slot="table-wrapper"] tbody tr:nth-child(even),
[data-table-card="1"][data-table-style="striped"] > div.grid:nth-of-type(n+3):nth-of-type(even) {
  background-color: color-mix(in srgb, var(--muted) 55%, transparent);
}
`;
