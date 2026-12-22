/**
 * Five structurally & visually distinct Sidebar/Navigation layouts driven by pure scoped CSS
 * so Studio Edit, Studio Preview, and Exported React Apps render identically.
 */

export const SIDEBAR_VARIANT_CSS = `
/* Keep dashboard shell scroll-independent: lock sidebar to viewport height while content scrolls */
[data-app-shell] {
  overflow-x: clip !important;
  overflow-y: visible !important;
}
[data-app-shell] > [data-sidebar]:not([data-sidebar-style="top-pill"]) {
  position: sticky !important;
  top: 0 !important;
  height: 100dvh !important;
  max-height: 100dvh !important;
  align-self: flex-start !important;
  overflow-y: auto !important;
}
[data-app-shell] > [data-sidebar-style="floating"] {
  top: 0.875rem !important;
  height: calc(100dvh - 1.75rem) !important;
  max-height: calc(100dvh - 1.75rem) !important;
}
[data-app-shell] > [data-sidebar]:not([data-sidebar-style="top-pill"]) > div:has([data-nav-item]) {
  min-height: 0 !important;
  overflow-y: auto !important;
}

/* Shared clean nav-item reset inside styled sidebars */
[data-sidebar-style] [data-nav-item] {
  border: none !important;
  box-shadow: none !important;
  background: transparent !important;
  border-radius: var(--ds-radius, var(--radius, 0.5rem)) !important;
  color: var(--muted-foreground);
  transition: background-color 150ms ease, color 150ms ease, box-shadow 150ms ease;
}
[data-sidebar-style] [data-nav-item]:hover {
  background: color-mix(in srgb, var(--foreground) 7%, transparent) !important;
  color: var(--foreground);
}

/* Style 1: Classic Left Sidebar (Creative Tim / Material Dashboard style) */
[data-sidebar-style="classic"] {
  width: 240px !important;
  min-width: 240px !important;
}
[data-sidebar-style="classic"] [data-nav-item][data-active="1"] {
  background: var(--primary) !important;
  color: var(--primary-foreground) !important;
  font-weight: 600 !important;
  border-radius: var(--ds-radius, var(--radius, 0.5rem)) !important;
  box-shadow: 0 2px 6px color-mix(in srgb, var(--primary) 24%, transparent) !important;
}

/* Style 2: Top Pill Navbar (Fitonist horizontal bar + centered pill nav) */
[data-app-shell]:has(> [data-sidebar-style="top-pill"]) {
  flex-direction: column !important;
}
[data-app-shell]:has(> [data-sidebar-style="top-pill"]) [data-sidebar-toggle] {
  display: none !important;
}
[data-sidebar-style="top-pill"] {
  width: 100% !important;
  min-width: 0 !important;
  min-height: 0 !important;
  height: auto !important;
  flex-direction: row !important;
  align-items: center !important;
  justify-content: space-between !important;
  gap: 1rem !important;
  padding: 0.75rem 1.5rem !important;
  border-right: none !important;
  border-bottom: 1px solid var(--border) !important;
}
[data-sidebar-style="top-pill"] [data-app-brand] {
  border-bottom: none !important;
  height: auto !important;
  padding: 0 !important;
  flex-shrink: 0 !important;
}
[data-sidebar-style="top-pill"] > div:has([data-nav-item]) {
  flex: 0 1 auto !important;
  flex-direction: row !important;
  align-items: center !important;
  gap: 0.25rem !important;
  padding: 0.25rem !important;
  border-radius: 9999px !important;
  background: color-mix(in srgb, var(--muted) 75%, transparent) !important;
  border: 1px solid var(--border) !important;
  overflow-x: auto !important;
}
[data-sidebar-style="top-pill"] > div:has([data-nav-item]) p {
  display: none !important;
}
[data-sidebar-style="top-pill"] [data-nav-item] {
  width: auto !important;
  border-radius: 9999px !important;
  padding: 0.45rem 1rem !important;
  white-space: nowrap !important;
  justify-content: center !important;
}
[data-sidebar-style="top-pill"] [data-nav-item][data-active="1"] {
  background: var(--primary) !important;
  color: var(--primary-foreground) !important;
  font-weight: 600 !important;
  box-shadow: 0 1px 4px color-mix(in srgb, var(--primary) 24%, transparent) !important;
}
[data-sidebar-style="top-pill"] [data-user-menu] {
  margin-top: 0 !important;
  border-top: none !important;
  padding: 0 !important;
  flex-shrink: 0 !important;
}

/* Style 3: Profile-Top Brand Sidebar (Design-System Primary Gradient + Hero Avatar at Top) */
[data-sidebar-style="profile-brand"] {
  width: 240px !important;
  min-width: 240px !important;
  background: linear-gradient(180deg, var(--primary) 0%, color-mix(in srgb, var(--primary) 82%, black) 100%) !important;
  color: var(--primary-foreground) !important;
  border-right: none !important;
  --foreground: var(--primary-foreground);
  --muted-foreground: color-mix(in srgb, var(--primary-foreground) 72%, transparent);
  --accent: color-mix(in srgb, var(--primary-foreground) 14%, transparent);
  --accent-foreground: var(--primary-foreground);
  --border: color-mix(in srgb, var(--primary-foreground) 16%, transparent);
}
[data-sidebar-style="profile-brand"] [data-app-brand] {
  display: none !important;
}
[data-sidebar-style="profile-brand"] [data-user-menu] {
  order: -1 !important;
  margin-top: 0 !important;
  border-top: none !important;
  border-bottom: 1px solid color-mix(in srgb, var(--primary-foreground) 16%, transparent) !important;
  padding: 1.75rem 1rem 1.25rem !important;
  display: flex !important;
  justify-content: center !important;
}
[data-sidebar-style="profile-brand"] [data-user-menu] > div,
[data-sidebar-style="profile-brand"] [data-user-menu] button {
  flex-direction: column !important;
  align-items: center !important;
  text-align: center !important;
  gap: 0.65rem !important;
  padding: 0 !important;
}
[data-sidebar-style="profile-brand"] [data-user-menu] > div > div:first-child,
[data-sidebar-style="profile-brand"] [data-user-menu] button > div:first-child,
[data-sidebar-style="profile-brand"] [data-user-menu] img {
  width: 4rem !important;
  height: 4rem !important;
  font-size: 1.25rem !important;
  background: color-mix(in srgb, var(--primary-foreground) 16%, transparent) !important;
  color: var(--primary-foreground) !important;
  border: 2px solid color-mix(in srgb, var(--primary-foreground) 28%, transparent) !important;
}
[data-sidebar-style="profile-brand"] [data-user-menu] > div > div:nth-child(2),
[data-sidebar-style="profile-brand"] [data-user-menu] button > div:nth-child(2) {
  align-items: center !important;
  text-align: center !important;
}
[data-sidebar-style="profile-brand"] [data-user-menu] svg {
  display: none !important;
}
[data-sidebar-style="profile-brand"] [data-nav-item] {
  color: color-mix(in srgb, var(--primary-foreground) 82%, transparent) !important;
  border-radius: var(--ds-radius, var(--radius, 0.5rem)) !important;
}
[data-sidebar-style="profile-brand"] [data-nav-item]:hover {
  background: color-mix(in srgb, var(--primary-foreground) 10%, transparent) !important;
  color: var(--primary-foreground) !important;
}
[data-sidebar-style="profile-brand"] [data-nav-item][data-active="1"] {
  background: color-mix(in srgb, var(--primary-foreground) 18%, transparent) !important;
  color: var(--primary-foreground) !important;
  box-shadow: inset 3px 0 0 var(--primary-foreground) !important;
  font-weight: 600 !important;
}

/* Style 4: Compact Icon Rail (68px Slim Rail) */
[data-sidebar-style="icon-rail"],
[data-sidebar-collapsed="1"] {
  width: 68px !important;
  min-width: 68px !important;
  transition: width 180ms ease;
}
[data-sidebar-style="icon-rail"] [data-app-brand],
[data-sidebar-collapsed="1"] [data-app-brand] {
  justify-content: center !important;
  padding-inline: 0.5rem !important;
}
[data-sidebar-style="icon-rail"] [data-app-brand] > div:not(:first-child),
[data-sidebar-collapsed="1"] [data-app-brand] > div:not(:first-child),
[data-sidebar-style="icon-rail"] [data-nav-item] > span,
[data-sidebar-collapsed="1"] [data-nav-item] > span,
[data-sidebar-style="icon-rail"] p,
[data-sidebar-collapsed="1"] p,
[data-sidebar-style="icon-rail"] [data-user-menu] > div > div:not(:first-child),
[data-sidebar-collapsed="1"] [data-user-menu] > div > div:not(:first-child),
[data-sidebar-style="icon-rail"] [data-user-menu] button > div:not(:first-child),
[data-sidebar-collapsed="1"] [data-user-menu] button > div:not(:first-child),
[data-sidebar-style="icon-rail"] [data-user-menu] svg,
[data-sidebar-collapsed="1"] [data-user-menu] svg {
  display: none !important;
}
[data-sidebar-style="icon-rail"] [data-nav-item],
[data-sidebar-collapsed="1"] [data-nav-item] {
  width: 44px !important;
  height: 44px !important;
  padding: 0 !important;
  margin-inline: auto !important;
  justify-content: center !important;
  border-radius: var(--ds-radius, var(--radius, 0.5rem)) !important;
}
[data-sidebar-style="icon-rail"] [data-nav-item][data-active="1"],
[data-sidebar-collapsed="1"] [data-nav-item][data-active="1"] {
  background: var(--primary) !important;
  color: var(--primary-foreground) !important;
}
[data-sidebar-style="icon-rail"] [data-user-menu] > div,
[data-sidebar-collapsed="1"] [data-user-menu] > div,
[data-sidebar-style="icon-rail"] [data-user-menu] button,
[data-sidebar-collapsed="1"] [data-user-menu] button {
  justify-content: center !important;
  padding: 0.25rem !important;
}

/* Style 5: Floating Card Sidebar */
[data-app-shell]:has(> [data-sidebar-style="floating"]) {
  background: color-mix(in srgb, var(--muted) 45%, var(--background)) !important;
}
[data-sidebar-style="floating"] {
  width: 248px !important;
  min-width: 248px !important;
  margin: 0.875rem !important;
  border-radius: calc(var(--ds-radius, var(--radius, 0.5rem)) * 1.5) !important;
  border: 1px solid var(--border) !important;
  background: var(--card) !important;
  box-shadow: 0 10px 30px -10px rgb(0 0 0 / 0.14), 0 2px 6px -2px rgb(0 0 0 / 0.06) !important;
}
[data-sidebar-style="floating"] [data-nav-item][data-active="1"] {
  background: color-mix(in srgb, var(--primary) 12%, transparent) !important;
  color: var(--primary) !important;
  font-weight: 600 !important;
  border-radius: var(--ds-radius, var(--radius, 0.5rem)) !important;
}

/* Desktop Sidebar Toggle States (placed after style rules so collapse overrides all styles) */
[data-sidebar][data-sidebar-collapsed="1"] {
  width: 68px !important;
  min-width: 68px !important;
  transition: width 180ms ease;
}
[data-sidebar][data-sidebar-collapsed="1"] [data-app-brand] {
  justify-content: center !important;
  padding-inline: 0.5rem !important;
}
[data-sidebar][data-sidebar-collapsed="1"] [data-app-brand] > div:not(:first-child),
[data-sidebar][data-sidebar-collapsed="1"] [data-nav-item] > span,
[data-sidebar][data-sidebar-collapsed="1"] p,
[data-sidebar][data-sidebar-collapsed="1"] [data-user-menu] > div > div:not(:first-child),
[data-sidebar][data-sidebar-collapsed="1"] [data-user-menu] button > div:not(:first-child),
[data-sidebar][data-sidebar-collapsed="1"] [data-user-menu] svg {
  display: none !important;
}
[data-sidebar][data-sidebar-collapsed="1"] [data-nav-item] {
  width: 44px !important;
  height: 44px !important;
  padding: 0 !important;
  margin-inline: auto !important;
  justify-content: center !important;
  border-radius: var(--ds-radius, var(--radius, 0.5rem)) !important;
}
[data-sidebar][data-sidebar-collapsed="1"] [data-nav-item][data-active="1"] {
  background: var(--primary) !important;
  color: var(--primary-foreground) !important;
}
[data-sidebar][data-sidebar-collapsed="1"] [data-user-menu] > div,
[data-sidebar][data-sidebar-collapsed="1"] [data-user-menu] button {
  justify-content: center !important;
  padding: 0.25rem !important;
}
[data-sidebar][data-sidebar-hidden="1"] {
  display: none !important;
}

/* Mobile Bottom Navigation Bar (hidden on desktop, active on <768px & Studio mobile canvas) */
[data-mobile-bottom-bar] {
  display: none;
  width: 100%;
  min-height: 64px;
  align-items: center;
  justify-content: space-around;
  border-top: 1px solid var(--border);
  background: color-mix(in srgb, var(--card) 94%, transparent);
  backdrop-filter: blur(8px);
  padding: 0.25rem 0.375rem;
  color: var(--card-foreground);
}
[data-mobile-nav-btn] {
  display: flex;
  min-height: 48px;
  min-width: 0;
  flex: 1 1 0%;
  cursor: pointer;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.125rem;
  border: none;
  background: transparent;
  border-radius: var(--ds-radius, var(--radius, 0.5rem));
  padding: 0.25rem;
  font-size: 11px;
  line-height: 1.2;
  color: var(--muted-foreground);
  transition: background-color 150ms ease, color 150ms ease;
}
[data-mobile-nav-btn]:hover {
  background: var(--accent);
  color: var(--accent-foreground);
}
[data-mobile-nav-btn][data-active="1"] {
  font-weight: 600;
  color: var(--primary);
}
[data-mobile-sheet-backdrop] {
  position: fixed;
  inset: 0;
  z-index: 50;
  display: flex;
  align-items: flex-end;
  justify-content: center;
  background: rgb(0 0 0 / 0.45);
  backdrop-filter: blur(1px);
}
[data-mobile-sheet] {
  width: 100%;
  max-width: 28rem;
  border-top-left-radius: calc(var(--ds-radius, var(--radius, 0.5rem)) * 1.5);
  border-top-right-radius: calc(var(--ds-radius, var(--radius, 0.5rem)) * 1.5);
  border-top: 1px solid var(--border);
  background: var(--card);
  padding: 1rem;
  color: var(--card-foreground);
  box-shadow: 0 -10px 25px -5px rgb(0 0 0 / 0.2);
}
[data-mobile-sheet-header] {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 0.75rem;
  font-size: 0.875rem;
  font-weight: 600;
  color: var(--foreground);
}
[data-mobile-sheet-close] {
  display: inline-flex;
  width: 36px;
  height: 36px;
  cursor: pointer;
  align-items: center;
  justify-content: center;
  border: none;
  background: transparent;
  border-radius: var(--ds-radius, var(--radius, 0.375rem));
  color: var(--muted-foreground);
}
[data-mobile-sheet-close]:hover {
  background: var(--accent);
  color: var(--accent-foreground);
}
[data-mobile-sheet-list] {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}
[data-mobile-sheet-item] {
  display: flex;
  min-height: 48px;
  width: 100%;
  cursor: pointer;
  align-items: center;
  gap: 0.75rem;
  border: none;
  background: transparent;
  border-radius: var(--ds-radius, var(--radius, 0.5rem));
  padding: 0.5rem 0.75rem;
  text-align: left;
  font-size: 0.875rem;
  color: var(--foreground);
  transition: background-color 150ms ease, color 150ms ease;
}
[data-mobile-sheet-item]:hover,
[data-mobile-sheet-item][data-active="1"] {
  background: var(--accent);
  color: var(--accent-foreground);
}
[data-mobile-sheet-item][data-active="1"] {
  font-weight: 600;
}
[data-canvas="mobile"] [data-app-shell] {
  position: relative !important;
  flex-direction: column !important;
  padding-bottom: 64px !important;
}
[data-canvas="mobile"] [data-app-shell] > [data-sidebar],
[data-canvas="mobile"] [data-app-shell] [data-sidebar-toggle] {
  display: none !important;
}
[data-canvas="mobile"] [data-mobile-bottom-bar] {
  display: flex !important;
  position: fixed !important;
  bottom: 0 !important;
  left: 0 !important;
  right: 0 !important;
  z-index: 40 !important;
}
@media (max-width: 767px) {
  [data-app-shell] {
    flex-direction: column !important;
    padding-bottom: 64px !important;
  }
  [data-app-shell] > [data-sidebar],
  [data-app-shell] [data-sidebar-toggle] {
    display: none !important;
  }
  [data-mobile-bottom-bar] {
    display: flex !important;
    position: fixed !important;
    bottom: 0 !important;
    left: 0 !important;
    right: 0 !important;
    z-index: 40 !important;
  }
}
`;

