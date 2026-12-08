import { writeFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { createProject } from "@/domain/factories";
import { compileFrontendModel, type ModelSpec } from "@/domain/frontend-model";
import { widgetsFromHtml } from "@/domain/html-to-widgets";
import type { AssetElement, BlockElement, ClientActionElement, ScreenElement, VariableElement, Widget } from "@/domain/model";
import type { Project } from "@/domain/project";
import { validateProject } from "@/domain/validate";

const project = (): Project => createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });

const SPEC: ModelSpec = {
  structures: [
    { name: "Material", fields: [{ name: "nama", type: "text" }, { name: "stok", type: "integer" }] },
    { name: "Stat", fields: [{ name: "label", type: "text" }, { name: "value", type: "text" }] },
    { name: "Pick", fields: [{ name: "nama", type: "text" }] },
  ],
  variables: [{ name: "Materials", type: "list:Material", value: [{ nama: "Gula", stok: 12 }] }],
  blocks: [
    {
      name: "StatCard",
      inputs: [{ name: "Data", type: "Stat" }],
      events: [{ name: "Picked" }],
      widgets: [
        { type: "container", name: "Card", classes: "rounded-xl p-4", children: [
          { type: "expression", name: "Label", props: { value: "Data.label" } },
          { type: "button", name: "Choose", props: { label: "Pilih" }, onClick: "Choose" },
        ] },
      ],
      actions: [{ name: "Choose", steps: [{ trigger: "Picked" }] }],
    },
  ],
  actions: [{ name: "GoStok", steps: [{ navigate: "/stok" }, { feedback: '"Dibuka"' }] }],
  screens: [
    { name: "Home", route: "/", widgets: [{ type: "button", name: "Open", props: { label: "Stok" }, onClick: "GoStok" }] },
    {
      name: "Stok",
      route: "/stok",
      locals: [{ name: "Chosen", type: "Pick" }, { name: "Head", type: "Stat" }],
      handlers: { onInitialize: "Prepare" },
      widgets: [
        { type: "block", block: "StatCard", name: "Kpi", in: { Data: "Head" }, on: { Picked: "OnPicked" } },
        { type: "list", name: "Rows", props: { source: "Materials" }, children: [{ type: "expression", name: "Name", props: { value: "Current.nama" } }] },
        { type: "link", name: "Back", props: { label: "Kembali" }, to: "/" },
      ],
      actions: [
        { name: "Prepare", steps: [{ assign: [{ to: "Head.label", value: '"Total"' }, { to: "Head.value", value: '"24"' }] }] },
        { name: "OnPicked", steps: [{ assign: [{ to: "Chosen.nama", value: '"Gula"' }] }] },
      ],
    },
  ],
};

