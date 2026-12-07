package react

import (
	"encoding/json"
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
