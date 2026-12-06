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
		{Path: "public/theme-init.js", Content: emitReactThemeInitJS()},
		{Path: "server.mjs", Content: emitReactServerMJS(proj)},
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
		toolchain.File{Path: "src/vite-env.d.ts", Content: ir.GeneratedHeader + "/// <reference types=\"vite/client\" />\n"},
		toolchain.File{Path: "src/index.css", Content: "/* Generated by Masih Awam. The page's utility classes live in the model, and Tailwind builds the CSS for them. */\n@import \"tailwindcss\";\n@custom-variant dark (&:where([data-theme=\"dark\"], [data-theme=\"dark\"] *));\n"},
	)
	files = append(files, toolchain.File{Path: "src/model.ts", Content: emitReactModelTS(proj)})
	files = append(files, assetFiles(proj)...)
	if strings.TrimSpace(proj.PrototypeCSS) != "" {
		files = append(files, toolchain.File{Path: "public/prototype.css", Content: proj.PrototypeCSS + "\n"})
	}
	files = append(files, runtimeFiles()...)
	files = append(files, runtimeTestFile())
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
		toolchain.PackageJSONDeps(false, []string{"react", "react-dom", "lucide-react"}),
		toolchain.PackageJSONDeps(true, []string{"@biomejs/biome", "@tailwindcss/vite", "@types/react", "@types/react-dom", "@vitejs/plugin-react", "tailwindcss", "typescript", "vite", "vitest"}))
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
	return ir.GeneratedHeader + `import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  base: "./",
});
`
}

func emitReactVitestConfig() string {
	return ir.GeneratedHeader + `import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    environment: "node",
    include: ["tests/**/*.test.{ts,tsx}"],
  },
});
`
}

