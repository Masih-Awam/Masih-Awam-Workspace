import { createAttribute } from "./attributes";
import { createId } from "./ids";
import type { ClientActionElement, FlowNode, Parameter, StructureElement, UiElement, Widget } from "./model";
import type { Project } from "./project";

type FlowEdge = ClientActionElement["edges"][number];

const FORM_INPUT_SLUGS = new Set([
  "input",
  "textarea",
  "select",
  "native-select",
  "checkbox",
  "switch",
  "radio-group",
  "slider",
  "combobox",
  "date-picker",
  "calendar",
  "input-otp",
  "toggle",
  "toggle-group",
  "field",
  "input-group",
  "pagination",
]);

const CHANGE_REACTIVE_SLUGS = new Set([
  "select",
  "native-select",
  "checkbox",
  "switch",
  "radio-group",
  "slider",
  "combobox",
  "date-picker",
  "calendar",
  "toggle",
  "toggle-group",
  "tabs",
  "pagination",
]);

const DIALOG_SLUGS = new Set(["dialog", "alert-dialog", "sheet", "drawer"]);
const MENU_SLUGS = new Set(["dropdown-menu", "context-menu", "menubar", "command", "navigation-menu"]);

function buildFeedbackAction(
  name: string,
  message: string,
  messageType: "success" | "info" = "info",
): ClientActionElement {
  const startId = createId();
  const msgId = createId();
  const endId = createId();
  const nodes: FlowNode[] = [
    { id: startId, type: "start", name: "Start", x: 200, y: 60, props: {}, assignments: [] },
    {
      id: msgId,
      type: "feedbackMessage",
      name: "Feedback1",
      x: 200,
      y: 170,
      props: { message: `"${message.replace(/"/g, '\\"')}"`, messageType },
      assignments: [],
    },
    { id: endId, type: "end", name: "End", x: 200, y: 280, props: {}, assignments: [] },
  ];
  const edges: FlowEdge[] = [
    { id: createId(), from: startId, port: "out", to: msgId },
    { id: createId(), from: msgId, port: "out", to: endId },
  ];
  return { id: createId(), name, kind: "clientAction", inputs: [], outputs: [], locals: [], nodes, edges };
}

export function scaffoldWidgetLogic(
  project: Project,
  owner: UiElement,
  widget: Widget,
  shadcnSlug?: string,
): {
  widget: Widget;
  actions: ClientActionElement[];
  structures: StructureElement[];
  updatedStructure?: StructureElement;
  locals: Parameter[];
} {
  const actions: ClientActionElement[] = [];
  const structures: StructureElement[] = [];
  const locals: Parameter[] = [];
  let updatedStructure: StructureElement | undefined;
  const nextProps = { ...widget.props };
  let changed = false;

  const ensureAction = (name: string, message: string, messageType: "success" | "info" = "info"): string => {
    const existing =
      project.elements.find((e): e is ClientActionElement => e.kind === "clientAction" && e.name === name) ??
      actions.find((a) => a.name === name);
    if (existing) return existing.id;
    const created = buildFeedbackAction(name, message, messageType);
    actions.push(created);
    return created.id;
  };

  const ensureFormFieldBinding = () => {
    if (nextProps.variable?.trim()) return;
    const baseOwnerName = owner.name.replace(/[^A-Za-z0-9]/g, "") || "Screen";
    const structName = `${baseOwnerName}Form`;
    const attrName = widget.name.replace(/[^A-Za-z0-9]/g, "") || "Field1";

    const existingStruct = project.elements.find(
      (e): e is StructureElement => e.kind === "structure" && e.name === structName,
    );
    let structureId = existingStruct?.id;
    if (existingStruct) {
      if (!existingStruct.attributes.some((a) => a.name === attrName)) {
        updatedStructure = {
          ...existingStruct,
          attributes: [...existingStruct.attributes, { ...createAttribute([]), name: attrName }],
        };
      }
    } else {
      structureId = createId();
      structures.push({
        id: structureId,
        name: structName,
        kind: "structure",
        layer: "logic",
        attributes: [{ ...createAttribute([]), name: attrName }],
      });
    }

    if (structureId && !owner.locals.some((l) => l.name === structName)) {
      locals.push({ id: createId(), name: structName, dataType: "structure", refStructureId: structureId });
    }
    nextProps.variable = `${structName}.${attrName}`;
    changed = true;
  };

  const slug = shadcnSlug?.trim().toLowerCase();

  // 1. Button (basic or shadcn)
  if ((widget.type === "button" || slug === "button" || slug === "button-group") && !nextProps.onClick) {
    const cleanLabel = (nextProps.label || widget.name).replace(/^"(.*)"$/, "$1").trim() || widget.name;
    nextProps.onClick = ensureAction(`On${widget.name}Click`, `${cleanLabel} clicked.`, "info");
    changed = true;
  }

  // 2. Link
  if (widget.type === "link" && owner.kind === "screen" && !nextProps.screenId && !nextProps.href) {
    nextProps.screenId = owner.id;
    changed = true;
  }

  // 3. Form
  if ((widget.type === "form" || slug === "form") && !nextProps.onSubmit) {
    nextProps.onSubmit = ensureAction(`On${widget.name}Submit`, "Form submitted successfully.", "success");
    changed = true;
  }

  // 4. Dialog / Sheet / Drawer / AlertDialog
  if (widget.type === "dialog" || (slug && DIALOG_SLUGS.has(slug))) {
    if (!nextProps.onClose) {
      nextProps.onClose = ensureAction(`On${widget.name}Close`, "Dialog closed.", "info");
      changed = true;
    }
    if (widget.type === "dialog" && !nextProps.domId) {
      nextProps.domId = widget.name.toLowerCase();
      changed = true;
    }
  }

  // 5. Inputs & Form Controls -> consolidated Form Structure + Local Variable
  if (widget.type === "input" || (slug && FORM_INPUT_SLUGS.has(slug))) {
    ensureFormFieldBinding();
  }

  // 6. Change-reactive UI components -> OnChange Client Action
  if (slug && CHANGE_REACTIVE_SLUGS.has(slug) && !nextProps.onChange) {
    nextProps.onChange = ensureAction(`On${widget.name}Change`, `${widget.name} updated.`, "info");
    changed = true;
  }

  // 7. Interactive Menus -> OnSelect Client Action
  if (slug && MENU_SLUGS.has(slug) && !nextProps.onClick) {
    nextProps.onClick = ensureAction(`On${widget.name}Select`, "Menu item selected.", "info");
    changed = true;
  }

  return {
    widget: changed ? { ...widget, props: nextProps } : widget,
    actions,
    structures,
    updatedStructure,
    locals,
  };
}
