package react

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitReactPackageJSON(proj ir.IRProject) string {
	slug := proj.Slug
	if slug == "" {
		slug = "masih-awam-frontend"
	}
	hasE2E := hasInteractiveBrowserSteps(proj)
	e2eScript := ""
	devPkgs := []string{"@biomejs/biome", "@tailwindcss/vite", "@types/react", "@types/react-dom", "@vitejs/plugin-react", "tailwindcss", "typescript", "vite", "vitest"}
	if hasE2E {
		e2eScript = ",\n    \"test:e2e\": \"playwright test\""
		devPkgs = append(devPkgs, "@playwright/test")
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
    "test": "vitest run"%s
  },
  "dependencies": {
%s
  },
  "devDependencies": {
%s
  }%s
}
`, strconv.Quote(slug), e2eScript,
		toolchain.PackageJSONDeps(false, []string{"react", "react-dom", "lucide-react", "@iconify/react", "radix-ui", "class-variance-authority", "clsx", "tailwind-merge"}),
		toolchain.PackageJSONDeps(true, devPkgs),
		toolchain.FormatPackageOverrides(proj.DependencyOverrides))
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
    exclude: ["tests/**/*.e2e.spec.{ts,tsx}"],
  },
});
`
}

func emitReactPlaywrightConfig() string {
	return ir.GeneratedHeader + `import { defineConfig, devices } from "@playwright/test";

export default defineConfig({
  testDir: "./tests",
  testMatch: "**/*.e2e.spec.ts",
  use: {
    baseURL: process.env.PLAYWRIGHT_BASE_URL ?? "http://127.0.0.1:4173",
    trace: "on-first-retry",
  },
  projects: [
    {
      name: "desktop",
      use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 } },
    },
    {
      name: "mobile",
      use: { ...devices["Pixel 7"], viewport: { width: 390, height: 844 } },
    },
  ],
});
`
}

