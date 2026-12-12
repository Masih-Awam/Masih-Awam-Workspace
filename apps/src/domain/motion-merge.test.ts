import { describe, expect, it } from "vitest";
import { mergeCss, mergeMotionScript, scriptParts } from "./motion-merge";

const THREE = "const { THREE } = libs;\nconst host = root.querySelector('#stage');\nif (!host || !THREE) return;\nhost.dataset.ready = '1';";
const GSAP = "const { gsap } = libs;\nif (!gsap) return;\ngsap.from('.card', { opacity: 0 });";

describe("a later screen's motion script", () => {
  it("is the script of the project when the project had none", () => {
    expect(mergeMotionScript(undefined, THREE)).toBe(THREE);
    expect(mergeMotionScript("  ", THREE)).toBe(THREE);
  });

  it("keeps the project's script when the model brings none", () => {
    expect(mergeMotionScript(THREE, undefined)).toBe(THREE);
    expect(mergeMotionScript(THREE, "   ")).toBe(THREE);
    expect(mergeMotionScript(undefined, undefined)).toBeUndefined();
  });

  it("is added to the earlier one instead of replacing it, each part on its own", () => {
    const merged = mergeMotionScript(THREE, GSAP)!;
    expect(scriptParts(merged)).toEqual([THREE, GSAP]);
    // Each part is its own function: both declare names the other uses, and both return early.
    expect(() => new Function("root", "libs", merged)).not.toThrow();
    const run = (libs: Record<string, unknown>, host: unknown) => new Function("root", "libs", merged)({ querySelector: () => host }, libs);
    const host = { dataset: {} as Record<string, string> };
    const calls: string[] = [];
    run({ THREE: {}, gsap: { from: (s: string) => calls.push(s) } }, host);
    expect(host.dataset.ready).toBe("1");
    expect(calls).toEqual([".card"]);
    // The three part returns early with no library; the gsap part still runs.
    const gsapOnly: string[] = [];
    run({ gsap: { from: (s: string) => gsapOnly.push(s) } }, null);
    expect(gsapOnly).toEqual([".card"]);
  });

  it("keeps every earlier part when a third screen is merged, and never adds a part twice", () => {
    const two = mergeMotionScript(THREE, GSAP)!;
    const third = "console.log('third');";
    const three = mergeMotionScript(two, third)!;
    expect(scriptParts(three)).toEqual([THREE, GSAP, third]);
    expect(mergeMotionScript(three, GSAP)).toBe(three);
    expect(mergeMotionScript(three, third)).toBe(three);
  });

  it("stands when the model writes the whole thing again, the old script inside the new one", () => {
    const again = `${THREE}\n${GSAP}`;
    expect(mergeMotionScript(THREE, again)).toBe(again);
  });
});

describe("a later screen's stylesheet", () => {
  it("is added to the earlier one, without repeating what is there", () => {
    expect(mergeCss(undefined, ".a{}")).toBe(".a{}");
    expect(mergeCss(".a{}", undefined)).toBe(".a{}");
    expect(mergeCss(".a{}", ".b{}")).toBe(".a{}\n.b{}");
    expect(mergeCss(".a{}\n.b{}", ".b{}")).toBe(".a{}\n.b{}");
    expect(mergeCss(".a{}", ".a{}\n.b{}")).toBe(".a{}\n.b{}");
  });
});
