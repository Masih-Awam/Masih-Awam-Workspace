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
});