func hasMotionScript(proj ir.IRProject) bool {
	return strings.TrimSpace(proj.MotionScript) != ""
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
		fmt.Fprintf(&fonts, "    <link rel=\"stylesheet\" href=\"%s\" />\n", ir.HTMLEscapeText(u))
	}
	if !proj.BundledFontCSS {
		if u := presetFontStylesheet(proj.DesignTokens); u != "" && !strings.Contains(fonts.String(), u) {
			fmt.Fprintf(&fonts, "    <link rel=\"stylesheet\" href=\"%s\" />\n", ir.HTMLEscapeText(u))
		}
	}
	bodyClass := "bg-background text-foreground antialiased"
	if strings.TrimSpace(proj.PrototypeCSS) != "" {
		fonts.WriteString("    <link rel=\"stylesheet\" href=\"prototype.css\" />\n")
		bodyClass = "antialiased"
	}
	if hasMotionScript(proj) {
		fonts.WriteString("    <script src=\"motion-libs.js\"></script>\n")
		fonts.WriteString("    <script src=\"https://cdn.jsdelivr.net/npm/gsap@3.15.1/dist/gsap.min.js\"></script>\n")
		fonts.WriteString("    <script src=\"https://cdn.jsdelivr.net/npm/gsap@3.15.1/dist/ScrollTrigger.min.js\"></script>\n")
		fonts.WriteString("    <script src=\"https://cdn.jsdelivr.net/npm/gsap@3.15.1/dist/Flip.min.js\"></script>\n")
		fonts.WriteString("    <script src=\"https://cdn.jsdelivr.net/npm/gsap@3.15.1/dist/SplitText.min.js\"></script>\n")
	}
	styleAttr := ""
	if preset := stylePresetOf(proj.DesignTokens); preset != "" {
		styleAttr = fmt.Sprintf(` data-style="%s"`, preset)
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="en" data-theme="light"%s>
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
`, styleAttr, ir.HTMLEscapeText(title), fonts.String(), bodyClass)
}

// emitReactMotionLibsJS is the script that loads Three.js and its add-ons (the glTF loader and the orbit controls) for the
// page script. They are ES modules of one pinned version, so every add-on shares the same copy of Three.js (a model built
// by the loader belongs to the scene's classes). It is a classic script that calls import(), like env.js and theme-init.js
// beside it: Vite would try to bundle a module script and fail to resolve a file of public/. It is a file, not inline,
// because the Content-Security-Policy has no 'unsafe-inline'. The page script waits for `window.__motionLibs`; a failed load leaves it an empty object, never a crash.
func emitReactMotionLibsJS() string {
	return ir.GeneratedHeader + `const THREE_BASE = "https://cdn.jsdelivr.net/npm/three@0.187.0";

window.__motionLibs = Promise.all([
  import(` + "`${THREE_BASE}/+esm`" + `),
  import(` + "`${THREE_BASE}/examples/jsm/loaders/GLTFLoader.js/+esm`" + `),
  import(` + "`${THREE_BASE}/examples/jsm/loaders/DRACOLoader.js/+esm`" + `),
  import(` + "`${THREE_BASE}/examples/jsm/controls/OrbitControls.js/+esm`" + `),
])
  .then(async ([THREE, loader, draco, controls]) => {
    window.THREE = THREE;
    const [envRes, roundedRes] = await Promise.allSettled([
      import(` + "`${THREE_BASE}/examples/jsm/environments/RoomEnvironment.js/+esm`" + `),
      import(` + "`${THREE_BASE}/examples/jsm/geometries/RoundedBoxGeometry.js/+esm`" + `),
    ]);
    return {
      THREE,
      GLTFLoader: loader.GLTFLoader,
      DRACOLoader: draco.DRACOLoader,
      OrbitControls: controls.OrbitControls,
      RoomEnvironment: envRes.status === "fulfilled" ? envRes.value.RoomEnvironment : undefined,
      RoundedBoxGeometry: roundedRes.status === "fulfilled" ? roundedRes.value.RoundedBoxGeometry : undefined,
    };
  })
  .catch((err) => {
    // A warning, not an error: a build check without a network cannot load them, and the page script copes with that.
    console.warn("[MotionLibs]", err);
    return {};
  });
`
}

func emitReactThemeInitJS() string {
	return ir.GeneratedHeader + `(function () {
  try {
    const stored = localStorage.getItem("theme");
    document.documentElement.dataset.theme = stored === "dark" ? "dark" : "light";
  } catch {
    document.documentElement.dataset.theme = "light";
  }
})();
`
}

func emitReactServerMJS(proj ir.IRProject) string {
	securityProfile := "standalone-mock"
	if len(proj.ServiceImports) > 0 {
		securityProfile = "strict-backend"
	}
	scriptSrc := "script-src 'self'"
	motionConnect := ""
	if hasMotionScript(proj) {
		scriptSrc = "script-src 'self' 'unsafe-eval' 'wasm-unsafe-eval' https://cdn.jsdelivr.net"
		motionConnect = "https://cdn.jsdelivr.net"
	}
	return ir.GeneratedHeader + fmt.Sprintf(`import { createReadStream, existsSync, statSync } from "node:fs";
import { createServer } from "node:http";
import { extname, join, normalize, resolve } from "node:path";

const distDir = resolve("dist");
const host = process.env.HOST || "127.0.0.1";
const port = Number(process.env.PORT || 3000);
const basePath = (process.env.BASE_PATH || "").replace(/\/+$/, "");
const SECURITY_PROFILE = %q;
const SCRIPT_SRC = %q;
const MOTION_CONNECT_SRC = %q;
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
  ".mp4": "video/mp4",
  ".webm": "video/webm",
  ".glb": "model/gltf-binary",
  ".gltf": "model/gltf+json",
};

