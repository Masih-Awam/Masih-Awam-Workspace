import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import * as editor from "../../src/domain/route-path";
import * as runtime from "../../../backend/internal/codegen/react/runtime/route";
import { locate } from "../../../backend/internal/codegen/react/runtime/locate";
import { compileFrontendModel } from "../../src/domain/frontend-model";
import { buildElement, createProject } from "../../src/domain/factories";
import { runFlow } from "../../src/domain/run";
import type { ClientActionElement, ScreenElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import type { Model } from "../../../backend/internal/codegen/react/runtime/types";
import { validateProject } from "../../src/domain/validate";

const GRAMMAR: [string, string | null][] = [
  ["/", null],
  ["/items", null],
  ["/items/:id", null],
  ["/counts/:sessionId/lines/:lineId", null],
  ["/items/", 'cannot end with "/".'],
  ["/items//x", 'cannot have "//" in it.'],
  ["items", 'needs an address that starts with "/".'],
  ["/items/:id/:id", 'uses the path parameter ":id" twice.'],
  ["/items/:1", 'needs an address that starts with "/" and uses letters, digits, "-" and "_" in each part, with ":name" for a path parameter.'],
  ["/items/a b", 'needs an address that starts with "/" and uses letters, digits, "-" and "_" in each part, with ":name" for a path parameter.'],
];

const MATCH: [string[], string, { route: string; params: Record<string, string> } | null][] = [
  [["/", "/items", "/items/:id"], "/items/42", { route: "/items/:id", params: { id: "42" } }],
  [["/items/:id", "/items/new"], "/items/new", { route: "/items/new", params: {} }],
  [["/items/:id"], "/items/a%20b", { route: "/items/:id", params: { id: "a b" } }],
  [["/items/:id"], "/items/%E0%A4%A", null],
  [["/items/:id"], "/items", null],
  [["/items/:id"], "/items/1/extra", null],
  [["/", "/items"], "/", { route: "/", params: {} }],
  [["/a/:x/c", "/a/b/:y"], "/a/b/c", { route: "/a/b/:y", params: { y: "c" } }],
];

describe.each([
  ["editor", editor],
  ["generated runtime", runtime],
] as const)("route grammar (%s)", (_name, impl) => {
  it.each(GRAMMAR)("grammar %s", (route, problem) => {
    expect(impl.routeGrammarProblem(route)).toBe(problem);
  });
  it.each(MATCH)("match %j %s", (routes, path, expected) => {
    expect(impl.matchRoute(routes, path)).toEqual(expected);
  });
  it("builds and encodes paths, and refuses a missing parameter", () => {
    expect(impl.buildPath("/items/:id", { id: "a b/c" })).toBe("/items/a%20b%2Fc");
    expect(impl.buildPath("/", {})).toBe("/");
    expect(() => impl.buildPath("/items/:id", {})).toThrow(/needs a value for ":id"/);
    expect(() => impl.buildPath("/items/:id", { id: "" })).toThrow(/needs a value/);
  });
  it("reports same-shape addresses as colliding regardless of parameter names or case", () => {
    expect(impl.routesCollide("/items/:id", "/Items/:itemId")).toBe(true);
    expect(impl.routesCollide("/items/:id", "/items/new")).toBe(false);
  });
  it("checks values strictly for every advertised type", () => {
    const bad: [string, string][] = [["date", "2026-02-30"], ["date", "2026-13-01"], ["integer", "2147483648"], ["longInteger", "9007199254740993"], ["time", "25:00"], ["dateTime", "2026-01-01"], ["email", "a@b"], ["phoneNumber", "abc"], ["decimal", "1e5"], ["boolean", "TRUE"], ["binary", "x"], ["text", ""]];
    for (const [type, text] of bad) expect(impl.routeValueProblem(type, text), `${type} ${text}`).not.toBeNull();
    const good: [string, string][] = [["date", "2024-02-29"], ["integer", "-2147483647"], ["longInteger", "9007199254740991"], ["time", "23:59:59"], ["dateTime", "2026-01-01T10:00:00Z"], ["email", "a@b.co"], ["phoneNumber", "+62 812-3456"], ["decimal", "-12.50"], ["currency", "10"], ["identifier", "abc-123"]];
    for (const [type, text] of good) expect(impl.routeValueProblem(type, text), `${type} ${text}`).toBeNull();
  });
  it("checks values against the type of the input", () => {
    expect(impl.routeValueProblem("integer", "12")).toBeNull();
    expect(impl.routeValueProblem("integer", "x")).toBe("is not a whole number");
    expect(impl.routeValueProblem("boolean", "yes")).toBe('is not "true" or "false"');
    expect(impl.routeValueProblem("text", "")).toBe("is empty");
    expect(impl.decodeRouteValue("integer", "12")).toBe(12);
    expect(impl.decodeRouteValue("boolean", "true")).toBe(true);
    expect(impl.decodeRouteValue("text", "x")).toBe("x");
  });
});

describe("the generated runtime locates a screen by address", () => {
  const model = {
    projectId: "p",
    screens: [
      { id: "s-home", name: "Home", route: "/", inputs: [], locals: [], handlers: {}, widgets: [] },
      { id: "s-new", name: "NewItem", route: "/items/new", inputs: [], locals: [], handlers: {}, widgets: [] },
      { id: "s-item", name: "ItemDetail", route: "/items/:id", inputs: [{ id: "i1", name: "id", dataType: "integer" }], locals: [], handlers: {}, widgets: [] },
      { id: "s-bad", name: "BadParam", route: "/bad/:ghost", inputs: [], locals: [], handlers: {}, widgets: [] },
    ],
  } as unknown as Model;

  it("decodes a path parameter to the type of the input and prefers a static address", () => {
    expect(locate(model, "/items/42")).toMatchObject({ screen: { id: "s-item" }, params: { id: 42 }, problem: null });
    expect(locate(model, "/items/new")).toMatchObject({ screen: { id: "s-new" }, params: {}, problem: null });
  });
  it("does not show a screen whose parameter is invalid, and does not fall back to another screen", () => {
    const bad = locate(model, "/items/abc");
    expect(bad.screen?.id).toBe("s-item");
    expect(bad.problem).toMatch(/is not a whole number/);
    expect(locate(model, "/bad/1").problem).toMatch(/no such input/);
  });
  it("is not found, never another screen, for an address that matches nothing or cannot be decoded", () => {
    for (const path of ["/nowhere", "/items/%E0%A4%A", "/items/1/extra"]) {
      const out = locate(model, path);
      expect(out.screen).toBeUndefined();
      expect(out.problem).toMatch(/No screen has the address/);
    }
  });
  it("opens the entry screen only when there is no address at all", () => {
    expect(locate(model, "").screen?.id).toBe("s-home");
    expect(locate({ ...model, screens: model.screens.slice(1) } as Model, "").screen?.id).toBe("s-new");
  });
});

describe("dynamic routes in a project", () => {
  const detail = (route: string, inputs = [{ id: "in-id", name: "id", dataType: "integer" as const }]) => ({ ...(buildElement("screen", "ItemDetail") as ScreenElement), route, inputs });
  const frontend = (screens: ScreenElement[]): Project => ({ ...createProject({ name: "P", description: "", kind: "frontend", stackId: "react", colorId: "amber" }), elements: screens });
  const errorsOf = (project: Project) => validateProject(project, [project]).filter((issue) => issue.severity === "error").map((issue) => issue.message);

  it("accepts a path parameter that names a typed input", () => {
    expect(errorsOf(frontend([detail("/items/:id")]))).toEqual([]);
  });
  it("rejects a path parameter without an input of that name, or with a type an address cannot carry", () => {
    expect(errorsOf(frontend([detail("/items/:id", [])])).join("\n")).toMatch(/path parameter ":id" but no input of that name/);
    expect(errorsOf(frontend([detail("/items/:id", [{ id: "in-id", name: "id", dataType: "binary" as never }])])).join("\n")).toMatch(/carries only basic types/);
  });
  it("rejects two screens whose addresses can match the same path", () => {
    const a = detail("/items/:id");
    const b = { ...detail("/items/:other", [{ id: "x", name: "other", dataType: "integer" as const }]), id: "other-screen", name: "Other" };
    expect(errorsOf(frontend([a, b])).join("\n")).toMatch(/matches too/);
  });
  it("compiles a navigate step to a dynamic route and the simulator refuses a missing or ill-typed value", async () => {
    const compiled = compileFrontendModel(
      {
        schemaVersion: 2,
        screens: [
          { name: "Home", route: "/", widgets: [{ type: "text", props: { text: "Home" } }] },
          { name: "ItemDetail", route: "/items/:id", inputs: [{ name: "id", type: "integer" }], widgets: [{ type: "text", props: { text: "Detail" } }] },
        ],
        actions: [
          { name: "Open", steps: [{ navigate: { screen: "/items/:id", inputs: { id: "7" } } }] },
          { name: "OpenBlind", steps: [{ navigate: { screen: "/items/:id" } }] },
        ],
      },
      createProject({ name: "P", description: "", kind: "frontend", stackId: "react", colorId: "amber" }),
    );
    expect(compiled.problems).toEqual([]);
    const project: Project = { ...createProject({ name: "P", description: "", kind: "frontend", stackId: "react", colorId: "amber" }), elements: compiled.elements };
    const screen = project.elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "ItemDetail")!;
    expect(screen.route).toBe("/items/:id");
    const open = project.elements.find((e): e is ClientActionElement => e.kind === "clientAction" && e.name === "Open")!;
    let went: { id: string; inputs: Record<string, unknown> } | null = null;
    await runFlow(project, open, { onLine: () => undefined, onNavigate: (id, inputs) => { went = { id, inputs }; } });
    expect(went).toEqual({ id: screen.id, inputs: { id: 7 } });
    const blind = project.elements.find((e): e is ClientActionElement => e.kind === "clientAction" && e.name === "OpenBlind")!;
    expect(errorsOf(project).join("\n")).toMatch(/needs a value for ":id"/);
    const lines: string[] = [];
    const ok = await runFlow(project, blind, { onLine: (line) => lines.push(`${line.level}: ${line.text}`) });
    expect(ok).toBe(false);
    expect(lines.join("\n")).toMatch(/without a value for ":id"/);
  });
});

