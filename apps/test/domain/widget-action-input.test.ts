import { describe, expect, it } from "vitest";
import { widgetActionInput } from "@/domain/widgets";

describe("widget Client Action input bindings", () => {
  it("writes stable input-id keys and reads existing name-key bindings", () => {
    const input = { id: "parameter-current", name: "Current" };

    expect(widgetActionInput(input, {})).toEqual({ key: "in:parameter-current", value: "" });
    expect(widgetActionInput(input, { "in:Current": "Current" })).toEqual({ key: "in:parameter-current", value: "Current" });
    expect(widgetActionInput(input, { "in:Current": "Legacy", "in:parameter-current": "Current" })).toEqual({
      key: "in:parameter-current",
      value: "Current",
    });
  });
});
