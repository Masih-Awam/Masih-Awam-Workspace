// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { useThemeStore } from "@/store/theme-store";

describe("useThemeStore", () => {
  it("defaults to system and updates mode cleanly", () => {
    expect(useThemeStore.getState().mode).toBe("system");
    useThemeStore.getState().setMode("dark");
    expect(useThemeStore.getState().mode).toBe("dark");
    useThemeStore.getState().setMode("light");
    expect(useThemeStore.getState().mode).toBe("light");
  });
});
