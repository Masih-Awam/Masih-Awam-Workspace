// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ClassCodeEditor } from "@/features/studio/shell/ClassStyleEditor";

describe("ClassCodeEditor", () => {
  afterEach(cleanup);

  it("renders Tailwind classes as read-only without Reset to default", () => {
    const onChange = vi.fn();
    render(
      <ClassCodeEditor
        classes="scroll-m-20 text-2xl font-semibold tracking-tight text-foreground"
        defaultClasses="text-sm"
        onChange={onChange}
      />,
    );

    const textarea = screen.getByLabelText("Tailwind classes") as HTMLTextAreaElement;
    expect(textarea.readOnly).toBe(true);
    expect(textarea.value).toBe("scroll-m-20 text-2xl font-semibold tracking-tight text-foreground");
    expect(screen.queryByRole("button", { name: /Reset to default/i })).toBeNull();
    expect(screen.getByText(/Read-only\. Edit styling via Design Systems\./)).toBeTruthy();

    fireEvent.change(textarea, { target: { value: "bg-red-500" } });
    expect(onChange).not.toHaveBeenCalled();
  });
});
