import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { readProtoVar, writeProtoVar } from "@/features/studio/editors/ui/proto-storage";

function createMemoryStorage(): Storage {
  const map = new Map<string, string>();
  return {
    get length() {
      return map.size;
    },
    clear: () => map.clear(),
    getItem: (key: string) => map.get(key) ?? null,
    key: (index: number) => [...map.keys()][index] ?? null,
    removeItem: (key: string) => {
      map.delete(key);
    },
    setItem: (key: string, value: string) => {
      map.set(key, value);
    },
  };
}

describe("proto-storage seed-versioned cache", () => {
  const originalWindow = globalThis.window;

  beforeEach(() => {
    const mockWin = {
      localStorage: createMemoryStorage(),
      sessionStorage: createMemoryStorage(),
    };
    Object.defineProperty(globalThis, "window", {
      value: mockWin,
      configurable: true,
      writable: true,
    });
  });

  afterEach(() => {
    if (originalWindow === undefined) {
      Reflect.deleteProperty(globalThis, "window");
    } else {
      Object.defineProperty(globalThis, "window", {
        value: originalWindow,
        configurable: true,
        writable: true,
      });
    }
  });

  it("returns cached value when seed matches and invalidates when seed changes", () => {
    const oldSeed = JSON.stringify([{ Title: "Meridian", Photo: "" }]);
    const newSeed = JSON.stringify([{ Title: "Meridian", Photo: "/api/v1/projects/p1/assets/p1.webp" }]);

    writeProtoVar("p1", "clientVariable", "v1", [{ Title: "Meridian", Photo: "" }], oldSeed);
    expect(readProtoVar("p1", "clientVariable", "v1", oldSeed)).toEqual([{ Title: "Meridian", Photo: "" }]);
    expect(readProtoVar("p1", "clientVariable", "v1", newSeed)).toBeUndefined();
  });

  it("ignores legacy unseeded localStorage entries", () => {
    window.localStorage.setItem("mawam:proto:p1:v1", JSON.stringify([{ Title: "Legacy" }]));
    expect(readProtoVar("p1", "clientVariable", "v1", "[]")).toBeUndefined();
  });
});
