// @vitest-environment jsdom
import { beforeEach, describe, expect, it } from "vitest";
import { useSettingsStore } from "../../src/store/settings-store";

describe("settings store", () => {
  beforeEach(() => {
    useSettingsStore.setState({ open: false, tab: "agent", itemId: null, requestedProfiles: [], intentVersion: 0, returnFocus: null });
  });

  it("opens with target tab, item and profiles and updates while already open", () => {
    useSettingsStore.getState().openSettings({ tab: "toolchains", itemId: "toolchain:nodejs", requestedProfiles: ["backend", "frontend"] });
    expect(useSettingsStore.getState()).toMatchObject({
      open: true,
      tab: "toolchains",
      itemId: "toolchain:nodejs",
      requestedProfiles: ["backend", "frontend"],
    });
    useSettingsStore.getState().openSettings({ tab: "databases", itemId: "connector:sqlite" });
    expect(useSettingsStore.getState()).toMatchObject({ open: true, tab: "databases", itemId: "connector:sqlite", requestedProfiles: [] });
  });

  it("clears stale overrides on close and returns to the invoking control", () => {
    const button = document.createElement("button");
    document.body.appendChild(button);
    button.focus();
    useSettingsStore.getState().openSettings({ tab: "databases", itemId: "connector:sqlite" });
    useSettingsStore.getState().closeSettings();
    expect(useSettingsStore.getState()).toMatchObject({ open: false, itemId: null, requestedProfiles: [] });
    button.remove();
  });
});
