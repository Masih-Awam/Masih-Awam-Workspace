import { describe, expect, it } from "vitest";
import { createProject } from "@/domain/factories";
import { compileFrontendModel } from "@/domain/frontend-model";
import { parseHtml, resolveClasses, themeOf, widgetsFromHtml } from "@/domain/html-to-widgets";
import type { Widget } from "@/domain/model";
import { validateProject } from "@/domain/validate";

const PAGE = `<!doctype html><html><head>
<script>tailwind.config = { theme: { extend: { colors: { canvas: '#0b1413', mint: { 500: '#2dd4a7', DEFAULT: '#2dd4a7' } }, fontFamily: { display: ['Sora', 'sans-serif'] } } } }</script>
<style>:root{--accent:#2dd4a7;--canvas:#0b1413} body{background:var(--canvas);color:#e6f2ef;font-family:'DM Sans',sans-serif} .card{border:1px solid var(--accent);border-radius:12px} .card:hover{background:#111}</style></head>
<body class="bg-canvas text-white min-h-screen">
  <aside class="w-60 flex flex-col"><a href="/produksi" class="px-3 text-mint-500">Produksi</a><a href="https://x.dev">Luar</a></aside>
  <main><h1 class="font-display text-2xl card">Produksi</h1><p>Total <b>24</b> bahan &amp; lainnya</p>
  <button class="bg-mint px-4"><i data-lucide="play"></i> Mulai</button><button class="bg-mint">Simpan</button>
  <input placeholder="Cari bahan" class="border-[var(--accent)]">
  <table class="w-full"><tr><th>Nama</th><td>Nastar</td></tr></table></main>
  <script>document.title='x'</script></body></html>`;

const walk = (ws: Widget[]): Widget[] => ws.flatMap((w) => [w, ...walk(w.children)]);

describe("parseHtml and themeOf", () => {
  it("reads the Tailwind colors, fonts, :root variables and the prototype's own CSS rules", () => {
    const { scripts, styles } = parseHtml(PAGE);
    const theme = themeOf(scripts, styles);
    expect(theme.colors).toEqual(expect.objectContaining({ canvas: "#0b1413", "mint-500": "#2dd4a7", mint: "#2dd4a7" }));
    expect(theme.fonts.display).toBe("Sora");
    expect(theme.vars["--accent"]).toBe("#2dd4a7");
    expect(theme.tags.body).toContain("[background:#0b1413]");
    expect(theme.rules.card).toContain("hover:[background:#111]");
  });

  it("writes the prototype's own names as values in class lists", () => {
    const parsed = parseHtml(PAGE);
    const theme = themeOf(parsed.scripts, parsed.styles);
    expect(resolveClasses("bg-canvas md:text-mint-500/50 font-display text-sm", theme)).toBe("bg-[#0b1413] md:text-[#2dd4a7]/50 font-['Sora'] text-sm");
  });
});

