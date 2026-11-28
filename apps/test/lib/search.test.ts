import { describe, expect, it } from "vitest";
import { filterOptions } from "../../src/lib/search";

const options = [
  { value: "1", label: "Invoice Identifier", group: "Table references" },
  { value: "2", label: "Customer Identifier", group: "Table references" },
  { value: "3", label: "InvoiceSummary", group: "Structures" },
  { value: "4", label: "Text" },
];

describe("filterOptions", () => {
  it("keeps everything for an empty query", () => {
    expect(filterOptions(options, "")).toHaveLength(4);
    expect(filterOptions(options, "   ")).toHaveLength(4);
  });
  it("ignores case", () => {
    expect(filterOptions(options, "TEXT").map((o) => o.value)).toEqual(["4"]);
  });
  it("needs every word, in any order, so a long list narrows quickly", () => {
    expect(filterOptions(options, "inv ident").map((o) => o.value)).toEqual(["1"]);
    expect(filterOptions(options, "ident inv").map((o) => o.value)).toEqual(["1"]);
  });
  it("also matches the group name", () => {
    expect(filterOptions(options, "structures").map((o) => o.value)).toEqual(["3"]);
  });
  it("returns nothing when nothing matches", () => {
    expect(filterOptions(options, "zzz")).toEqual([]);
  });
});
