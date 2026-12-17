// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

const { mockUseThemeStore, mockUseAuthStore, mockNavigate } = vi.hoisted(() => ({
  mockUseThemeStore: vi.fn(),
  mockUseAuthStore: vi.fn(),
  mockNavigate: vi.fn(),
}));

vi.mock("@/store/theme-store", () => ({
  useThemeStore: (selector: (s: unknown) => unknown) => mockUseThemeStore(selector),
}));

vi.mock("@/store/auth-store", () => ({
  useAuthStore: (selector: (s: unknown) => unknown) => mockUseAuthStore(selector),
}));

vi.mock("react-router-dom", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-router-dom")>();
  return {
    ...actual,
    useNavigate: () => mockNavigate,
  };
});

import { InfoTip } from "@/components/info-tip";
import { SearchableSelect } from "@/components/searchable-select";
import { ThemeToggle } from "@/components/theme-toggle";
import { TooltipProvider } from "@/components/ui/tooltip";
import { UserMenu } from "@/components/user-menu";

describe("InfoTip", () => {
  beforeEach(() => {
    globalThis.ResizeObserver = class {
      observe() {}
      unobserve() {}
      disconnect() {}
    };
  });
  afterEach(cleanup);

  it("toggles tooltip on click", () => {
    render(
      <TooltipProvider>
        <InfoTip label="Help info">Helpful details</InfoTip>
      </TooltipProvider>,
    );
    const btn = screen.getByRole("button", { name: "Help info" });
    fireEvent.click(btn);
    expect(screen.getAllByText("Helpful details").length).toBeGreaterThan(0);
    fireEvent.click(btn);
  });
});

describe("SearchableSelect", () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn();
  });
  afterEach(cleanup);

  it("filters, navigates with keyboard, handles disabled and empty states, and selects", () => {
    const onChange = vi.fn();
    const options = [
      { value: "a", label: "Alpha", group: "Group 1" },
      { value: "b", label: "Beta", group: "Group 1", disabled: true, note: "Unavailable" },
      { value: "c", label: "Gamma", group: "Group 2" },
    ];
    render(<SearchableSelect value="a" options={options} onChange={onChange} label="Item" />);

    const trigger = screen.getByRole("combobox", { name: "Item" });
    expect(trigger.textContent).toContain("Alpha");
    fireEvent.click(trigger);

    const search = screen.getByLabelText("Search Item");
    fireEvent.keyDown(search, { key: "ArrowDown" });
    // Index 1 is disabled, Enter should not call onChange
    fireEvent.keyDown(search, { key: "Enter" });
    expect(onChange).not.toHaveBeenCalled();

    fireEvent.keyDown(search, { key: "ArrowDown" });
    fireEvent.keyDown(search, { key: "ArrowUp" });
    fireEvent.keyDown(search, { key: "ArrowDown" });
    fireEvent.keyDown(search, { key: "Enter" });
    expect(onChange).toHaveBeenCalledWith("c");

    // Reopen and search for no matches, press Enter on empty, press non-nav key, then close via Escape
    fireEvent.click(trigger);
    const search2 = screen.getByLabelText("Search Item");
    fireEvent.change(search2, { target: { value: "zzzz" } });
    expect(screen.getByText("No matches.")).toBeTruthy();
    fireEvent.keyDown(search2, { key: "Enter" });
    fireEvent.keyDown(search2, { key: "a" });

    fireEvent.change(search2, { target: { value: "" } });
    const betaOpt = screen.getByRole("option", { name: "Beta" });
    fireEvent.mouseMove(betaOpt);
    fireEvent.click(betaOpt);
    expect(onChange).toHaveBeenCalledTimes(1);

    const alphaOpt = screen.getByRole("option", { name: "Alpha" });
    fireEvent.click(alphaOpt);
    expect(onChange).toHaveBeenCalledWith("a");

    fireEvent.click(trigger);
    fireEvent.keyDown(screen.getByLabelText("Search Item"), { key: "Escape" });
  });

  it("renders placeholder when value is undefined", () => {
    render(
      <SearchableSelect
        value={undefined}
        options={[{ value: "x", label: "X" }]}
        onChange={vi.fn()}
        label="EmptySelect"
        placeholder="Pick one"
      />,
    );
    expect(screen.getByRole("combobox", { name: "EmptySelect" }).textContent).toContain("Pick one");
  });
});

describe("ThemeToggle & UserMenu", () => {
  afterEach(cleanup);

  it("opens ThemeToggle menu and selects a mode", () => {
    const setMode = vi.fn();
    mockUseThemeStore.mockImplementation((sel: (s: { mode: string; setMode: (m: string) => void }) => unknown) =>
      sel({ mode: "system", setMode }),
    );
    render(<ThemeToggle />);
    const trigger = screen.getByRole("button", { name: "Change theme" });
    fireEvent.keyDown(trigger, { key: "ArrowDown" });
    const darkItem = screen.getByRole("menuitemradio", { name: /Dark/i });
    fireEvent.click(darkItem);
    expect(setMode).toHaveBeenCalledWith("dark");
  });

  it("renders UserMenu with email initial or fallback and triggers actions", () => {
    const logout = vi.fn().mockResolvedValue(undefined);
    mockUseAuthStore.mockImplementation(
      (sel: (s: { user: { email: string } | null; logout: () => Promise<void> }) => unknown) =>
        sel({ user: { email: "faris@example.com" }, logout }),
    );
    const { rerender } = render(
      <MemoryRouter>
        <UserMenu />
      </MemoryRouter>,
    );
    const trigger = screen.getByRole("button", { name: "Account menu" });
    expect(trigger.textContent).toBe("f");
    fireEvent.keyDown(trigger, { key: "ArrowDown" });
    fireEvent.click(screen.getByRole("menuitem", { name: /Library/i }));
    expect(mockNavigate).toHaveBeenCalledWith("/library");

    // Reopen for logout
    fireEvent.keyDown(trigger, { key: "ArrowDown" });
    fireEvent.click(screen.getByRole("menuitem", { name: /Log out/i }));
    expect(logout).toHaveBeenCalled();

    mockUseAuthStore.mockImplementation(
      (sel: (s: { user: { email: string } | null; logout: () => Promise<void> }) => unknown) =>
        sel({ user: null, logout }),
    );
    rerender(
      <MemoryRouter>
        <UserMenu />
      </MemoryRouter>,
    );
    expect(screen.getByRole("button", { name: "Account menu" }).textContent).toBe("?");
  });
});