export function sidebarDataAttrs(props: Record<string, string>): Record<string, string> {
  return {
    "data-sidebar": "1",
    "data-sidebar-style": props.sidebarStyle || "classic",
  };
}

export function toggleSidebarFromButton(buttonEl: Element): void {
  const sidebar = buttonEl.closest("[data-app-shell]")?.querySelector("[data-sidebar]");
  if (!sidebar) return;
  const style = sidebar.getAttribute("data-sidebar-style") || "classic";
  if (style === "icon-rail") {
    const isHidden = sidebar.getAttribute("data-sidebar-hidden") === "1";
    if (isHidden) sidebar.removeAttribute("data-sidebar-hidden");
    else sidebar.setAttribute("data-sidebar-hidden", "1");
    buttonEl.setAttribute("aria-expanded", String(isHidden));
    return;
  }
  const isCollapsed = sidebar.getAttribute("data-sidebar-collapsed") === "1";
  if (isCollapsed) sidebar.removeAttribute("data-sidebar-collapsed");
  else sidebar.setAttribute("data-sidebar-collapsed", "1");
  buttonEl.setAttribute("aria-expanded", String(isCollapsed));
}

export function activateSidebarNavButton(buttonEl: HTMLElement, label?: string): void {
  const shell = buttonEl.closest("[data-app-shell]") ?? buttonEl.closest("[data-sidebar]");
  const navButtons = shell?.querySelectorAll("[data-nav-item]") ?? [];
  for (const btn of navButtons) {
    const active = btn === buttonEl;
    if (active) btn.setAttribute("data-active", "1");
    else btn.removeAttribute("data-active");
    btn.classList.toggle("bg-accent", active);
    btn.classList.toggle("font-medium", active);
    btn.classList.toggle("text-accent-foreground", active);
    btn.classList.toggle("text-muted-foreground", !active);
  }
  const titleEl = shell?.querySelector("[data-page-title]");
  if (titleEl && label) titleEl.textContent = label;
}

