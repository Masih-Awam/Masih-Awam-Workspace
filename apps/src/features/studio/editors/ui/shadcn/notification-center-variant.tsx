import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { DesignSystemIcon } from "@/components/DesignSystemIcon";

const NOTIFICATION_VARIANT_CSS = `
[data-notif-trigger="1"] {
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
  transition: background-color 150ms ease, border-color 150ms ease;
}
[data-notif-trigger="1"]:hover {
  background: var(--accent);
}
[data-notif-trigger-badge="1"] {
  position: absolute;
  top: -0.25rem;
  right: -0.25rem;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1rem;
  height: 1rem;
  padding: 0 0.25rem;
  border-radius: 9999px;
  background: var(--primary);
  color: var(--primary-foreground);
  font-size: 0.625rem;
  font-weight: 700;
  line-height: 1;
  box-shadow: 0 0 0 2px var(--background);
  font-variant-numeric: tabular-nums;
}
[data-notification-center="1"] {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border-radius: var(--ds-radius, 0.75rem);
  border: 1px solid var(--border);
  background: var(--card);
  color: var(--card-foreground);
  box-shadow: 0 16px 40px -10px rgb(0 0 0 / 0.18), 0 4px 12px -2px rgb(0 0 0 / 0.08);
}
[data-notif-header="1"] {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.875rem 1.125rem;
  border-bottom: 1px solid var(--border);
}
[data-notif-title-wrap="1"] {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}
[data-notif-title="1"] {
  font-size: 0.9375rem;
  font-weight: 600;
  color: var(--foreground);
}
[data-notif-badge="1"] {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1.25rem;
  height: 1.25rem;
  padding: 0 0.375rem;
  border-radius: 9999px;
  background: var(--primary);
  color: var(--primary-foreground);
  font-size: 0.6875rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
[data-notif-mark-btn="1"] {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  font-size: 0.75rem;
  font-weight: 500;
  color: var(--muted-foreground);
  cursor: pointer;
  transition: color 150ms ease;
}
[data-notif-mark-btn="1"]:hover:not(:disabled) {
  color: var(--foreground);
}
[data-notif-mark-btn="1"]:disabled {
  opacity: 0.5;
  cursor: default;
}
[data-notif-tabs="1"] {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.5rem 1.125rem;
  border-bottom: 1px solid var(--border);
  background: color-mix(in srgb, var(--muted) 30%, transparent);
}
[data-notif-tab="1"] {
  padding: 0.25rem 0.625rem;
  border-radius: var(--ds-radius, 0.375rem);
  font-size: 0.75rem;
  font-weight: 500;
  color: var(--muted-foreground);
  cursor: pointer;
  transition: background-color 150ms ease, color 150ms ease;
}
[data-notif-tab="1"][data-active="1"] {
  background: var(--background);
  color: var(--foreground);
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.06);
}
[data-notif-list="1"] {
  display: flex;
  flex-direction: column;
  max-height: 22rem;
  overflow-y: auto;
}
[data-notif-list="1"] > div {
  position: relative;
  border-bottom: 1px solid color-mix(in srgb, var(--border) 65%, transparent);
  transition: background-color 150ms ease;
}
[data-notif-list="1"] > div:last-child {
  border-bottom: 0;
}
[data-notif-all-read="0"] [data-notif-list="1"] > div:nth-of-type(-n+2)::after {
  content: "";
  width: 0.4375rem;
  height: 0.4375rem;
  border-radius: 9999px;
  background: var(--primary);
  flex-shrink: 0;
  margin-left: auto;
}
[data-notif-filter="unread"] [data-notif-list="1"] > div:nth-of-type(n+3) {
  display: none !important;
}
[data-notif-all-read="1"][data-notif-filter="unread"] [data-notif-list="1"] > div {
  display: none !important;
}
[data-notif-footer="1"] {
  display: none;
  align-items: center;
  justify-content: center;
  padding: 0.625rem 1rem;
  border-top: 1px solid var(--border);
  font-size: 0.75rem;
  font-weight: 500;
  color: var(--primary);
  background: color-mix(in srgb, var(--muted) 25%, transparent);
}

/* Style 2: Floating Alert Cards (Stripe) */
[data-notification-center="1"][data-notification-style="cards"] {
  background: color-mix(in srgb, var(--muted) 92%, var(--background)) !important;
  border: 1px solid var(--border) !important;
  padding: 1rem !important;
  gap: 0.625rem !important;
}
[data-notification-center="1"][data-notification-style="cards"] [data-notif-header="1"] {
  padding: 0 0.25rem 0.5rem !important;
  border-bottom: 0 !important;
}
[data-notification-center="1"][data-notification-style="cards"] [data-notif-tabs="1"] {
  padding: 0 0.25rem 0.25rem !important;
  border-bottom: 0 !important;
  background: transparent !important;
}
[data-notification-center="1"][data-notification-style="cards"] [data-notif-list="1"] {
  gap: 0.625rem !important;
}
[data-notification-center="1"][data-notification-style="cards"] [data-notif-list="1"] > div {
  background: var(--card) !important;
  border: 1px solid var(--border) !important;
  border-radius: var(--ds-radius, 0.75rem) !important;
  padding: 0.875rem 1rem !important;
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.04) !important;
  transition: transform 150ms ease, box-shadow 150ms ease !important;
}
[data-notification-center="1"][data-notification-style="cards"] [data-notif-list="1"] > div:hover {
  transform: translateY(-1px);
  box-shadow: 0 4px 12px rgb(0 0 0 / 0.07) !important;
}
[data-notification-center="1"][data-notification-style="cards"][data-notif-all-read="0"] [data-notif-list="1"] > div:nth-of-type(-n+2) {
  border-left: 3px solid var(--primary) !important;
}

/* Style 3: Compact Bell Tray (GitHub & Notion) */
[data-notification-center="1"][data-notification-style="compact-tray"] [data-notif-header="1"] {
  padding: 0.625rem 0.875rem !important;
}
[data-notification-center="1"][data-notification-style="compact-tray"] [data-notif-tabs="1"] {
  padding: 0.375rem 0.875rem !important;
}
[data-notification-center="1"][data-notification-style="compact-tray"] [data-notif-list="1"] > div {
  padding: 0.625rem 0.875rem !important;
}
[data-notification-center="1"][data-notification-style="compact-tray"][data-notif-all-read="0"] [data-notif-list="1"] > div:nth-of-type(-n+2) {
  background: color-mix(in srgb, var(--primary) 6%, transparent) !important;
}
[data-notification-center="1"][data-notification-style="compact-tray"] [data-notif-list="1"] > div > div:first-child {
  width: 1.75rem !important;
  height: 1.75rem !important;
  border-radius: 9999px !important;
}
[data-notification-center="1"][data-notification-style="compact-tray"] [data-notif-footer="1"] {
  display: flex !important;
}
`;

