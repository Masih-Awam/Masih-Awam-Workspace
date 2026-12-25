import { describe, expect, it } from "vitest";
import { buildElement } from "../../src/domain/factories";
import type { ClientActionElement, ScreenElement, StructureElement, VariableElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import { validateProject } from "../../src/domain/validate";

describe("OutSystems scoping validation rules", () => {
  it("warns on transient clientVariable, screens/blocks with no parameters or owned actions, direct shared clientAction calls, and stateful parameterless actions", () => {
    const st: StructureElement = {
      ...(buildElement("structure", "SlugArg") as StructureElement),
      layer: "logic",
      attributes: [{ id: "f1", name: "value", dataType: "text" }],
    };
    const badVar: VariableElement = {
      ...(buildElement("clientVariable", "CatalogModalOpen") as VariableElement),
      dataType: "boolean",
      value: "False",
    };
    const goodVar: VariableElement = {
      ...(buildElement("clientVariable", "PreferredLanguage") as VariableElement),
      dataType: "text",
      value: "it",
    };
    const sharedStatefulAction: ClientActionElement = {
      ...(buildElement("clientAction", "MutateGlobal") as ClientActionElement),
      nodes: [
        {
          id: "n-assign-global",
          type: "assign",
          name: "SetLang",
          x: 0,
          y: 0,
          props: {},
          assignments: [{ id: "a1", variableId: goodVar.id, value: '"en"' }],
        },
      ],
    };
    const badScreen: ScreenElement = {
      ...(buildElement("screen", "BadHome") as ScreenElement),
      route: "/bad",
      widgets: [
        {
          id: "w-bad-btn",
          type: "button",
          name: "BadBtn",
          props: { label: '"Click"', onClick: sharedStatefulAction.id },
          children: [],
        },
      ],
    };
    const noParamsScreen: ScreenElement = {
      ...(buildElement("screen", "NoParamsHome") as ScreenElement),
      route: "/noparams",
      widgets: [],
    };
    const noParamsOwnedAction: ClientActionElement = {
      ...(buildElement("clientAction", "OnNoParamsClick") as ClientActionElement),
      ownerId: noParamsScreen.id,
      nodes: [{ id: "n-delegate", type: "runClientAction", name: "Call", x: 0, y: 0, props: { actionId: sharedStatefulAction.id }, assignments: [] }],
    };
    noParamsScreen.widgets = [
      {
        id: "w-np-btn",
        type: "button",
        name: "NoParamsBtn",
        props: { label: '"Click"', onClick: noParamsOwnedAction.id },
        children: [],
      },
    ];
    const goodScreen: ScreenElement = {
      ...(buildElement("screen", "GoodHome") as ScreenElement),
      route: "/good",
      locals: [{ id: "loc-1", name: "SelectedSlug", dataType: "structure", refStructureId: st.id }],
      widgets: [],
    };
    const ownedAction: ClientActionElement = {
      ...(buildElement("clientAction", "OnSelect") as ClientActionElement),
      ownerId: goodScreen.id,
      nodes: [
        {
          id: "n-assign-local",
          type: "assign",
          name: "SetSlug",
          x: 0,
          y: 0,
          props: {},
          assignments: [{ id: "a2", variableId: "loc-1", value: '"k-up"' }],
        },
      ],
    };
    goodScreen.widgets = [
      {
        id: "w-good-btn",
        type: "button",
        name: "GoodBtn",
        props: { label: '"Select"', onClick: ownedAction.id },
        children: [],
      },
    ];

    const project: Project = {
      id: "proj-1",
      name: "OutSystemsScope",
      description: "",
      kind: "frontend",
      stackId: "react",
      colorId: "slate",
      updatedAt: 0,
      elements: [
        st,
        badVar,
        goodVar,
        sharedStatefulAction,
        noParamsOwnedAction,
        ownedAction,
        badScreen,
        noParamsScreen,
        goodScreen,
      ],
    };

    const issues = validateProject(project, [project]);

    expect(issues.some((i) => i.id === `${badVar.id}:outsystems:transient-client-var`)).toBe(true);
    expect(issues.some((i) => i.id === `${goodVar.id}:outsystems:transient-client-var`)).toBe(false);
    expect(issues.some((i) => i.id === `${badScreen.id}:outsystems:empty-ui-scope`)).toBe(true);
    expect(issues.some((i) => i.id === `${badScreen.id}:outsystems:ui-no-parameters`)).toBe(true);
    expect(issues.some((i) => i.id === `${noParamsScreen.id}:outsystems:ui-no-parameters`)).toBe(true);
    expect(issues.some((i) => i.id === `${noParamsScreen.id}:outsystems:empty-ui-scope`)).toBe(false);
    expect(issues.some((i) => i.id === `${goodScreen.id}:outsystems:ui-no-parameters`)).toBe(false);
    expect(issues.some((i) => i.id === `${goodScreen.id}:outsystems:empty-ui-scope`)).toBe(false);
    expect(issues.some((i) => i.id === `${badScreen.id}:widget:w-bad-btn:onClick:shared-action-direct`)).toBe(true);
    expect(issues.some((i) => i.id === `${sharedStatefulAction.id}:outsystems:action-no-parameters`)).toBe(true);
    expect(issues.some((i) => i.id === `${noParamsOwnedAction.id}:outsystems:action-no-parameters`)).toBe(false);
    expect(issues.some((i) => i.id === `${ownedAction.id}:outsystems:action-no-parameters`)).toBe(false);
  });
});
