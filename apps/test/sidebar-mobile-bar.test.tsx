// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MobileBottomBar, type MobileNavItem } from "@/features/studio/editors/ui/shadcn/mobile-bottom-bar";
import { collectSidebarNavWidgets, toggleSidebarFromButton } from "@/features/studio/editors/ui/shadcn/sidebar-variant";
import { addPatternAt } from "@/domain/shadcn-patterns";
import type { ScreenElement, Widget } from "@/domain/model";

afterEach(() => cleanup());

function makeItems(count: number, onSelect = vi.fn()): MobileNavItem[] {
  return Array.from({ length: count }, (_, i) => ({
    id: `nav-${i + 1}`,
    label: `Page ${i + 1}`,
    icon: "home",
    active: i === 0,
    onSelect: () => onSelect(`nav-${i + 1}`),
  }));
}

describe("Sidebar desktop toggle & mobile bottom bar", () => {
  it("toggles data-sidebar-collapsed on classic/floating/profile-brand and data-sidebar-hidden on icon-rail", () => {
    const shell = document.createElement("div");
    shell.setAttribute("data-app-shell", "1");
    const sidebar = document.createElement("div");
    sidebar.setAttribute("data-sidebar", "1");
    sidebar.setAttribute("data-sidebar-style", "classic");
    const btn = document.createElement("button");
    btn.setAttribute("data-sidebar-toggle", "1");
    shell.append(sidebar, btn);
    document.body.appendChild(shell);

    toggleSidebarFromButton(btn);
    expect(sidebar.getAttribute("data-sidebar-collapsed")).toBe("1");
    expect(btn.getAttribute("aria-expanded")).toBe("false");

    toggleSidebarFromButton(btn);
    expect(sidebar.getAttribute("data-sidebar-collapsed")).toBeNull();
    expect(btn.getAttribute("aria-expanded")).toBe("true");

    sidebar.setAttribute("data-sidebar-style", "icon-rail");
    toggleSidebarFromButton(btn);
    expect(sidebar.getAttribute("data-sidebar-hidden")).toBe("1");
    expect(btn.getAttribute("aria-expanded")).toBe("false");

    toggleSidebarFromButton(btn);
    expect(sidebar.getAttribute("data-sidebar-hidden")).toBeNull();
    expect(btn.getAttribute("aria-expanded")).toBe("true");
    shell.remove();
  });

  it("renders up to 5 items directly in MobileBottomBar without Menu overflow", () => {
    const { rerender } = render(
      <MobileBottomBar items={makeItems(4)} renderIcon={() => <span />} />,
    );
    expect(screen.getByText("Page 4")).toBeTruthy();
    expect(screen.queryByText("Menu")).toBeNull();

    rerender(<MobileBottomBar items={makeItems(5)} renderIcon={() => <span />} />);
    expect(screen.getByText("Page 5")).toBeTruthy();
    expect(screen.queryByText("Menu")).toBeNull();
  });

  it("switches to 4 items + Menu overflow sheet when > 5 items", () => {
    const onSelect = vi.fn();
    render(<MobileBottomBar items={makeItems(7, onSelect)} renderIcon={() => <span />} />);

    expect(screen.getByText("Page 1")).toBeTruthy();
    expect(screen.getByText("Page 4")).toBeTruthy();
    expect(screen.queryByText("Page 5")).toBeNull();

    const menuBtn = screen.getByRole("button", { name: "Menu" });
    expect(menuBtn).toBeTruthy();

    fireEvent.click(menuBtn);
    expect(screen.getByRole("dialog", { name: "More navigation" })).toBeTruthy();
    expect(screen.getByText("Page 5")).toBeTruthy();
    expect(screen.getByText("Page 6")).toBeTruthy();
    expect(screen.getByText("Page 7")).toBeTruthy();

    fireEvent.click(screen.getByText("Page 6"));
    expect(onSelect).toHaveBeenCalledWith("nav-6");
    expect(screen.queryByRole("dialog", { name: "More navigation" })).toBeNull();
  });

  it("toggles sidebar even when elements live inside an isolated iframe document", () => {
    const iframe = document.createElement("iframe");
    document.body.appendChild(iframe);
    const idoc = iframe.contentDocument!;
    const shell = idoc.createElement("div");
    shell.setAttribute("data-app-shell", "1");
    const sidebar = idoc.createElement("div");
    sidebar.setAttribute("data-sidebar", "1");
    sidebar.setAttribute("data-sidebar-style", "classic");
    const btn = idoc.createElement("button");
    btn.setAttribute("data-sidebar-toggle", "1");
    shell.append(sidebar, btn);
    idoc.body.appendChild(shell);

    expect(sidebar instanceof HTMLElement).toBe(false);
    toggleSidebarFromButton(btn);
    expect(sidebar.getAttribute("data-sidebar-collapsed")).toBe("1");
    toggleSidebarFromButton(btn);
    expect(sidebar.getAttribute("data-sidebar-collapsed")).toBeNull();
    iframe.remove();
  });

  it("collects 10 navlinks (including plain links/buttons) from DashboardPage sidebar and collapses >5 into Menu", () => {
    const scr: ScreenElement = {
      id: "scr-home",
      kind: "screen",
      name: "Dashboard",
      route: "/",
      access: "anyone",
      inputs: [],
      locals: [],
      outputs: [],
      handlers: {},
      widgets: [],
    };
    const { widget: shell } = addPatternAt(scr, "dashboard-page", null, 0, [{ id: scr.id, name: scr.name }]);
    expect(shell).toBeTruthy();

    // DashboardPage starts with 4 nav items (Overview, Analytics, Customers, Settings).
    // Add 6 more nav items (mix of button with navItem & plain link) into SidebarNav => 10 total.
    const sidebar = shell!.children.find((c) => c.props.shellRole === "sidebar")!;
    const sidebarNav = sidebar.children.find((c) => c.name.startsWith("SidebarNav"))!;
    const extraNavs: Widget[] = [
      { id: "nav-5", name: "NavOrders", type: "button", props: { label: '"Orders"', icon: '"shopping-bag"', navItem: "true" }, children: [] },
      { id: "nav-6", name: "NavProducts", type: "link", props: { label: '"Products"', icon: '"package"', href: "#products" }, children: [] },
      { id: "nav-7", name: "NavInvoices", type: "link", props: { label: '"Invoices"', icon: '"file-text"', href: "#invoices" }, children: [] },
      { id: "nav-8", name: "NavReports", type: "button", props: { label: '"Reports"', icon: '"pie-chart"' }, children: [] },
      { id: "nav-9", name: "NavTeam", type: "link", props: { label: '"Team"', icon: '"users"', href: "#team" }, children: [] },
      { id: "nav-10", name: "NavBilling", type: "link", props: { label: '"Billing"', icon: '"credit-card"', href: "#billing" }, children: [] },
    ];
    sidebarNav.children.push(...extraNavs);

    const onSelect = vi.fn();
    const items = collectSidebarNavWidgets(shell!, (_nw, lbl) => onSelect(lbl));
    expect(items).toHaveLength(10);

    render(<MobileBottomBar items={items} renderIcon={() => <span />} />);

    // Bar shows first 4 + Menu button (5 buttons total), hiding items 5..10
    const barButtons = screen.getByRole("navigation", { name: "Mobile navigation" }).querySelectorAll("button");
    expect(barButtons).toHaveLength(5);
    expect(screen.getByText("Overview")).toBeTruthy();
    expect(screen.getByText("Analytics")).toBeTruthy();
    expect(screen.getByText("Customers")).toBeTruthy();
    expect(screen.getByText("Settings")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Menu" })).toBeTruthy();
    expect(screen.queryByText("Orders")).toBeNull();
    expect(screen.queryByText("Billing")).toBeNull();

    // Open Menu -> shows remaining 6 items (Orders .. Billing)
    fireEvent.click(screen.getByRole("button", { name: "Menu" }));
    expect(screen.getByRole("dialog", { name: "More navigation" })).toBeTruthy();
    for (const lbl of ["Orders", "Products", "Invoices", "Reports", "Team", "Billing"]) {
      expect(screen.getByText(lbl)).toBeTruthy();
    }

    // Select Reports (#8) -> calls handler, closes sheet, marks Menu button active
    fireEvent.click(screen.getByText("Reports"));
    expect(onSelect).toHaveBeenCalledWith("Reports");
    expect(screen.queryByRole("dialog", { name: "More navigation" })).toBeNull();
    expect(screen.getByRole("button", { name: "Menu" }).getAttribute("data-active")).toBe("1");
  });
});
