// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { renderShadcnWidget } from "@/features/studio/editors/ui/shadcn/shadcn-renderer";
import { navigateHref } from "@/features/studio/editors/ui/motion-vars";
import { ImagePreviewNode } from "@/features/studio/editors/ui/widget-media-nodes";
import { SHADCN_INTERNAL_CLASSES, type ShadcnRenderParams } from "@/features/studio/editors/ui/shadcn/shadcn-utils";

afterEach(() => cleanup());

function renderWidget(slug: string, props: Record<string, string> = {}, overrides: Partial<ShadcnRenderParams> = {}) {
  const params: ShadcnRenderParams = {
    slug,
    props,
    className: "",
    domEditProps: {},
    mode: "preview",
    portalContainer: null,
    children: null,
    hasChildren: false,
    ...overrides,
  };
  return render(<>{renderShadcnWidget(params)}</>);
}

describe("shadcn P0/P1/P2 component states", () => {
  it("renders button disabled, loading, and icon-sm states", () => {
    const onAction = vi.fn();
    const { rerender } = renderWidget("button", { label: "Save", disabled: "true" }, { onAction });
    const btn = screen.getByRole("button", { name: "Save" }) as HTMLButtonElement;
    expect(btn.disabled).toBe(true);
    fireEvent.click(btn);
    expect(onAction).not.toHaveBeenCalled();

    rerender(
      <>
        {renderShadcnWidget({
          slug: "button",
          props: { label: "Saving", loading: "true", size: "icon-sm" },
          className: "",
          domEditProps: {},
          mode: "preview",
          portalContainer: null,
          children: null,
          hasChildren: false,
          onAction,
        })}
      </>,
    );
    const loadingBtn = screen.getByRole("button", { name: "Saving" }) as HTMLButtonElement;
    expect(loadingBtn.disabled).toBe(true);
    expect(loadingBtn.getAttribute("aria-busy")).toBe("true");
    expect(loadingBtn.className).toContain("size-8");
  });

  it("renders toast/sonner semantic variants and respects dismissible=false", () => {
    renderWidget("sonner", { variant: "success", title: "Saved", dismissible: "false", position: "top-right" });
    const toast = screen.getByRole("status");
    expect(toast.getAttribute("data-variant")).toBe("success");
    expect(toast.getAttribute("data-position")).toBe("top-right");
    expect(screen.queryByRole("button", { name: "Dismiss notification" })).toBeNull();
  });

  it("renders alert and badge semantic variants", () => {
    renderWidget("alert", { variant: "warning", title: "Careful" });
    expect(screen.getByRole("alert").getAttribute("data-variant")).toBe("warning");

    renderWidget("badge", { variant: "info", text: "Beta" });
    expect(screen.getByText("Beta").getAttribute("data-variant")).toBe("info");
  });

  it("renders input and textarea disabled, readOnly, and invalid states", () => {
    renderWidget("input", { placeholder: "Email", disabled: "true", invalid: "true" });
    const input = screen.getByPlaceholderText("Email") as HTMLInputElement;
    expect(input.disabled).toBe(true);
    expect(input.getAttribute("aria-invalid")).toBe("true");

    renderWidget("textarea", { placeholder: "Bio", readOnly: "true", rows: "5", invalid: "true" });
    const textarea = screen.getByPlaceholderText("Bio") as HTMLTextAreaElement;
    expect(textarea.readOnly).toBe(true);
    expect(textarea.rows).toBe(5);
    expect(textarea.getAttribute("aria-invalid")).toBe("true");
  });

  it("renders checkbox indeterminate/disabled and switch sm/disabled", () => {
    renderWidget("checkbox", { label: "Select all", checked: "indeterminate", disabled: "true" });
    const cb = screen.getByRole("checkbox") as HTMLButtonElement;
    expect(cb.getAttribute("data-state")).toBe("indeterminate");
    expect(cb.disabled).toBe(true);

    renderWidget("switch", { label: "Compact", size: "sm", disabled: "true" });
    const sw = screen.getByRole("switch") as HTMLButtonElement;
    expect(sw.disabled).toBe(true);
    expect(sw.className).toContain("h-4");
  });

  it("renders toggle outline/lg and toggle-group multiple", () => {
    const { rerender } = renderWidget("toggle", { label: "Italic", variant: "outline", size: "lg", disabled: "true" });
    const toggle = screen.getByRole("button", { name: "Italic" }) as HTMLButtonElement;
    expect(toggle.disabled).toBe(true);
    expect(toggle.className).toContain("h-10");

    rerender(
      <>
        {renderShadcnWidget({
          slug: "toggle-group",
          props: { type: "multiple", variant: "outline", items: JSON.stringify(["B", "I"]) },
          className: "",
          domEditProps: {},
          mode: "preview",
          portalContainer: null,
          children: null,
          hasChildren: false,
        })}
      </>,
    );
    expect(screen.getByRole("button", { name: "B" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "I" })).toBeTruthy();
  });

  it("renders tabs line variant, progress indeterminate, spinner lg, avatar status, and field errorText", () => {
    renderWidget("tabs", { variant: "line" });
    expect(screen.getByRole("tablist").getAttribute("data-variant")).toBe("line");

    cleanup();
    renderWidget("progress", { indeterminate: "true", variant: "success" });
    expect(screen.getByRole("progressbar").getAttribute("data-indeterminate")).toBe("true");

    cleanup();
    renderWidget("spinner", { size: "lg", text: "" });
    expect(screen.getByRole("status").querySelector("svg")?.getAttribute("class")).toContain("size-6");

    cleanup();
    renderWidget("avatar", { size: "lg", status: "online", fallback: "FM" });
    expect(screen.getByLabelText("Status: online")).toBeTruthy();

    cleanup();
    renderWidget("field", { invalid: "true", errorText: "Required field" });
    expect(screen.getByText("Required field")).toBeTruthy();
  });

  it("renders table compact density, loading skeleton, and empty state", () => {
    const { rerender } = renderWidget("table", { density: "compact", rows: "[]" });
    expect(screen.getByText("No results.")).toBeTruthy();

    rerender(
      <>
        {renderShadcnWidget({
          slug: "table",
          props: { loading: "true" },
          className: "",
          domEditProps: {},
          mode: "preview",
          portalContainer: null,
          children: null,
          hasChildren: false,
        })}
      </>,
    );
    expect(screen.queryByText("INV001")).toBeNull();
  });

  it("renders Round-2 layout, calendar, chart, pagination ellipsis, direction, and input-group states", () => {
    renderWidget("sidebar", { variant: "floating", collapsible: "icon", side: "right" });
    const sidebar = document.querySelector('[data-slot="sidebar"]');
    expect(sidebar?.getAttribute("data-variant")).toBe("floating");
    expect(sidebar?.getAttribute("data-collapsible")).toBe("icon");
    expect(sidebar?.getAttribute("data-side")).toBe("right");

    cleanup();
    renderWidget("item", { variant: "muted", size: "xs" });
    const item = document.querySelector('[data-slot="item"]');
    expect(item?.getAttribute("data-variant")).toBe("muted");
    expect(item?.getAttribute("data-size")).toBe("xs");

    cleanup();
    renderWidget("empty", { variant: "outline", title: "Nothing here" });
    expect(screen.getByText("Nothing here")).toBeTruthy();

    cleanup();
    renderWidget("card", { variant: "muted", size: "sm" });
    const card = document.querySelector('[data-slot="card"]');
    expect(card?.getAttribute("data-size")).toBe("sm");

    cleanup();
    renderWidget("aspect-ratio", { ratio: "4/3" });
    expect(document.querySelector('[data-slot="aspect-ratio"]')?.getAttribute("data-ratio")).toBe("4/3");

    cleanup();
    renderWidget("calendar", { mode: "range", disabled: "true" });
    expect(document.querySelector('[data-mode="range"]')?.getAttribute("data-disabled")).toBe("true");

    cleanup();
    renderWidget("chart", { chartType: "donut", title: "Share" });
    expect(document.querySelector('[data-chart-type="donut"]')).toBeTruthy();

    cleanup();
    renderWidget("pagination", { totalPages: "12", page: "6", size: "sm" });
    expect(document.querySelectorAll('[data-slot="pagination-ellipsis"]').length).toBe(2);

    cleanup();
    renderWidget("direction", { dir: "rtl" });
    expect(document.querySelector('[dir="rtl"]')).toBeTruthy();

    cleanup();
    renderWidget("input-group", { size: "sm", disabled: "true", invalid: "true" });
    const group = document.querySelector('[data-slot="input-group"]');
    expect(group?.getAttribute("data-size")).toBe("sm");
    expect(group?.getAttribute("data-disabled")).toBe("true");
    expect(group?.getAttribute("data-invalid")).toBe("true");
  });

  it("renders Round-3 remaining 12 component states", () => {
    renderWidget("code-block", { language: "tsx", showLineNumbers: "true", text: "const a = 1;\nconst b = 2;" });
    expect(document.querySelector('[data-slot="code-block"]')?.getAttribute("data-language")).toBe("tsx");
    expect(screen.getByRole("button", { name: "Copy code" })).toBeTruthy();

    cleanup();
    renderWidget("label", { text: "Email", required: "true", disabled: "true" });
    expect(screen.getByText("*")).toBeTruthy();

    cleanup();
    renderWidget("scroll-area", { orientation: "vertical" });
    expect(document.querySelector('[data-slot="scroll-area"]')?.getAttribute("data-orientation")).toBe("vertical");

    cleanup();
    renderWidget("breadcrumb", { separator: "slash" });
    expect(screen.getAllByText("/").length).toBeGreaterThan(0);

    cleanup();
    renderWidget("carousel", { loop: "false", showDots: "true" });
    expect((screen.getByRole("button", { name: "Previous slide" }) as HTMLButtonElement).disabled).toBe(true);
    expect(document.querySelector('[data-slot="carousel-dots"]')).toBeTruthy();

    cleanup();
    renderWidget("kbd", { size: "lg", text: "⌘K" });
    expect(screen.getByText("⌘K").getAttribute("data-size")).toBe("lg");

    cleanup();
    renderWidget("form", { disabled: "true" });
    expect(document.querySelector("form")?.getAttribute("data-disabled")).toBe("true");

    cleanup();
    renderWidget("bubble", { variant: "outgoing" });
    expect(document.querySelector('[data-slot="bubble"]')?.getAttribute("data-variant")).toBe("outgoing");

    cleanup();
    renderWidget("marker", { variant: "success", text: "OK" });
    expect(screen.getByText("OK").getAttribute("data-variant")).toBe("success");

    cleanup();
    renderWidget("trace", { status: "error" });
    expect(document.querySelector('[data-slot="trace"]')?.getAttribute("data-status")).toBe("error");

    cleanup();
    renderWidget("attachment", { removable: "true" });
    expect(screen.getByRole("button", { name: "Remove attachment" })).toBeTruthy();

    for (const cls of [
      "bg-success/5",
      "bg-warning/5",
      "bg-destructive/5",
      "bg-primary/5",
      "bg-destructive/15",
      "border-primary/40",
      "ml-auto",
      "bg-muted-foreground/30",
      "opacity-60",
      "cursor-not-allowed",
      "contents",
      "max-w-[80%]",
    ]) {
      expect(SHADCN_INTERNAL_CLASSES).toContain(cls);
    }
  });

  it("exposes semantic data-slot hooks across core form and display primitives", () => {
    const cases: Array<[string, string]> = [
      ["checkbox", '[data-slot="checkbox"]'],
      ["switch", '[data-slot="switch"]'],
      ["select", '[data-slot="select-trigger"]'],
      ["tabs", '[data-slot="tabs-list"]'],
      ["tabs", '[data-slot="tabs-trigger"]'],
      ["badge", '[data-slot="badge"]'],
      ["progress", '[data-slot="progress"]'],
      ["button", '[data-slot="button"]'],
      ["input", '[data-slot="input"]'],
      ["table", '[data-slot="table"]'],
      ["native-select", '[data-slot="select-trigger"]'],
      ["combobox", '[data-slot="select-trigger"]'],
      ["date-picker", '[data-slot="select-trigger"]'],
      ["input-otp", '[data-slot="input"]'],
      ["calendar", '[data-slot="card"]'],
      ["accordion", '[data-slot="card"]'],
      ["alert", '[data-slot="card"]'],
      ["chart", '[data-slot="card"]'],
      ["command", '[data-slot="card"]'],
      ["command", '[data-slot="input"]'],
      ["resizable", '[data-slot="card"]'],
      ["toast", '[data-slot="popover"]'],
      ["menubar", '[data-slot="nav"]'],
      ["toggle", '[data-slot="button"]'],
      ["toggle-group", '[data-slot="button"]'],
      ["button-group", '[data-slot="input-group"]'],
      ["collapsible", '[data-slot="card"]'],
    ];
    for (const [slug, selector] of cases) {
      cleanup();
      renderWidget(slug, {});
      expect(document.querySelector(selector), `${slug} missing ${selector}`).toBeTruthy();
    }
  });

  it("renders interactive Card as a clickable button-card with Enter key support", () => {
    const onAction = vi.fn();
    render(
      <>
        {renderShadcnWidget({
          slug: "card",
          props: { interactive: "true" },
          className: "",
          domEditProps: {},
          mode: "preview",
          portalContainer: null,
          children: <span>Clickable Card</span>,
          hasChildren: true,
          onAction,
        })}
      </>,
    );
    const cardBtn = screen.getByRole("button", { name: "Clickable Card" });
    expect(cardBtn.getAttribute("data-interactive")).toBe("true");
    fireEvent.click(cardBtn);
    fireEvent.keyDown(cardBtn, { key: "Enter" });
    expect(onAction).toHaveBeenCalledTimes(2);
  });

  it("renders button variants with data-variant and secondary classes", () => {
    renderWidget("button", { variant: "secondary", size: "lg", label: "Contact sales" });
    const btn = screen.getByRole("button", { name: "Contact sales" });
    expect(btn.getAttribute("data-variant")).toBe("secondary");
    expect(btn.className).toContain("bg-secondary");
    expect(btn.className).toContain("px-6");
  });

  it("retains buttonVariants primary token when custom classes like rounded-full are passed", () => {
    renderWidget("button", { variant: "default", label: "Get started" }, { className: "rounded-full" });
    const btn = screen.getByRole("button", { name: "Get started" });
    expect(btn.className).toContain("bg-primary");
    expect(btn.className).toContain("rounded-full");
  });

  it("renders lazy-load image skeleton until image load completes", () => {
    render(
      <ImagePreviewNode
        domEditProps={{}}
        assetUrl=""
        srcText="https://example.com/hero.png"
        srcFailed={false}
        safeSrc={true}
        alt="Hero preview"
        className="h-48 w-full rounded-lg"
      />,
    );
    expect(document.querySelector('[data-slot="image-skeleton"]')).toBeTruthy();
    const img = screen.getByRole("img", { name: "Hero preview" });
    expect(img.getAttribute("loading")).toBe("lazy");
    expect(img.className).toContain("opacity-0");
    fireEvent.load(img);
    expect(document.querySelector('[data-slot="image-skeleton"]')).toBeNull();
    expect(img.className).toContain("opacity-100");
  });

  it("navigateHref returns false for placeholder # and true for matching #id target", () => {
    expect(navigateHref(document, "#")).toBe(false);
    expect(navigateHref(document, "#missing-section")).toBe(false);
    const section = document.createElement("section");
    section.id = "audition";
    section.scrollIntoView = vi.fn();
    document.body.appendChild(section);
    expect(navigateHref(document, "#audition")).toBe(true);
    expect(section.scrollIntoView).toHaveBeenCalledWith({ behavior: "smooth" });
    section.remove();
  });
});
