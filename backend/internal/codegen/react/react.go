package react

import (
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"sort"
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

// Next.js reserves src/pages for file-based routing, including index.ts.
func screenDirectory(proj ir.IRProject) string {
	if proj.StackID == "nextjs" {
		return "screens"
	}
	return "pages"
}

// Generate emits a complete Vite + React 19 + TypeScript project using feature-based foldering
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
	if hasInteractiveBrowserSteps(proj) {
		files = append(files, toolchain.File{Path: "playwright.config.ts", Content: emitReactPlaywrightConfig()})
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
			symbol: am.FnName,
			suffix: "Action",
		})
	}
	files = append(files, toolchain.File{Path: "src/actions/index.ts", Content: emitReactActionsIndex(actionMetas)})

	screenFiles, screenMeta := emitReactScreens(proj)
	files = append(files, screenFiles...)
	for _, sm := range screenMeta {
		barrelItems = append(barrelItems, reactBarrelItem{
			base:   reactFeatureBase(proj, sm.FolderID),
			tsPath: sm.FilePath,
			symbol: sm.CompName,
			suffix: "Page",
		})
	}

	files = append(files, emitReactFeatureBarrels(barrelItems)...)
	files = append(files,
		toolchain.File{Path: "src/" + screenDirectory(proj) + "/index.ts", Content: emitReactPagesIndex(proj, screenMeta)},
		toolchain.File{Path: "src/App.tsx", Content: emitReactAppTSX(proj, screenMeta)},
		toolchain.File{Path: "src/main.tsx", Content: emitReactMainTSX()},
		toolchain.File{Path: "src/vite-env.d.ts", Content: ir.GeneratedHeader + "/// <reference types=\"vite/client\" />\n"},
		toolchain.File{Path: "src/index.css", Content: emitReactIndexCSS(proj)},
	)
	files = append(files, toolchain.File{Path: "src/model.ts", Content: emitReactModelTS(proj)})
	files = append(files, assetFiles(proj)...)
	if strings.TrimSpace(proj.PrototypeCSS) != "" {
		files = append(files, toolchain.File{Path: "public/prototype.css", Content: proj.PrototypeCSS + "\n"})
	}
	if hasMotionScript(proj) {
		files = append(files, toolchain.File{Path: "public/motion-libs.js", Content: emitReactMotionLibsJS()})
	}
	files = append(files, runtimeFiles()...)
	files = append(files, runtimeTestFile())
	files = append(files, emitReactVitestTests(proj, screenMeta)...)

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
	symbol string
	suffix string
	isType bool
}

func formatBarrelExport(it reactBarrelItem, used map[string]bool) string {
	kw := "export"
	if it.isType {
		kw = "export type"
	}
	if !used[it.symbol] {
		used[it.symbol] = true
		return fmt.Sprintf("%s { %s }", kw, it.symbol)
	}
	alias := uniqueIdent(it.symbol+it.suffix, it.symbol, used)
	return fmt.Sprintf("%s { %s as %s }", kw, it.symbol, alias)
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
	sharedUsed := map[string]bool{
		"ENV_DEFAULTS":        true,
		"getEnv":              true,
		"ApiResponse":         true,
		"callServiceApi":      true,
		"CONNECTED_SERVICES":  true,
		"ScreenProps":         true,
		"AppClientVariables":  true,
		"AppSessionVariables": true,
	}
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
		fmt.Fprintf(&sb, "%s from %q;\n", formatBarrelExport(it, sharedUsed), rel)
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
		used := map[string]bool{}
		var fb strings.Builder
		fb.WriteString(ir.GeneratedHeader)
		for _, it := range byBase[base] {
			targetJS := strings.TrimSuffix(strings.TrimSuffix(it.tsPath, ".tsx"), ".ts") + ".js"
			rel := ir.RelativeImport(idxPath, targetJS)
			fmt.Fprintf(&fb, "%s from %q;\n", formatBarrelExport(it, used), rel)
		}
		files = append(files, toolchain.File{Path: idxPath, Content: fb.String()})
	}
	return files
}

