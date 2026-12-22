import { createAttribute } from "./attributes";
import { createId } from "./ids";
import type { Attribute, ClientActionElement, FlowNode, Parameter, StructureElement, UiElement, Widget } from "./model";
import { matchScreenId } from "./pattern-helpers";
import type { Project } from "./project";

type FlowEdge = ClientActionElement["edges"][number];

type StepSpec =
  | { type: "navigate"; screenId: string }
  | { type: "feedbackMessage"; message: string; messageType: "success" | "info" };

function buildClientAction(name: string, steps: readonly StepSpec[]): ClientActionElement {
  const startId = createId();
  const nodes: FlowNode[] = [{ id: startId, type: "start", name: "Start", x: 200, y: 60, props: {}, assignments: [] }];
  const edges: FlowEdge[] = [];
  let prevId = startId;
  let y = 170;

  for (const [idx, step] of steps.entries()) {
    const id = createId();
    const props: Record<string, string> =
      step.type === "navigate"
        ? { screenId: step.screenId }
        : { message: `"${step.message}"`, messageType: step.messageType };
    const nodeName = step.type === "navigate" ? `Navigate${idx + 1}` : `Feedback${idx + 1}`;
    nodes.push({ id, type: step.type, name: nodeName, x: 200, y, props, assignments: [] });
    edges.push({ id: createId(), from: prevId, port: "out", to: id });
    prevId = id;
    y += 110;
  }

  const endId = createId();
  nodes.push({ id: endId, type: "end", name: "End", x: 200, y: y + 10, props: {}, assignments: [] });
  edges.push({ id: createId(), from: prevId, port: "out", to: endId });

  return { id: createId(), name, kind: "clientAction", inputs: [], outputs: [], locals: [], nodes, edges };
}

function wireByBaseName(widget: Widget, wiring: ReadonlyMap<string, string>, draftFields: Map<string, Set<string>>): Widget {
  let nextProps = widget.props;
  for (const [base, actionId] of wiring) {
    if (widget.name === base || widget.name.startsWith(base)) {
      nextProps = { ...nextProps, onClick: actionId };
      break;
    }
  }
  if (widget.type === "input" && widget.props.variable?.includes(".")) {
    const [varName, attrName] = widget.props.variable.split(".", 2);
    if (varName && attrName) {
      const set = draftFields.get(varName) ?? new Set<string>();
      set.add(attrName);
      draftFields.set(varName, set);
    }
  }
  const nextChildren = widget.children.map((child) => wireByBaseName(child, wiring, draftFields));
  return nextProps === widget.props && nextChildren.every((c, i) => c === widget.children[i])
    ? widget
    : { ...widget, props: nextProps, children: nextChildren };
}

