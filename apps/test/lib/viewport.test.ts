import { describe, expect, it } from "vitest";
import { layoutFor } from "../../src/lib/viewport";

describe("layoutFor", () => {
  it("is mobile below 768", () => {
    expect(layoutFor(320)).toBe("mobile");
    expect(layoutFor(767)).toBe("mobile");
  });
  it("is tablet from 768 to 1023", () => {
    expect(layoutFor(768)).toBe("tablet");
    expect(layoutFor(1023)).toBe("tablet");
  });
  it("is desktop from 1024", () => {
    expect(layoutFor(1024)).toBe("desktop");
    expect(layoutFor(1920)).toBe("desktop");
  });
});