// defaultLight is what the light palette is when a project says nothing; a custom brand color is one that differs from it.
var defaultLight = map[string]string{
	"primary":            "#18181b",
	"primary-foreground": "#fafafa",
	"ring":               "#18181b",
}

// defaultDark is the dark palette of a project that sets no dark colors. success and warning are not here: they keep their
// light values in dark mode unless the project sets them.
var defaultDark = map[string]string{
	"background": "#09090b", "foreground": "#fafafa",
	"card": "#09090b", "card-foreground": "#fafafa",
	"popover": "#09090b", "popover-foreground": "#fafafa",
	"primary": "#fafafa", "primary-foreground": "#18181b",
	"secondary": "#27272a", "secondary-foreground": "#fafafa",
	"muted": "#27272a", "muted-foreground": "#a1a1aa",
	"accent": "#27272a", "accent-foreground": "#fafafa",
	"destructive": "#7f1d1d", "destructive-foreground": "#fafafa",
	"border": "#27272a", "input": "#27272a", "ring": "#d4d4d8",
}

// darkPalette is the dark colors of a project: the neutral dark defaults, with a custom brand primary, its foreground and
// its ring carried over from the light palette (so dark mode does not turn the brand color back into white), and then
// whatever the project sets for dark mode itself.
func darkPalette(tokens *ir.IRDesignTokens, light map[string]string) map[string]string {
	dark := make(map[string]string, len(defaultDark))
	for k, v := range defaultDark {
		dark[k] = v
	}
	if tokens == nil {
		return dark
	}
	for k, base := range defaultLight {
		if v := strings.TrimSpace(tokens.Colors[k]); v != "" && !strings.EqualFold(v, base) {
			dark[k] = light[k]
		}
	}
	for k, v := range tokens.DarkColors {
		if strings.TrimSpace(v) != "" {
			dark[k] = v
		}
	}
	return dark
}