describe("widgetsFromHtml", () => {
  const widgets = widgetsFromHtml(PAGE, { routes: new Set(["/produksi"]) });
  const all = walk(widgets);

  it("keeps the page's body classes and CSS on the outermost container", () => {
    expect(widgets).toHaveLength(1);
    expect(widgets[0]!.classes).toContain("bg-[#0b1413] text-white min-h-screen");
    expect(widgets[0]!.classes).toContain("[font-family:'DM_Sans',sans-serif]");
  });

  it("keeps the words and the classes of what it translates", () => {
    const heading = all.find((w) => w.props.text === '"Produksi"' && w.classes?.includes("text-2xl"))!;
    expect(heading.classes).toContain("font-['Sora']");
    expect(heading.classes).toContain("[border:1px_solid_#2dd4a7]");
    expect(all.some((w) => w.props.text === '"Total 24 bahan & lainnya"')).toBe(true);
  });

  it("makes a link only for a route the project has, and a button of every button", () => {
    expect(all.filter((w) => w.type === "link").map((w) => w.props.to)).toEqual(["/produksi"]);
    expect(all.some((w) => w.props.text === '"Luar"')).toBe(true);
    expect(all.filter((w) => w.type === "button").map((w) => w.props.label)).toEqual(["", '"Simpan"']);
  });

  it("turns icons into icon widgets, inputs into inputs, and drops scripts", () => {
    const icon = all.find((w) => w.type === "icon")!;
    expect(icon.props.name).toBe('"play"');
    expect(all.find((w) => w.type === "input")!.props.placeholder).toBe('"Cari bahan"');
    expect(JSON.stringify(widgets)).not.toContain("document.title");
  });

  it("registers prototype img elements as assets when registerAsset is provided, and translates <dialog>", () => {
    const seen: string[] = [];
    const ws = walk(
      widgetsFromHtml(
        '<body><img src="https://example.com/hero.jpg" alt="Hero"><dialog class="hidden p-4" data-title="Confirm"><p>Sure?</p></dialog></body>',
        {
          routes: new Set(),
          registerAsset: ({ src }) => {
            seen.push(src);
            return "asset-1";
          },
        },
      ),
    );
    expect(seen).toEqual(["https://example.com/hero.jpg"]);
    const img = ws.find((w) => w.type === "image")!;
    expect(img.props.asset).toBe("asset-1");
    expect(img.props.src).toBeUndefined();
    const dlg = ws.find((w) => w.type === "dialog")!;
    expect(dlg.props.open).toBe("False");
    expect(dlg.props.title).toBe('"Confirm"');
    expect(dlg.classes).not.toContain("hidden");
  });

  it("keeps an SVG icon's own attribute names and the color it was drawn in", () => {
    const [page] = widgetsFromHtml('<body><svg xmlns="http://www.w3.org/2000/svg" data-color="rgb(1, 2, 3)" viewBox="0 0 24 24" stroke="currentColor"><path d="M1 1"/></svg></body>', { routes: new Set() });
    const src = decodeURIComponent(JSON.parse(page!.children[0]!.props.src!).replace("data:image/svg+xml;utf8,", ""));
    expect(src).toContain('viewBox="0 0 24 24"');
    expect(src).toContain("rgb(1, 2, 3)");
    expect(src).not.toContain("currentColor");
    expect(src.match(/xmlns=/g)).toHaveLength(1);
  });

  it("keeps an element's style attribute as classes and a dot drawn by an empty span", () => {
    const ws = widgetsFromHtml('<body><h1 class="font-bold" style="font-size:clamp(2.5rem,6vw,5rem);display:none">Judul</h1><p><span class="h-1.5 w-1.5 rounded-full bg-accent"></span>Eyebrow</p></body>', { routes: new Set() });
    const all2 = walk(ws);
    expect(all2.find((w) => w.props.text === '"Judul"')!.classes).toContain("[font-size:clamp(2.5rem,6vw,5rem)]");
    const eyebrow = all2.find((w) => w.name === "p")!;
    expect(eyebrow.type).toBe("container");
    expect(eyebrow.children.map((c) => c.classes)).toContain("inline h-1.5 w-1.5 rounded-full bg-accent");
  });

  it("applies a rule written for several classes at once, and wraps a link around what it holds", () => {
    const html = '<style>.nav-item{display:flex}.nav-item.is-active{background:rgba(1,2,3,.15)}</style><body><a href="/produksi" class="nav-item is-active"><i data-lucide="box"></i><span>Produksi</span></a><a href="/produksi" class="nav-item">Lain</a></body>';
    const ws = walk(widgetsFromHtml(html, { routes: new Set(["/produksi"]) }));
    const links = ws.filter((w) => w.type === "link");
    expect(links).toHaveLength(2);
    expect(links[0]!.children.length).toBeGreaterThan(0);
    expect(links[0]!.classes).toContain("[background:rgba(1,2,3,.15)]");
    expect(links[1]!.classes).not.toContain("[background:rgba(1,2,3,.15)]");
    expect(links[0]!.classes).toContain("w-full");
  });

  it("applies rules for an element inside another and for an attribute, and keeps a styled span on its own", () => {
    const html = '<style>.tbl td{padding:8px 12px}.navlink[aria-current="page"]{background:#111}.chip > svg{width:14px}</style><body><table class="tbl"><tr><td>Satu</td></tr></table><a href="/produksi" class="navlink" aria-current="page">Ya</a><a href="/produksi" class="navlink">Tidak</a><div class="flex"><span class="num text-3xl">5</span> bahan</div></body>';
    const ws = walk(widgetsFromHtml(html, { routes: new Set(["/produksi"]) }));
    expect(ws.find((w) => w.name === "td")!.classes).toContain("[padding:8px_12px]");
    const links = ws.filter((w) => w.type === "link");
    expect(links[0]!.classes).toContain("[background:#111]");
    expect(links[1]!.classes).not.toContain("[background:#111]");
    const five = ws.find((w) => w.props.text === "5")!;
    expect(five.classes).toContain("text-3xl");
    expect(ws.find((w) => w.props.text === '" bahan"')!.classes).toContain("inline");
  });

  it("lets a utility on the element win over the same property from the page's CSS", () => {
    const ws = walk(widgetsFromHtml('<style>.field{padding:0 12px;color:#fff;height:40px}</style><body><input class="field pl-9 h-10" placeholder="Cari"></body>', { routes: new Set() }));
    const input = ws.find((w) => w.type === "input")!;
    expect(input.classes).toContain("pl-9");
    expect(input.classes).not.toContain("[padding:0_12px]");
    expect(input.classes).not.toContain("[height:40px]");
    expect(input.classes).toContain("[color:#fff]");
  });

  it("keeps only the last of the page's rules for one property", () => {
    const ws = walk(widgetsFromHtml('<style>[role="tab"]{background:transparent;color:#999}[role="tab"][aria-selected="true"]{background:#2dd4a7}</style><body><div role="tab" aria-selected="true">Semua</div></body>', { routes: new Set() }));
    const tab = ws.find((w) => w.name === "div" && w.props.text === '"Semua"')!;
    expect(tab.classes).toContain("[background:#2dd4a7]");
    expect(tab.classes).not.toContain("[background:transparent]");
    expect(tab.classes).toContain("[color:#999]");
  });

  it("does not turn a span the page's CSS made a flex row into an inline one", () => {
    const ws = walk(widgetsFromHtml('<style>.chip{display:inline-flex;gap:6px}</style><body><span class="chip"><i data-lucide="check"></i>Aman</span><span>Biasa</span></body>', { routes: new Set() }));
    const chip = ws.find((w) => w.classes?.includes("chip"))!;
    expect(chip.classes).toContain("[display:inline-flex]");
    expect(chip.classes?.split(" ")).not.toContain("inline");
    expect(ws.find((w) => w.props.text === '"Biasa"')!.classes?.split(" ")).toContain("inline");
  });

  it("keeps a button's icon and words together and lets a screen bind its action", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const translated = widgetsFromHtml('<body><button class="b"><i data-lucide="plus"></i>Buat PO</button><button>Lain</button></body>', { routes: new Set() });
    expect(walk(translated).find((w) => w.type === "button" && w.children.length > 0)).toBeTruthy();
    const { elements, problems } = compileFrontendModel(
      {
        structures: [{ name: "Box", fields: [{ name: "n", type: "integer" }] }],
        variables: [{ name: "Cart", type: "Box", value: { n: 0 } }],
        actions: [{ name: "BuatPO", steps: [{ assign: [{ to: "Cart.n", value: "1" }] }] }],
        screens: [{ name: "Home", route: "/", from: "/", bind: [{ text: "buat po", action: "BuatPO" }, { text: "tidak ada", action: "BuatPO" }, { text: "lain", action: "Buat" }] }],
      },
      project,
      { prototypeWidgets: new Map([["/", translated]]) },
    );
    const home = elements.find((e) => e.kind === "screen" && e.name === "Home");
    const buttons = walk(home && "widgets" in home ? home.widgets : []).filter((w) => w.type === "button");
    expect(buttons.filter((b) => b.props.onClick)).toHaveLength(2);
    expect(problems.join("\n")).toContain('no button says "tidak ada"');
    expect(validateProject({ ...project, elements }).filter((i) => i.severity === "error").map((i) => i.message)).toEqual([]);
  });

  it("keeps a table a table", () => {
    const table = all.find((w) => w.name === "table")!;
    expect(table.classes).toContain("table");
    expect(all.find((w) => w.name === "tr")!.classes).toContain("table-row");
    expect(all.find((w) => w.name === "td")!.classes).toContain("table-cell");
  });
});