// One range: "bytes=a-b", "bytes=a-" or "bytes=-n". Null when the request has none (or asks for several), the whole file is sent.
function parseRange(header, size) {
  const match = /^bytes=(\d*)-(\d*)$/.exec(String(header || "").trim());
  if (!match || (match[1] === "" && match[2] === "")) return null;
  let start;
  let end;
  if (match[1] === "") {
    start = Math.max(0, size - Number(match[2]));
    end = size - 1;
  } else {
    start = Number(match[1]);
    end = match[2] === "" ? size - 1 : Math.min(Number(match[2]), size - 1);
  }
  if (size === 0 || start >= size || start > end) return "unsatisfiable";
  return { start, end };
}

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

  // blob: and data: are what a 3D model's own textures and buffers load from; they reach no other server.
  const connectSrc = ["'self'", "blob:", "data:", MOTION_CONNECT_SRC, EXTRA_CONNECT_SRC].filter(Boolean).join(" ");
  if (SECURITY_PROFILE === "strict-backend") {
    res.setHeader("X-Frame-Options", "DENY");
    res.setHeader("Cross-Origin-Opener-Policy", "same-origin");
    res.setHeader("Cross-Origin-Resource-Policy", "same-origin");
    res.setHeader(
      "Content-Security-Policy",
      [
        "default-src 'self'",
        SCRIPT_SRC,
        "style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
        "font-src 'self' data: https://fonts.gstatic.com",
        "img-src 'self' data: blob: https:",
        "media-src 'self' blob: https:",
        ["connect-src", connectSrc].join(" "),
        "worker-src 'self' blob:",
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
        SCRIPT_SRC,
        "style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
        "font-src 'self' data: https://fonts.gstatic.com",
        "img-src 'self' data: blob: https:",
        "media-src 'self' blob: https:",
        ["connect-src", connectSrc].join(" "),
        "worker-src 'self' blob:",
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
    const size = statSync(target).size;
    const mime = MIME_TYPES[extname(target)] || "application/octet-stream";
    const fileName = target.endsWith("index.html") ? "index.html" : safePath;
    applySecurityHeaders(req, res, fileName);
    // A browser seeks in a video with byte ranges, and Safari will not play one without them.
    const range = parseRange(req.headers.range, size);
    if (range === "unsatisfiable") {
      res.writeHead(416, { "Content-Range": `+"`bytes */${size}`"+` });
      res.end();
      return;
    }
    const headers = { "Content-Type": mime, "Accept-Ranges": "bytes" };
    const { start, end } = range || { start: 0, end: size - 1 };
    if (range) {
      headers["Content-Range"] = `+"`bytes ${start}-${end}/${size}`"+`;
      res.writeHead(206, { ...headers, "Content-Length": end - start + 1 });
    } else {
      res.writeHead(200, { ...headers, "Content-Length": size });
    }
    if (req.method === "HEAD" || size === 0) {
      res.end();
      return;
    }
    const stream = createReadStream(target, { start, end });
    stream.on("error", () => res.destroy());
    stream.pipe(res);
  } catch {
    applySecurityHeaders(req, res, "");
    res.writeHead(404, { "Content-Type": "text/plain" });
    res.end("Not found");
  }
});

