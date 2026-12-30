// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { buildDesignTokens } from "@/domain/design-system";
import type { DesignTokensElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { applyThemePreset } from "@/domain/theme-presets";
import { DesignTokensEditor } from "@/features/studio/editors/DesignTokensEditor";

const updateElementMock = vi.fn();

vi.mock("@/shared/state/projects-store", () => ({
  useProjectsStore: (selector: (s: { updateElement: typeof updateElementMock; projects: Project[] }) => unknown) =>
    selector({ updateElement: updateElementMock, projects: [] }),
}));

vi.mock("@/features/studio/editors/EditableTitle", () => ({
  EditableTitle: ({ name }: { name: string }) => <h1>{name}</h1>,
}));

afterEach(() => {
  cleanup();
  updateElementMock.mockReset();
});

function makeProject(tokens: DesignTokensElement): Project {
  return {
    id: "proj-1",
    name: "Test App",
    description: "",
    colorId: "amber",
    kind: "frontend",
    stackId: "react",
    updatedAt: 1700000000000,
    elements: [tokens],
  };
}

describe("DesignTokensEditor (Style + 4-knob theme)", () => {
  it("renders Style, Primary, Neutral, Font, Radius, Light/Dark mode, and Reset theme", () => {
    const tokens = applyThemePreset(buildDesignTokens("tok-1", "Tokens"), {
      style: "fluent",
      primary: "emerald",
      neutral: "slate",
      font: "inter",
      radius: "0.5rem",
    });

    render(<DesignTokensEditor project={makeProject(tokens)} element={tokens} />);

    expect(screen.getByRole("button", { name: /Style/i })).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Primary\s*Emerald$/i })).toBeTruthy();
    expect(screen.getByRole("button", { name: /Neutral/i })).toBeTruthy();
    expect(screen.getByRole("button", { name: /Font/i })).toBeTruthy();
    expect(screen.getByRole("button", { name: /Radius\s*0\.5rem/i })).toBeTruthy();
    const preview = screen.getByTestId("design-system-preview");
    expect(preview.getAttribute("data-style")).toBe("fluent");
    expect(preview.getAttribute("data-preview-template")).toBe("dashboard");
    expect(preview.querySelector('[data-slot="card"]')).toBeTruthy();
    expect(preview.querySelector('[data-slot="table-wrapper"]')).toBeTruthy();
    expect(preview.querySelector('[data-slot="table"]')).toBeTruthy();
    expect(preview.querySelector('[data-slot="tabs-list"]')).toBeTruthy();
    expect(preview.querySelector('[data-slot="input"]')).toBeTruthy();
    expect(preview.querySelector('[data-slot="progress"]')).toBeTruthy();
    expect(preview.querySelector('[data-slot="checkbox"]')).toBeTruthy();
    expect(preview.querySelector('[data-slot="switch"]')).toBeTruthy();
    expect(preview.querySelector('[data-slot="kbd"]')).toBeTruthy();
    expect(preview.querySelector("img")?.getAttribute("alt")).toBeTruthy();
    const previewStyleCss = preview.querySelector("style")?.textContent ?? "";
    expect(previewStyleCss).toContain('[data-style="fluent"]');
    expect(previewStyleCss).toContain('[data-testid="design-system-preview"] [data-slot="card"]');
    expect(previewStyleCss).toContain("backdrop-filter: blur(var(--ds-backdrop-blur));");
    expect(previewStyleCss).toContain("box-shadow: var(--ds-shadow-control);");
    expect(previewStyleCss).toContain("padding-block: calc(0.5rem * var(--ds-density));");

    // Interactive bar chart updates active month readout
    const octBar = screen.getByRole("button", { name: /^Oct /i });
    fireEvent.click(octBar);
    expect(octBar.getAttribute("aria-pressed")).toBe("true");

    // Interactive dashboard controls respond to clicks and typing
    const settingsTab = screen.getByRole("tab", { name: "settings" });
    fireEvent.click(settingsTab);
    expect(settingsTab.getAttribute("data-state")).toBe("active");

    const searchInput = screen.getByLabelText("Search preview") as HTMLInputElement;
    fireEvent.change(searchInput, { target: { value: "INV-2041" } });
    expect(searchInput.value).toBe("INV-2041");

    const switchBtn = screen.getByRole("switch");
    expect(switchBtn.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(switchBtn);
    expect(switchBtn.getAttribute("aria-checked")).toBe("false");

    // Switching template to Landing renders navbar, ghost links, and hero artwork
    fireEvent.click(screen.getByRole("button", { name: "Landing" }));
    expect(preview.getAttribute("data-preview-template")).toBe("landing");
    expect(preview.querySelector('[data-slot="nav"]')).toBeTruthy();
    expect(preview.querySelector("img")?.getAttribute("alt")).toBeTruthy();
    expect(preview.querySelectorAll('[data-slot="button"][data-variant="ghost"]').length).toBe(3);

    // Switching template to Components renders popover, select-trigger, and tabs-content
    fireEvent.click(screen.getByRole("button", { name: "Components" }));
    expect(preview.getAttribute("data-preview-template")).toBe("components");
    expect(preview.querySelector('[data-slot="popover"]')).toBeTruthy();
    expect(preview.querySelector('[data-slot="select-trigger"]')).toBeTruthy();
    expect(preview.querySelector('[data-slot="tabs-content"]')).toBeTruthy();

    // Toggling dark preview mode updates preview container
    fireEvent.click(screen.getByRole("button", { name: "Dark mode" }));
    expect(screen.getByTestId("design-system-preview").getAttribute("data-preview-mode")).toBe("dark");

    // Reset theme is enabled for non-default theme and resets to DEFAULT_THEME_PRESET
    const resetBtn = screen.getByRole("button", { name: "Reset theme" }) as HTMLButtonElement;
    expect(resetBtn.disabled).toBe(false);
    fireEvent.click(resetBtn);
    expect(updateElementMock).toHaveBeenCalledTimes(1);
  });

  it("displays custom primary hex label instead of falling back to Black", () => {
    const tokens = buildDesignTokens("tok-custom", "Tokens");
    tokens.stylePreset = "linear";
    tokens.colors = { ...tokens.colors, primary: "#0F766E" };

    render(<DesignTokensEditor project={makeProject(tokens)} element={tokens} />);

    expect(screen.getByRole("button", { name: /^Primary\s*#0F766E$/i })).toBeTruthy();
    expect(screen.getByText(/Linear · #0F766E/i)).toBeTruthy();
  });
});
