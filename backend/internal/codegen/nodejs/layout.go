package nodejs

import (
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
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

func layoutFor(proj ir.IRProject) nodeLayout {
	if proj.FrameworkID == "nestjs" {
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

func (l nodeLayout) featureBase(proj ir.IRProject, folderID string) string {
	fp := proj.FolderPath(folderID)
	if fp == "" {
		return l.sharedRoot
	}
	return l.featureRoot + "/" + fp
}

func (l nodeLayout) jsPath(tsPath string) string {
	return strings.TrimSuffix(tsPath, ".ts") + ".js"
}

func (l nodeLayout) entityPath(proj ir.IRProject, ent ir.IREntity) string {
	return ir.JoinFilePath(l.featureBase(proj, ent.FolderID), "entities", ir.ToKebab(ent.Name)+".entity.ts")
}

func (l nodeLayout) queryPath(proj ir.IRProject, q ir.IRQuery) string {
	return ir.JoinFilePath(l.featureBase(proj, q.FolderID), "queries", ir.ToKebab(q.Name)+".query.ts")
}

func (l nodeLayout) structurePath(proj ir.IRProject, st ir.IRStructure) string {
	return ir.JoinFilePath(l.featureBase(proj, st.FolderID), l.structDir, ir.ToKebab(st.Name)+".structure.ts")
}

func (l nodeLayout) repoActionPath(proj ir.IRProject, ra ir.IRFlow) string {
	return ir.JoinFilePath(l.featureBase(proj, ra.FolderID), "repository", ir.ToKebab(ra.Name)+".repository.ts")
}

func (l nodeLayout) logicActionPath(proj ir.IRProject, act ir.IRFlow) string {
	return ir.JoinFilePath(l.featureBase(proj, act.FolderID), l.actionDir, ir.ToKebab(act.Name)+".action.ts")
}

func (l nodeLayout) workflowPath(proj ir.IRProject, wf ir.IRFlow) string {
	return ir.JoinFilePath(l.featureBase(proj, wf.FolderID), "workflows", ir.ToKebab(wf.Name)+".workflow.ts")
}

func (l nodeLayout) timerPath(proj ir.IRProject, t ir.IRTimer) string {
	return ir.JoinFilePath(l.featureBase(proj, t.FolderID), "timers", ir.ToKebab(t.Name)+".timer.ts")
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
func emitNodeFeatureBarrels(proj ir.IRProject) []toolchain.File {
	l := layoutFor(proj)
	byBase := map[string][]featureExportItem{}
	featureBases := map[string]bool{}

	add := func(folderID, tsPath, clause string) {
		base := l.featureBase(proj, folderID)
		byBase[base] = append(byBase[base], featureExportItem{tsPath: tsPath, clause: clause})
		if base != l.sharedRoot {
			featureBases[base] = true
		}
	}

	for _, ent := range proj.Entities {
		add(ent.FolderID, l.entityPath(proj, ent), fmt.Sprintf("export type { %s }", ir.ToPascal(ent.Name)))
	}
	for _, q := range proj.Queries {
		add(q.FolderID, l.queryPath(proj, q), fmt.Sprintf("export { %sQuery }", ir.ToPascal(q.Name)))
	}
	for _, st := range proj.Structures {
		add(st.FolderID, l.structurePath(proj, st), fmt.Sprintf("export type { %s }", ir.ToPascal(st.Name)))
	}
	for _, ra := range proj.RepositoryActions {
		add(ra.FolderID, l.repoActionPath(proj, ra), fmt.Sprintf("export { %s, type %sInput, type %sOutput }", ir.ToCamel(ra.Name), ir.ToPascal(ra.Name), ir.ToPascal(ra.Name)))
	}
	for _, act := range proj.ServerActions {
		add(act.FolderID, l.logicActionPath(proj, act), fmt.Sprintf("export { %s, type %sInput, type %sOutput }", ir.ToCamel(act.Name), ir.ToPascal(act.Name), ir.ToPascal(act.Name)))
	}
	for _, wf := range proj.Workflows {
		add(wf.FolderID, l.workflowPath(proj, wf), fmt.Sprintf("export { %sMeta, start%s }", ir.ToCamel(wf.Name), ir.ToPascal(wf.Name)))
	}
	for _, t := range proj.Timers {
		add(t.FolderID, l.timerPath(proj, t), fmt.Sprintf("export { %sTimer }", ir.ToCamel(t.Name)))
	}

	var files []toolchain.File

	// 1. Emit `<sharedRoot>/index.ts`
	var shared strings.Builder
	shared.WriteString(ir.GeneratedHeader)
	shared.WriteString(`export { createDatabasePool, InMemoryDatabase, type DatabasePort, type QueryResult } from "./db.js";
export { RepositoryError, toRepositoryError } from "./repository-errors.js";
export { DomainError, DomainForbiddenError, DomainNotFoundError, toDomainError } from "./errors.js";
export * from "./roles.js";
export * from "./env.js";
export * from "./migrations/migrator.js";
`)
	if len(proj.ServerVariables) > 0 {
		shared.WriteString("export * from \"./server-variables.js\";\n")
	}
	if len(proj.Workflows) > 0 {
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
		rel := ir.RelativeImport(l.sharedIndexPath(), l.jsPath(item.tsPath))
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
	featuresRoot.WriteString(ir.GeneratedHeader)
	if len(sortedBases) == 0 {
		featuresRoot.WriteString("export {};\n")
	} else {
		for _, base := range sortedBases {
			idxPath := base + "/index.ts"
			var fb strings.Builder
			fb.WriteString(ir.GeneratedHeader)
			for _, item := range byBase[base] {
				rel := ir.RelativeImport(idxPath, l.jsPath(item.tsPath))
				fb.WriteString(fmt.Sprintf("%s from %q;\n", item.clause, rel))
			}
			files = append(files, toolchain.File{Path: idxPath, Content: fb.String()})

			relFeature := ir.RelativeImport(l.featuresIndexPath(), l.jsPath(idxPath))
			featuresRoot.WriteString(fmt.Sprintf("export * from %q;\n", relFeature))
		}
	}
	files = append(files, toolchain.File{Path: l.featuresIndexPath(), Content: featuresRoot.String()})
	return files
}
