package codegen

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// nodeLayout defines framework-standard feature-based paths for Node.js code generation.
// Express / Fastify / Hapi use `src/features/<feature>/` + `src/shared/`.
// NestJS uses `src/modules/<feature>/` + `src/common/` with `dto/` and `services/`.
type nodeLayout struct {
	featureRoot string
	sharedRoot  string
	structDir   string
	actionDir   string
}

func layoutFor(ir IRProject) nodeLayout {
	if ir.FrameworkID == "nestjs" {
		return nodeLayout{
			featureRoot: "src/modules",
			sharedRoot:  "src/common",
			structDir:   "dto",
			actionDir:   "services",
		}
	}
	return nodeLayout{
		featureRoot: "src/features",
		sharedRoot:  "src/shared",
		structDir:   "structures",
		actionDir:   "actions",
	}
}

func (l nodeLayout) featureBase(ir IRProject, folderID string) string {
	fp := ir.FolderPath(folderID)
	if fp == "" {
		return l.sharedRoot
	}
	return l.featureRoot + "/" + fp
}

func (l nodeLayout) jsPath(tsPath string) string {
	return strings.TrimSuffix(tsPath, ".ts") + ".js"
}

func (l nodeLayout) entityPath(ir IRProject, ent IREntity) string {
	return JoinFilePath(l.featureBase(ir, ent.FolderID), "entities", ToKebab(ent.Name)+".entity.ts")
}

func (l nodeLayout) queryPath(ir IRProject, q IRQuery) string {
	return JoinFilePath(l.featureBase(ir, q.FolderID), "queries", ToKebab(q.Name)+".query.ts")
}

func (l nodeLayout) structurePath(ir IRProject, st IRStructure) string {
	return JoinFilePath(l.featureBase(ir, st.FolderID), l.structDir, ToKebab(st.Name)+".structure.ts")
}

func (l nodeLayout) repoActionPath(ir IRProject, ra IRFlow) string {
	return JoinFilePath(l.featureBase(ir, ra.FolderID), "repository", ToKebab(ra.Name)+".repository.ts")
}

func (l nodeLayout) logicActionPath(ir IRProject, act IRFlow) string {
	return JoinFilePath(l.featureBase(ir, act.FolderID), l.actionDir, ToKebab(act.Name)+".action.ts")
}

func (l nodeLayout) workflowPath(ir IRProject, wf IRFlow) string {
	return JoinFilePath(l.featureBase(ir, wf.FolderID), "workflows", ToKebab(wf.Name)+".workflow.ts")
}

func (l nodeLayout) timerPath(ir IRProject, t IRTimer) string {
	return JoinFilePath(l.featureBase(ir, t.FolderID), "timers", ToKebab(t.Name)+".timer.ts")
}

func (l nodeLayout) dbPath() string             { return l.sharedRoot + "/db.ts" }
func (l nodeLayout) repoErrorsPath() string     { return l.sharedRoot + "/repository-errors.ts" }
func (l nodeLayout) logicErrorsPath() string    { return l.sharedRoot + "/errors.ts" }
func (l nodeLayout) rolesPath() string          { return l.sharedRoot + "/roles.ts" }
func (l nodeLayout) envPath() string            { return l.sharedRoot + "/env.ts" }
func (l nodeLayout) serverVarsPath() string     { return l.sharedRoot + "/server-variables.ts" }
func (l nodeLayout) migratorPath() string       { return l.sharedRoot + "/migrations/migrator.ts" }
func (l nodeLayout) workflowEnginePath() string { return l.sharedRoot + "/workflows/engine.ts" }
func (l nodeLayout) sharedIndexPath() string    { return l.sharedRoot + "/index.ts" }
func (l nodeLayout) featuresIndexPath() string  { return l.featureRoot + "/index.ts" }

type featureExportItem struct {
	tsPath string
	clause string // e.g. `export *` or `export type { Foo }`
}