func emitReactIndexCSS(proj ir.IRProject) string {
	light := map[string]string{
		"background":             "#ffffff",
		"foreground":             "#09090b",
		"card":                   "#ffffff",
		"card-foreground":        "#09090b",
		"popover":                "#ffffff",
		"popover-foreground":     "#09090b",
		"primary":                "#18181b",
		"primary-foreground":     "#fafafa",
		"secondary":              "#f4f4f5",
		"secondary-foreground":   "#18181b",
		"muted":                  "#f4f4f5",
		"muted-foreground":       "#71717a",
		"accent":                 "#f4f4f5",
		"accent-foreground":      "#18181b",
		"destructive":            "#ef4444",
		"destructive-foreground": "#fafafa",
		"border":                 "#e4e4e7",
		"input":                  "#e4e4e7",
		"ring":                   "#18181b",
		"success":                "#15803d",
		"warning":                "#b45309",
	}
	radius := "0.5rem"
	fontSans := `Inter, ui-sans-serif, system-ui, sans-serif`
	fontSerif := `ui-serif, Georgia, serif`
	fontMono := `JetBrains Mono, ui-monospace, Menlo, monospace`
	if proj.DesignTokens != nil {
		for k, v := range proj.DesignTokens.Colors {
			if strings.TrimSpace(v) != "" {
				light[k] = v
			}
		}
		if strings.TrimSpace(proj.DesignTokens.Radius) != "" {
			radius = proj.DesignTokens.Radius
		}
		if strings.TrimSpace(proj.DesignTokens.Fonts["sans"]) != "" {
			fontSans = proj.DesignTokens.Fonts["sans"]
		}
		if strings.TrimSpace(proj.DesignTokens.Fonts["serif"]) != "" {
			fontSerif = proj.DesignTokens.Fonts["serif"]
		}
		if strings.TrimSpace(proj.DesignTokens.Fonts["mono"]) != "" {
			fontMono = proj.DesignTokens.Fonts["mono"]
		}
	}
	colorOrder := []string{
		"background", "foreground", "card", "card-foreground", "popover", "popover-foreground",
		"primary", "primary-foreground", "secondary", "secondary-foreground", "muted", "muted-foreground",
		"accent", "accent-foreground", "destructive", "destructive-foreground", "border", "input", "ring",
		"success", "warning",
	}
	var b strings.Builder
	b.WriteString("/* Generated by Masih Awam. Tailwind CSS v4 + Design System semantic tokens (Light default). */\n")
	b.WriteString("@import \"tailwindcss\";\n")
	b.WriteString("@custom-variant dark (&:where([data-theme=\"dark\"], [data-theme=\"dark\"] *));\n\n")
	b.WriteString(":root {\n")
	fmt.Fprintf(&b, "  --radius: %s;\n", radius)
	for _, k := range colorOrder {
		fmt.Fprintf(&b, "  --%s: %s;\n", k, light[k])
	}
	for _, kv := range structuralVariables(proj.DesignTokens) {
		fmt.Fprintf(&b, "  %s: %s;\n", kv[0], kv[1])
	}
	b.WriteString("}\n\n")
	b.WriteString("[data-theme=\"dark\"], .dark {\n")
	dark := darkPalette(proj.DesignTokens, light)
	for _, k := range colorOrder {
		if v, ok := dark[k]; ok {
			fmt.Fprintf(&b, "  --%s: %s;\n", k, v)
		}
	}
	b.WriteString("}\n\n")
	b.WriteString("@theme inline {\n")
	b.WriteString("  --radius-sm: calc(var(--radius) * 0.5);\n")
	b.WriteString("  --radius-md: calc(var(--radius) * 0.75);\n")
	b.WriteString("  --radius-lg: var(--radius);\n")
	b.WriteString("  --radius-xl: calc(var(--radius) * 1.5);\n")
	b.WriteString("  --radius-2xl: calc(var(--radius) * 2);\n")
	fmt.Fprintf(&b, "  --font-sans: %s;\n", fontSans)
	fmt.Fprintf(&b, "  --font-serif: %s;\n", fontSerif)
	fmt.Fprintf(&b, "  --font-mono: %s;\n", fontMono)
	for _, k := range colorOrder {
		fmt.Fprintf(&b, "  --color-%s: var(--%s);\n", k, k)
	}
	b.WriteString("}\n\n")
	b.WriteString("@layer base {\n")
	b.WriteString("  *, ::after, ::before {\n    border-color: var(--border);\n    outline-color: color-mix(in oklab, var(--ring) 50%, transparent);\n  }\n")
	b.WriteString("  html, body {\n    height: 100%;\n    overflow: hidden;\n  }\n")
	b.WriteString("  body {\n    background-color: var(--background);\n    color: var(--foreground);\n    font-family: var(--font-sans);\n  }\n")
	b.WriteString("  *::-webkit-scrollbar {\n    width: 8px;\n    height: 8px;\n  }\n")
	b.WriteString("  *::-webkit-scrollbar-thumb {\n    border-radius: 9999px;\n    border: 2px solid transparent;\n    background-clip: content-box;\n    background-color: var(--border);\n  }\n")
	b.WriteString("  *::-webkit-scrollbar-thumb:hover {\n    background-color: color-mix(in oklab, var(--muted-foreground) 50%, transparent);\n  }\n")
	b.WriteString("  *::-webkit-scrollbar-track, *::-webkit-scrollbar-corner {\n    background: transparent;\n  }\n")
	b.WriteString("  *::-webkit-scrollbar-button {\n    display: none;\n  }\n")
	b.WriteString("  @supports not selector(::-webkit-scrollbar) {\n    * {\n      scrollbar-width: thin;\n      scrollbar-color: var(--border) transparent;\n    }\n  }\n")
	b.WriteString("}\n")
	b.WriteString("\n" + declarativeMotionCSS)
	b.WriteString("\n" + defaultMicroInteractionCSS)
	if css := structuralCSS(proj.DesignTokens); css != "" {
		b.WriteString("\n" + css)
	}
	return b.String()
}
