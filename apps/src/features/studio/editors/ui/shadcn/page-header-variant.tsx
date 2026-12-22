import { useState, type ReactNode } from "react";

const DEFAULT_HEADER_COVER =
  "https://images.unsplash.com/photo-1497366811353-6870744d04b2?auto=format&fit=crop&w=1400&q=80";

const PAGE_HEADER_CSS = `
[data-page-header] {
  display: flex !important;
  flex-direction: column !important;
  align-items: stretch !important;
  width: 100% !important;
  gap: 0 !important;
}
[data-page-header-main] {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  width: 100%;
}
[data-page-header-style="classic"] {
  border-bottom: 1px solid var(--border) !important;
  padding: 1rem 1.5rem !important;
}
[data-app-shell] [data-page-header-style="classic"] {
  padding: 0 0 1rem !important;
}
[data-page-header-style="breadcrumb-badge"] {
  border-bottom: 1px solid var(--border) !important;
  padding: 0.875rem 1.5rem 1.125rem !important;
  gap: 0.625rem !important;
}
[data-app-shell] [data-page-header-style="breadcrumb-badge"] {
  padding: 0 0 1rem !important;
}
[data-ph-meta-row] {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  width: 100%;
}
[data-ph-breadcrumb] {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
  font-size: 0.75rem;
  color: var(--muted-foreground);
}
[data-ph-breadcrumb-current] {
  color: var(--foreground);
  font-weight: 500;
}
[data-ph-status] {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  border-radius: 9999px;
  background: color-mix(in srgb, var(--primary) 12%, transparent);
  color: var(--primary);
  padding: 0.1875rem 0.625rem;
  font-size: 0.75rem;
  font-weight: 600;
  line-height: 1.25;
}
[data-ph-status-dot] {
  width: 0.4375rem;
  height: 0.4375rem;
  border-radius: 9999px;
  background: var(--primary);
}
[data-page-header-style="tabbed"] {
  border-bottom: 1px solid var(--border) !important;
  padding: 0 !important;
}
[data-page-header-style="tabbed"] > [data-page-header-main] {
  padding: 1rem 1.5rem 0.75rem;
}
[data-ph-tabs] {
  display: flex;
  align-items: center;
  gap: 1.25rem;
  width: 100%;
  padding: 0 1.5rem;
  overflow-x: auto;
}
[data-ph-tab] {
  position: relative;
  display: inline-flex;
  align-items: center;
  padding: 0.625rem 0.125rem;
  font-size: 0.8125rem;
  font-weight: 500;
  color: var(--muted-foreground);
  background: transparent;
  border: none;
  border-bottom: 2px solid transparent;
  cursor: pointer;
  white-space: nowrap;
  transition: color 150ms ease, border-color 150ms ease;
}
[data-ph-tab]:hover {
  color: var(--foreground);
}
[data-ph-tab][data-active="1"] {
  color: var(--foreground);
  font-weight: 600;
  border-bottom-color: var(--primary);
}
[data-page-header-style="banner-card"] {
  border: 1px solid var(--border) !important;
  border-radius: var(--ds-radius, 0.75rem) !important;
  background: linear-gradient(135deg, color-mix(in srgb, var(--primary) 8%, var(--card)) 0%, var(--card) 68%) !important;
  padding: 1.25rem 1.5rem !important;
  gap: 0.875rem !important;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.05) !important;
}
[data-ph-icon-badge] {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  border-radius: var(--ds-radius, 0.5rem);
  background: var(--primary);
  color: var(--primary-foreground);
  flex-shrink: 0;
}
[data-page-header-style="cover-banner"] {
  border: 1px solid var(--border) !important;
  border-radius: var(--ds-radius, 0.75rem) !important;
  background: var(--card) !important;
  padding: 0 !important;
  overflow: hidden !important;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.05) !important;
}
[data-ph-cover] {
  position: relative;
  width: 100%;
  height: 7rem;
  background: #18181b;
  border-bottom: 1px solid var(--border);
  overflow: hidden;
}
[data-ph-cover-img] {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}
[data-ph-cover-scrim] {
  position: absolute;
  inset: 0;
  background: linear-gradient(180deg, rgba(9, 9, 11, 0.12) 0%, rgba(9, 9, 11, 0.55) 100%);
}
[data-page-header-style="cover-banner"] > [data-ph-cover-body] {
  padding: 0 1.5rem 1.25rem;
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}
[data-ph-overlap-row] {
  position: relative;
  z-index: 5;
  margin-top: -1.35rem;
  display: flex;
  align-items: flex-end;
  justify-content: flex-start;
  width: 100%;
}
[data-ph-overlap-badge] {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.75rem;
  height: 2.75rem;
  border-radius: var(--ds-radius, 0.625rem);
  background: var(--primary);
  color: var(--primary-foreground);
  border: 3px solid var(--card);
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.12);
}
`;