describe("a link cannot target an address that needs parameters", () => {
  it("reports it and points to navigate", () => {
    const compiled = compileFrontendModel(
      {
        schemaVersion: 2,
        screens: [
          { name: "Home", route: "/", widgets: [{ type: "link", name: "Go", props: { text: "Go" }, to: "/items/:id" }] },
          { name: "ItemDetail", route: "/items/:id", inputs: [{ name: "id", type: "integer" }], widgets: [{ type: "text", props: { text: "Detail" } }] },
        ],
      },
      createProject({ name: "P", description: "", kind: "frontend", stackId: "react", colorId: "amber" }),
    );
    expect(compiled.problems.join("\n")).toMatch(/needs path parameters; use a navigate step/);
  });
});

describe("the generated runtime carries the editor's address functions byte for byte", () => {
  const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), "utf8");
  const editorSrc = read("../../src/domain/route-path.ts");
  const runtimeSrc = read("../../../backend/internal/codegen/react/runtime/route.ts");
  const body = (src: string, name: string): string => {
    const start = src.indexOf(`export function ${name}`);
    expect(start, `${name} exists`).toBeGreaterThanOrEqual(0);
    const next = src.indexOf("\n}\n", start);
    return src.slice(start, next + 3);
  };
  it.each(["routeGrammarProblem", "routeParams", "isDynamicRoute", "routeShape", "routesCollide", "routeValueProblem", "decodeRouteValue", "matchRoute", "buildPath"])("%s", (name) => {
    expect(body(runtimeSrc, name)).toBe(body(editorSrc, name));
  });
  it("the segment grammar constants are identical", () => {
    for (const name of ["STATIC_SEGMENT", "PARAM_SEGMENT"]) {
      const line = (src: string) => src.split("\n").find((l) => l.startsWith(`const ${name}`));
      expect(line(runtimeSrc)).toBe(line(editorSrc));
    }
  });
});