func emitReactIndexHTML(proj ir.IRProject) string {
	title := proj.Name
	if strings.TrimSpace(title) == "" {
		title = "Masih Awam App"
	}
	var fonts strings.Builder
	if proj.BundledFontCSS {
		fonts.WriteString("    <link rel=\"stylesheet\" href=\"assets/fonts.css\" />\n")
	}
	for _, u := range proj.FontStylesheets {
		fonts.WriteString(fmt.Sprintf("    <link rel=\"stylesheet\" href=\"%s\" />\n", ir.HTMLEscapeText(u)))
	}
	bodyClass := "bg-white dark:bg-zinc-950 text-zinc-900 dark:text-zinc-100 antialiased"
	if strings.TrimSpace(proj.PrototypeCSS) != "" {
		fonts.WriteString("    <link rel=\"stylesheet\" href=\"prototype.css\" />\n")
		bodyClass = "antialiased"
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>%s</title>
%s    <script src="theme-init.js"></script>
    <script src="env.js"></script>
  </head>
  <body class="%s">
    <div id="root"></div>
    <script type="module" src="/src/main.tsx"></script>
  </body>
</html>
`, ir.HTMLEscapeText(title), fonts.String(), bodyClass)
}

func emitReactThemeInitJS() string {
	return ir.GeneratedHeader + `(function () {
  try {
    let t = localStorage.getItem("theme");
    if (!t) {
      t = window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
    }
    document.documentElement.dataset.theme = t;
  } catch {
    // Ignore storage errors in restricted contexts.
  }
})();
`
}

func emitReactServerMJS(proj ir.IRProject) string {
	securityProfile := "standalone-mock"
	if len(proj.ServiceImports) > 0 {
		securityProfile = "strict-backend"
	}
	return ir.GeneratedHeader + fmt.Sprintf(`import { existsSync, readFileSync, statSync } from "node:fs";
import { createServer } from "node:http";
import { extname, join, normalize, resolve } from "node:path";

const distDir = resolve("dist");
const host = process.env.HOST || "127.0.0.1";
const port = Number(process.env.PORT || 3000);
const basePath = (process.env.BASE_PATH || "").replace(/\/+$/, "");
const SECURITY_PROFILE = %q;
const EXTRA_CONNECT_SRC = (process.env.CSP_CONNECT_SRC || "").trim();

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
  ".webp": "image/webp",
  ".gif": "image/gif",
  ".avif": "image/avif",
  ".ico": "image/x-icon",
  ".woff": "font/woff",
  ".woff2": "font/woff2",
  ".ttf": "font/ttf",
  ".otf": "font/otf",
};

function stripBase(urlPath) {
  if (basePath && urlPath.startsWith(basePath)) {
    const rest = urlPath.slice(basePath.length);
    return rest || "/";
  }
  return urlPath || "/";
}

function applySecurityHeaders(req, res, fileName) {
  res.setHeader("X-MasihAwam-Security-Profile", SECURITY_PROFILE);
  res.setHeader("X-Content-Type-Options", "nosniff");
  res.setHeader("Referrer-Policy", "strict-origin-when-cross-origin");
  res.setHeader("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()");

  const connectSrc = EXTRA_CONNECT_SRC ? ["'self'", EXTRA_CONNECT_SRC].join(" ") : "'self'";
  if (SECURITY_PROFILE === "strict-backend") {
    res.setHeader("X-Frame-Options", "DENY");
    res.setHeader("Cross-Origin-Opener-Policy", "same-origin");
    res.setHeader("Cross-Origin-Resource-Policy", "same-origin");
    res.setHeader(
      "Content-Security-Policy",
      [
        "default-src 'self'",
        "script-src 'self'",
        "style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
        "font-src 'self' data: https://fonts.gstatic.com",
        "img-src 'self' data: blob: https:",
        ["connect-src", connectSrc].join(" "),
        "object-src 'none'",
        "base-uri 'self'",
        "form-action 'self'",
        "frame-ancestors 'none'",
      ].join("; "),
    );
    if (req.headers["x-forwarded-proto"] === "https" || process.env.FORCE_HSTS === "true") {
      res.setHeader("Strict-Transport-Security", "max-age=31536000; includeSubDomains");
    }
    if (fileName === "index.html" || fileName === "env.js") {
      res.setHeader("Cache-Control", "no-store");
    }
  } else {
    res.setHeader("X-Frame-Options", "SAMEORIGIN");
    res.setHeader(
      "Content-Security-Policy",
      [
        "default-src 'self'",
        "script-src 'self'",
        "style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
        "font-src 'self' data: https://fonts.gstatic.com",
        "img-src 'self' data: blob: https:",
        ["connect-src", connectSrc].join(" "),
        "object-src 'none'",
        "base-uri 'self'",
        "form-action 'self'",
        "frame-ancestors 'self'",
      ].join("; "),
    );
  }
}

const server = createServer((req, res) => {
  const rawUrl = req.url || "/";
  const pathname = rawUrl.split("?")[0] || "/";
  const relPath = stripBase(pathname);

  if (relPath === "/healthz") {
    applySecurityHeaders(req, res, "");
    res.writeHead(200, { "Content-Type": "application/json" });
    res.end(JSON.stringify({ ok: true, securityProfile: SECURITY_PROFILE }));
    return;
  }

  const candidatePath = relPath === "/" ? "index.html" : relPath.replace(/^\/+/, "");
  if (SECURITY_PROFILE === "strict-backend" && candidatePath.split("/").some((seg) => seg.startsWith("."))) {
    applySecurityHeaders(req, res, "");
    res.writeHead(404, { "Content-Type": "text/plain" });
    res.end("Not found");
    return;
  }

  const safePath = normalize(candidatePath).replace(/^(\.\.[/\\])+/, "");
  const fullPath = resolve(distDir, safePath);

  let target = fullPath;
  if (!fullPath.startsWith(distDir) || !existsSync(fullPath) || statSync(fullPath).isDirectory()) {
    target = join(distDir, "index.html");
  }

  try {
    const body = readFileSync(target);
    const mime = MIME_TYPES[extname(target)] || "application/octet-stream";
    const fileName = target.endsWith("index.html") ? "index.html" : safePath;
    applySecurityHeaders(req, res, fileName);
    res.writeHead(200, { "Content-Type": mime });
    res.end(body);
  } catch {
    applySecurityHeaders(req, res, "");
    res.writeHead(404, { "Content-Type": "text/plain" });
    res.end("Not found");
  }
});

server.listen(port, host, () => {
  console.log(["Frontend server listening on http://", host, ":", port, " (", SECURITY_PROFILE, ")"].join(""));
});
`, securityProfile)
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
  inputs?: Record<string, unknown>;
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
	emit := func(name string, vars []ir.IRParam) {
		var fields strings.Builder
		for _, v := range vars {
			field := ir.ToCamel(v.Name)
			if field == "" {
				continue
			}
			fields.WriteString(fmt.Sprintf("  %s?: %s;\n", field, reactTSType(v)))
		}
		if fields.Len() == 0 {
			b.WriteString(fmt.Sprintf("export type %s = Record<string, never>;\n", name))
			return
		}
		b.WriteString(fmt.Sprintf("export interface %s {\n%s}\n", name, fields.String()))
	}
	emit("AppClientVariables", proj.ClientVariables)
	b.WriteString("\n")
	emit("AppSessionVariables", proj.SessionVariables)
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
		b.WriteString(fmt.Sprintf("import { MODEL } from %q;\n", ir.RelativeImport(filePath, "src/model.js")))
		b.WriteString(fmt.Sprintf("import { BlockById } from %q;\n\n", ir.RelativeImport(filePath, "src/shared/runtime/render.js")))
		b.WriteString(fmt.Sprintf("export function %s({ inputs = {} }: { inputs?: Record<string, unknown> }) {\n", comp))
		b.WriteString(fmt.Sprintf("  return <BlockById model={MODEL} blockId={%s} inputs={inputs} />;\n", strconv.Quote(bl.ID)))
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
  const cleanPath = path.startsWith("/") ? path : "/".concat(path);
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
		b.WriteString(fmt.Sprintf("import { MODEL } from %q;\n", ir.RelativeImport(filePath, "src/model.js")))
		b.WriteString(fmt.Sprintf("import { runActionById } from %q;\n\n", ir.RelativeImport(filePath, "src/shared/runtime/headless.js")))
		b.WriteString(fmt.Sprintf("export async function %s(inputs: Record<string, unknown> = {}): Promise<Record<string, unknown>> {\n", fn))
		b.WriteString(fmt.Sprintf("  return runActionById(MODEL, %s, inputs);\n", strconv.Quote(act.ID)))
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
	b.WriteString(fmt.Sprintf("import { MODEL } from %q;\n", ir.RelativeImport(filePath, "src/model.js")))
	b.WriteString(fmt.Sprintf("import { ScreenView } from %q;\n", ir.RelativeImport(filePath, "src/shared/runtime/render.js")))
	b.WriteString(fmt.Sprintf("import type { ScreenProps } from %q;\n\n", propsRel))
	b.WriteString(fmt.Sprintf("export function %s({ inputs = {} }: ScreenProps) {\n", compName))
	b.WriteString(fmt.Sprintf("  const screen = MODEL.screens.find((entry) => entry.id === %s);\n", strconv.Quote(sc.ID)))
	b.WriteString("  return screen ? <ScreenView screen={screen} inputs={inputs} /> : null;\n")
	b.WriteString("}\n")
	return b.String()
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
	b.WriteString("  component: (props: { inputs?: Record<string, unknown> }) => JSX.Element | null;\n")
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
	_ = proj
	_ = metas
	return ir.GeneratedHeader + `import { MODEL } from "./model";
import { SCREENS } from "./pages";
import { ModelApp } from "./shared/runtime/app";

export function App() {
  return <ModelApp model={MODEL} pages={SCREENS} />;
}
`
}

func emitReactMainTSX() string {
	return ir.GeneratedHeader + `import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import "./index.css";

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