export function StudioNotificationCenterView({
  domId,
  className,
  domEditProps,
  notificationStyle = "inbox",
  isEdit,
  portalContainer,
  onMarkAllRead,
  children,
}: {
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  notificationStyle?: string;
  isEdit?: boolean;
  portalContainer?: HTMLElement | null;
  onMarkAllRead?: () => void;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const [filter, setFilter] = useState<"all" | "unread">("all");
  const [allRead, setAllRead] = useState(false);
  const [panelStyle, setPanelStyle] = useState<CSSProperties>({});
  const [fallbackPortalTarget, setFallbackPortalTarget] = useState<HTMLElement | null>(null);
  const rootRef = useRef<HTMLDivElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const style = notificationStyle || "inbox";

  useEffect(() => {
    if (!open) return;
    const doc = rootRef.current?.ownerDocument;
    if (!doc) return;
    const win = doc.defaultView;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    doc.addEventListener("keydown", onKeyDown);
    if (isEdit) return () => doc.removeEventListener("keydown", onKeyDown);
    const onPointerDown = (event: PointerEvent) => {
      const target = event.target as Node | null;
      if (!target) return;
      if (rootRef.current?.contains(target) || panelRef.current?.contains(target)) return;
      setOpen(false);
    };
    const onClose = () => setOpen(false);
    doc.addEventListener("pointerdown", onPointerDown, true);
    win?.addEventListener("resize", onClose);
    win?.addEventListener("scroll", onClose, true);
    return () => {
      doc.removeEventListener("keydown", onKeyDown);
      doc.removeEventListener("pointerdown", onPointerDown, true);
      win?.removeEventListener("resize", onClose);
      win?.removeEventListener("scroll", onClose, true);
    };
  }, [open, isEdit]);

  const toggleOpen = () => {
    const el = rootRef.current;
    if (el) {
      const rect = el.getBoundingClientRect();
      const doc = el.ownerDocument;
      const win = doc.defaultView;
      const vw = win?.innerWidth ?? 1280;
      const vh = win?.innerHeight ?? 720;
      const panelWidth = Math.min(style === "compact-tray" ? 336 : 360, vw - 16);
      const left = Math.min(Math.max(8, rect.right - panelWidth), Math.max(8, vw - panelWidth - 8));
      const openUp = rect.bottom + 360 > vh && rect.top > 360;
      setPanelStyle(
        openUp
          ? { position: "fixed", bottom: Math.max(8, vh - rect.top + 8), left, width: panelWidth, zIndex: 9999 }
          : { position: "fixed", top: rect.bottom + 8, left, width: panelWidth, zIndex: 9999 },
      );
      setFallbackPortalTarget(doc.body);
    }
    setOpen((prev) => !prev);
  };

  const portalTarget = portalContainer ?? fallbackPortalTarget;

  return (
    <div {...domEditProps} ref={rootRef} id={domId} className={className}>
      <style data-ma-notif-css="1">{NOTIFICATION_VARIANT_CSS}</style>
      <button
        type="button"
        data-slot="button"
        data-variant="outline"
        data-notif-trigger="1"
        aria-label="Notifications"
        aria-expanded={open}
        aria-haspopup="dialog"
        onClick={(event) => {
          if (!isEdit) event.stopPropagation();
          toggleOpen();
        }}
      >
        <DesignSystemIcon name="bell" className="size-4" />
        {!allRead && <span data-notif-trigger-badge="1">2</span>}
      </button>

      {open && portalTarget && createPortal(
        <div
          ref={panelRef}
          style={panelStyle}
          data-slot="popover"
          data-notification-center="1"
          data-notification-style={style}
          data-notif-filter={filter}
          data-notif-all-read={allRead ? "1" : "0"}
          role="dialog"
          aria-label="Notifications"
          onClick={(event) => event.stopPropagation()}
        >
          <div data-notif-header="1">
            <div data-notif-title-wrap="1">
              <span data-notif-title="1">Notifications</span>
              {!allRead && <span data-notif-badge="1">2</span>}
            </div>
            <button
              type="button"
              data-notif-mark-btn="1"
              disabled={allRead}
              onClick={() => {
                setAllRead(true);
                onMarkAllRead?.();
              }}
            >
              <DesignSystemIcon name="check-check" className="size-3.5" />
              <span>Mark all as read</span>
            </button>
          </div>

          <div data-slot="tabs-list" data-notif-tabs="1" role="tablist" aria-label="Notification filter">
            <button
              type="button"
              role="tab"
              aria-selected={filter === "all"}
              data-slot="tabs-trigger"
              data-state={filter === "all" ? "active" : "inactive"}
              data-notif-tab="1"
              data-active={filter === "all" ? "1" : "0"}
              onClick={() => setFilter("all")}
            >
              All
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={filter === "unread"}
              data-slot="tabs-trigger"
              data-state={filter === "unread" ? "active" : "inactive"}
              data-notif-tab="1"
              data-active={filter === "unread" ? "1" : "0"}
              onClick={() => setFilter("unread")}
            >
              Unread
            </button>
          </div>

          <div data-notif-list="1">
            {children}
            {filter === "unread" && allRead && (
              <div className="px-4 py-8 text-center text-xs text-muted-foreground">
                You&apos;re all caught up.
              </div>
            )}
          </div>

          <div data-notif-footer="1">View all notifications</div>
        </div>,
        portalTarget,
      )}
    </div>
  );
}