function HeaderAccentIcon() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="size-4" aria-hidden="true">
      <path d="M12 2 2 7l10 5 10-5-10-5Z" />
      <path d="m2 17 10 5 10-5" />
      <path d="m2 12 10 5 10-5" />
    </svg>
  );
}

export function StudioPageHeaderView({
  domId,
  className,
  domEditProps,
  headerStyle = "classic",
  breadcrumb,
  statusBadge,
  tabs,
  imageUrl,
  alt,
  isEdit,
  onTabSelect,
  children,
}: {
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  headerStyle?: string;
  breadcrumb?: string;
  statusBadge?: string;
  tabs?: string;
  imageUrl?: string;
  alt?: string;
  isEdit?: boolean;
  onTabSelect?: (tab: string) => void;
  children: ReactNode;
}) {
  const [activeTab, setActiveTab] = useState(0);
  const style = headerStyle || "classic";
  const crumbs = (breadcrumb?.trim() || "Workspace / Projects")
    .split("/")
    .map((s) => s.trim())
    .filter(Boolean);
  const badgeText = statusBadge?.trim() || "12 Active";
  const tabItems = (tabs?.trim() || "Overview, Active, Archived, Settings")
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
  const coverSrc = imageUrl?.trim() || DEFAULT_HEADER_COVER;

  return (
    <div
      {...domEditProps}
      id={domId}
      data-slot={style === "banner-card" || style === "cover-banner" ? "card" : undefined}
      data-page-header="1"
      data-page-header-style={style}
      className={className}
    >
      <style data-ma-page-header-css="1">{PAGE_HEADER_CSS}</style>

      {style === "breadcrumb-badge" && (
        <div data-ph-meta-row="1">
          <nav data-ph-breadcrumb="1" aria-label="Breadcrumb">
            {crumbs.map((part, idx) => (
              <span key={`${part}-${idx}`} style={{ display: "inline-flex", alignItems: "center", gap: "0.375rem" }}>
                {idx > 0 && <span aria-hidden="true">/</span>}
                <span data-ph-breadcrumb-current={idx === crumbs.length - 1 ? "1" : undefined}>{part}</span>
              </span>
            ))}
          </nav>
          <span data-slot="badge" data-ph-status="1">
            <span data-ph-status-dot="1" aria-hidden="true" />
            <span>{badgeText}</span>
          </span>
        </div>
      )}

      {style === "banner-card" && (
        <div data-ph-meta-row="1">
          <div style={{ display: "inline-flex", alignItems: "center", gap: "0.625rem" }}>
            <span data-ph-icon-badge="1">
              <HeaderAccentIcon />
            </span>
            <nav data-ph-breadcrumb="1" aria-label="Breadcrumb">
              {crumbs.map((part, idx) => (
                <span key={`${part}-${idx}`} style={{ display: "inline-flex", alignItems: "center", gap: "0.375rem" }}>
                  {idx > 0 && <span aria-hidden="true">/</span>}
                  <span data-ph-breadcrumb-current={idx === crumbs.length - 1 ? "1" : undefined}>{part}</span>
                </span>
              ))}
            </nav>
          </div>
          <span data-slot="badge" data-ph-status="1">
            <span data-ph-status-dot="1" aria-hidden="true" />
            <span>{badgeText}</span>
          </span>
        </div>
      )}

      {style === "cover-banner" ? (
        <>
          <div data-ph-cover="1">
            <img data-ph-cover-img="1" src={coverSrc} alt={alt?.trim() || "Workspace cover banner"} />
            <div data-ph-cover-scrim="1" />
          </div>
          <div data-ph-cover-body="1">
            <div data-ph-overlap-row="1">
              <span data-ph-overlap-badge="1">
                <HeaderAccentIcon />
              </span>
            </div>
            <div data-page-header-main="1">{children}</div>
          </div>
        </>
      ) : (
        <div data-page-header-main="1">{children}</div>
      )}

      {style === "tabbed" && (
        <div data-slot="tabs-list" data-ph-tabs="1" role="tablist" aria-label="Page sections">
          {tabItems.map((tab, idx) => (
            <button
              key={`${tab}-${idx}`}
              type="button"
              role="tab"
              aria-selected={activeTab === idx}
              data-slot="tabs-trigger"
              data-state={activeTab === idx ? "active" : "inactive"}
              data-ph-tab="1"
              data-active={activeTab === idx ? "1" : undefined}
              onClick={(event) => {
                if (isEdit) return;
                event.stopPropagation();
                setActiveTab(idx);
                onTabSelect?.(tab);
              }}
            >
              {tab}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
