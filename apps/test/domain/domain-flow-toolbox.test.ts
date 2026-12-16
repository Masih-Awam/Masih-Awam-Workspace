import { describe, expect, it } from "vitest";
import {
  actionCalls,
  callsReach,
  describeNode,
  nodeOutputs,
  nodesFor,
  owningBlock,
  upstreamIds,
} from "@/domain/flow-analysis";
import {
  applyDesignTokensSpec,
  buildToolboxPattern,
  compilePatternWidget,
  findHardcodedColorClasses,
  injectPatternChildren,
  mergeClassOverrides,
  normalizeExpressionProps,
  resolveCompiledWidgetStyle,
  resolveToolboxComponent,
  resolveToolboxVariantClasses,
} from "@/domain/frontend-model-toolbox";
import type { FlowElement, FlowNode, ModelElement, UiComponentElement, Widget } from "@/domain/model";

describe("flow-analysis extra coverage", () => {
  const elements: ModelElement[] = [
    { id: "r1", kind: "role", name: "Admin", x: 0, y: 0 } as never,
    { id: "wf1", kind: "workflow", name: "Onboard", nodes: [], edges: [], inputs: [], outputs: [], locals: [], x: 0, y: 0 } as never,
    {
      id: "svc1",
      kind: "externalService",
      name: "Payments",
      operations: [{ id: "op1", name: "Charge" }],
      x: 0,
      y: 0,
    } as never,
    { id: "blk1", kind: "block", name: "Card", widgets: [], inputs: [], locals: [], x: 0, y: 0 } as never,
    {
      id: "ca1",
      kind: "clientAction",
      name: "DoIt",
      ownerId: "blk1",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [{ id: "n1", type: "runServerAction", name: "Run", props: { actionId: "sa1" }, x: 0, y: 0 } as never],
      edges: [],
      x: 0,
      y: 0,
    } as never,
    {
      id: "sa1",
      kind: "serverAction",
      name: "Save",
      inputs: [],
      outputs: [],
      locals: [],
      nodes: [{ id: "n2", type: "startWorkflow", name: "StartWF", props: { workflowId: "wf1" }, x: 0, y: 0 } as never],
      edges: [],
      x: 0,
      y: 0,
    } as never,
  ];

  const owner = {
    id: "sa2",
    kind: "serverAction",
    name: "Demo",
    inputs: [{ id: "in1", name: "Payload" }],
    outputs: [{ id: "out1", name: "Result" }],
    locals: [],
  } as unknown as FlowElement;

  it("summarizes all node types in describeNode", () => {
    const mk = (type: FlowNode["type"], props: Record<string, string> = {}): FlowNode =>
      ({ id: "x", type, name: "Node", props, x: 0, y: 0 }) as never;

    expect(describeNode(mk("wait", { mode: "duration", duration: "5", unit: "minutes" }), elements, owner)).toBeTruthy();
    expect(describeNode(mk("humanApproval", { roleId: "r1" }), elements, owner)).toBeTruthy();
    expect(describeNode(mk("startWorkflow", { workflowId: "wf1" }), elements, owner)).toBe("Onboard");
    expect(describeNode(mk("checkRole", { roleId: "r1" }), elements, owner)).toBe("Has role Admin?");
    expect(describeNode(mk("checkRole", {}), elements, owner)).toBe("Which role?");
    expect(describeNode(mk("crypto", {}), elements, owner)).toBe("");
    expect(describeNode(mk("crypto", { operation: "HashPassword" }), elements, owner)).toBe("HashPassword (argon2id)");
    expect(describeNode(mk("crypto", { operation: "HashToken" }), elements, owner)).toBe("HashToken (SHA-256)");
    expect(describeNode(mk("crypto", { operation: "SignJWT" }), elements, owner)).toBe("SignJWT (HS256)");
    expect(describeNode(mk("crypto", { operation: "GenerateToken" }), elements, owner)).toBe("GenerateToken");
    expect(describeNode(mk("callExternalService", { serviceId: "svc1", operationId: "op1" }), elements, owner)).toBe("Payments.Charge");
    expect(describeNode(mk("raiseException", { status: "404" }), elements, owner)).toContain("404");
    expect(describeNode(mk("jsonSerialize", { data: "in1" }), elements, owner)).toBe("Payload to JSON");
    expect(describeNode(mk("jsonDeserialize", { target: "out1" }), elements, owner)).toBe("JSON to Result");
    expect(describeNode(mk("log", { message: "hi" }), elements, owner)).toBe("hi");
    expect(describeNode(mk("comment", { text: "note" }), elements, owner)).toBe("note");
    expect(describeNode(mk("start"), elements, owner)).toBe("");
  });

  it("computes upstreamIds, nodeOutputs, nodesFor, owningBlock, actionCalls, and callsReach", () => {
    const nodes: FlowNode[] = [
      { id: "n1", type: "callExternalService", name: "Ext", props: {}, x: 0, y: 0 },
      { id: "n2", type: "jsonSerialize", name: "Ser", props: {}, x: 0, y: 0 },
      { id: "n3", type: "humanApproval", name: "Appr", props: {}, x: 0, y: 0 },
      { id: "n4", type: "wait", name: "WaitEv", props: { mode: "event" }, x: 0, y: 0 },
      { id: "n5", type: "startWorkflow", name: "WF", props: {}, x: 0, y: 0 },
      { id: "n6", type: "forEach", name: "Loop", props: {}, x: 0, y: 0 },
      { id: "n7", type: "entityAction", name: "EA1", props: { action: "List" }, x: 0, y: 0 },
      { id: "n8", type: "entityAction", name: "EA2", props: { action: "Get" }, x: 0, y: 0 },
      { id: "n9", type: "entityAction", name: "EA3", props: { action: "Create" }, x: 0, y: 0 },
      { id: "n10", type: "entityAction", name: "EA4", props: { action: "Delete" }, x: 0, y: 0 },
      { id: "n11", type: "aggregate", name: "Agg", props: {}, x: 0, y: 0 },
      { id: "n12", type: "sql", name: "Sql", props: {}, x: 0, y: 0 },
      { id: "n13", type: "crypto", name: "C1", props: { operation: "HashPassword" }, x: 0, y: 0 },
      { id: "n14", type: "crypto", name: "C2", props: { operation: "VerifyPassword" }, x: 0, y: 0 },
      { id: "n15", type: "crypto", name: "C3", props: { operation: "GenerateToken" }, x: 0, y: 0 },
      { id: "n16", type: "crypto", name: "C4", props: { operation: "SignJWT" }, x: 0, y: 0 },
      { id: "n17", type: "crypto", name: "C5", props: { operation: "VerifyJWT" }, x: 0, y: 0 },
      { id: "n18", type: "end", name: "End", props: {}, x: 0, y: 0 },
    ] as never;
    const edges = [{ id: "e1", from: "n1", to: "n18", port: "out" }];
    expect(upstreamIds({ edges }, "n18").has("n1")).toBe(true);
    expect(nodeOutputs({ nodes, edges }, "n18").length).toBe(2);
    expect(nodeOutputs({ nodes, edges }).length).toBeGreaterThan(20);

    expect(nodesFor("clientAction", "frontend", true).length).toBeGreaterThan(0);
    expect(owningBlock(elements[4] as FlowElement, elements)?.id).toBe("blk1");
    expect(owningBlock(elements[5] as FlowElement, elements)).toBeUndefined();

    const calls = actionCalls(elements);
    expect(callsReach(calls, "ca1", "wf1")).toBe(true);
    expect(callsReach(calls, "sa1", "ca1")).toBe(false);
  });
});