server.listen(port, host, () => {
  console.log(["Frontend server listening on http://", host, ":", port, " (", SECURITY_PROFILE, ")"].join(""));
});
`, securityProfile, scriptSrc, motionConnect)
}

func emitReactEnvTS(proj ir.IRProject) string {
	defaults := map[string]string{}
	for _, env := range proj.Environments {
		name := strings.TrimSpace(env.Name)
		if name == "" {
			continue
		}
		if ir.NormalizeEnvVisibility(string(env.Visibility), name, proj.Kind) != ir.EnvVisibilityPublic {
			continue
		}
		defaults[name] = env.Value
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
			fmt.Fprintf(&fields, "  %s?: %s;\n", field, reactTSType(v))
		}
		if fields.Len() == 0 {
			fmt.Fprintf(&b, "export type %s = Record<string, never>;\n", name)
			return
		}
		fmt.Fprintf(&b, "export interface %s {\n%s}\n", name, fields.String())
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
		fmt.Fprintf(&b, "export interface %s {\n", name)
		for _, attr := range st.Attributes {
			field := ir.ToCamel(attr.Name)
			if field == "" {
				field = "field"
			}
			fmt.Fprintf(&b, "  %s?: %s;\n", field, reactTSType(attr))
		}
		b.WriteString("}\n")
		files = append(files, toolchain.File{Path: filePath, Content: b.String()})
		barrels = append(barrels, reactBarrelItem{
			base:   base,
			tsPath: filePath,
			symbol: name,
			suffix: "Type",
			isType: true,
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
		fmt.Fprintf(&b, "import { MODEL } from %q;\n", ir.RelativeImport(filePath, "src/model.js"))
		fmt.Fprintf(&b, "import { BlockById } from %q;\n\n", ir.RelativeImport(filePath, "src/shared/runtime/render.js"))
		fmt.Fprintf(&b, "export function %s({ inputs = {} }: { inputs?: Record<string, unknown> }) {\n", comp)
		fmt.Fprintf(&b, "  return <BlockById model={MODEL} blockId={%s} inputs={inputs} />;\n", strconv.Quote(bl.ID))
		b.WriteString("}\n")
		files = append(files, toolchain.File{Path: filePath, Content: b.String()})
		barrels = append(barrels, reactBarrelItem{
			base:   reactFeatureBase(proj, bl.FolderID),
			tsPath: filePath,
			symbol: comp,
			suffix: "Block",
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
			fmt.Fprintf(&b, "  { projectId: %s, name: %s, envKey: %s },\n",
				strconv.Quote(imp.ProjectID), strconv.Quote(imp.Name), strconv.Quote(envKey))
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
		fmt.Fprintf(&b, "import { MODEL } from %q;\n", ir.RelativeImport(filePath, "src/model.js"))
		fmt.Fprintf(&b, "import { runActionById } from %q;\n\n", ir.RelativeImport(filePath, "src/shared/runtime/headless.js"))
		fmt.Fprintf(&b, "export async function %s(inputs: Record<string, unknown> = {}): Promise<Record<string, unknown>> {\n", fn)
		fmt.Fprintf(&b, "  return runActionById(MODEL, %s, inputs);\n", strconv.Quote(act.ID))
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
		fmt.Fprintf(&b, "import { %s } from %q;\n", meta.FnName, rel)
	}
	if len(metas) > 0 {
		b.WriteString("\n")
	}
	b.WriteString("export const CLIENT_ACTIONS: Record<string, (inputs?: ClientActionInput) => Promise<ClientActionResult>> = {\n")
	for _, meta := range metas {
		fmt.Fprintf(&b, "  %s: %s,\n", strconv.Quote(meta.ID), meta.FnName)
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
	fmt.Fprintf(&b, "import { MODEL } from %q;\n", ir.RelativeImport(filePath, "src/model.js"))
	fmt.Fprintf(&b, "import { ScreenView } from %q;\n", ir.RelativeImport(filePath, "src/shared/runtime/render.js"))
	fmt.Fprintf(&b, "import type { ScreenProps } from %q;\n\n", propsRel)
	fmt.Fprintf(&b, "export function %s({ inputs = {} }: ScreenProps) {\n", compName)
	fmt.Fprintf(&b, "  const screen = MODEL.screens.find((entry) => entry.id === %s);\n", strconv.Quote(sc.ID))
	b.WriteString("  return screen ? <ScreenView screen={screen} inputs={inputs} /> : null;\n")
	b.WriteString("}\n")
	return b.String()
}

func emitReactPagesIndex(proj ir.IRProject, metas []generatedScreenMeta) string {
	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	b.WriteString("import type { JSX } from \"react\";\n")
	for _, m := range metas {
		rel := ir.RelativeImport("src/"+screenDirectory(proj)+"/index.ts", strings.TrimSuffix(m.FilePath, ".tsx")+".js")
		fmt.Fprintf(&b, "import { %s } from %q;\n", m.CompName, rel)
	}
	b.WriteString("\nexport interface ScreenEntry {\n")
	b.WriteString("  id: string;\n")
	b.WriteString("  name: string;\n")
	b.WriteString("  route: string;\n")
	b.WriteString("  component: (props: { inputs?: Record<string, unknown> }) => JSX.Element | null;\n")
	b.WriteString("}\n\n")
	b.WriteString("export const SCREENS: ScreenEntry[] = [\n")
	for _, m := range metas {
		fmt.Fprintf(&b, "  { id: %s, name: %s, route: %s, component: %s },\n",
			strconv.Quote(m.ID), strconv.Quote(m.Name), strconv.Quote(m.Route), m.CompName)
	}
	b.WriteString("];\n")
	return b.String()
}

func emitReactAppTSX(proj ir.IRProject, metas []generatedScreenMeta) string {
	_ = metas
	return ir.GeneratedHeader + `import { MODEL } from "./model";
import { SCREENS } from "./` + screenDirectory(proj) + `";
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