describe("compileFrontendModel", () => {
  const base = project();
  const { elements, problems } = compileFrontendModel(SPEC, base);
  const compiled: Project = { ...base, elements };

  it("can write the compiled project out for the code generator's end-to-end check", () => {
    if (process.env.MODEL_OUT) writeFileSync(process.env.MODEL_OUT, JSON.stringify(compiled));
    expect(compiled.elements.length).toBeGreaterThan(5);
  });

  it("builds every part by name without problems", () => {
    expect(problems).toEqual([]);
    expect(elements.filter((e) => e.kind === "structure").map((e) => e.name).sort()).toEqual(["Material", "Pick", "Stat"]);
    expect(elements.find((e): e is VariableElement => e.kind === "clientVariable")!.value).toContain("Gula");
    expect(elements.find((e): e is BlockElement => e.kind === "block")!.events).toHaveLength(1);
    const stok = elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "Stok")!;
    expect(Object.keys(stok.handlers)).toEqual(["onInitialize"]);
    expect(elements.filter((e): e is ClientActionElement => e.kind === "clientAction").map((e) => e.name).sort()).toEqual(["Choose", "GoStok", "OnPicked", "Prepare"]);
  });

  it("passes the same checks as a project built by hand", () => {
    const errors = validateProject(compiled).filter((i) => i.severity === "error").map((i) => i.message);
    expect(errors).toEqual([]);
  });

  it("is idempotent: compiling again replaces by name instead of piling up", () => {
    const again = compileFrontendModel(SPEC, compiled);
    expect(again.elements.filter((e) => e.kind === "screen" && e.name === "Stok")).toHaveLength(1);
    expect(again.elements.filter((e) => e.kind === "block")).toHaveLength(1);
  });

  it("takes a link's target from its props, makes block events optional, and replaces the empty default screen at the same address", () => {
    const fresh = project();
    const home = fresh.elements.find((e) => e.kind === "screen" && e.name === "Home") as ScreenElement;
    const result = compileFrontendModel(
      {
        blocks: [{ name: "Nav", events: [{ name: "Picked" }], widgets: [{ type: "link", name: "L", props: { label: "Stok", to: "/stok" } }] }],
        screens: [
          { name: "Landing", route: home.route, widgets: [{ type: "block", block: "Nav" }] },
          { name: "Stok", route: "/stok", widgets: [] },
        ],
      },
      fresh,
    );
    expect(result.problems).toEqual([]);
    expect(result.elements.filter((e) => e.kind === "screen").map((e) => e.name).sort()).toEqual(["Landing", "Stok"]);
    const errors = validateProject({ ...fresh, elements: result.elements }).filter((i) => i.severity === "error").map((i) => i.message);
    expect(errors).toEqual([]);
  });

  it("defines a name once when batches name it again, the later one winning", () => {
    const fresh = project();
    const twice: ModelSpec = {
      structures: [
        { name: "Feedback", fields: [{ name: "text", type: "text" }] },
        { name: "Feedback", fields: [{ name: "text", type: "text" }, { name: "kind", type: "text" }] },
      ],
      variables: [{ name: "Notice", type: "Feedback" }, { name: "Notice", type: "Feedback" }],
      screens: [{ name: "A", route: "/a", widgets: [] }, { name: "A", route: "/a", widgets: [] }],
    };
    const { elements, problems } = compileFrontendModel(twice, fresh);
    expect(problems).toEqual([]);
    expect(elements.filter((e) => e.kind === "structure")).toHaveLength(1);
    expect(elements.filter((e) => e.kind === "clientVariable")).toHaveLength(1);
    expect(elements.filter((e) => e.kind === "screen" && e.name === "A")).toHaveLength(1);
    const errors = validateProject({ ...fresh, elements }).filter((i) => i.severity === "error").map((i) => i.message);
    expect(errors).toEqual([]);
  });

  it("reads the block, the action and the link target however the model wrote them", () => {
    const fresh = project();
    const result = compileFrontendModel(
      {
        structures: [{ name: "Row", fields: [{ name: "t", type: "text" }] }],
        blocks: [{ name: "Card", inputs: [{ name: "Data", type: "Row" }], widgets: [{ type: "text", props: { text: "x" } }] }],
        actions: [{ name: "Save", steps: [{ feedback: '"ok"' }] }],
        screens: [
          {
            name: "S",
            route: "/s",
            locals: [{ name: "Head", type: "Row" }],
            widgets: [
              { type: "block", name: "Card", in: { Data: "Head" } },
              { type: "button", props: { label: "Simpan", onClick: "Save" } },
              { type: "link", props: { label: "Masalah", to: "#masalah" } },
            ],
          },
        ],
      },
      fresh,
    );
    expect(result.problems).toEqual([]);
    const errors = validateProject({ ...fresh, elements: result.elements }).filter((i) => i.severity === "error").map((i) => i.message);
    expect(errors).toEqual([]);
  });

  it("clears a name that earlier batches left defined twice in the project", () => {
    const fresh = project();
    const once = compileFrontendModel({ structures: [{ name: "Dup", fields: [{ name: "a", type: "text" }] }] }, fresh).elements;
    const doubled = [...once, ...once.filter((e) => e.kind === "structure").map((e) => ({ ...e, id: `${e.id}-copy` }))];
    const result = compileFrontendModel({}, { ...fresh, elements: doubled });
    expect(result.elements.filter((e) => e.kind === "structure" && e.name === "Dup")).toHaveLength(1);
  });

  it("finds a name however it is written, and keeps the ids of what it rebuilds so earlier batches still point at it", () => {
    const fresh = project();
    const first = compileFrontendModel(
      {
        structures: [{ name: "Row", fields: [{ name: "t", type: "text" }] }],
        blocks: [{ name: "MetricCard", inputs: [{ name: "Data", type: "Row" }], widgets: [{ type: "text", props: { text: "x" } }] }],
        actions: [{ name: "SaveRow", steps: [{ feedback: '"ok"' }] }],
      },
      fresh,
    );
    const later = compileFrontendModel(
      {
        structures: [{ name: "Row", fields: [{ name: "t", type: "text" }, { name: "u", type: "text" }] }],
        actions: [{ name: "SaveRow", steps: [{ feedback: '"again"' }] }],
        screens: [{ name: "S", route: "/s", locals: [{ name: "Head", type: "Row" }], widgets: [{ type: "block", block: "metric-card", in: { Data: "Head" } }, { type: "button", props: { label: "Go" }, onClick: "save-row" }] }],
      },
      { ...fresh, elements: first.elements },
    );
    expect(later.problems).toEqual([]);
    const ids = (kind: string, name: string) => later.elements.filter((e) => e.kind === kind && e.name === name).map((e) => e.id);
    expect(ids("structure", "Row")).toEqual(first.elements.filter((e) => e.kind === "structure" && e.name === "Row").map((e) => e.id));
    expect(ids("clientAction", "SaveRow")).toHaveLength(1);
    const errors = validateProject({ ...fresh, elements: later.elements }).filter((i) => i.severity === "error").map((i) => i.message);
    expect(errors).toEqual([]);
  });

  it("says what it could not build", () => {
    const bad = compileFrontendModel({ screens: [{ name: "X", route: "/x", widgets: [{ type: "button", name: "B", props: { label: "b" }, onClick: "Nope" }, { type: "chart" as never }] }] }, base);
    expect(bad.problems.join("\n")).toContain('"Nope"');
    expect(bad.problems.join("\n")).toContain('"chart"');
  });
});

