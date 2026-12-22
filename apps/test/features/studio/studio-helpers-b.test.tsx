// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useAltBypassSnap, useCtrlModifier } from "@/features/studio/editors/use-alt-bypass-snap";
import { useRowReorder } from "@/features/studio/editors/use-row-reorder";

function ModifierProbe() {
  const alt = useAltBypassSnap();
  const ctrl = useCtrlModifier();
  return <span data-testid="mods">{`${alt}:${ctrl}`}</span>;
}

function ReorderProbe({ onMove }: { onMove: (id: string, toIndex: number) => void }) {
  const { rowProps, handleProps } = useRowReorder(onMove);
  return (
    <table>
      <tbody>
        <tr {...rowProps("r1", 0)}>
          <td>
            <button {...handleProps("r1", 0, "Row 1")}>Drag 1</button>
          </td>
        </tr>
        <tr {...rowProps("r2", 1)}>
          <td>
            <button {...handleProps("r2", 1, "Row 2")}>Drag 2</button>
          </td>
        </tr>
      </tbody>
    </table>
  );
}

describe("studio editor hooks", () => {
  afterEach(cleanup);

  it("tracks Alt and Ctrl/Meta keys and resets on blur", () => {
    render(<ModifierProbe />);
    expect(screen.getByTestId("mods").textContent).toBe("false:false");
    fireEvent.keyDown(window, { key: "Alt" });
    fireEvent.keyDown(window, { key: "Control" });
    expect(screen.getByTestId("mods").textContent).toBe("true:true");
    fireEvent.keyUp(window, { key: "Alt" });
    fireEvent.keyUp(window, { key: "Meta" });
    expect(screen.getByTestId("mods").textContent).toBe("false:false");
    fireEvent.keyDown(window, { key: "Alt" });
    fireEvent(window, new Event("blur"));
    expect(screen.getByTestId("mods").textContent).toBe("false:false");
  });

  it("reorders rows via keyboard arrows and drag/drop", () => {
    const onMove = vi.fn();
    render(<ReorderProbe onMove={onMove} />);
    const btn1 = screen.getByRole("button", { name: "Move Row 1" });
    fireEvent.keyDown(btn1, { key: "ArrowDown" });
    fireEvent.keyDown(btn1, { key: "ArrowUp" });
    fireEvent.keyDown(btn1, { key: "Enter" });
    expect(onMove).toHaveBeenCalledWith("r1", 1);
    expect(onMove).toHaveBeenCalledWith("r1", -1);

    const dataTransfer = { effectAllowed: "", setDragImage: vi.fn() };
    fireEvent.dragStart(btn1, { dataTransfer });
    const row2 = screen.getByRole("button", { name: "Move Row 2" }).closest("tr")!;
    fireEvent.dragOver(row2);
    fireEvent.drop(row2);
    expect(onMove).toHaveBeenCalledWith("r1", 1);
    fireEvent.dragEnd(btn1);
  });
});
