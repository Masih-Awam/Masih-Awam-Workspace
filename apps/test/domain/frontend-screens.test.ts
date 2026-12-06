import { describe, expect, it } from "vitest";
import { fontStylesheetsOf } from "@/domain/frontend-screens";

describe("fontStylesheetsOf", () => {
  it("lists the Google Fonts a prototype loads and nothing else", () => {
    const html = '<link href="https://fonts.googleapis.com/css2?family=Sora:wght@600&amp;display=swap" rel="stylesheet"><link href="https://evil.example/x.css" rel="stylesheet">';
    expect(fontStylesheetsOf(html)).toEqual(["https://fonts.googleapis.com/css2?family=Sora:wght@600&display=swap"]);
  });
});