describe("a model written with maps where lists belong", () => {
  it("reads fields given as a map and leaves mock rows alone", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const { problems, elements } = compileFrontendModel(
      {
        structures: { Bahan: { fields: { nama: "text", stok: "integer" } } } as never,
        variables: [{ name: "Bahans", type: "list:Bahan", value: [{ nama: "Tepung", events: { a: 1 } }] }],
      },
      project,
    );
    expect(problems).toEqual([]);
    const bahan = elements.find((e) => e.kind === "structure" && e.name === "Bahan");
    expect(bahan && "attributes" in bahan ? bahan.attributes.map((a) => a.name) : []).toEqual(["nama", "stok"]);
  });

  it("does not crash on an entry without a name", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    expect(() => compileFrontendModel({ structures: [{ fields: [{ type: "text" }] } as never], actions: [{ steps: [] } as never] }, project)).not.toThrow();
  });

  it("tells apart an owned action that shares a name with another action", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const { elements } = compileFrontendModel(
      {
        structures: [{ name: "Box", fields: [{ name: "n", type: "integer" }] }],
        variables: [{ name: "Cart", type: "Box", value: { n: 0 } }],
        screens: [{ name: "Home", route: "/", actions: [{ name: "Save", steps: [{ assign: [{ to: "Cart.n", value: "1" }] }] }] } as never],
        actions: [{ name: "Save", steps: [{ assign: [{ to: "Cart.n", value: "2" }] }] }],
      },
      project,
    );
    const names = elements.filter((e) => e.kind === "clientAction").map((e) => e.name.toLowerCase());
    expect(new Set(names).size).toBe(names.length);
    expect(validateProject({ ...project, elements }).filter((i) => /already defined/.test(i.message))).toEqual([]);
  });

  it("reads a number or an object written as a widget property as text", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const { elements } = compileFrontendModel({ screens: [{ name: "Home", route: "/", widgets: [{ type: "text", name: "T", props: { text: 5 } }, { type: "button", name: "B", props: { label: { a: 1 } } }] } as never] }, project);
    expect(() => validateProject({ ...project, elements })).not.toThrow();
    const home = elements.find((e) => e.kind === "screen" && e.name === "Home");
    expect(home && "widgets" in home ? home.widgets[0]!.props.text : null).toBe("5");
  });

  it("keeps one of an input, local or event written twice under one name", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const { elements } = compileFrontendModel(
      {
        structures: [{ name: "Box", fields: [{ name: "n", type: "integer" }] }],
        blocks: [{ name: "Row", inputs: [{ name: "Item", type: "Box" }, { name: "item", type: "Box" }], events: [{ name: "Item" }, { name: "Item" }], widgets: [] } as never],
      },
      project,
    );
    expect(validateProject({ ...project, elements }).filter((i) => /already defined/.test(i.message))).toEqual([]);
  });

  it("leaves out an assignment that has no value and says so", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const { elements, problems } = compileFrontendModel(
      {
        structures: [{ name: "Box", fields: [{ name: "n", type: "integer" }] }],
        variables: [{ name: "Cart", type: "Box", value: { n: 0 } }],
        actions: [{ name: "Go", steps: [{ assign: [{ to: "Cart.n", value: "" }] }, { assign: [{ to: "Cart.n", value: 3 as never }] }] }],
      },
      project,
    );
    expect(problems.join("\n")).toContain("has no value");
    expect(validateProject({ ...project, elements }).filter((i) => /needs a variable and a value/.test(i.message))).toEqual([]);
  });

  it("drops an unused numbered action left by an earlier build, and keeps one that is run", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const first = compileFrontendModel(
      {
        structures: [{ name: "Box", fields: [{ name: "n", type: "integer" }] }],
        variables: [{ name: "Cart", type: "Box", value: { n: 0 } }],
        actions: [{ name: "Save", steps: [{ assign: [{ to: "Cart.n", value: "1" }] }] }, { name: "Save2", steps: [{ assign: [{ to: "Cart.n", value: "2" }] }] }],
      },
      project,
    );
    const second = compileFrontendModel({ actions: [{ name: "Save", steps: [{ assign: [{ to: "Cart.n", value: "3" }] }] }] }, { ...project, elements: first.elements });
    const names = second.elements.filter((e) => e.kind === "clientAction").map((e) => e.name);
    expect(names).toEqual(["Save"]);
  });

  it("binds values, lists, dialogs and prototypeAssets onto translated prototype screens", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const html = `<body>
      <span class="num">24</span>
      <div class="rows">
        <div class="row"><span class="name">Gula</span><span class="qty">12</span></div>
        <div class="row"><span class="name">Tepung</span><span class="qty">5</span></div>
      </div>
      <dialog class="hidden p-4"><p>Tambah</p></dialog>
    </body>`;
    const prototypeWidgets = new Map([["/stok", widgetsFromHtml(html, { routes: new Set(["/stok"]) })]]);
    const prototypeAssets: AssetElement[] = [
      { id: "asset-1", name: "Logo", kind: "asset", assetKind: "image", mimeType: "image/png", fileName: "logo.png", storageKey: "k-logo.png" },
    ];
    const { elements, problems } = compileFrontendModel(
      {
        structures: [{ name: "Material", fields: [{ name: "nama", type: "text" }, { name: "stok", type: "integer" }] }],
        variables: [
          { name: "Materials", type: "list:Material", value: [{ nama: "Gula", stok: 12 }] },
          { name: "UiState", type: "Material", value: { nama: "", stok: 0 } },
        ],
        actions: [{ name: "CloseDlg", steps: [{ feedback: '"closed"' }] }],
        screens: [
          {
            name: "Stok",
            route: "/stok",
            from: "/stok",
            values: [{ text: "24", expr: "IntegerToText(Length(Materials))" }],
            lists: [{ itemText: "Gula", source: "Materials", fields: [{ text: "Gula", expr: "Current.nama" }, { text: "12", expr: "IntegerToText(Current.stok)" }] }],
            dialogs: [{ title: "Tambah Bahan", open: "UiState.stok > 0", onClose: "CloseDlg" }],
          },
        ],
      },
      project,
      { prototypeWidgets, prototypeAssets },
    );
    expect(problems).toEqual([]);
    const stok = elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "Stok")!;
    const walk = (ws: Widget[]): Widget[] => ws.flatMap((w) => [w, ...walk(w.children)]);
    const all = walk(stok.widgets);
    expect(all.some((w) => w.type === "expression" && w.props.value === "IntegerToText(Length(Materials))")).toBe(true);
    const listWidget = all.find((w) => w.type === "list")!;
    expect(listWidget.props.source).toBe("Materials");
    expect(listWidget.children).toHaveLength(1);
    expect(walk(listWidget.children).some((w) => w.type === "expression" && w.props.value === "Current.nama")).toBe(true);
    const dlg = all.find((w) => w.type === "dialog")!;
    expect(dlg.props.open).toBe("UiState.stok > 0");
    expect(dlg.props.title).toBe("Tambah Bahan");
    expect(dlg.props.onClose).toBeTruthy();
    expect(elements.some((e) => e.kind === "asset" && e.id === "asset-1")).toBe(true);
  });

  it("compiles { if, then, else } validation steps into an if node with true/false branches", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const { elements, problems } = compileFrontendModel(
      {
        structures: [{ name: "Form", fields: [{ name: "name", type: "text" }] }],
        variables: [{ name: "FormState", type: "Form", value: { name: "" } }],
        actions: [
          {
            name: "SubmitForm",
            steps: [
              {
                if: 'Trim(FormState.name) = ""',
                then: [{ feedback: '"Nama wajib diisi"', kind: "error" }],
                else: [{ assign: [{ to: "FormState.name", value: "Trim(FormState.name)" }] }, { feedback: '"Tersimpan"', kind: "success" }],
              },
            ],
          },
        ],
      },
      project,
    );
    expect(problems).toEqual([]);
    const action = elements.find((e) => e.kind === "clientAction" && e.name === "SubmitForm");
    expect(action && "nodes" in action && action.nodes.some((n) => n.type === "if" && n.props.condition === 'Trim(FormState.name) = ""')).toBe(true);
    expect(action && "edges" in action && action.edges.some((edge) => edge.port === "true")).toBe(true);
    expect(action && "edges" in action && action.edges.some((edge) => edge.port === "false")).toBe(true);
    expect(validateProject({ ...project, elements })).toEqual([]);
  });

  it("auto-layouts nested { if, then, else } branches without TrueChange layout warnings", () => {
    const project = createProject({ name: "Karsa", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const { elements, problems } = compileFrontendModel(
      {
        structures: [{ name: "Wizard", fields: [{ name: "step", type: "integer" }] }],
        variables: [{ name: "State", type: "Wizard", value: { step: 1 } }],
        actions: [
          {
            name: "NextStep",
            steps: [
              {
                if: "State.step = 1",
                then: [{ assign: [{ to: "State.step", value: "2" }] }],
                else: [
                  {
                    if: "State.step = 2",
                    then: [{ assign: [{ to: "State.step", value: "3" }] }],
                    else: [{ feedback: '"Already at final step"', kind: "info" }],
                  },
                ],
              },
            ],
          },
        ],
      },
      project,
    );
    expect(problems).toEqual([]);
    expect(validateProject({ ...project, elements })).toEqual([]);
  });

  it("creates and reuses up to 2-level feature folders for structures, blocks, shared actions, and screens", () => {
    const project = createProject({ name: "Karsa", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const { elements, folders, problems } = compileFrontendModel(
      {
        structures: [{ name: "Invoice", folder: "Checkout/Payment", fields: [{ name: "status", type: "text" }] }],
        variables: [{ name: "InvState", type: "Invoice", value: { status: "UNPAID" } }],
        blocks: [{ name: "StatusBadge", folder: "Shared", inputs: [{ name: "Label", type: "Invoice" }], widgets: [{ type: "expression", props: { value: "Label.status" } }] }],
        actions: [{ name: "MarkPaid", folder: "Checkout/Payment", steps: [{ assign: [{ to: "InvState.status", value: '"PAID"' }] }] }],
        screens: [
          {
            name: "CheckoutPage",
            route: "/checkout",
            folder: "Checkout/Payment/IgnoredDepth",
            actions: [{ name: "LocalClick", folder: "ShouldNotCreate", steps: [{ run: "MarkPaid" }] }],
            widgets: [{ type: "block", block: "StatusBadge", in: { Label: "InvState" } }],
          },
        ],
      },
      project,
    );
    expect(problems).toEqual([]);
    expect(validateProject({ ...project, elements, folders })).toEqual([]);

    const structFolder = folders.find((f) => f.scope === "logic-structures" && f.name === "Payment");
    expect(structFolder?.parentId).toBeTruthy();
    const structParent = folders.find((f) => f.id === structFolder?.parentId);
    expect(structParent?.name).toBe("Checkout");

    const blockFolder = folders.find((f) => f.scope === "blocks" && f.name === "Shared");
    expect(blockFolder).toBeTruthy();

    const actionFolder = folders.find((f) => f.scope === "client-actions" && f.name === "Payment");
    expect(actionFolder).toBeTruthy();

    // Max depth 2: IgnoredDepth should not be created
    expect(folders.some((f) => f.name === "IgnoredDepth")).toBe(false);
    // Screen-owned action must not create client-actions folder
    expect(folders.some((f) => f.name === "ShouldNotCreate")).toBe(false);

    const invStruct = elements.find((e) => e.kind === "structure" && e.name === "Invoice");
    const badgeBlock = elements.find((e) => e.kind === "block" && e.name === "StatusBadge");
    const markPaid = elements.find((e) => e.kind === "clientAction" && e.name === "MarkPaid");
    const screen = elements.find((e) => e.kind === "screen" && e.name === "CheckoutPage");
    expect(invStruct?.folderId).toBe(structFolder?.id);
    expect(badgeBlock?.folderId).toBe(blockFolder?.id);
    expect(markPaid?.folderId).toBe(actionFolder?.id);
    expect(screen?.folderId).toBe(folders.find((f) => f.scope === "screens" && f.name === "Payment")?.id);
  });

  it("applies surgical patches (classes, props) by widgetId on an existing screen without wiping widgets or metadata", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const first = compileFrontendModel(
      {
        structures: [{ name: "UiState", fields: [{ name: "title", type: "text" }] }],
        actions: [{ name: "InitHome", steps: [{ feedback: '"ready"' }] }],
        screens: [
          {
            name: "LandingPage",
            route: "/landing",
            inputs: [{ name: "Initial", type: "UiState" }],
            locals: [{ name: "LocalState", type: "UiState" }],
            handlers: { onInitialize: "InitHome" },
            widgets: [
              {
                type: "container",
                name: "Header",
                classes: "flex items-center justify-between px-4",
                children: [{ type: "text", name: "Title", props: { text: "MasihAwam" } }],
              },
              { type: "text", name: "Hero", props: { text: "Welcome" } },
            ],
          },
          {
            name: "OtherPage",
            route: "/other",
            widgets: [{ type: "text", name: "Keep", props: { text: "Stay" } }],
          },
        ],
      },
      project,
    );
    expect(first.problems).toEqual([]);
    const landingBefore = first.elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "LandingPage")!;
    const headerId = landingBefore.widgets[0]!.id;
    const titleId = landingBefore.widgets[0]!.children[0]!.id;

    const second = compileFrontendModel(
      {
        screens: [
          {
            name: "LandingPage",
            patches: [
              { widgetId: headerId, removeClasses: "px-4", addClasses: "px-6 gap-4 bg-slate-950" },
              { widgetId: titleId, props: { text: "Racik ERP" } },
            ],
          },
        ],
      },
      { ...project, elements: first.elements, folders: first.folders },
    );

    expect(second.problems).toEqual([]);
    const landingAfter = second.elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "LandingPage")!;
    expect(landingAfter.route).toBe("/landing");
    expect(landingAfter.inputs).toHaveLength(1);
    expect(landingAfter.locals).toHaveLength(1);
    expect(landingAfter.handlers.onInitialize).toBeTruthy();
    expect(landingAfter.widgets).toHaveLength(2);
    expect(landingAfter.widgets[0]!.classes).toBe("flex items-center justify-between px-6 gap-4 bg-slate-950");
    expect(landingAfter.widgets[0]!.children[0]!.props.text).toBe("Racik ERP");
    expect(landingAfter.widgets[1]!.props.text).toBe("Welcome");
    const otherAfter = second.elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "OtherPage")!;
    expect(otherAfter.widgets[0]!.props.text).toBe("Stay");
  });

  it("replaces an annotated widget with a reusable block via replaceWith patch", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const html = `<body>
      <header class="sticky top-0"><div class="mx-auto flex justify-between"><span>Racik ERP</span><button>Coba gratis</button></div></header>
      <main><p>Hero Content</p></main>
    </body>`;
    const prototypeWidgets = new Map([["/", widgetsFromHtml(html, { routes: new Set(["/"]) })]]);
    const first = compileFrontendModel(
      { screens: [{ name: "LandingPage", route: "/", from: "/" }] },
      project,
      { prototypeWidgets },
    );
    expect(first.problems).toEqual([]);
    const landingBefore = first.elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "LandingPage")!;
    const headerRowId = landingBefore.widgets[0]!.children[0]!.id;

    const second = compileFrontendModel(
      {
        structures: [{ name: "HeaderCfg", fields: [{ name: "cta", type: "text" }] }],
        variables: [{ name: "SiteCfg", type: "HeaderCfg", value: { cta: "Coba gratis" } }],
        blocks: [
          {
            name: "SiteHeader",
            folder: "Shared",
            inputs: [{ name: "CtaLabel", type: "HeaderCfg" }],
            widgets: [
              {
                type: "container",
                name: "HeaderInner",
                classes: "mx-auto flex items-center justify-between gap-6 px-6",
                children: [{ type: "expression", name: "CtaText", props: { value: "CtaLabel.cta" } }],
              },
            ],
          },
        ],
        screens: [
          {
            name: "LandingPage",
            patches: [
              {
                widgetId: headerRowId,
                replaceWith: { type: "block", block: "SiteHeader", in: { CtaLabel: "SiteCfg" } },
              },
            ],
          },
        ],
      },
      { ...project, elements: first.elements, folders: first.folders },
    );

    expect(second.problems).toEqual([]);
    expect(validateProject({ ...project, elements: second.elements, folders: second.folders })).toEqual([]);
    const landingAfter = second.elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "LandingPage")!;
    const patchedSlot = landingAfter.widgets[0]!.children[0]!;
    expect(patchedSlot.id).toBe(headerRowId);
    expect(patchedSlot.type).toBe("blockInstance");
    const siteHeader = second.elements.find((e) => e.kind === "block" && e.name === "SiteHeader")!;
    expect(patchedSlot.props.blockId).toBe(siteHeader.id);
    expect(landingAfter.widgets.length).toBe(landingBefore.widgets.length);
  });

  it("reports a problem when a patch targets a missing widgetId", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const first = compileFrontendModel(
      { screens: [{ name: "Home", route: "/", widgets: [{ type: "text", name: "T", props: { text: "Hi" } }] }] },
      project,
    );
    const second = compileFrontendModel(
      { screens: [{ name: "Home", patches: [{ widgetId: "non-existent-id", addClasses: "text-red-500" }] }] },
      { ...project, elements: first.elements, folders: first.folders },
    );
    expect(second.problems).toContain('screen Home: widget "non-existent-id" not found for patch.');
  });

  it("hoists top-level patches fallback onto the matching screen", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const html = `<body><header><div class="mx-auto flex justify-between"><span>Racik</span><button>Go</button></div></header></body>`;
    const prototypeWidgets = new Map([["/", widgetsFromHtml(html, { routes: new Set(["/"]) })]]);
    const first = compileFrontendModel(
      { screens: [{ name: "LandingPage", route: "/", from: "/" }] },
      project,
      { prototypeWidgets },
    );
    const landingBefore = first.elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "LandingPage")!;
    const headerRowId = landingBefore.widgets[0]!.children[0]!.id;

    const second = compileFrontendModel(
      {
        blocks: [{ name: "SiteHeader", folder: "Shared", widgets: [{ type: "text", name: "Brand", props: { text: "Racik" } }] }],
        screens: [{ name: "LandingPage", route: "/" }],
        patches: {
          name: "LandingPage",
          patches: [{ widgetId: headerRowId, replaceWith: { type: "block", block: "SiteHeader", in: {} } }],
        },
      } as unknown as ModelSpec,
      { ...project, elements: first.elements, folders: first.folders },
    );

    expect(second.problems).toEqual([]);
    const landingAfter = second.elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "LandingPage")!;
    expect(landingAfter.widgets[0]!.children[0]!.type).toBe("blockInstance");
  });

  it("resolves dialog props.onClose to action ID inside blocks and via widget patches", () => {
    const project = createProject({ name: "Opname", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const first = compileFrontendModel(
      {
        structures: [{ name: "DlgState", fields: [{ name: "open", type: "boolean" }] }],
        variables: [{ name: "Dlg", type: "DlgState", value: { open: false } }],
        actions: [{ name: "CloseDlg", steps: [{ assign: [{ to: "Dlg.open", value: "false" }] }] }],
        blocks: [
          {
            name: "ConfirmDialog",
            actions: [{ name: "ConfirmNo", steps: [{ feedback: '"cancelled"' }] }],
            widgets: [
              {
                type: "dialog",
                name: "ConfirmDialog",
                props: { open: "true", title: "Confirm", onClose: "ConfirmNo" },
                children: [],
              },
            ],
          },
        ],
        screens: [
          {
            name: "Tinjauan",
            route: "/tinjauan",
            widgets: [
              { type: "dialog", name: "ReviewDlg", props: { open: "Dlg.open", title: "Review" }, children: [] },
            ],
          },
        ],
      },
      project,
    );
    expect(first.problems).toEqual([]);
    expect(validateProject({ ...project, elements: first.elements, folders: first.folders })).toEqual([]);
    const confirmBlock = first.elements.find((e): e is BlockElement => e.kind === "block" && e.name === "ConfirmDialog")!;
    const confirmNo = first.elements.find((e) => e.kind === "clientAction" && e.name === "ConfirmNo")!;
    expect(confirmBlock.widgets[0]!.props.onClose).toBe(confirmNo.id);

    const tinjauan = first.elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "Tinjauan")!;
    const dlgId = tinjauan.widgets[0]!.id;
    const second = compileFrontendModel(
      {
        screens: [{ name: "Tinjauan", patches: [{ widgetId: dlgId, props: { onClose: "CloseDlg" } }] }],
      },
      { ...project, elements: first.elements, folders: first.folders },
    );
    expect(second.problems).toEqual([]);
    expect(validateProject({ ...project, elements: second.elements, folders: second.folders })).toEqual([]);
    const closeDlg = second.elements.find((e) => e.kind === "clientAction" && e.name === "CloseDlg")!;
    const tinjauanAfter = second.elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "Tinjauan")!;
    expect(tinjauanAfter.widgets[0]!.props.onClose).toBe(closeDlg.id);
  });

  it("supports surgical patches on existing blocks without rewriting widgets or wiping inputs/events", () => {
    const project = createProject({ name: "Opname", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const first = compileFrontendModel(
      {
        structures: [{ name: "Dlg", fields: [{ name: "open", type: "boolean" }] }],
        blocks: [
          {
            name: "ConfirmDialog",
            inputs: [{ name: "dlg", type: "Dlg" }],
            events: [{ name: "Confirm" }, { name: "Cancel" }],
            actions: [{ name: "ConfirmNo", steps: [{ trigger: "Cancel" }] }],
            widgets: [{ type: "dialog", name: "ConfirmDialog", props: { open: "dlg.open", title: "Confirm" }, children: [] }],
          },
        ],
      },
      project,
    );
    const blockBefore = first.elements.find((e): e is BlockElement => e.kind === "block" && e.name === "ConfirmDialog")!;
    const dlgWidgetId = blockBefore.widgets[0]!.id;

    const second = compileFrontendModel(
      {
        blocks: [{ name: "ConfirmDialog", patches: [{ widgetId: dlgWidgetId, props: { onClose: "ConfirmNo" } }] }],
      },
      { ...project, elements: first.elements, folders: first.folders },
    );
    expect(second.problems).toEqual([]);
    expect(validateProject({ ...project, elements: second.elements, folders: second.folders })).toEqual([]);
    const blockAfter = second.elements.find((e): e is BlockElement => e.kind === "block" && e.name === "ConfirmDialog")!;
    const confirmNo = second.elements.find((e) => e.kind === "clientAction" && e.name === "ConfirmNo")!;
    expect(blockAfter.inputs).toHaveLength(1);
    expect(blockAfter.events).toHaveLength(2);
    expect(blockAfter.widgets[0]!.props.onClose).toBe(confirmNo.id);
  });

  it("instantiates Toolbox components and patterns with Tailwind overrides and flags unknown refs", () => {
    const proj = project();
    const res = compileFrontendModel(
      {
        actions: [{ name: "SaveItem", steps: [{ feedback: '"Saved"', kind: "success" }] }],
        screens: [
          {
            name: "Catalog",
            route: "/catalog",
            folder: "Catalog",
            widgets: [
              { pattern: "stat-cards", addClasses: "mt-4" },
              { component: "card", name: "ItemCard" },
              { component: "button", name: "SaveBtn", props: { label: '"Save"' }, onClick: "SaveItem", addClasses: "w-full" },
            ],
          },
        ],
      },
      proj,
    );

    expect(res.problems).toEqual([]);
    const screen = res.elements.find((e): e is ScreenElement => e.kind === "screen" && e.name === "Catalog")!;
    expect(screen.widgets).toHaveLength(3);
    expect(screen.widgets[0]!.classes).toContain("mt-4");
    expect(screen.widgets[1]!.componentId).toBeTruthy();
    expect(screen.widgets[1]!.children.length).toBeGreaterThan(0);
    expect(screen.widgets[2]!.componentId).toBeTruthy();
    expect(screen.widgets[2]!.classes).toContain("w-full");

    const bad = compileFrontendModel(
      {
        screens: [
          {
            name: "Broken",
            route: "/broken",
            widgets: [
              { component: "non-existent-widget" },
              { pattern: "non-existent-pattern" },
            ],
          },
        ],
      },
      proj,
    );
    expect(bad.problems.some((p) => p.includes('unknown Toolbox component "non-existent-widget"'))).toBe(true);
    expect(bad.problems.some((p) => p.includes('unknown Toolbox pattern "non-existent-pattern"'))).toBe(true);
  });

  it("applies top-level tokens (colors, fonts, radius) onto the project's designTokens element", () => {
    const proj = createProject({ name: "TokensApp", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const res = compileFrontendModel(
      {
        tokens: {
          colors: { primary: "#0016ec", background: "#f0f1fa" },
          fonts: { sans: "'DM Sans', sans-serif", mono: "'IBM Plex Mono', monospace" },
          radius: "1.25rem",
        },
      },
      proj,
    );
    expect(res.problems).toEqual([]);
    const tokensEl = res.elements.find((e) => e.kind === "designTokens");
    expect(tokensEl?.colors.primary).toBe("#0016ec");
    expect(tokensEl?.colors.background).toBe("#f0f1fa");
    expect(tokensEl?.fonts.sans).toBe("'DM Sans', sans-serif");
    expect(tokensEl?.fonts.mono).toBe("'IBM Plex Mono', monospace");
    expect(tokensEl?.radius).toBe("1.25rem");
  });

  it("removes obsolete structures, variables, and blocks listed in remove", () => {
    const proj = createProject({ name: "RemoveApp", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const first = compileFrontendModel(
      {
        structures: [
          { name: "PageIntro", fields: [{ name: "title", type: "text" }] },
          { name: "PageIntroContent", fields: [{ name: "title", type: "text" }] },
        ],
        variables: [{ name: "OldVar", type: "text", value: "hi" }],
      },
      proj,
    );
    const second = compileFrontendModel(
      { remove: { structures: ["PageIntro"], variables: ["OldVar"] } },
      { ...proj, elements: first.elements, folders: first.folders },
    );
    expect(second.problems).toEqual([]);
    expect(second.elements.some((e) => e.kind === "structure" && e.name === "PageIntro")).toBe(false);
    expect(second.elements.some((e) => e.kind === "clientVariable" && e.name === "OldVar")).toBe(false);
    expect(second.elements.some((e) => e.kind === "structure" && e.name === "PageIntroContent")).toBe(true);
  });

  it("preserves existing block input and event IDs when a block is updated", () => {
    const base = project();
    const initial = compileFrontendModel(SPEC, base);
    const compiledProj: Project = { ...base, elements: initial.elements, folders: initial.folders };
    const firstBlock = compiledProj.elements.find((e): e is BlockElement => e.kind === "block" && e.name === "StatCard")!;
    const firstInputId = firstBlock.inputs[0]!.id;
    const firstEventId = firstBlock.events[0]!.id;

    const updated = compileFrontendModel(
      {
        blocks: [
          {
            name: "StatCard",
            inputs: [{ name: "Data", type: "Stat" }],
            events: [{ name: "Picked" }],
            widgets: [
              { type: "container", name: "Card", classes: "rounded-xl p-6", children: [{ type: "expression", name: "Label", props: { value: "Data.label" } }] },
            ],
          },
        ],
      },
      compiledProj,
    );
    expect(updated.problems).toEqual([]);
    const nextBlock = updated.elements.find((e): e is BlockElement => e.kind === "block" && e.name === "StatCard")!;
    expect(nextBlock.inputs[0]!.id).toBe(firstInputId);
    expect(nextBlock.events[0]!.id).toBe(firstEventId);
    const errors = validateProject({ ...compiledProj, elements: updated.elements }).filter((i) => i.severity === "error").map((i) => i.message);
    expect(errors).toEqual([]);
  });
});

