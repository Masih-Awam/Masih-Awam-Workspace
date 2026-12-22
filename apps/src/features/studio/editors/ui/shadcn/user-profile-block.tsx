import { useEffect, useRef, useState, type CSSProperties } from "react";
import { createPortal } from "react-dom";
import { DesignSystemIcon } from "@/components/DesignSystemIcon";
import { assetPreviewUrl } from "@/adapters/assets-api";
import type { Scope } from "@/domain/expression";
import { showValue } from "@/domain/preview";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";

const safeImage = (value: string): boolean => /^(https:\/\/|data:image\/|\/)/i.test(value.trim());

function resolveImageUrl(project: Project, scope: Scope, assetId?: string, srcExpr?: string): string {
  const asset = assetId ? project.elements.find((entry) => entry.kind === "asset" && entry.id === assetId) : undefined;
  const assetUrl = asset?.kind === "asset" ? assetPreviewUrl(project.id, asset) : "";
  if (assetUrl && safeImage(assetUrl)) return assetUrl;
  if (!srcExpr) return "";
  const src = showValue(srcExpr, scope);
  return src.text && !src.failed && safeImage(src.text) ? src.text : "";
}

function initialsOf(name: string, fallback: string): string {
  return (
    name
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((w) => w[0]?.toUpperCase() ?? "")
      .join("") || fallback
  );
}

export type ProfileStyle = "compact-card" | "avatar-pill" | "profile-card" | "minimal-inline";

function toggleDocumentTheme(doc: Document): boolean {
  const next = doc.documentElement.dataset.theme === "dark" ? "light" : "dark";
  doc.documentElement.dataset.theme = next;
  return next === "dark";
}