// emitNodeFeatureBarrels emits `<featureRoot>/<feature>/index.ts`, `<featureRoot>/index.ts`, and `<sharedRoot>/index.ts`
// so every generated directory follows the Barrel Pattern while organizing files by feature.
func emitNodeFeatureBarrels(ir IRProject) []toolchain.File {
	l := layoutFor(ir)
	byBase := map[string][]featureExportItem{}
	featureBases := map[string]bool{}

	add := func(folderID, tsPath, clause string) {
		base := l.featureBase(ir, folderID)
		byBase[base] = append(byBase[base], featureExportItem{tsPath: tsPath, clause: clause})
		if base != l.sharedRoot {
			featureBases[base] = true
		}
	}

	for _, ent := range ir.Entities {
		add(ent.FolderID, l.entityPath(ir, ent), fmt.Sprintf("export type { %s }", ToPascal(ent.Name)))
	}
	for _, q := range ir.Queries {
		add(q.FolderID, l.queryPath(ir, q), fmt.Sprintf("export { %sQuery }", ToPascal(q.Name)))
	}
	for _, st := range ir.Structures {
		add(st.FolderID, l.structurePath(ir, st), fmt.Sprintf("export type { %s }", ToPascal(st.Name)))
	}
	for _, ra := range ir.RepositoryActions {
		add(ra.FolderID, l.repoActionPath(ir, ra), fmt.Sprintf("export { %s, type %sInput, type %sOutput }", ToCamel(ra.Name), ToPascal(ra.Name), ToPascal(ra.Name)))
	}
	for _, act := range ir.ServerActions {
		add(act.FolderID, l.logicActionPath(ir, act), fmt.Sprintf("export { %s, type %sInput, type %sOutput }", ToCamel(act.Name), ToPascal(act.Name), ToPascal(act.Name)))
	}
	for _, wf := range ir.Workflows {
		add(wf.FolderID, l.workflowPath(ir, wf), fmt.Sprintf("export { %sMeta, start%s }", ToCamel(wf.Name), ToPascal(wf.Name)))
	}
	for _, t := range ir.Timers {
		add(t.FolderID, l.timerPath(ir, t), fmt.Sprintf("export { %sTimer }", ToCamel(t.Name)))
	}

	var files []toolchain.File

	// 1. Emit `<sharedRoot>/index.ts`
	var shared strings.Builder
	shared.WriteString(generatedHeader)
	shared.WriteString(`export { createDatabasePool, InMemoryDatabase, type DatabasePort, type QueryResult } from "./db.js";
export { RepositoryError, toRepositoryError } from "./repository-errors.js";
export { DomainError, DomainForbiddenError, DomainNotFoundError, toDomainError } from "./errors.js";
export * from "./roles.js";
export * from "./env.js";
export * from "./migrations/migrator.js";
`)
	if len(ir.ServerVariables) > 0 {
		shared.WriteString("export * from \"./server-variables.js\";\n")
	}
	if len(ir.Workflows) > 0 {
		shared.WriteString(`export {
  createBullMQWorkflowQueue,
  InMemoryWorkflowQueue,
  WorkflowEngine,
  type TaskStatus,
  type WorkflowQueuePort,
  type WorkflowRun,
  type WorkflowStatus,
  type WorkflowTask,
} from "./workflows/engine.js";
`)
	}
	for _, item := range byBase[l.sharedRoot] {
		rel := RelativeImport(l.sharedIndexPath(), l.jsPath(item.tsPath))
		shared.WriteString(fmt.Sprintf("%s from %q;\n", item.clause, rel))
	}
	files = append(files, toolchain.File{Path: l.sharedIndexPath(), Content: shared.String()})

	// 2. Emit `<featureRoot>/<feature>/index.ts` and `<featureRoot>/index.ts`
	sortedBases := make([]string, 0, len(featureBases))
	for base := range featureBases {
		sortedBases = append(sortedBases, base)
	}
	sort.Strings(sortedBases)

	var featuresRoot strings.Builder
	featuresRoot.WriteString(generatedHeader)
	if len(sortedBases) == 0 {
		featuresRoot.WriteString("export {};\n")
	} else {
		for _, base := range sortedBases {
			idxPath := base + "/index.ts"
			var fb strings.Builder
			fb.WriteString(generatedHeader)
			for _, item := range byBase[base] {
				rel := RelativeImport(idxPath, l.jsPath(item.tsPath))
				fb.WriteString(fmt.Sprintf("%s from %q;\n", item.clause, rel))
			}
			files = append(files, toolchain.File{Path: idxPath, Content: fb.String()})

			relFeature := RelativeImport(l.featuresIndexPath(), l.jsPath(idxPath))
			featuresRoot.WriteString(fmt.Sprintf("export * from %q;\n", relFeature))
		}
	}
	files = append(files, toolchain.File{Path: l.featuresIndexPath(), Content: featuresRoot.String()})
	return files
}