export interface SidebarNavWidgetLike {
  id: string;
  name: string;
  type: string;
  props: Readonly<Record<string, string>>;
  classes?: string;
  children: readonly SidebarNavWidgetLike[];
}

export interface CollectedMobileNavItem {
  id: string;
  label: string;
  icon?: string;
  active: boolean;
  onSelect: () => void;
}

/** Collects nav items from a shell widget tree's sidebar (`shellRole === "sidebar"`). */
export function collectSidebarNavWidgets(
  shellWidget: SidebarNavWidgetLike,
  onSelectWidget: (navWidget: SidebarNavWidgetLike, label: string) => void,
): CollectedMobileNavItem[] {
  let sidebar: SidebarNavWidgetLike | undefined;
  const findSidebar = (node: SidebarNavWidgetLike) => {
    if (sidebar) return;
    if (node.props.shellRole === "sidebar") {
      sidebar = node;
      return;
    }
    for (const c of node.children) findSidebar(c);
  };
  findSidebar(shellWidget);
  if (!sidebar) return [];

  const out: CollectedMobileNavItem[] = [];
  const walk = (node: SidebarNavWidgetLike) => {
    if (node.props.shellRole === "brand" || node.props.shellRole === "user-menu") return;
    const isNav =
      node.props.navItem === "true" ||
      ((node.type === "button" || node.type === "link") &&
        node.props.sidebarToggle !== "true" &&
        node.props.themeToggle !== "true");
    if (isNav) {
      const label = (node.props.label ?? "").trim().replace(/^["']|["']$/g, "") || node.name;
      const icon = (node.props.icon ?? "").trim().replace(/^["']|["']$/g, "") || undefined;
      const active =
        node.props.variant === "secondary" ||
        (node.classes ?? "").split(/\s+/).includes("bg-accent");
      out.push({ id: node.id, label, icon, active, onSelect: () => onSelectWidget(node, label) });
      return;
    }
    for (const c of node.children) walk(c);
  };
  walk(sidebar);
  return out;
}