export function StudioUserMenuView({
  props: p,
  domId,
  className,
  domEditProps,
  project,
  scope,
  isEdit,
  portalContainer,
  onLogout,
  onNavigate,
}: {
  props: Record<string, string>;
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  project: Project;
  scope: Scope;
  isEdit: boolean;
  portalContainer?: HTMLElement | null;
  onLogout: () => void;
  onNavigate?: (screenId: string | undefined, label: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [menuStyle, setMenuStyle] = useState<CSSProperties>({});
  const [isDark, setIsDark] = useState(false);
  const [fallbackPortalTarget, setFallbackPortalTarget] = useState<HTMLElement | null>(null);
  const rootRef = useRef<HTMLDivElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);

  const style = (p.profileStyle || "compact-card") as ProfileStyle;
  const avatarUrl = resolveImageUrl(project, scope, p.asset, p.src);
  const userName = p.name || "Alex Doe";
  const userEmail = p.email || "alex@company.com";
  const userRole = p.role || "Admin";
  const initials = initialsOf(userName, "AD");

  useEffect(() => {
    if (!open) return;
    const doc = rootRef.current?.ownerDocument;
    if (!doc) return;
    const win = doc.defaultView;
    const onPointerDown = (event: PointerEvent) => {
      const target = event.target as Node | null;
      if (!target) return;
      if (rootRef.current?.contains(target) || menuRef.current?.contains(target)) return;
      setOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    const onClose = () => setOpen(false);
    doc.addEventListener("pointerdown", onPointerDown, true);
    doc.addEventListener("keydown", onKeyDown);
    win?.addEventListener("resize", onClose);
    win?.addEventListener("scroll", onClose, true);
    return () => {
      doc.removeEventListener("pointerdown", onPointerDown, true);
      doc.removeEventListener("keydown", onKeyDown);
      win?.removeEventListener("resize", onClose);
      win?.removeEventListener("scroll", onClose, true);
    };
  }, [open]);

  const toggleOpen = () => {
    if (isEdit) return;
    const el = rootRef.current;
    if (el) {
      const rect = el.getBoundingClientRect();
      const doc = el.ownerDocument;
      const win = doc.defaultView;
      const vw = win?.innerWidth ?? 1280;
      const vh = win?.innerHeight ?? 720;
      const menuWidth = style === "avatar-pill" || style === "profile-card" ? 256 : 224;
      const left = Math.min(Math.max(8, rect.left), Math.max(8, vw - menuWidth - 8));
      const inTopBar = Boolean(el.closest('[data-sidebar-style="top-pill"]'));
      const openDown = inTopBar || rect.top < 260;
      setMenuStyle(
        openDown
          ? { position: "fixed", top: rect.bottom + 8, left, width: menuWidth, zIndex: 9999 }
          : { position: "fixed", bottom: Math.max(8, vh - rect.top + 8), left, width: menuWidth, zIndex: 9999 },
      );
      setIsDark(doc.documentElement.dataset.theme === "dark");
      setFallbackPortalTarget(doc.body);
    }
    setOpen((prev) => !prev);
  };

  const toggleTheme = () => {
    const doc = rootRef.current?.ownerDocument;
    if (!doc) return;
    setIsDark(toggleDocumentTheme(doc));
  };

  const avatarEl = (sizeCls = "size-8", roundedCls = "rounded-full") =>
    avatarUrl ? (
      <img src={avatarUrl} alt={`${userName} avatar`} className={cn(sizeCls, roundedCls, "shrink-0 object-cover")} />
    ) : (
      <div className={cn(sizeCls, roundedCls, "flex shrink-0 items-center justify-center bg-primary/15 text-xs font-semibold text-primary")}>
        {initials}
      </div>
    );

  const renderTrigger = () => {
    switch (style) {
      case "avatar-pill":
        return (
          <div className="inline-flex w-full items-center justify-between gap-2 rounded-full border border-border bg-card px-2 py-1 text-card-foreground shadow-xs transition-colors hover:bg-accent">
            <div className="flex min-w-0 items-center gap-2">
              {avatarEl("size-7")}
              <div className="flex min-w-0 flex-col text-left">
                <span className="truncate text-xs font-medium text-foreground">{userName}</span>
              </div>
            </div>
            <div className="flex shrink-0 items-center gap-1.5 pr-1">
              <span className="rounded-full bg-primary/10 px-1.5 py-0.5 text-[10px] font-medium text-primary">{userRole}</span>
              <DesignSystemIcon name="chevrons-up-down" className="size-3.5 text-muted-foreground" />
            </div>
          </div>
        );
      case "profile-card":
        return (
          <div className="flex w-full items-center gap-2.5 rounded-xl border border-border bg-card p-2.5 text-card-foreground shadow-xs transition-colors hover:bg-accent">
            {avatarEl("size-9")}
            <div className="flex min-w-0 flex-1 flex-col text-left">
              <div className="flex items-center gap-1.5">
                <span className="truncate text-xs font-semibold text-foreground">{userName}</span>
                <span className="shrink-0 rounded bg-primary/10 px-1.5 py-0.5 text-[10px] font-medium text-primary">{userRole}</span>
              </div>
              {userEmail ? <span className="truncate text-[11px] text-muted-foreground">{userEmail}</span> : null}
            </div>
            <DesignSystemIcon name="chevrons-up-down" className="size-4 shrink-0 text-muted-foreground" />
          </div>
        );
      case "minimal-inline":
        return (
          <div className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 transition-colors hover:bg-accent">
            {avatarEl("size-7", "rounded-md")}
            <span className="min-w-0 flex-1 truncate text-left text-xs font-medium text-foreground">{userName}</span>
            <DesignSystemIcon name="chevrons-up-down" className="size-3.5 shrink-0 text-muted-foreground" />
          </div>
        );
      default:
        return (
          <div className="flex w-full items-center gap-2.5 rounded-md p-1.5 transition-colors hover:bg-accent">
            {avatarEl("size-8")}
            <div className="flex min-w-0 flex-1 flex-col text-left">
              <span className="truncate text-xs font-medium text-foreground">{userName}</span>
              {userEmail ? <span className="truncate text-[11px] text-muted-foreground">{userEmail}</span> : null}
            </div>
            <DesignSystemIcon name="chevrons-up-down" className="size-4 shrink-0 text-muted-foreground" />
          </div>
        );
    }
  };

  const renderMenu = () => {
    const menuItemCls = "flex w-full cursor-pointer items-center gap-2 rounded-md px-2.5 py-1.5 text-left text-xs text-popover-foreground outline-none transition-colors hover:bg-accent hover:text-accent-foreground";

    if (style === "avatar-pill") {
      return (
        <div ref={menuRef} data-slot="popover" role="menu" style={menuStyle} className="rounded-xl border border-border bg-popover p-1.5 text-popover-foreground shadow-lg">
          <div className="flex items-center gap-2.5 rounded-lg bg-muted/50 p-2.5">
            {avatarEl("size-9")}
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-1.5">
                <p className="truncate text-xs font-semibold text-foreground">{userName}</p>
                <span className="rounded-full bg-primary/15 px-1.5 py-0.5 text-[10px] font-medium text-primary">{userRole}</span>
              </div>
              {userEmail ? <p className="truncate text-[11px] text-muted-foreground">{userEmail}</p> : null}
            </div>
          </div>
          <div className="my-1.5 h-px bg-border" />
          <button type="button" role="menuitem" onClick={() => { setOpen(false); onNavigate?.(p.accountScreenId, "Account"); }} className={menuItemCls}>
            <DesignSystemIcon name="user" className="size-3.5 text-muted-foreground" />
            Account
          </button>
          <button type="button" role="menuitem" onClick={() => { setOpen(false); onNavigate?.(p.settingsScreenId, "Billing & Plan"); }} className={menuItemCls}>
            <DesignSystemIcon name="credit-card" className="size-3.5 text-muted-foreground" />
            Billing &amp; Plan
          </button>
          <button type="button" role="menuitem" onClick={() => { setOpen(false); onNavigate?.(p.settingsScreenId, "Settings"); }} className={menuItemCls}>
            <DesignSystemIcon name="settings" className="size-3.5 text-muted-foreground" />
            Settings
          </button>
          <button type="button" role="menuitem" onClick={toggleTheme} className={cn(menuItemCls, "justify-between")}>
            <span className="flex items-center gap-2">
              {isDark ? <DesignSystemIcon name="sun" className="size-3.5 text-muted-foreground" /> : <DesignSystemIcon name="moon" className="size-3.5 text-muted-foreground" />}
              Theme
            </span>
            <span className="rounded bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground">{isDark ? "Dark" : "Light"}</span>
          </button>
          <div className="my-1.5 h-px bg-border" />
          <button
            type="button"
            role="menuitem"
            onClick={() => {
              setOpen(false);
              onLogout();
            }}
            className={cn(menuItemCls, "text-destructive hover:bg-destructive/10 hover:text-destructive")}
          >
            <DesignSystemIcon name="log-out" className="size-3.5" />
            Log out
          </button>
        </div>
      );
    }

    if (style === "profile-card") {
      return (
        <div ref={menuRef} data-slot="popover" role="menu" style={menuStyle} className="rounded-xl border border-border bg-popover p-2 text-popover-foreground shadow-lg">
          <div className="px-2 py-1.5">
            <div className="flex items-center justify-between gap-2">
              <p className="truncate text-xs font-semibold text-foreground">{userName}</p>
              <span className="inline-flex items-center gap-1 rounded bg-primary/10 px-1.5 py-0.5 text-[10px] font-medium text-primary">
                <DesignSystemIcon name="shield-check" className="size-3" />
                {userRole}
              </span>
            </div>
            {userEmail ? <p className="mt-0.5 truncate text-[11px] text-muted-foreground">{userEmail}</p> : null}
          </div>
          <div className="my-1.5 h-px bg-border" />
          <button type="button" role="menuitem" onClick={() => { setOpen(false); onNavigate?.(p.accountScreenId, "Account Profile"); }} className={menuItemCls}>
            <DesignSystemIcon name="user" className="size-3.5 text-muted-foreground" />
            Account Profile
          </button>
          <button type="button" role="menuitem" onClick={() => { setOpen(false); onNavigate?.(p.settingsScreenId, "Workspace Settings"); }} className={menuItemCls}>
            <DesignSystemIcon name="settings" className="size-3.5 text-muted-foreground" />
            Workspace Settings
          </button>
          <div className="my-1.5 h-px bg-border" />
          <button
            type="button"
            role="menuitem"
            onClick={() => {
              setOpen(false);
              onLogout();
            }}
            className="flex w-full cursor-pointer items-center justify-center gap-2 rounded-lg bg-destructive/10 px-2.5 py-1.5 text-xs font-medium text-destructive transition-colors hover:bg-destructive/20"
          >
            <DesignSystemIcon name="log-out" className="size-3.5" />
            Log out
          </button>
        </div>
      );
    }

    if (style === "minimal-inline") {
      return (
        <div ref={menuRef} data-slot="popover" role="menu" style={menuStyle} className="rounded-lg border border-border bg-popover p-1 text-popover-foreground shadow-md">
          <div className="px-2.5 py-1.5">
            <p className="truncate text-xs font-medium text-foreground">{userName}</p>
            {userEmail ? <p className="truncate text-[11px] text-muted-foreground">{userEmail}</p> : null}
          </div>
          <div className="my-1 h-px bg-border" />
          <button type="button" role="menuitem" onClick={() => { setOpen(false); onNavigate?.(p.accountScreenId, "Profile"); }} className={cn(menuItemCls, "justify-between")}>
            <span className="flex items-center gap-2">
              <DesignSystemIcon name="user" className="size-3.5 text-muted-foreground" />
              Profile
            </span>
            <kbd className="text-[10px] text-muted-foreground">⌘P</kbd>
          </button>
          <button type="button" role="menuitem" onClick={() => { setOpen(false); onNavigate?.(p.settingsScreenId, "Settings"); }} className={cn(menuItemCls, "justify-between")}>
            <span className="flex items-center gap-2">
              <DesignSystemIcon name="settings" className="size-3.5 text-muted-foreground" />
              Settings
            </span>
            <kbd className="text-[10px] text-muted-foreground">⌘,</kbd>
          </button>
          <div className="my-1 h-px bg-border" />
          <button
            type="button"
            role="menuitem"
            onClick={() => {
              setOpen(false);
              onLogout();
            }}
            className={cn(menuItemCls, "text-destructive hover:bg-destructive/10 hover:text-destructive")}
          >
            <DesignSystemIcon name="log-out" className="size-3.5" />
            Log out
          </button>
        </div>
      );
    }

    return (
      <div ref={menuRef} data-slot="popover" role="menu" style={menuStyle} className="rounded-lg border border-border bg-popover p-1 text-popover-foreground shadow-md">
        <div className="px-2.5 py-1.5 text-xs">
          <p className="font-medium text-foreground">{userName}</p>
          {userEmail ? <p className="text-[11px] text-muted-foreground">{userEmail}</p> : null}
        </div>
        <div className="my-1 h-px bg-border" />
        <button type="button" role="menuitem" onClick={() => { setOpen(false); onNavigate?.(p.accountScreenId, "Account"); }} className={menuItemCls}>
          <DesignSystemIcon name="user" className="size-3.5 text-muted-foreground" />
          Account
        </button>
        <button type="button" role="menuitem" onClick={() => { setOpen(false); onNavigate?.(p.settingsScreenId, "Settings"); }} className={menuItemCls}>
          <DesignSystemIcon name="settings" className="size-3.5 text-muted-foreground" />
          Settings
        </button>
        <div className="my-1 h-px bg-border" />
        <button
          type="button"
          role="menuitem"
          onClick={() => {
            setOpen(false);
            onLogout();
          }}
          className={cn(menuItemCls, "text-destructive hover:bg-destructive/10 hover:text-destructive")}
        >
          <DesignSystemIcon name="log-out" className="size-3.5" />
          Log out
        </button>
      </div>
    );
  };

  if (isEdit) {
    return (
      <div {...domEditProps} ref={rootRef} id={domId} data-user-menu="1" data-profile-style={style} className={cn("relative", className)}>
        {renderTrigger()}
      </div>
    );
  }

  const portalTarget = portalContainer ?? fallbackPortalTarget;

  return (
    <div {...domEditProps} ref={rootRef} id={domId} data-user-menu="1" data-profile-style={style} className={cn("relative", className)}>
      <button
        type="button"
        data-slot="button"
        data-variant="ghost"
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={toggleOpen}
        className="w-full cursor-pointer text-left outline-none focus-visible:ring-2 focus-visible:ring-ring rounded-md"
      >
        {renderTrigger()}
      </button>
      {open ? (portalTarget ? createPortal(renderMenu(), portalTarget) : renderMenu()) : null}
    </div>
  );
}
