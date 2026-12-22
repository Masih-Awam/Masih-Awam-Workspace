import { useState, type ReactNode } from "react";
import { DesignSystemIcon } from "@/components/DesignSystemIcon";

const TOPBAR_CSS = `
[data-topbar] {
  display: flex !important;
  flex-direction: row !important;
  align-items: center !important;
  justify-content: space-between !important;
  gap: 0.75rem !important;
  min-height: 3.5rem !important;
  position: relative;
  z-index: 20;
}
[data-topbar] > :first-child {
  order: 1;
  flex-shrink: 0;
  min-width: 0;
}
[data-topbar] > :nth-child(2) {
  order: 4;
  flex-shrink: 0;
}
[data-topbar-center] {
  order: 2;
  margin-left: auto;
  margin-right: auto;
  display: inline-flex;
  align-items: center;
  gap: 0.5rem;
  width: 100%;
  max-width: 17rem;
  height: 2.125rem;
  padding: 0 0.625rem;
  border-radius: var(--ds-radius, 0.5rem);
  border: 1px solid var(--border);
  background: color-mix(in srgb, var(--muted) 55%, var(--background));
  color: var(--muted-foreground);
  font-size: 0.75rem;
  cursor: pointer;
  transition: border-color 150ms ease, background-color 150ms ease;
}
[data-topbar-center]:hover {
  border-color: color-mix(in srgb, var(--foreground) 22%, var(--border));
  background: color-mix(in srgb, var(--muted) 80%, var(--background));
}
[data-topbar-kbd] {
  margin-left: auto;
  display: inline-flex;
  align-items: center;
  border-radius: calc(var(--ds-radius, 0.5rem) * 0.5);
  border: 1px solid var(--border);
  background: var(--background);
  padding: 0.0625rem 0.375rem;
  font-size: 0.625rem;
  font-weight: 600;
  color: var(--muted-foreground);
}
[data-topbar-env] {
  order: 2;
  margin-right: auto;
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  border-radius: 9999px;
  border: 1px solid color-mix(in srgb, var(--primary) 28%, var(--border));
  background: color-mix(in srgb, var(--primary) 10%, transparent);
  color: var(--primary);
  padding: 0.1875rem 0.625rem;
  font-size: 0.6875rem;
  font-weight: 600;
  line-height: 1.25;
  flex-shrink: 0;
}
[data-topbar-env-dot] {
  width: 0.375rem;
  height: 0.375rem;
  border-radius: 9999px;
  background: var(--primary);
}
[data-topbar-bell-wrap] {
  order: 3;
  position: relative;
  flex-shrink: 0;
}
[data-topbar]:has([data-notif-trigger="1"]) [data-topbar-bell-wrap="1"] {
  display: none !important;
}
[data-topbar-bell-wrap][data-push-left="1"] {
  margin-left: auto;
}
[data-topbar-bell] {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  border-radius: var(--ds-radius, 0.5rem);
  border: 1px solid var(--border);
  background: var(--background);
  color: var(--foreground);
  cursor: pointer;
  transition: background-color 150ms ease;
}
[data-topbar-bell]:hover {
  background: var(--accent);
}
[data-topbar-bell-dot] {
  position: absolute;
  top: 0.375rem;
  right: 0.4375rem;
  width: 0.4375rem;
  height: 0.4375rem;
  border-radius: 9999px;
  background: var(--primary);
  box-shadow: 0 0 0 2px var(--background);
}
[data-topbar-popover] {
  position: absolute;
  top: calc(100% + 0.5rem);
  right: 0;
  width: 15.5rem;
  border-radius: var(--ds-radius, 0.75rem);
  border: 1px solid var(--border);
  background: var(--card);
  color: var(--card-foreground);
  padding: 0.75rem;
  box-shadow: 0 12px 32px -8px rgba(0, 0, 0, 0.2);
  z-index: 50;
}
[data-topbar-style="breadcrumb-env"] {
  background: color-mix(in srgb, var(--background) 82%, transparent) !important;
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}
[data-topbar-style="floating-bar"] {
  margin: 0.75rem 1rem 0 !important;
  border: 1px solid var(--border) !important;
  border-radius: var(--ds-radius, 0.75rem) !important;
  background: var(--card) !important;
  box-shadow: 0 2px 10px rgba(0, 0, 0, 0.04) !important;
}
[data-canvas="mobile"] [data-topbar-center],
[data-canvas="mobile"] [data-topbar-env] {
  display: none !important;
}
@media (max-width: 640px) {
  [data-topbar-center],
  [data-topbar-env] {
    display: none !important;
  }
}
`;

