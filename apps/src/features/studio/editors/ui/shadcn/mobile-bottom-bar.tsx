import { useEffect, useRef, useState, type ReactNode } from "react";
import { DesignSystemIcon } from "@/components/DesignSystemIcon";

export interface MobileNavItem {
  id: string;
  label: string;
  icon?: string;
  active: boolean;
  onSelect: () => void;
}

export function MobileBottomBar({
  items,
  renderIcon,
  isEditMode = false,
}: {
  items: readonly MobileNavItem[];
  renderIcon: (name: string | undefined, className: string) => ReactNode;
  isEditMode?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [activeIdOverride, setActiveIdOverride] = useState<string | null>(null);
  const navRef = useRef<HTMLElement | null>(null);

  useEffect(() => {
    if (!open) return;
    const doc = navRef.current?.ownerDocument ?? document;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    doc.addEventListener("keydown", onKey);
    return () => doc.removeEventListener("keydown", onKey);
  }, [open]);

  if (items.length === 0) return null;

  const hasOverflow = items.length > 5;
  const visibleItems = hasOverflow ? items.slice(0, 4) : items;
  const overflowItems = hasOverflow ? items.slice(4) : [];
  const isItemActive = (item: MobileNavItem) =>
    activeIdOverride ? item.id === activeIdOverride : item.active;
  const overflowActive = overflowItems.some(isItemActive);

  const handleSelect = (item: MobileNavItem) => {
    if (isEditMode) return;
    setActiveIdOverride(item.id);
    setOpen(false);
    item.onSelect();
  };

  return (
    <>
      <nav
        ref={navRef}
        data-slot="nav"
        data-mobile-bottom-bar="1"
        aria-label="Mobile navigation"
      >
        {visibleItems.map((item) => {
          const active = isItemActive(item);
          return (
            <button
              key={item.id}
              type="button"
              data-mobile-nav-btn="1"
              data-active={active ? "1" : undefined}
              onClick={() => handleSelect(item)}
              aria-current={active ? "page" : undefined}
            >
              {renderIcon(item.icon, "size-5 shrink-0")}
              <span className="max-w-full truncate">{item.label}</span>
            </button>
          );
        })}
        {hasOverflow && (
          <button
            type="button"
            data-mobile-nav-btn="1"
            data-active={overflowActive || open ? "1" : undefined}
            onClick={() => {
              if (!isEditMode) setOpen((v) => !v);
            }}
            aria-expanded={open}
            aria-haspopup="dialog"
          >
            <DesignSystemIcon name="menu" className="size-5 shrink-0" />
            <span className="max-w-full truncate">Menu</span>
          </button>
        )}
      </nav>

      {open && overflowItems.length > 0 && (
        <div
          data-mobile-sheet-backdrop="1"
          onClick={(e) => {
            if (e.target === e.currentTarget) setOpen(false);
          }}
        >
          <div
            role="dialog"
            aria-modal="true"
            aria-label="More navigation"
            data-slot="dialog"
            data-mobile-sheet="1"
          >
            <div data-mobile-sheet-header="1">
              <span>Menu</span>
              <button
                type="button"
                aria-label="Close menu"
                data-mobile-sheet-close="1"
                onClick={() => setOpen(false)}
              >
                <DesignSystemIcon name="x" className="size-4" />
              </button>
            </div>
            <div data-mobile-sheet-list="1">
              {overflowItems.map((item) => {
                const active = isItemActive(item);
                return (
                  <button
                    key={item.id}
                    type="button"
                    data-mobile-sheet-item="1"
                    data-active={active ? "1" : undefined}
                    onClick={() => handleSelect(item)}
                  >
                    {renderIcon(item.icon, "size-5 shrink-0")}
                    <span className="truncate">{item.label}</span>
                  </button>
                );
              })}
            </div>
          </div>
        </div>
      )}
    </>
  );
}