describe("a model screen that is a prototype screen", () => {
  it("takes the translated prototype as its widgets and passes the project's checks", () => {
    const project = createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const translated = widgetsFromHtml(PAGE, { routes: new Set(["/produksi"]) });
    const { elements, problems } = compileFrontendModel(
      { screens: [{ name: "Produksi", route: "/produksi", from: "/produksi" }, { name: "Gone", route: "/gone", from: "/nope" }] },
      project,
      { prototypeWidgets: new Map([["/produksi", translated]]) },
    );
    expect(problems.join("\n")).toContain('no screen at "/nope"');
    const screen = elements.find((e) => e.kind === "screen" && e.name === "Produksi");
    expect(screen && "widgets" in screen ? screen.widgets : []).toHaveLength(1);
    const errors = validateProject({ ...project, elements }).filter((i) => i.severity === "error" && !/Gone/.test(i.message)).map((i) => i.message);
    expect(errors).toEqual([]);
  });

  it("emits dual-theme dark: classes, themeToggle, native select/textarea, lucide/currentColor svg, and asset-backed images", () => {
    const registered: { src: string; alt?: string }[] = [];
    const html = `
      <style>
        :root { --surface: #ffffff; --ink: #111827; }
        [data-theme="dark"] { --surface: #09090b; --ink: #f4f4f5; }
        .card { background-color: var(--surface); color: var(--ink); }
      </style>
      <body>
        <div class="card">
          <div class="bg-[var(--surface)]">inner</div>
          <button data-theme-toggle aria-label="Toggle theme"><svg class="lucide lucide-sun"></svg></button>
          <svg class="text-[#2563eb]" viewBox="0 0 24 24"><path fill="currentColor" d="M0 0h24v24H0z"/></svg>
          <textarea rows="4" placeholder="Notes"></textarea>
          <select><option value="id">Indonesia</option><option value="en">English</option></select>
          <input type="email" placeholder="Email" />
          <img src="data:image/png;base64,iVBORw0KGgo=" alt="Hero" />
        </div>
      </body>
    `;
    const ws = walk(
      widgetsFromHtml(html, {
        routes: new Set(),
        registerAsset: (input) => {
          registered.push(input);
          return "asset-hero-1";
        },
      }),
    );

    const card = ws.find((w) => w.classes?.includes("card"))!;
    expect(card.classes).toContain("[background-color:#ffffff]");
    expect(card.classes).toContain("dark:[background-color:#09090b]");
    const innerDiv = ws.find((w) => w.classes?.includes("bg-[#ffffff]"))!;
    expect(innerDiv.classes).toContain("dark:bg-[#09090b]");

    const toggleBtn = ws.find((w) => w.type === "button")!;
    expect(toggleBtn.props.themeToggle).toBe("true");

    const lucideIcon = ws.find((w) => w.type === "icon")!;
    expect(lucideIcon.props.name).toBe('"sun"');

    const customSvg = ws.find((w) => w.type === "image" && w.name === "icon")!;
    expect(decodeURIComponent(customSvg.props.src ?? "")).toContain("#2563eb");
    expect(decodeURIComponent(customSvg.props.src ?? "")).not.toContain("#e6f2ef");

    const textarea = ws.find((w) => w.type === "input" && w.props.inputType === "textarea")!;
    expect(textarea.props.rows).toBe("4");

    const select = ws.find((w) => w.type === "input" && w.props.inputType === "select")!;
    expect(JSON.parse(select.props.options ?? "[]")).toEqual([
      { value: "id", label: "Indonesia" },
      { value: "en", label: "English" },
    ]);

    const email = ws.find((w) => w.type === "input" && w.props.inputType === "email")!;
    expect(email.props.placeholder).toBe('"Email"');

    const img = ws.find((w) => w.type === "image" && w.name === "image")!;
    expect(img.props.asset).toBe("asset-hero-1");
    expect(img.props.src).toBeUndefined();
    expect(registered).toHaveLength(1);
    expect(registered[0]?.src).toBe("data:image/png;base64,iVBORw0KGgo=");
  });

  it("preserves hash anchor links (#section), section domId, and themeBtn aria-label toggle", () => {
    const html = `<body>
      <header><a href="#studio">Studio</a><button id="themeBtn" aria-label="Toggle theme">Theme</button></header>
      <section id="studio"><p>Studio section</p></section>
    </body>`;
    const ws = walk(widgetsFromHtml(html, { routes: new Set() }));
    const link = ws.find((w) => w.type === "link")!;
    expect(link.props.href).toBe("#studio");
    expect(link.props.label).toBe('"Studio"');
    const themeBtn = ws.find((w) => w.type === "button")!;
    expect(themeBtn.props.themeToggle).toBe("true");
    const section = ws.find((w) => w.name === "section")!;
    expect(section.props.domId).toBe("studio");
  });
});
