// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { IdeFileExplorer } from "../../src/features/ide/IdeFileExplorer";

afterEach(cleanup);

describe("IdeFileExplorer folder suggestions", () => {
  const entries = [
    { path: "src/app.ts", size: 20, sha256: "a" },
    { path: "src/utils/math.ts", size: 15, sha256: "b" },
    { path: "README.md", size: 10, sha256: "c" },
  ];

  it("suggests matching folders while typing and prefills dir/ on Tab or click", async () => {
    const onCreateFile = vi.fn(async () => ({ ok: true }));
    render(
      <IdeFileExplorer
        entries={entries}
        activePath={null}
        readOnly={false}
        onSelectFile={() => {}}
        onCreateFile={onCreateFile}
        onRenameFile={async () => ({ ok: true })}
        onDeleteFile={async () => ({ ok: true })}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "New file" }));
    const input = await screen.findByPlaceholderText("src/index.ts");

    fireEvent.change(input, { target: { value: "s" } });
    expect(screen.getByText("src/")).toBeInTheDocument();

    fireEvent.keyDown(input, { key: "Tab" });
    expect(input).toHaveValue("src/");

    fireEvent.change(input, { target: { value: "src/main.ts" } });
    fireEvent.click(screen.getByRole("button", { name: "Create" }));
    expect(onCreateFile).toHaveBeenCalledWith("src/main.ts");
  });

  it("prefills folder path when clicking folder New file action", async () => {
    render(
      <IdeFileExplorer
        entries={entries}
        activePath={null}
        readOnly={false}
        onSelectFile={() => {}}
        onCreateFile={async () => ({ ok: true })}
        onRenameFile={async () => ({ ok: true })}
        onDeleteFile={async () => ({ ok: true })}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /^New file in src$/ }));
    const input = await screen.findByPlaceholderText("src/index.ts");
    expect(input).toHaveValue("src/");
  });
});
