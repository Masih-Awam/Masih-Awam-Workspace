import { describe, expect, it } from "vitest";
import type { ExposedServiceElement, FlowElement, Parameter, ServiceOperation } from "@/domain/model";
import type { Project } from "@/domain/project";
import {
  buildDefaultInputs,
  getNestedValue,
  hasAnyNonEmptyValue,
  isPlainObject,
  isSensitiveFieldName,
  mergeJsonDrafts,
  mergeRememberedInputs,
  needsInputPrompt,
  normalizeInputsForRun,
  resolveAuthMiddlewareAction,
  setNestedValue,
  stripSensitiveValues,
} from "@/domain/run-inputs";

describe("run-inputs extra coverage", () => {
  it("handles plain object checks, emptiness checks, and nested get/set/mergeJsonDrafts", () => {
    expect(isPlainObject({})).toBe(true);
    expect(isPlainObject([])).toBe(false);
    expect(isPlainObject(null)).toBe(false);

    expect(hasAnyNonEmptyValue(" a ")).toBe(true);
    expect(hasAnyNonEmptyValue("  ")).toBe(false);
    expect(hasAnyNonEmptyValue(1)).toBe(true);
    expect(hasAnyNonEmptyValue(0)).toBe(false);
    expect(hasAnyNonEmptyValue(true)).toBe(true);
    expect(hasAnyNonEmptyValue([1])).toBe(true);
    expect(hasAnyNonEmptyValue({ a: "ok" })).toBe(true);
    expect(hasAnyNonEmptyValue(null)).toBe(false);

    expect(setNestedValue({ a: 1 }, [], 2)).toEqual({ a: 1 });
    const nested = setNestedValue({ a: "not-obj" }, ["a", "b"], 42);
    expect(nested).toEqual({ a: { b: 42 } });
    expect(getNestedValue(nested, ["a", "b"])).toBe(42);
    expect(getNestedValue(nested, ["a", "b", "c"])).toBeUndefined();

    const merged = mergeJsonDrafts(
      { x: 1 },
      {
        "other:y": "2",
        "req:a.b": '{"c":3}',
        "req:empty": "   ",
      },
      "req",
    );
    expect(merged).toEqual({ ok: true, values: { x: 1, a: { b: { c: 3 } }, empty: undefined } });

    expect(mergeJsonDrafts({}, { "req:bad": "{oops" }, "req")).toEqual({
      ok: false,
      message: 'Invalid JSON in "bad".',
    });
  });

  it("resolves auth middleware, needsInputPrompt, defaults, normalization, and sensitive stripping", () => {
    const authAction = {
      id: "auth-1",
      kind: "serverAction",
      name: "CheckAuth",
      inputs: [{ id: "p1", name: "token", dataType: "text" }],
      outputs: [],
      locals: [],
      nodes: [],
    };
    const project = {
      id: "p1",
      name: "API",
      kind: "backend",
      stackId: "nodejs",
      colorId: "amber",
      description: "",
      updatedAt: 1,
      elements: [authAction],
    } as unknown as Project;

    const service = { auth: { type: "action", authActionId: "auth-1" } } as unknown as ExposedServiceElement;
    const opProtected = { allowAnonymous: false } as unknown as ServiceOperation;
    const opAnon = { allowAnonymous: true } as unknown as ServiceOperation;

    expect(resolveAuthMiddlewareAction(project)).toBeNull();
    expect(resolveAuthMiddlewareAction(project, { service, operation: opAnon })).toBeNull();
    expect(resolveAuthMiddlewareAction(project, { service, operation: opProtected })?.id).toBe("auth-1");

    const emptyAction = { inputs: [] } as unknown as FlowElement;
    const nonEmptyAction = { inputs: [{ id: "i1", name: "x", dataType: "text" }] } as unknown as FlowElement;
    expect(needsInputPrompt(project, nonEmptyAction)).toBe(true);
    expect(needsInputPrompt(project, emptyAction, { service, operation: opProtected })).toBe(true);
    expect(needsInputPrompt(project, emptyAction, { service, operation: opAnon })).toBe(false);

    const params: Parameter[] = [
      { id: "p1", name: "title", dataType: "text" },
      { id: "p2", name: "count", dataType: "integer" },
    ];
    expect(buildDefaultInputs(params, [])).toEqual({ title: "", count: 0 });
    expect(normalizeInputsForRun(params, { title: "hi", count: "5" }, [])).toEqual({ title: "hi", count: 5 });

    expect(
      mergeRememberedInputs({ a: 1, nested: { x: 1, y: 2 }, keep: "def" }, { nested: { x: 9 }, keep: undefined, stale: 99 }),
    ).toEqual({ a: 1, nested: { x: 9, y: 2 }, keep: "def" });
    expect(mergeRememberedInputs({ a: 1 }, undefined)).toEqual({ a: 1 });

    expect(isSensitiveFieldName("api_key")).toBe(true);
    expect(isSensitiveFieldName("username")).toBe(false);
    expect(stripSensitiveValues([{ password: "123", name: "Alice" }, "plain"])).toEqual([{ name: "Alice" }, "plain"]);
  });
});
