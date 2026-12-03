package react

import (
	"encoding/json"
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"sort"
	"strconv"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func reactFeatureBase(proj ir.IRProject, folderID string) string {
	fp := proj.FolderPath(folderID)
	if fp == "" {
		return "src/shared"
	}
	return "src/features/" + fp
}

type reactPlacement struct {
	base   string
	subdir string
}

func resolveReactActionLocations(proj ir.IRProject) map[string]reactPlacement {
	locs := make(map[string]reactPlacement, len(proj.ClientActions))
	screenByID := make(map[string]ir.IRScreen, len(proj.Screens))
	for _, sc := range proj.Screens {
		screenByID[sc.ID] = sc
	}
	blockByID := make(map[string]ir.IRBlock, len(proj.Blocks))
	for _, bl := range proj.Blocks {
		blockByID[bl.ID] = bl
	}

	// 1. Explicit folder or owner screen/block inheritance
	for _, act := range proj.ClientActions {
		if act.FolderID != "" {
			locs[act.ID] = reactPlacement{base: reactFeatureBase(proj, act.FolderID)}
			continue
		}
		if act.OwnerID != "" {
			if sc, ok := screenByID[act.OwnerID]; ok {
				base := reactFeatureBase(proj, sc.FolderID)
				subdir := ""
				if base == "src/shared" {
					subdir = ir.ToKebab(sc.Name)
				}
				locs[act.ID] = reactPlacement{base: base, subdir: subdir}
				continue
			}
			if bl, ok := blockByID[act.OwnerID]; ok {
				base := reactFeatureBase(proj, bl.FolderID)
				subdir := ""
				if base == "src/shared" {
					subdir = ir.ToKebab(bl.Name)
				}
				locs[act.ID] = reactPlacement{base: base, subdir: subdir}
				continue
			}
		}
	}

	// 2. Single-feature caller inference for unfoldered, unowned shared actions
	// Iterate until fixed point so helper chains (e.g. Screen -> ActionA -> ActionB) propagate cleanly.
	for pass := 0; pass < 4; pass++ {
		callers := map[string]map[string]bool{}
		addCaller := func(actionID, base string) {
			if actionID == "" || base == "" || base == "src/shared" {
				return
			}
			if callers[actionID] == nil {
				callers[actionID] = map[string]bool{}
			}
			callers[actionID][base] = true
		}

		for _, sc := range proj.Screens {
			base := reactFeatureBase(proj, sc.FolderID)
			for _, actionID := range sc.Handlers {
				addCaller(actionID, base)
			}
		}
		for _, act := range proj.ClientActions {
			callerBase := locs[act.ID].base
			for _, n := range act.Nodes {
				if targetID := n.Props["actionId"]; targetID != "" {
					addCaller(targetID, callerBase)
				}
			}
		}

		changed := false
		for _, act := range proj.ClientActions {
			if _, fixed := locs[act.ID]; fixed {
				continue
			}
			if bases := callers[act.ID]; len(bases) == 1 {
				for onlyBase := range bases {
					locs[act.ID] = reactPlacement{base: onlyBase}
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}

	// 3. Remaining cross-feature / global actions live in src/shared
	for _, act := range proj.ClientActions {
		if _, ok := locs[act.ID]; !ok {
			locs[act.ID] = reactPlacement{base: "src/shared"}
		}
	}
	return locs
}

func resolveReactStructureLocations(proj ir.IRProject, actionLocs map[string]reactPlacement) map[string]string {
	locs := make(map[string]string, len(proj.Structures))
	refs := map[string]map[string]bool{}
	addParamRefs := func(params []ir.IRParam, base string) {
		if base == "" || base == "src/shared" {
			return
		}
		for _, p := range params {
			sid := p.RefStructureID
			if sid == "" && p.Item != nil {
				sid = p.Item.RefStructureID
			}
			if sid != "" {
				if refs[sid] == nil {
					refs[sid] = map[string]bool{}
				}
				refs[sid][base] = true
			}
		}
	}

	for _, sc := range proj.Screens {
		base := reactFeatureBase(proj, sc.FolderID)
		addParamRefs(sc.Inputs, base)
		addParamRefs(sc.Locals, base)
	}
	for _, bl := range proj.Blocks {
		base := reactFeatureBase(proj, bl.FolderID)
		addParamRefs(bl.Inputs, base)
		addParamRefs(bl.Locals, base)
	}
	for _, act := range proj.ClientActions {
		base := actionLocs[act.ID].base
		addParamRefs(act.Inputs, base)
		addParamRefs(act.Outputs, base)
		addParamRefs(act.Locals, base)
	}

	for _, st := range proj.Structures {
		if st.FolderID != "" {
			locs[st.ID] = reactFeatureBase(proj, st.FolderID)
			continue
		}
		if bases := refs[st.ID]; len(bases) == 1 {
			for onlyBase := range bases {
				locs[st.ID] = onlyBase
			}
		} else {
			locs[st.ID] = "src/shared"
		}
	}
	return locs
}

// GenerateReact emits a complete Vite + React 19 + TypeScript project using feature-based foldering
// (`src/features/<feature>/{pages,components,actions,types}/` + `src/shared/`).
func Generate(proj ir.IRProject) ([]toolchain.File, error) {
	actionLocs := resolveReactActionLocations(proj)
	structLocs := resolveReactStructureLocations(proj, actionLocs)

	files := []toolchain.File{
		{Path: "package.json", Content: emitReactPackageJSON(proj)},
		{Path: "tsconfig.json", Content: emitReactTSConfig()},
		{Path: "biome.json", Content: ir.EmitBiomeConfig()},
		{Path: "vite.config.ts", Content: emitReactViteConfig()},
		{Path: "vitest.config.ts", Content: emitReactVitestConfig()},
		{Path: "index.html", Content: emitReactIndexHTML(proj)},
		{Path: "server.mjs", Content: emitReactServerMJS()},
		{Path: "src/shared/lib/env.ts", Content: emitReactEnvTS(proj)},
		{Path: "src/shared/types/screen.ts", Content: emitReactScreenPropsTS()},
		{Path: "src/shared/types/variables.ts", Content: emitReactVariablesTypesTS(proj)},
		{Path: "src/shared/services/api.ts", Content: emitReactServicesAPI(proj)},
	}

	var barrelItems []reactBarrelItem

	typeFiles, typeBarrels := emitReactFeatureTypes(proj, structLocs)
	files = append(files, typeFiles...)
	barrelItems = append(barrelItems, typeBarrels...)

	blockFiles, blockBarrels := emitReactBlocks(proj)
	files = append(files, blockFiles...)
	barrelItems = append(barrelItems, blockBarrels...)

	actionFiles, actionMetas := emitReactActions(proj, actionLocs)
	files = append(files, actionFiles...)
	for _, am := range actionMetas {
		barrelItems = append(barrelItems, reactBarrelItem{
			base:   am.Base,
			tsPath: am.FilePath,
			clause: fmt.Sprintf("export { %s }", am.FnName),
		})
	}
	files = append(files, toolchain.File{Path: "src/actions/index.ts", Content: emitReactActionsIndex(actionMetas)})

	screenFiles, screenMeta := emitReactScreens(proj)
	files = append(files, screenFiles...)
	for _, sm := range screenMeta {
		barrelItems = append(barrelItems, reactBarrelItem{
			base:   reactFeatureBase(proj, sm.FolderID),
			tsPath: sm.FilePath,
			clause: fmt.Sprintf("export { %s }", sm.CompName),
		})
	}

	files = append(files, emitReactFeatureBarrels(barrelItems)...)
	files = append(files,
		toolchain.File{Path: "src/pages/index.ts", Content: emitReactPagesIndex(screenMeta)},
		toolchain.File{Path: "src/App.tsx", Content: emitReactAppTSX(proj, screenMeta)},
		toolchain.File{Path: "src/main.tsx", Content: emitReactMainTSX()},
	)
	files = append(files, emitReactVitestTests(proj, screenMeta)...)
	if len(proj.UIUXImports) > 0 {
		refBytes, refErr := json.MarshalIndent(map[string]any{
			"uiuxReferences": proj.UIUXImports,
		}, "", "  ")
		if refErr == nil {
			files = append(files, toolchain.File{
				Path:    "uiux-reference.json",
				Content: string(refBytes) + "\n",
			})
		}
	}

	// Deduplicate deterministically
	seen := make(map[string]int, len(files))
	out := make([]toolchain.File, 0, len(files))
	for _, f := range files {
		if idx, exists := seen[f.Path]; exists {
			out[idx] = f
			continue
		}
		seen[f.Path] = len(out)
		out = append(out, f)
	}
	return out, nil
}

type reactBarrelItem struct {
	base   string
	tsPath string
	clause string
}

func emitReactFeatureBarrels(items []reactBarrelItem) []toolchain.File {
	byBase := map[string][]reactBarrelItem{}
	featureBases := map[string]bool{}
	for _, it := range items {
		byBase[it.base] = append(byBase[it.base], it)
		if it.base != "src/shared" {
			featureBases[it.base] = true
		}
	}

	var files []toolchain.File

	// Shared barrel
	sharedIdx := "src/shared/index.ts"
	var sb strings.Builder
	sb.WriteString(ir.GeneratedHeader)
	sb.WriteString("export * from \"./lib/env.js\";\n")
	sb.WriteString("export * from \"./services/api.js\";\n")
	sb.WriteString("export * from \"./types/screen.js\";\n")
	sb.WriteString("export * from \"./types/variables.js\";\n")
	for _, it := range byBase["src/shared"] {
		rel := ir.RelativeImport(sharedIdx, strings.TrimSuffix(it.tsPath, ".ts")+".js")
		rel = strings.TrimSuffix(rel, ".tsx")
		if strings.HasSuffix(it.tsPath, ".tsx") {
			rel = strings.TrimSuffix(ir.RelativeImport(sharedIdx, it.tsPath), ".tsx") + ".js"
		}
		sb.WriteString(fmt.Sprintf("%s from %q;\n", it.clause, rel))
	}
	files = append(files, toolchain.File{Path: sharedIdx, Content: sb.String()})

	// Feature barrels
	sortedBases := make([]string, 0, len(featureBases))
	for base := range featureBases {
		sortedBases = append(sortedBases, base)
	}
	sort.Strings(sortedBases)
	for _, base := range sortedBases {
		idxPath := base + "/index.ts"
		var fb strings.Builder
		fb.WriteString(ir.GeneratedHeader)
		for _, it := range byBase[base] {
			targetJS := strings.TrimSuffix(strings.TrimSuffix(it.tsPath, ".tsx"), ".ts") + ".js"
			rel := ir.RelativeImport(idxPath, targetJS)
			fb.WriteString(fmt.Sprintf("%s from %q;\n", it.clause, rel))
		}
		files = append(files, toolchain.File{Path: idxPath, Content: fb.String()})
	}
	return files
}

func emitReactPackageJSON(proj ir.IRProject) string {
	slug := proj.Slug
	if slug == "" {
		slug = "masih-awam-frontend"
	}
	return fmt.Sprintf(`{
  "name": %s,
  "version": "1.0.0",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "vite build",
    "preview": "vite preview",
    "start": "node server.mjs",
    "typecheck": "tsc --noEmit",
    "lint": "biome check .",
    "test": "vitest run"
  },
  "dependencies": {
%s
  },
  "devDependencies": {
%s
  }
}
`, strconv.Quote(slug),
		toolchain.PackageJSONDeps(false, []string{"react", "react-dom"}),
		toolchain.PackageJSONDeps(true, []string{"@biomejs/biome", "@types/react", "@types/react-dom", "@vitejs/plugin-react", "typescript", "vite", "vitest"}))
}

func emitReactTSConfig() string {
	return `{
  "compilerOptions": {
    "target": "ES2023",
    "module": "ESNext",
    "moduleResolution": "bundler",
    "jsx": "react-jsx",
    "strict": true,
    "esModuleInterop": true,
    "skipLibCheck": true,
    "noEmit": true,
    "types": ["node"]
  },
  "include": ["src", "tests"]
}
`
}

func emitReactViteConfig() string {
	return ir.GeneratedHeader + `import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react()],
  base: "./",
});
`
}

func emitReactVitestConfig() string {
	return ir.GeneratedHeader + `import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    environment: "node",
    include: ["tests/**/*.test.ts"],
  },
});
`
}

func emitReactIndexHTML(proj ir.IRProject) string {
	title := proj.Name
	if strings.TrimSpace(title) == "" {
		title = "Masih Awam App"
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>%s</title>
    <script src="https://cdn.tailwindcss.com"></script>
    <script src="env.js"></script>
  </head>
  <body class="bg-white text-zinc-900 antialiased">
    <div id="root"></div>
    <script type="module" src="/src/main.tsx"></script>
  </body>
</html>
`, ir.HTMLEscapeText(title))
}

func emitReactServerMJS() string {
	return ir.GeneratedHeader + `import { existsSync, readFileSync, statSync } from "node:fs";
import { createServer } from "node:http";
import { extname, join, normalize, resolve } from "node:path";

const distDir = resolve("dist");
const host = process.env.HOST || "127.0.0.1";
const port = Number(process.env.PORT || 3000);
const basePath = (process.env.BASE_PATH || "").replace(/\/+$/, "");

const MIME_TYPES = {
  ".html": "text/html; charset=utf-8",
  ".js": "application/javascript; charset=utf-8",
  ".mjs": "application/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg",
  ".ico": "image/x-icon",
  ".woff2": "font/woff2",
};

function stripBase(urlPath) {
  if (basePath && urlPath.startsWith(basePath)) {
    const rest = urlPath.slice(basePath.length);
    return rest || "/";
  }
  return urlPath || "/";
}

const server = createServer((req, res) => {
  const rawUrl = req.url || "/";
  const pathname = rawUrl.split("?")[0] || "/";
  const relPath = stripBase(pathname);

  if (relPath === "/healthz") {
    res.writeHead(200, { "Content-Type": "application/json" });
    res.end(JSON.stringify({ ok: true }));
    return;
  }

  const candidatePath = relPath === "/" ? "index.html" : relPath.replace(/^\/+/, "");
  const safePath = normalize(candidatePath).replace(/^(\.\.[/\\])+/, "");
  const fullPath = resolve(distDir, safePath);

  let target = fullPath;
  if (!fullPath.startsWith(distDir) || !existsSync(fullPath) || statSync(fullPath).isDirectory()) {
    target = join(distDir, "index.html");
  }

  try {
    const body = readFileSync(target);
    const mime = MIME_TYPES[extname(target)] || "application/octet-stream";
    res.writeHead(200, { "Content-Type": mime });
    res.end(body);
  } catch {
    res.writeHead(404, { "Content-Type": "text/plain" });
    res.end("Not found");
  }
});

server.listen(port, host, () => {
  console.log("Frontend server listening on http://" + host + ":" + port);
});
`
}

func emitReactEnvTS(proj ir.IRProject) string {
	defaults := map[string]string{}
	for _, env := range proj.Environments {
		if strings.TrimSpace(env.Name) != "" {
			defaults[strings.TrimSpace(env.Name)] = env.Value
		}
	}
	rawDefaults, err := json.MarshalIndent(defaults, "", "  ")
	if err != nil {
		rawDefaults = []byte("{}")
	}
	return fmt.Sprintf(`%sdeclare global {
  var __ENV__: Record<string, string> | undefined;
}

export const ENV_DEFAULTS: Record<string, string> = %s;

export function getEnv(name: string, fallback = ""): string {
  const runtimeEnv = typeof globalThis !== "undefined" ? globalThis.__ENV__ : undefined;
  if (runtimeEnv && typeof runtimeEnv[name] === "string") {
    return runtimeEnv[name];
  }
  return ENV_DEFAULTS[name] ?? fallback;
}
`, ir.GeneratedHeader, string(rawDefaults))
}

func emitReactScreenPropsTS() string {
	return ir.GeneratedHeader + `export interface ScreenProps {
  onNavigate: (route: string) => void;
}
`
}

func reactTSType(p ir.IRParam) string {
	switch strings.ToLower(p.DataType) {
	case "integer", "longinteger", "long_integer", "decimal", "currency":
		return "number"
	case "boolean":
		return "boolean"
	case "list":
		return "unknown[]"
	case "record", "structure":
		return "Record<string, unknown>"
	default:
		return "string"
	}
}

func emitReactVariablesTypesTS(proj ir.IRProject) string {
	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	b.WriteString("export interface AppClientVariables {\n")
	for _, cv := range proj.ClientVariables {
		field := ir.ToCamel(cv.Name)
		if field == "" {
			continue
		}
		b.WriteString(fmt.Sprintf("  %s?: %s;\n", field, reactTSType(cv)))
	}
	b.WriteString("}\n\n")
	b.WriteString("export interface AppSessionVariables {\n")
	for _, sv := range proj.SessionVariables {
		field := ir.ToCamel(sv.Name)
		if field == "" {
			continue
		}
		b.WriteString(fmt.Sprintf("  %s?: %s;\n", field, reactTSType(sv)))
	}
	b.WriteString("}\n")
	return b.String()
}

func emitReactFeatureTypes(proj ir.IRProject, structLocs map[string]string) ([]toolchain.File, []reactBarrelItem) {
	used := map[string]bool{}
	var files []toolchain.File
	var barrels []reactBarrelItem
	for _, st := range proj.Structures {
		name := uniqueIdent(ir.ToPascal(st.Name), "Structure", used)
		base := structLocs[st.ID]
		if base == "" {
			base = reactFeatureBase(proj, st.FolderID)
		}
		filePath := ir.JoinFilePath(base, "types", ir.ToKebab(st.Name)+".type.ts")
		var b strings.Builder
		b.WriteString(ir.GeneratedHeader)
		b.WriteString(fmt.Sprintf("export interface %s {\n", name))
		for _, attr := range st.Attributes {
			field := ir.ToCamel(attr.Name)
			if field == "" {
				field = "field"
			}
			b.WriteString(fmt.Sprintf("  %s?: %s;\n", field, reactTSType(attr)))
		}
		b.WriteString("}\n")
		files = append(files, toolchain.File{Path: filePath, Content: b.String()})
		barrels = append(barrels, reactBarrelItem{
			base:   base,
			tsPath: filePath,
			clause: fmt.Sprintf("export type { %s }", name),
		})
	}
	return files, barrels
}

func emitReactBlocks(proj ir.IRProject) ([]toolchain.File, []reactBarrelItem) {
	used := map[string]bool{}
	var files []toolchain.File
	var barrels []reactBarrelItem
	for _, bl := range proj.Blocks {
		comp := uniqueIdent(ir.ToPascal(bl.Name), "BlockComponent", used)
		filePath := ir.JoinFilePath(reactFeatureBase(proj, bl.FolderID), "components", comp+".tsx")
		var b strings.Builder
		b.WriteString(ir.GeneratedHeader)
		b.WriteString(fmt.Sprintf("export function %s() {\n", comp))
		b.WriteString("  const onNavigate = (_route: string) => {};\n")
		b.WriteString("  void onNavigate;\n")
		b.WriteString("  return (\n")
		b.WriteString("    <div className=\"space-y-3\">\n")
		if len(bl.Widgets) == 0 {
			b.WriteString(fmt.Sprintf("      <span>%s</span>\n", ir.HTMLEscapeText(bl.Name)))
		} else {
			for _, w := range bl.Widgets {
				emitWidgetJSX(&b, w, "      ")
			}
		}
		b.WriteString("    </div>\n")
		b.WriteString("  );\n")
		b.WriteString("}\n")
		files = append(files, toolchain.File{Path: filePath, Content: b.String()})
		barrels = append(barrels, reactBarrelItem{
			base:   reactFeatureBase(proj, bl.FolderID),
			tsPath: filePath,
			clause: fmt.Sprintf("export { %s }", comp),
		})
	}
	return files, barrels
}

func emitReactServicesAPI(proj ir.IRProject) string {
	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	b.WriteString(`import { getEnv } from "../lib/env.js";

export interface ApiResponse<T = unknown> {
  ok: boolean;
  status: number;
  data: T | null;
}

export async function callServiceApi<T = unknown>(
  envKey: string,
  path: string,
  init: RequestInit = {},
): Promise<ApiResponse<T>> {
  const baseUrl = getEnv(envKey).replace(/\/+$/, "");
  const cleanPath = path.startsWith("/") ? path : "/" + path;
  const target = baseUrl ? baseUrl + cleanPath : cleanPath;
  const response = await fetch(target, {
    ...init,
    credentials: "include",
    headers: {
      "Content-Type": "application/json",
      ...(init.headers ?? {}),
    },
  });
  let data: T | null = null;
  try {
    data = (await response.json()) as T;
  } catch {
    data = null;
  }
  return { ok: response.ok, status: response.status, data };
}
`)

	if len(proj.ServiceImports) > 0 {
		b.WriteString("\nexport const CONNECTED_SERVICES = [\n")
		for _, imp := range proj.ServiceImports {
			envKey := strings.ToUpper(ir.ToSnake(imp.Name)) + "_URL"
			if envKey == "_URL" {
				envKey = "BACKEND_URL"
			}
			b.WriteString(fmt.Sprintf("  { projectId: %s, name: %s, envKey: %s },\n",
				strconv.Quote(imp.ProjectID), strconv.Quote(imp.Name), strconv.Quote(envKey)))
		}
		b.WriteString("] as const;\n")
	}
	return b.String()
}

func uniqueIdent(base, fallback string, used map[string]bool) string {
	name := base
	if name == "" {
		name = fallback
	}
	if !used[name] {
		used[name] = true
		return name
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s%d", name, i)
		if !used[cand] {
			used[cand] = true
			return cand
		}
	}
}

type generatedActionMeta struct {
	ID       string
	Name     string
	Base     string
	FnName   string
	FilePath string
}

func emitReactActions(proj ir.IRProject, actionLocs map[string]reactPlacement) ([]toolchain.File, []generatedActionMeta) {
	used := map[string]bool{}
	files := make([]toolchain.File, 0, len(proj.ClientActions))
	metas := make([]generatedActionMeta, 0, len(proj.ClientActions))

	for _, act := range proj.ClientActions {
		fn := uniqueIdent(ir.ToCamel(act.Name), "clientAction", used)
		kebab := ir.ToKebab(act.Name)
		if kebab == "" {
			kebab = fn
		}
		loc := actionLocs[act.ID]
		if loc.base == "" {
			loc.base = reactFeatureBase(proj, act.FolderID)
		}
		filePath := ir.JoinFilePath(loc.base+"/actions", loc.subdir, kebab+".action.ts")
		var b strings.Builder
		b.WriteString(ir.GeneratedHeader)
		b.WriteString(fmt.Sprintf("export async function %s(inputs: Record<string, unknown> = {}): Promise<Record<string, unknown>> {\n", fn))
		if len(act.Outputs) == 0 {
			b.WriteString("  return { ...inputs };\n")
		} else {
			b.WriteString("  return {\n")
			b.WriteString("    ...inputs,\n")
			for _, out := range act.Outputs {
				val := `""`
				switch reactTSType(out) {
				case "number":
					val = "0"
				case "boolean":
					val = "false"
				case "unknown[]":
					val = "[]"
				case "Record<string, unknown>":
					val = "{}"
				}
				b.WriteString(fmt.Sprintf("    %s: inputs[%s] ?? %s,\n",
					strconv.Quote(out.Name), strconv.Quote(out.Name), val))
			}
			b.WriteString("  };\n")
		}
		b.WriteString("}\n")
		files = append(files, toolchain.File{Path: filePath, Content: b.String()})
		metas = append(metas, generatedActionMeta{
			ID:       act.ID,
			Name:     act.Name,
			Base:     loc.base,
			FnName:   fn,
			FilePath: filePath,
		})
	}
	return files, metas
}

func emitReactActionsIndex(metas []generatedActionMeta) string {
	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	b.WriteString("export type ClientActionInput = Record<string, unknown>;\n")
	b.WriteString("export type ClientActionResult = Record<string, unknown>;\n\n")
	for _, meta := range metas {
		rel := ir.RelativeImport("src/actions/index.ts", strings.TrimSuffix(meta.FilePath, ".ts")+".js")
		b.WriteString(fmt.Sprintf("import { %s } from %q;\n", meta.FnName, rel))
	}
	if len(metas) > 0 {
		b.WriteString("\n")
	}
	b.WriteString("export const CLIENT_ACTIONS: Record<string, (inputs?: ClientActionInput) => Promise<ClientActionResult>> = {\n")
	for _, meta := range metas {
		b.WriteString(fmt.Sprintf("  %s: %s,\n", strconv.Quote(meta.ID), meta.FnName))
	}
	b.WriteString("};\n")
	return b.String()
}

type generatedScreenMeta struct {
	ID       string
	Name     string
	FolderID string
	CompName string
	FilePath string
	Route    string
}

func emitReactScreens(proj ir.IRProject) ([]toolchain.File, []generatedScreenMeta) {
	used := map[string]bool{}
	files := make([]toolchain.File, 0, len(proj.Screens))
	metas := make([]generatedScreenMeta, 0, len(proj.Screens))
	for _, sc := range proj.Screens {
		comp := uniqueIdent(ir.ToPascal(sc.Name), "ScreenPage", used)
		filePath := ir.JoinFilePath(reactFeatureBase(proj, sc.FolderID), "pages", comp+".tsx")
		route := sc.Route
		if strings.TrimSpace(route) == "" {
			route = "/" + ir.ToKebab(sc.Name)
		}
		metas = append(metas, generatedScreenMeta{
			ID:       sc.ID,
			Name:     sc.Name,
			FolderID: sc.FolderID,
			CompName: comp,
			FilePath: filePath,
			Route:    route,
		})
		files = append(files, toolchain.File{
			Path:    filePath,
			Content: emitReactScreenFile(sc, comp, filePath),
		})
	}
	return files, metas
}

func emitReactScreenFile(sc ir.IRScreen, compName, filePath string) string {
	propsRel := ir.RelativeImport(filePath, "src/shared/types/screen.js")
	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	b.WriteString(fmt.Sprintf("import type { ScreenProps } from %q;\n\n", propsRel))
	b.WriteString(fmt.Sprintf("export function %s({ onNavigate }: ScreenProps) {\n", compName))
	b.WriteString("  void onNavigate;\n")
	b.WriteString("  return (\n")
	b.WriteString(`    <section className="mx-auto max-w-6xl space-y-4 p-6">` + "\n")
	if len(sc.Widgets) == 0 {
		b.WriteString(fmt.Sprintf(`      <h1 className="text-lg font-semibold">%s</h1>`+"\n", ir.HTMLEscapeText(sc.Name)))
	} else {
		for _, w := range sc.Widgets {
			emitWidgetJSX(&b, w, "      ")
		}
	}
	b.WriteString("    </section>\n")
	b.WriteString("  );\n")
	b.WriteString("}\n")
	return b.String()
}

func emitWidgetJSX(b *strings.Builder, w ir.IRWidget, indent string) {
	cls := strings.TrimSpace(w.Classes)
	classAttr := ""
	if cls != "" {
		classAttr = fmt.Sprintf(" className={%s}", strconv.Quote(cls))
	}

	switch w.Type {
	case "text":
		content := w.Props["text"]
		if content == "" {
			content = w.Name
		}
		b.WriteString(fmt.Sprintf("%s<p%s>{%s}</p>\n", indent, classAttr, strconv.Quote(content)))
	case "expression":
		expr := w.Props["value"]
		if expr == "" {
			expr = w.Name
		}
		b.WriteString(fmt.Sprintf("%s<span%s>{%s}</span>\n", indent, classAttr, strconv.Quote(expr)))
	case "button":
		label := w.Props["label"]
		if label == "" {
			label = w.Name
		}
		btnCls := cls
		if btnCls == "" {
			btnCls = "inline-flex items-center rounded-md border border-zinc-300 bg-white px-3 py-1.5 text-sm font-medium text-zinc-900 hover:bg-zinc-50"
		}
		b.WriteString(fmt.Sprintf("%s<button type=\"button\" className={%s}>{%s}</button>\n",
			indent, strconv.Quote(btnCls), strconv.Quote(label)))
	case "link":
		label := w.Props["label"]
		if label == "" {
			label = w.Name
		}
		to := w.Props["to"]
		if to == "" {
			to = "/"
		}
		linkCls := cls
		if linkCls == "" {
			linkCls = "text-sm font-medium text-blue-600 hover:underline"
		}
		b.WriteString(fmt.Sprintf("%s<button type=\"button\" onClick={() => onNavigate(%s)} className={%s}>{%s}</button>\n",
			indent, strconv.Quote(to), strconv.Quote(linkCls), strconv.Quote(label)))
	case "input":
		placeholder := w.Props["placeholder"]
		if placeholder == "" {
			placeholder = w.Name
		}
		inputCls := cls
		if inputCls == "" {
			inputCls = "w-full rounded-md border border-zinc-300 px-3 py-1.5 text-sm"
		}
		b.WriteString(fmt.Sprintf("%s<input type=\"text\" placeholder={%s} className={%s} />\n",
			indent, strconv.Quote(placeholder), strconv.Quote(inputCls)))
	case "image":
		src := w.Props["src"]
		alt := w.Props["alt"]
		if alt == "" {
			alt = w.Name
		}
		b.WriteString(fmt.Sprintf("%s<img src={%s} alt={%s}%s />\n",
			indent, strconv.Quote(src), strconv.Quote(alt), classAttr))
	default:
		tag := "div"
		if w.Type == "form" {
			tag = "form"
		}
		if len(w.Children) == 0 {
			b.WriteString(fmt.Sprintf("%s<%s%s />\n", indent, tag, classAttr))
			return
		}
		b.WriteString(fmt.Sprintf("%s<%s%s>\n", indent, tag, classAttr))
		for _, child := range w.Children {
			emitWidgetJSX(b, child, indent+"  ")
		}
		b.WriteString(fmt.Sprintf("%s</%s>\n", indent, tag))
	}
}

func emitReactPagesIndex(metas []generatedScreenMeta) string {
	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	b.WriteString("import type { JSX } from \"react\";\n")
	for _, m := range metas {
		rel := ir.RelativeImport("src/pages/index.ts", strings.TrimSuffix(m.FilePath, ".tsx")+".js")
		b.WriteString(fmt.Sprintf("import { %s } from %q;\n", m.CompName, rel))
	}
	b.WriteString("\nexport interface ScreenEntry {\n")
	b.WriteString("  id: string;\n")
	b.WriteString("  name: string;\n")
	b.WriteString("  route: string;\n")
	b.WriteString("  component: (props: { onNavigate: (route: string) => void }) => JSX.Element;\n")
	b.WriteString("}\n\n")
	b.WriteString("export const SCREENS: ScreenEntry[] = [\n")
	for _, m := range metas {
		b.WriteString(fmt.Sprintf("  { id: %s, name: %s, route: %s, component: %s },\n",
			strconv.Quote(m.ID), strconv.Quote(m.Name), strconv.Quote(m.Route), m.CompName))
	}
	b.WriteString("];\n")
	return b.String()
}

func emitReactAppTSX(proj ir.IRProject, metas []generatedScreenMeta) string {
	defaultRoute := "/"
	if len(metas) > 0 {
		defaultRoute = metas[0].Route
	}
	appName := proj.Name
	if strings.TrimSpace(appName) == "" {
		appName = "Masih Awam App"
	}
	var sorted []generatedScreenMeta
	sorted = append(sorted, metas...)
	sort.SliceStable(sorted, func(i, j int) bool { return i < j })

	return fmt.Sprintf(`%simport { useState } from "react";
import { SCREENS } from "./pages";

export function App() {
  const [route, setRoute] = useState<string>(%s);
  const active = SCREENS.find((s) => s.route === route) ?? SCREENS[0];
  const ActiveScreen = active?.component;

  return (
    <div className="min-h-screen bg-zinc-50 text-zinc-900">
      <header className="border-b border-zinc-200 bg-white">
        <div className="mx-auto flex h-12 max-w-6xl items-center justify-between px-4">
          <span className="text-sm font-semibold">%s</span>
          <nav className="flex items-center gap-1 overflow-x-auto">
            {SCREENS.map((screen) => (
              <button
                key={screen.id}
                type="button"
                onClick={() => setRoute(screen.route)}
                className={
                  screen.route === active?.route
                    ? "rounded-md bg-zinc-900 px-2.5 py-1 text-xs font-medium text-white"
                    : "rounded-md px-2.5 py-1 text-xs font-medium text-zinc-600 hover:bg-zinc-100"
                }
              >
                {screen.name}
              </button>
            ))}
          </nav>
        </div>
      </header>
      <main>
        {ActiveScreen ? (
          <ActiveScreen onNavigate={setRoute} />
        ) : (
          <div className="p-8 text-center text-sm text-zinc-500">No screens configured.</div>
        )}
      </main>
    </div>
  );
}
`, ir.GeneratedHeader, strconv.Quote(defaultRoute), strconv.Quote(appName))
}

func emitReactMainTSX() string {
	return ir.GeneratedHeader + `import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";

const rootEl = document.getElementById("root");
if (rootEl) {
  createRoot(rootEl).render(
    <StrictMode>
      <App />
    </StrictMode>,
  );
}
`
}
