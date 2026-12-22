// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { StudioUserMenuView } from "@/features/studio/editors/ui/shadcn/user-profile-block";
import type { Project } from "@/domain/project";

const stubProject = {
  id: "proj-1",
  name: "Test",
  elements: [],
} as unknown as Project;

const emptyScope = new Map<string, unknown>();

describe("StudioUserMenuView", () => {
  afterEach(cleanup);

  it.each(["compact-card", "avatar-pill", "profile-card", "minimal-inline"] as const)(
    "opens, closes on re-click, and closes on outside pointerdown for %s",
    (profileStyle) => {
      const onLogout = vi.fn();
      render(
        <StudioUserMenuView
          props={{ profileStyle, name: "Alex Doe", email: "alex@company.com", role: "Admin" }}
          className=""
          domEditProps={{}}
          project={stubProject}
          scope={emptyScope}
          isEdit={false}
          portalContainer={document.body}
          onLogout={onLogout}
        />,
      );

      const trigger = screen.getByRole("button");
      expect(screen.queryByRole("menu")).toBeNull();

      // Open
      fireEvent.click(trigger);
      const menu = screen.getByRole("menu");
      expect(menu.style.position).toBe("fixed");
      expect(trigger.getAttribute("aria-expanded")).toBe("true");

      // Close by clicking trigger again
      fireEvent.click(trigger);
      expect(screen.queryByRole("menu")).toBeNull();
      expect(trigger.getAttribute("aria-expanded")).toBe("false");

      // Re-open and close on outside pointerdown
      fireEvent.click(trigger);
      expect(screen.getByRole("menu")).toBeTruthy();
      fireEvent.pointerDown(document.body);
      expect(screen.queryByRole("menu")).toBeNull();
    },
  );
});