describe("frontend-model-toolbox extra coverage", () => {
  it("handles class overrides, variant classes, designTokens, and hardcoded color detection", () => {
    expect(mergeClassOverrides("p-2 text-sm", undefined, undefined, undefined)).toBeUndefined();
    expect(mergeClassOverrides("p-2 text-sm", undefined, "p-4", "text-sm")).toContain("p-4");
    expect(mergeClassOverrides("p-2 text-sm", "m-1", undefined, "m-1")).toBe("");

    expect(resolveToolboxVariantClasses("button", "px-2", "default")).toBe("px-2");
    expect(resolveToolboxVariantClasses("button", "px-2", '"outline"')).toContain("border");
    expect(resolveToolboxVariantClasses("badge", "px-2", "secondary")).toContain("bg-secondary");
    expect(resolveToolboxVariantClasses("card", "px-2", "unknown")).toBe("px-2");

    const problems: string[] = [];
    const elems = applyDesignTokensSpec(
      [],
      {
        colors: { primary: "#111111", bogus: "#fff" },
        fonts: { sans: "Inter", serif: "Georgia", mono: "JetBrains Mono" },
        radius: "0.5rem",
        contentWidth: "72rem",
        wideWidth: "90rem",
      },
      problems,
    );
    expect(problems[0]).toContain("unknown color token");
    expect(elems.some((e) => e.kind === "designTokens")).toBe(true);
    expect(applyDesignTokensSpec(elems, undefined, problems)).toBe(elems);

    expect(findHardcodedColorClasses(undefined)).toEqual([]);
    expect(findHardcodedColorClasses("bg-red-500 text-[#fff]")).toEqual(["bg-red-500", "text-[#fff]"]);
  });

  it("handles resolveCompiledWidgetStyle, compilePatternWidget, resolveToolboxComponent, injectPatternChildren, and normalizeExpressionProps", () => {
    const problems: string[] = [];
    const badgeComp = { id: "c1", kind: "uiComponent", name: "Badge", shadcn: "badge", props: {}, classes: "px-2" } as unknown as UiComponentElement;
    const styled = resolveCompiledWidgetStyle({
      toolboxComp: badgeComp,
      defaults: {},
      rawProps: { label: "Hello world", variant: "outline" },
      addClasses: "bg-blue-500",
      enforceTokens: true,
      ownerName: "Home",
      widgetName: "Status",
      problems,
    });
    expect(styled.props.text).toBe('"Hello world"');
    expect(problems[0]).toContain("hardcoded color classes");

    expect(resolveToolboxComponent([badgeComp], "")).toBeUndefined();
    expect(resolveToolboxComponent([badgeComp], "badge")?.id).toBe("c1");

    expect(compilePatternWidget("missing-pattern", {}, [], "Home", problems)).toEqual([]);
    const customChild: Widget = { id: "w1", type: "text", name: "Child", props: { text: '"Hi"' }, children: [] };
    const built = compilePatternWidget("app-shell", { props: { brand: "Acme", brandSubtitle: "Pro", userName: "U", userEmail: "u@x", pageTitle: "Dash", ctaLabel: "New" } }, [customChild], "Home", problems);
    expect(built).toHaveLength(1);
    expect(buildToolboxPattern("unknown", [])).toBeNull();

    const fallbackParent: Widget = { id: "p", type: "container", name: "Box", props: {}, children: [] };
    expect(injectPatternChildren(fallbackParent, []).children).toHaveLength(0);
    expect(injectPatternChildren(fallbackParent, [customChild]).children).toHaveLength(1);

    expect(normalizeExpressionProps(undefined)).toBeUndefined();
    expect(normalizeExpressionProps({ text: '"Already"', label: "Plain words", count: "42" })).toEqual({
      text: '"Already"',
      label: '"Plain words"',
      count: "42",
    });
  });
});
