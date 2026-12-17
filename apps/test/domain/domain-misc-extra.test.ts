import { describe, expect, it, vi } from "vitest";
import { fontStylesheetsOf, prototypeStylesOf } from "@/domain/frontend-screens";
import { forbidsBody, needsLocation, readValidationErrors, statusesIn, supportsValidationErrors, validPointer, validValidationErrors } from "@/domain/http-status";
import { createId, uniqueName } from "@/domain/ids";
import { isProjectKindAvailable, kindLabel, projectColor, techLabel } from "@/domain/project";
import { parseProject, parseProjects, projectFailureMessage } from "@/domain/projects-api";
import { structureJson } from "@/domain/structure-json";
import type { StructureElement } from "@/domain/model";

describe("frontend-screens, ids, project, projects-api, http-status, structure-json", () => {
  it("fontStylesheetsOf & prototypeStylesOf extract and deduplicate styles", () => {
    const html = `
      <link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter&amp;display=swap">
      <style>@import url("x"); .a { color: red; }</style>
      <style>   </style>
      <style>.a { color: red; }</style>
      <style>.b { color: blue; }</style>
    `;
    expect(fontStylesheetsOf(html)).toEqual(["https://fonts.googleapis.com/css2?family=Inter&display=swap"]);
    expect(prototypeStylesOf(html)).toBe(".a { color: red; }\n.b { color: blue; }");
  });

  it("createId (with and without randomUUID) & uniqueName", () => {
    expect(createId()).toMatch(/^[0-9a-f-]{36}$/);
    const origCrypto = globalThis.crypto;
    vi.stubGlobal("crypto", { getRandomValues: origCrypto.getRandomValues.bind(origCrypto) });
    expect(createId()).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    vi.unstubAllGlobals();
    expect(uniqueName("Item", ["item1", "item2"])).toBe("Item3");
  });

  it("project helpers handle all kinds, colors, and tech labels", () => {
    expect(isProjectKindAvailable("frontend")).toBe(true);
    expect(isProjectKindAvailable("fullstack")).toBe(false);
    expect(projectColor("unknown")).toBe("#d97706");
    expect(kindLabel("design")).toBe("design");
    expect(techLabel({ kind: "design", stackId: "react" })).toBe("Tailwind");
    expect(techLabel({ kind: "database", stackId: "postgres" })).toBe("PostgreSQL");
    expect(techLabel({ kind: "backend", stackId: "nodejs", frameworkId: "express" })).toContain("Node");
  });

  it("projects-api parsers and failure messages cover all branches", () => {
    expect(parseProject(null)).toBeNull();
    expect(parseProject({ id: "1" })).toBeNull();
    expect(
      parseProject({ id: "1", name: "A", kind: "frontend", stackId: "react", colorId: "amber", updatedAt: 1, elements: [] })?.description,
    ).toBe("");
    expect(parseProjects("not-array")).toEqual([]);
    expect(parseProjects([{ id: "bad" }])).toEqual([]);

    for (const [status, code] of [
      [401, undefined],
      [429, undefined],
      [404, "not_found"],
      [405, undefined],
      [409, undefined],
      [400, "unsupported_stack"],
      [400, undefined],
      [413, undefined],
      [403, undefined],
      [503, undefined],
      [500, undefined],
    ] as const) {
      expect(projectFailureMessage(status, code)).toBeTruthy();
    }
  });

  it("http-status helpers cover pointer decoding, malformed JSON, and validation", () => {
    expect(statusesIn(200, 201)).toHaveLength(2);
    expect(needsLocation(302)).toBe(true);
    expect(forbidsBody(204)).toBe(true);
    expect(supportsValidationErrors(422)).toBe(true);
    expect(validPointer("no-hash")).toBe(false);
    expect(validPointer("#%E0%A4%A")).toBe(false);
    expect(validPointer("#/a~2")).toBe(false);
    expect(validPointer("#/a~1b")).toBe(true);
    expect(readValidationErrors(undefined)).toEqual([]);
    expect(readValidationErrors("{bad")).toBeNull();
    expect(readValidationErrors("[1]")).toBeNull();
    expect(readValidationErrors('[{"pointer":"#/x","detail":"bad"}]')).toEqual([{ pointer: "#/x", detail: "bad" }]);
    expect(validValidationErrors([{ pointer: "#/x", detail: "ok" }])).toBe(true);
  });

  it("structureJson handles record, environment, list, recursive structure, and primitive types", () => {
    const struct: StructureElement = {
      id: "s1",
      kind: "structure",
      layer: "logic",
      name: "Order",
      attributes: [
        { id: "1", name: "title", dataType: "text" },
        { id: "2", name: "user", dataType: "record", refEntityId: "e1" },
        { id: "3", name: "missingRec", dataType: "record", refEntityId: "missing" },
        { id: "4", name: "env", dataType: "environment", refEnvironmentId: "env1" },
        { id: "5", name: "missingEnv", dataType: "environment", refEnvironmentId: "missing" },
        { id: "6", name: "self", dataType: "structure", refStructureId: "s1" },
        { id: "7", name: "tags", dataType: "list", item: { dataType: "text" } },
        { id: "8", name: "emptyList", dataType: "list" },
        { id: "9", name: "unknown", dataType: "custom" as never },
      ],
    };
    const out = JSON.parse(
      structureJson(struct, {
        structures: [struct],
        entities: [{ id: "e1", kind: "entity", name: "User", deleteMode: "hard", attributes: [{ id: "a", name: "id", dataType: "integer" }] } as never],
        environments: [{ id: "env1", name: "API_URL" }],
      }),
    );
    expect(out).toMatchObject({
      title: "text",
      user: { id: 0 },
      missingRec: {},
      env: "<API_URL>",
      missingEnv: "<Environment>",
      self: {},
      tags: ["text"],
      emptyList: [],
      unknown: null,
    });
  });
});
