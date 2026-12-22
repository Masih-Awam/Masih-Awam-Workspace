import type { ReactNode } from "react";
import { DesignSystemIcon } from "@/components/DesignSystemIcon";

const EMPTY_STATE_CSS = `
[data-empty-state="1"] {
  width: 100%;
  border-radius: var(--ds-radius, 0.75rem);
}

/* Style 1: Dashed Centered Card (Default) */
[data-empty-state="1"][data-empty-style="dashed-centered"] {
  border: 1px dashed var(--border) !important;
  background: color-mix(in srgb, var(--card) 60%, transparent) !important;
  padding: 3rem 1.5rem !important;
}

/* Style 2: Horizontal Banner (Stripe) */
[data-empty-state="1"][data-empty-style="left-banner"] {
  display: grid !important;
  grid-template-columns: auto minmax(0, 1fr) auto !important;
  column-gap: 1.25rem !important;
  row-gap: 0.25rem !important;
  align-items: center !important;
  text-align: left !important;
  border: 1px solid var(--border) !important;
  background: var(--card) !important;
  padding: 1.5rem 1.75rem !important;
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.04) !important;
}
[data-empty-state="1"][data-empty-style="left-banner"] > :first-child {
  grid-column: 1 !important;
  grid-row: 1 / span 2 !important;
  border-radius: 0.625rem !important;
  background: color-mix(in srgb, var(--primary) 10%, transparent) !important;
  color: var(--primary) !important;
}
[data-empty-state="1"][data-empty-style="left-banner"] > p:nth-of-type(1) {
  grid-column: 2 !important;
  grid-row: 1 !important;
  align-self: end !important;
  margin: 0 !important;
}
[data-empty-state="1"][data-empty-style="left-banner"] > p:nth-of-type(2) {
  grid-column: 2 !important;
  grid-row: 2 !important;
  align-self: start !important;
  max-width: none !important;
  margin: 0 !important;
}
[data-empty-state="1"][data-empty-style="left-banner"] > button {
  grid-column: 3 !important;
  grid-row: 1 / span 2 !important;
  align-self: center !important;
  justify-self: end !important;
  margin-top: 0 !important;
}
[data-empty-state="1"][data-empty-style="left-banner"] > [data-dialog-preview="1"] {
  grid-column: 1 / -1 !important;
  justify-self: start !important;
  margin-top: 0.75rem !important;
}
[data-canvas="mobile"] [data-empty-state="1"][data-empty-style="left-banner"] {
  grid-template-columns: minmax(0, 1fr) !important;
  text-align: center !important;
  justify-items: center !important;
  row-gap: 0.75rem !important;
}
[data-canvas="mobile"] [data-empty-state="1"][data-empty-style="left-banner"] > * {
  grid-column: 1 !important;
  grid-row: auto !important;
  justify-self: center !important;
}
@media (max-width: 640px) {
  [data-empty-state="1"][data-empty-style="left-banner"] {
    grid-template-columns: minmax(0, 1fr) !important;
    text-align: center !important;
    justify-items: center !important;
    row-gap: 0.75rem !important;
  }
  [data-empty-state="1"][data-empty-style="left-banner"] > * {
    grid-column: 1 !important;
    grid-row: auto !important;
    justify-self: center !important;
  }
}

/* Style 3: Dot-Grid Spotlight (Linear / Vercel) */
[data-empty-state="1"][data-empty-style="spotlight-grid"] {
  border: 1px solid var(--border) !important;
  background-color: var(--card) !important;
  background-image: radial-gradient(color-mix(in srgb, var(--foreground) 11%, transparent) 1px, transparent 1px) !important;
  background-size: 18px 18px !important;
  padding: 3.25rem 1.5rem !important;
}
[data-empty-state="1"][data-empty-style="spotlight-grid"] > :first-child {
  border-radius: 0.75rem !important;
  border: 1px solid var(--border) !important;
  background: var(--background) !important;
  color: var(--primary) !important;
  box-shadow: 0 4px 14px -2px rgb(0 0 0 / 0.08), 0 0 0 4px color-mix(in srgb, var(--primary) 10%, transparent) !important;
}

/* Style 4: Onboarding Starter Cards (Notion) */
[data-empty-state="1"][data-empty-style="guide-cards"] {
  border: 1px solid var(--border) !important;
  background: var(--card) !important;
  padding: 2.25rem 1.75rem !important;
  gap: 0.75rem !important;
}
[data-empty-guides="1"] {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.875rem;
  width: 100%;
  margin-top: 1.25rem;
  padding-top: 1.25rem;
  border-top: 1px solid var(--border);
  text-align: left;
}
[data-empty-guides="1"] > * {
  padding: 1rem !important;
}
[data-canvas="mobile"] [data-empty-guides="1"] {
  grid-template-columns: minmax(0, 1fr);
}
@media (max-width: 640px) {
  [data-empty-guides="1"] {
    grid-template-columns: minmax(0, 1fr);
  }
}
`;

const STARTER_GUIDES = [
  { title: "Import existing data", desc: "Upload CSV or JSON in seconds.", iconName: "upload" },
  { title: "Start from template", desc: "Pick a pre-built starter layout.", iconName: "file-plus-2" },
  { title: "Quickstart guide", desc: "Learn workflows and shortcuts.", iconName: "book-open" },
] as const;

export function StudioEmptyStateView({
  domId,
  className,
  domEditProps,
  emptyStyle = "dashed-centered",
  isEdit,
  onGuideClick,
  children,
}: {
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  emptyStyle?: string;
  isEdit?: boolean;
  onGuideClick?: (title: string) => void;
  children: ReactNode;
}) {
  const style = emptyStyle || "dashed-centered";

  return (
    <>
      <style data-ma-empty-css="1">{EMPTY_STATE_CSS}</style>
      <div
        {...domEditProps}
        id={domId}
        data-slot="empty"
        data-empty-state="1"
        data-empty-style={style}
        className={className}
      >
        {children}

        {style === "spotlight-grid" && (
          <div className="mt-1 inline-flex items-center gap-1.5 text-[11px] text-muted-foreground">
            <span>Tip: Press</span>
            <kbd className="rounded border border-border bg-background px-1.5 py-0.5 font-mono text-[10px] font-semibold text-foreground shadow-2xs">
              N
            </kbd>
            <span>to create anytime</span>
          </div>
        )}

        {style === "guide-cards" && (
          <div data-empty-guides="1">
            {STARTER_GUIDES.map(({ title, desc, iconName }) => (
              <button
                key={title}
                type="button"
                data-slot="card"
                data-interactive="true"
                onClick={(event) => {
                  if (isEdit) return;
                  event.stopPropagation();
                  onGuideClick?.(title);
                }}
                className="flex cursor-pointer flex-col gap-2 rounded-lg border border-border bg-background p-4 text-left transition-colors hover:border-primary/40 hover:bg-muted/40"
              >
                <div className="flex size-7 items-center justify-center rounded-md bg-primary/10 text-primary">
                  <DesignSystemIcon name={iconName} className="size-3.5" />
                </div>
                <div className="text-xs font-semibold text-foreground">{title}</div>
                <div className="text-[11px] leading-relaxed text-muted-foreground">{desc}</div>
              </button>
            ))}
          </div>
        )}
      </div>
    </>
  );
}