export function scaffoldTemplateActions(
  project: Project,
  owner: UiElement,
  patternId: string,
  widget: Widget,
): { widget: Widget; actions: ClientActionElement[]; structures: StructureElement[]; locals: Parameter[] } {
  const id = patternId === "app-shell" ? "dashboard-page" : patternId;
  const screens = project.elements.filter((e) => e.kind === "screen").map((e) => ({ id: e.id, name: e.name }));
  const ctx = { defaultScreenId: owner.kind === "screen" ? owner.id : screens[0]?.id, screens };
  const actions: ClientActionElement[] = [];
  const wiring = new Map<string, string>();

  const ensureAction = (name: string, steps: readonly StepSpec[]): string | undefined => {
    if (steps.length === 0) return undefined;
    const existing =
      project.elements.find((e): e is ClientActionElement => e.kind === "clientAction" && e.name === name) ??
      actions.find((a) => a.name === name);
    if (existing) return existing.id;
    const created = buildClientAction(name, steps);
    actions.push(created);
    return created.id;
  };

  const bind = (baseName: string, actionName: string, steps: readonly StepSpec[]) => {
    const actionId = ensureAction(actionName, steps);
    if (actionId) wiring.set(baseName, actionId);
  };

  const navSteps = (keywords: readonly string[], fallbackLabel: string): StepSpec[] => {
    const target = matchScreenId(ctx, keywords);
    return target
      ? [{ type: "navigate", screenId: target }]
      : [{ type: "feedbackMessage", message: `Navigated to ${fallbackLabel}.`, messageType: "info" }];
  };

  const addSidebarActions = () => {
    bind("NavOverview", "OnNavigateOverview", navSteps(["overview", "dashboard", "home"], "Overview"));
    bind("NavAnalytics", "OnNavigateAnalytics", navSteps(["analytics", "report", "metric"], "Analytics"));
    bind("NavCustomers", "OnNavigateCustomers", navSteps(["customer", "user", "member"], "Customers"));
    bind("NavSettings", "OnNavigateSettings", navSteps(["setting", "config"], "Settings"));
    const loginScreen = matchScreenId(ctx, ["login", "signin", "auth"], false);
    const logoutSteps: StepSpec[] = [{ type: "feedbackMessage", message: "Signed out.", messageType: "info" }];
    if (loginScreen) logoutSteps.push({ type: "navigate", screenId: loginScreen });
    bind("UserProfile", "OnLogout", logoutSteps);
  };

  switch (id) {
    case "dashboard-page":
      addSidebarActions();
      bind("ExportBtn", "OnExportData", [{ type: "feedbackMessage", message: "Export started.", messageType: "info" }]);
      bind("PageCreateModalSubmitBtn", "OnCreateRecord", [{ type: "feedbackMessage", message: "Record created successfully.", messageType: "success" }]);
      bind("FilterBtn", "OnFilterRecords", [{ type: "feedbackMessage", message: "Filter applied.", messageType: "info" }]);
      bind("AddRecordModalSubmitBtn", "OnAddRecord", [{ type: "feedbackMessage", message: "Record added to table.", messageType: "success" }]);
      bind("PrevPageBtn", "OnPaginateRecords", [{ type: "feedbackMessage", message: "Page updated.", messageType: "info" }]);
      bind("NextPageBtn", "OnPaginateRecords", [{ type: "feedbackMessage", message: "Page updated.", messageType: "info" }]);
      break;
    case "sidebar":
      addSidebarActions();
      break;
    case "user-profile": {
      const loginScreen = matchScreenId(ctx, ["login", "signin", "auth"], false);
      const logoutSteps: StepSpec[] = [{ type: "feedbackMessage", message: "Signed out.", messageType: "info" }];
      if (loginScreen) logoutSteps.push({ type: "navigate", screenId: loginScreen });
      bind("UserProfile", "OnLogout", logoutSteps);
      break;
    }
    case "login-screen": {
      const home = matchScreenId(ctx, ["dashboard", "overview", "home"]);
      const signInSteps: StepSpec[] = [{ type: "feedbackMessage", message: "Signed in successfully.", messageType: "success" }];
      if (home) signInSteps.push({ type: "navigate", screenId: home });
      bind("SignInBtn", "OnSignIn", signInSteps);
      bind("SsoBtn", "OnSignIn", signInSteps);
      break;
    }
    case "signup-screen": {
      const home = matchScreenId(ctx, ["dashboard", "overview", "home"]);
      const signUpSteps: StepSpec[] = [{ type: "feedbackMessage", message: "Account created successfully.", messageType: "success" }];
      if (home) signUpSteps.push({ type: "navigate", screenId: home });
      bind("CreateAccountBtn", "OnSignUp", signUpSteps);
      break;
    }
    case "reset-password-screen":
      bind("SendResetLinkBtn", "OnSendResetLink", [{ type: "feedbackMessage", message: "If an account exists for that email, a reset link has been sent.", messageType: "info" }]);
      break;
    case "page-header":
      bind("ExportBtn", "OnExportData", [{ type: "feedbackMessage", message: "Export started.", messageType: "info" }]);
      bind("PageCreateModalSubmitBtn", "OnCreateRecord", [{ type: "feedbackMessage", message: "Record created successfully.", messageType: "success" }]);
      break;
    case "data-table-card":
      bind("FilterBtn", "OnFilterRecords", [{ type: "feedbackMessage", message: "Filter applied.", messageType: "info" }]);
      bind("AddRecordModalSubmitBtn", "OnAddRecord", [{ type: "feedbackMessage", message: "Record added to table.", messageType: "success" }]);
      bind("PrevPageBtn", "OnPaginateRecords", [{ type: "feedbackMessage", message: "Page updated.", messageType: "info" }]);
      bind("NextPageBtn", "OnPaginateRecords", [{ type: "feedbackMessage", message: "Page updated.", messageType: "info" }]);
      break;
    case "settings-card":
      bind("SaveSettingsBtn", "OnSaveSettings", [{ type: "feedbackMessage", message: "Settings saved successfully.", messageType: "success" }]);
      bind("CancelSettingsBtn", "OnCancelSettings", [{ type: "feedbackMessage", message: "Changes discarded.", messageType: "info" }]);
      break;
    case "empty-state":
      bind("CreateItemModalSubmitBtn", "OnCreateFirstItem", [{ type: "feedbackMessage", message: "First item created!", messageType: "success" }]);
      break;
    case "cta-banner": {
      const target = matchScreenId(ctx, ["signup", "sign up", "dashboard"]);
      const ctaSteps: StepSpec[] = [{ type: "feedbackMessage", message: "Workspace ready!", messageType: "success" }];
      if (target) ctaSteps.push({ type: "navigate", screenId: target });
      bind("CtaPrimaryBtn", "OnCreateWorkspace", ctaSteps);
      bind("BookDemoModalSubmitBtn", "OnBookDemo", [{ type: "feedbackMessage", message: "Demo request received!", messageType: "success" }]);
      break;
    }
    case "site-header": {
      const loginTarget = matchScreenId(ctx, ["login", "signin", "sign in"], false);
      const signInSteps: StepSpec[] = loginTarget
        ? [{ type: "navigate", screenId: loginTarget }]
        : [{ type: "feedbackMessage", message: "Opening sign in.", messageType: "info" }];
      bind("SignInBtn", "OnGoToSignIn", signInSteps);
      const startTarget = matchScreenId(ctx, ["signup", "sign up", "register", "dashboard"], false);
      const startSteps: StepSpec[] = startTarget
        ? [{ type: "navigate", screenId: startTarget }]
        : [{ type: "feedbackMessage", message: "Getting started!", messageType: "info" }];
      bind("GetStartedBtn", "OnGetStarted", startSteps);
      break;
    }
    case "hero-section": {
      const startTarget = matchScreenId(ctx, ["signup", "sign up", "dashboard"], false);
      const heroSteps: StepSpec[] = startTarget
        ? [{ type: "navigate", screenId: startTarget }]
        : [{ type: "feedbackMessage", message: "Getting started!", messageType: "info" }];
      bind("HeroSection", "OnHeroGetStarted", heroSteps);
      break;
    }
    case "pricing-section":
      bind("StarterPlanBtn", "OnSelectStarterPlan", [{ type: "feedbackMessage", message: "Selected Starter plan.", messageType: "info" }]);
      bind("ProPlanBtn", "OnSelectProPlan", [{ type: "feedbackMessage", message: "Selected Pro plan.", messageType: "success" }]);
      bind("EnterprisePlanBtn", "OnSelectEnterprisePlan", [{ type: "feedbackMessage", message: "Enterprise inquiry sent.", messageType: "info" }]);
      break;
  }

  const draftFields = new Map<string, Set<string>>();
  const wiredWidget = wireByBaseName(widget, wiring, draftFields);
  const existingLocalNames = new Set(owner.locals.map((l) => l.name));
  const structures: StructureElement[] = [];
  const locals: Parameter[] = [];

  for (const [varName, fieldSet] of draftFields) {
    const existingStruct = project.elements.find(
      (e): e is StructureElement => e.kind === "structure" && e.name === varName,
    );
    let structureId = existingStruct?.id;
    if (!structureId) {
      structureId = createId();
      const attributes: Attribute[] = [...fieldSet].map((name) => ({ ...createAttribute([]), name }));
      structures.push({ id: structureId, name: varName, kind: "structure", layer: "logic", attributes });
    }
    if (!existingLocalNames.has(varName)) {
      locals.push({ id: createId(), name: varName, dataType: "structure", refStructureId: structureId });
    }
  }

  return { widget: wiredWidget, actions, structures, locals };
}