export function StudioTopBarView({
  domId,
  className,
  domEditProps,
  topbarStyle = "classic",
  searchPlaceholder,
  envBadge,
  isEdit,
  onSearchClick,
  children,
}: {
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  topbarStyle?: string;
  searchPlaceholder?: string;
  envBadge?: string;
  isEdit?: boolean;
  onSearchClick?: () => void;
  children: ReactNode;
}) {
  const [notifOpen, setNotifOpen] = useState(false);
  const style = topbarStyle || "classic";
  const showSearch = style === "command-search" || style === "floating-bar";
  const showEnv = style === "breadcrumb-env";
  const showBell = style !== "classic";
  const searchLabel = searchPlaceholder?.trim() || "Search anything...";
  const envLabel = envBadge?.trim() || "Production";

  return (
    <>
      <style data-ma-topbar-css="1">{TOPBAR_CSS}</style>
      <div
        {...domEditProps}
        id={domId}
        data-slot="nav"
        data-topbar="1"
        data-topbar-style={style}
        className={className}
      >
        {children}

        {showSearch && (
          <button
            type="button"
            data-slot="input"
            data-topbar-center="1"
            onClick={(event) => {
              if (isEdit) return;
              event.stopPropagation();
              onSearchClick?.();
            }}
          >
            <DesignSystemIcon name="search" className="size-3.5 shrink-0" />
            <span className="truncate">{searchLabel}</span>
            <span data-topbar-kbd="1">⌘K</span>
          </button>
        )}

        {showEnv && (
          <span data-slot="badge" data-topbar-env="1">
            <span data-topbar-env-dot="1" aria-hidden="true" />
            <span>{envLabel}</span>
          </span>
        )}

        {showBell && (
          <div data-topbar-bell-wrap="1" data-push-left={!showSearch && !showEnv ? "1" : undefined}>
            <button
              type="button"
              data-slot="button"
              data-variant="outline"
              data-topbar-bell="1"
              aria-label="Notifications"
              aria-expanded={notifOpen}
              onClick={(event) => {
                if (isEdit) return;
                event.stopPropagation();
                setNotifOpen((prev) => !prev);
              }}
            >
              <DesignSystemIcon name="bell" className="size-4" />
              <span data-topbar-bell-dot="1" aria-hidden="true" />
            </button>
            {notifOpen && (
              <div data-slot="popover" data-topbar-popover="1" role="region" aria-label="Notifications">
                <div className="mb-1.5 flex items-center justify-between text-xs font-semibold text-foreground">
                  <span>Notifications</span>
                  <span className="text-[11px] font-medium text-primary">2 new</span>
                </div>
                <div className="space-y-1.5 text-[11px] text-muted-foreground">
                  <div className="rounded-md bg-muted/50 px-2.5 py-1.5">
                    <div className="font-medium text-foreground">Workspace synced</div>
                    <div>All records are up to date.</div>
                  </div>
                  <div className="rounded-md bg-muted/50 px-2.5 py-1.5">
                    <div className="font-medium text-foreground">Ready to publish</div>
                    <div>No validation issues found.</div>
                  </div>
                </div>
              </div>
            )}
          </div>
        )}
      </div>
    </>
  );
}
