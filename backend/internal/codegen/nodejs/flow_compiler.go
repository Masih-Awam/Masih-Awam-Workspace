package nodejs

import (
	"encoding/json"
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"sort"
	"strconv"
	"strings"
)

type flowCompileCtx struct {
	proj         ir.IRProject
	flow         ir.IRFlow
	filePath     string
	isRepo       bool
	pascal       string
	nodesByID    map[string]ir.IRNode
	edgesByFrom  map[string][]ir.IREdge
	paramByID    map[string]ir.IRParam
	outputByID   map[string]ir.IRParam
	localByID    map[string]ir.IRParam
	inputByID    map[string]ir.IRParam
	defaultRet   string
	seq          int
	needEval     bool
	needTruthy   bool
	needIterable bool
	needSetScope bool
	needCrypto   bool
	needTrace    bool
	needLogger   bool
	needInMemDB  bool
	needErrClass bool
	needToErr    bool
	needENV      bool
	calleeRefs   map[string]calleeRef
}

type calleeRef struct {
	fnName   string
	importJS string
}

func compileFlowAction(proj ir.IRProject, filePath string, flow ir.IRFlow, isRepo bool) string {
	pascal := ir.ToPascal(flow.Name)
	usedSymbols := map[string]string{
		pascal + "Input":  filePath,
		pascal + "Output": filePath,
	}
	var typeImports []tsTypeImport

	var inputFields strings.Builder
	for _, in := range flow.Inputs {
		tsType, _, imps := resolveParamTS(proj, filePath, "", in, usedSymbols)
		typeImports = append(typeImports, imps...)
		inputFields.WriteString(fmt.Sprintf("  %s?: %s;\n", ir.ToCamel(in.Name), tsType))
	}

	var outputFields strings.Builder
	var outputDefaults strings.Builder
	for _, out := range flow.Outputs {
		tsType, defExpr, imps := resolveParamTS(proj, filePath, "", out, usedSymbols)
		typeImports = append(typeImports, imps...)
		name := ir.ToCamel(out.Name)
		outputFields.WriteString(fmt.Sprintf("  %s: %s;\n", name, tsType))
		outputDefaults.WriteString(fmt.Sprintf("    %s: %s,\n", name, defExpr))
	}

	fc := &flowCompileCtx{
		proj:        proj,
		flow:        flow,
		filePath:    filePath,
		isRepo:      isRepo,
		pascal:      pascal,
		nodesByID:   make(map[string]ir.IRNode, len(flow.Nodes)),
		edgesByFrom: make(map[string][]ir.IREdge),
		paramByID:   make(map[string]ir.IRParam),
		outputByID:  make(map[string]ir.IRParam),
		localByID:   make(map[string]ir.IRParam),
		inputByID:   make(map[string]ir.IRParam),
		calleeRefs:  make(map[string]calleeRef),
	}
	for _, n := range flow.Nodes {
		fc.nodesByID[n.ID] = n
	}
	for _, e := range flow.Edges {
		fc.edgesByFrom[e.From] = append(fc.edgesByFrom[e.From], e)
	}
	for _, p := range flow.Inputs {
		fc.paramByID[p.ID] = p
		fc.inputByID[p.ID] = p
	}
	for _, p := range flow.Outputs {
		fc.paramByID[p.ID] = p
		fc.outputByID[p.ID] = p
	}
	for _, p := range flow.Locals {
		fc.paramByID[p.ID] = p
		fc.localByID[p.ID] = p
	}

	var localDecls strings.Builder
	var scopeInits strings.Builder
	seenLocals := map[string]bool{"db": true, "input": true, "ctx": true, "err": true, "output": true, "scope": true, "_rawIn": true}
	if len(flow.Inputs) > 0 {
		scopeInits.WriteString("  const _rawIn = input as Record<string, unknown>;\n")
		for _, in := range flow.Inputs {
			camel := ir.ToCamel(in.Name)
			if camel != "" {
				scopeInits.WriteString(fmt.Sprintf("  %s = input.%s ?? %s;\n", propAccess("scope", in.Name), camel, propAccess("_rawIn", in.Name)))
			}
		}
	}
	for _, loc := range flow.Locals {
		varName := ir.ToCamel(loc.Name)
		if varName == "" || seenLocals[varName] {
			continue
		}
		seenLocals[varName] = true
		tsType, defExpr, imps := resolveParamTS(proj, filePath, "", loc, usedSymbols)
		typeImports = append(typeImports, imps...)
		localDecls.WriteString(fmt.Sprintf("  let %s: %s = %s;\n", varName, tsType, defExpr))
		scopeInits.WriteString(fmt.Sprintf("  %s = %s;\n", propAccess("scope", loc.Name), varName))
	}

	var tryBody strings.Builder
	tryTerminated := false
	if startNode, ok := fc.findStartNode("start"); ok {
		firstEdges := fc.edgesByFrom[startNode.ID]
		if len(firstEdges) > 0 {
			tryTerminated = fc.compileFrom(firstEdges[0].To, "    ", map[string]bool{startNode.ID: true}, 0, false, &tryBody)
		}
	}

	var catchBody strings.Builder
	catchTerminated := false
	if ehNode, ok := fc.findStartNode("exceptionHandler"); ok {
		ehEdges := fc.edgesByFrom[ehNode.ID]
		if len(ehEdges) > 0 {
			catchTerminated = fc.compileFrom(ehEdges[0].To, "    ", map[string]bool{ehNode.ID: true}, 0, true, &catchBody)
		}
	}

	// Build imports cleanly (zero unused imports)
	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)

	l := layoutFor(proj)
	if isRepo {
		dbImport := ir.RelativeImport(filePath, l.jsPath(l.dbPath()))
		dbSpecs := []string{}
		if fc.needInMemDB {
			dbSpecs = append(dbSpecs, "InMemoryDatabase")
		}
		dbSpecs = append(dbSpecs, "type DatabasePort")
		b.WriteString(fmt.Sprintf("import { %s } from %q;\n", strings.Join(dbSpecs, ", "), dbImport))

		errImport := ir.RelativeImport(filePath, l.jsPath(l.repoErrorsPath()))
		var errSpecs []string
		if fc.needErrClass {
			errSpecs = append(errSpecs, "RepositoryError")
		}
		if fc.needToErr || !catchTerminated {
			errSpecs = append(errSpecs, "toRepositoryError")
		}
		if len(errSpecs) > 0 {
			b.WriteString(fmt.Sprintf("import { %s } from %q;\n", strings.Join(errSpecs, ", "), errImport))
		}
	} else {
		errImport := ir.RelativeImport(filePath, l.jsPath(l.logicErrorsPath()))
		var errSpecs []string
		if fc.needErrClass {
			errSpecs = append(errSpecs, "DomainError")
		}
		if fc.needToErr || !catchTerminated {
			errSpecs = append(errSpecs, "toDomainError")
		}
		if len(errSpecs) > 0 {
			b.WriteString(fmt.Sprintf("import { %s } from %q;\n", strings.Join(errSpecs, ", "), errImport))
		}
		if fc.needInMemDB {
			dbImport := ir.RelativeImport(filePath, l.jsPath(l.dbPath()))
			b.WriteString(fmt.Sprintf("import { InMemoryDatabase } from %q;\n", dbImport))
		}
	}

	infraImport := ir.RelativeImport(filePath, "src/infra/index.js")
	infraSpecs := []string{"type ActionExecutionContext"}
	if fc.needTruthy {
		infraSpecs = append(infraSpecs, "asTruthy")
	}
	if fc.needEval {
		infraSpecs = append(infraSpecs, "evalStudioExpr")
	}
	if fc.needCrypto {
		infraSpecs = append(infraSpecs, "executeCrypto")
	}
	if fc.needLogger {
		infraSpecs = append(infraSpecs, "logger")
	}
	if fc.needTrace {
		infraSpecs = append(infraSpecs, "outboundTraceHeaders")
	}
	if fc.needSetScope {
		infraSpecs = append(infraSpecs, "setScopePath")
	}
	if fc.needIterable {
		infraSpecs = append(infraSpecs, "toIterable")
	}
	sort.Strings(infraSpecs)
	b.WriteString(fmt.Sprintf("import { %s } from %q;\n", strings.Join(infraSpecs, ", "), infraImport))

	if fc.needENV {
		envImport := ir.RelativeImport(filePath, l.jsPath(l.envPath()))
		b.WriteString(fmt.Sprintf("import { ENV } from %q;\n", envImport))
	}

	if len(fc.calleeRefs) > 0 {
		keys := make([]string, 0, len(fc.calleeRefs))
		for k := range fc.calleeRefs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			ref := fc.calleeRefs[k]
			rel := ir.RelativeImport(filePath, ref.importJS)
			b.WriteString(fmt.Sprintf("import { %s } from %q;\n", ref.fnName, rel))
		}
	}

	if impStr := formatTypeImports(typeImports); impStr != "" {
		b.WriteString(impStr)
	} else {
		b.WriteString("\n")
	}

	if len(flow.Inputs) == 0 {
		b.WriteString("export type " + pascal + "Input = Record<string, unknown>;\n\n")
	} else {
		b.WriteString("export interface " + pascal + "Input {\n" + inputFields.String() + "}\n\n")
	}

	b.WriteString("export interface " + pascal + "Output {\n")
	if len(flow.Outputs) == 0 {
		b.WriteString("  ok: boolean;\n")
	} else {
		b.WriteString(outputFields.String())
	}
	b.WriteString("}\n\n")

	if isRepo {
		b.WriteString(fmt.Sprintf("export async function %s(db: DatabasePort, input: %sInput = {}, ctx?: ActionExecutionContext): Promise<%sOutput> {\n", ir.ToCamel(flow.Name), pascal, pascal))
		b.WriteString("  void db;\n")
	} else {
		b.WriteString(fmt.Sprintf("export async function %s(input: %sInput = {}, ctx?: ActionExecutionContext): Promise<%sOutput> {\n", ir.ToCamel(flow.Name), pascal, pascal))
	}
	b.WriteString("  void ctx;\n")
	if len(flow.Outputs) == 0 {
		b.WriteString("  const output: " + pascal + "Output = { ok: true };\n")
	} else {
		b.WriteString("  const output: " + pascal + "Output = {\n" + outputDefaults.String() + "  };\n")
	}
	if localDecls.Len() > 0 {
		b.WriteString(localDecls.String())
	}
	b.WriteString("  const scope: Record<string, unknown> = { ...input, Output: output };\n")
	if scopeInits.Len() > 0 {
		b.WriteString(scopeInits.String())
	}
	b.WriteString("  void scope;\n")
	b.WriteString("  try {\n")
	if tryBody.Len() > 0 {
		b.WriteString(tryBody.String())
	}
	if !tryTerminated {
		b.WriteString("    return output;\n")
	}
	b.WriteString("  } catch (err) {\n")
	b.WriteString("    scope.Error = err instanceof Error ? err.message : String(err);\n")
	if catchBody.Len() > 0 {
		b.WriteString(catchBody.String())
	}
	if !catchTerminated {
		if isRepo {
			b.WriteString("    throw toRepositoryError(err, \"REPOSITORY_ERROR\");\n")
		} else {
			b.WriteString("    throw toDomainError(err, \"DOMAIN_ERROR\");\n")
		}
	}
	b.WriteString("  }\n")
	b.WriteString("}\n")
	return b.String()
}

func (fc *flowCompileCtx) findStartNode(nodeType string) (ir.IRNode, bool) {
	for _, n := range fc.flow.Nodes {
		if n.Type == nodeType {
			return n, true
		}
	}
	return ir.IRNode{}, false
}

func (fc *flowCompileCtx) nextSeq() int {
	fc.seq++
	return fc.seq
}

func (fc *flowCompileCtx) findEdgeByPorts(edges []ir.IREdge, ports ...string) (ir.IREdge, bool) {
	for _, want := range ports {
		for _, e := range edges {
			if strings.EqualFold(strings.TrimSpace(e.Port), want) {
				return e, true
			}
		}
	}
	return ir.IREdge{}, false
}

func (fc *flowCompileCtx) copyVisited(v map[string]bool, add string) map[string]bool {
	next := make(map[string]bool, len(v)+1)
	for k, val := range v {
		next[k] = val
	}
	next[add] = true
	return next
}

func (fc *flowCompileCtx) compileFrom(nodeID, indent string, visited map[string]bool, depth int, inCatch bool, b *strings.Builder) bool {
	if nodeID == "" || visited[nodeID] || depth > 48 {
		return false
	}
	n, ok := fc.nodesByID[nodeID]
	if !ok {
		return false
	}
	nextVisited := fc.copyVisited(visited, nodeID)
	edges := fc.edgesByFrom[nodeID]

	switch n.Type {
	case "end":
		b.WriteString(indent + "return output;\n")
		return true

	case "raiseException":
		fc.needErrClass = true
		status := parseStatusCode(n.Props["status"], 400)
		if fc.isRepo {
			status = parseStatusCode(n.Props["status"], 500)
		}
		rawMsg := strings.TrimSpace(n.Props["message"])
		var msgExpr string
		if rawMsg != "" && (strings.HasPrefix(rawMsg, `"`) || strings.HasPrefix(rawMsg, `'`) || strings.ContainsAny(rawMsg, "()+")) {
			fc.needEval = true
			msgExpr = fmt.Sprintf("String(evalStudioExpr(%q, scope) ?? %q)", rawMsg, rawMsg)
		} else {
			if rawMsg == "" {
				rawMsg = n.Name
			}
			if rawMsg == "" {
				rawMsg = "Execution error"
			}
			msgExpr = fmt.Sprintf("%q", rawMsg)
		}
		errClass := "DomainError"
		if fc.isRepo {
			errClass = "RepositoryError"
		}
		code := ir.ToSnake(fc.flow.Name) + "_error"
		causeExpr := "undefined"
		if inCatch {
			causeExpr = "err"
		}
		b.WriteString(fmt.Sprintf("%sthrow new %s(%q, %s, %d, %s);\n", indent, errClass, code, msgExpr, status, causeExpr))
		return true

	case "httpResponse":
		status := parseStatusCode(n.Props["status"], 200)
		bodyExpr := "undefined"
		if rawBody := strings.TrimSpace(n.Props["body"]); rawBody != "" {
			fc.needEval = true
			bodyExpr = fmt.Sprintf("evalStudioExpr(%q, scope)", rawBody)
		}
		b.WriteString(fmt.Sprintf("%sscope._httpResponse = { status: %d, body: %s };\n", indent, status, bodyExpr))
		for _, out := range fc.flow.Outputs {
			cName := ir.ToCamel(out.Name)
			if cName == "status" || cName == "statusCode" {
				b.WriteString(fmt.Sprintf("%soutput.%s = %d;\n", indent, cName, status))
			} else if cName == "body" && bodyExpr != "undefined" {
				b.WriteString(fmt.Sprintf("%soutput.%s = %s as typeof output.%s;\n", indent, cName, bodyExpr, cName))
			}
		}
		if len(edges) == 0 {
			b.WriteString(indent + "return output;\n")
			return true
		}

	case "log":
		fc.needLogger = true
		method := "info"
		if inCatch {
			method = "error"
		}
		switch strings.ToLower(strings.TrimSpace(n.Props["severity"])) {
		case "warn", "warning":
			method = "warn"
		case "error":
			method = "error"
		}
		rawMsg := strings.TrimSpace(n.Props["message"])
		if rawMsg == "" {
			rawMsg = n.Name
		}
		extraMeta := ""
		if inCatch {
			extraMeta = ", err: scope.Error"
		}
		if strings.HasPrefix(rawMsg, `"`) || strings.HasPrefix(rawMsg, `'`) || strings.ContainsAny(rawMsg, "()+.") {
			fc.needEval = true
			b.WriteString(fmt.Sprintf("%slogger.%s(String(evalStudioExpr(%q, scope) ?? %q), { action: %q%s });\n", indent, method, rawMsg, rawMsg, fc.flow.Name, extraMeta))
		} else {
			b.WriteString(fmt.Sprintf("%slogger.%s(%q, { action: %q%s });\n", indent, method, rawMsg, fc.flow.Name, extraMeta))
		}

	case "assign":
		for _, a := range n.Assignments {
			fc.emitAssignment(a, indent, b)
		}

	case "if":
		fc.needEval = true
		fc.needTruthy = true
		cond := strings.TrimSpace(n.Props["condition"])
		if cond == "" {
			cond = "true"
		}
		trueEdge, hasTrue := fc.findEdgeByPorts(edges, "true", "yes", "out")
		falseEdge, hasFalse := fc.findEdgeByPorts(edges, "false", "no")
		b.WriteString(fmt.Sprintf("%sif (asTruthy(evalStudioExpr(%q, scope))) {\n", indent, cond))
		trueTerm := false
		if hasTrue {
			trueTerm = fc.compileFrom(trueEdge.To, indent+"  ", nextVisited, depth+1, inCatch, b)
		}
		falseTerm := false
		if hasFalse {
			if trueTerm {
				b.WriteString(indent + "}\n")
				falseTerm = fc.compileFrom(falseEdge.To, indent, nextVisited, depth+1, inCatch, b)
				return falseTerm
			}
			b.WriteString(indent + "} else {\n")
			falseTerm = fc.compileFrom(falseEdge.To, indent+"  ", nextVisited, depth+1, inCatch, b)
		}
		b.WriteString(indent + "}\n")
		return hasTrue && hasFalse && trueTerm && falseTerm

	case "checkRole":
		roleName := fc.proj.RoleNameByID(n.Props["roleId"])
		grantedEdge, hasGranted := fc.findEdgeByPorts(edges, "granted", "allow", "true", "out")
		deniedEdge, hasDenied := fc.findEdgeByPorts(edges, "denied", "deny", "false")
		b.WriteString(fmt.Sprintf("%sif ((ctx?.roles ?? []).includes(%q)) {\n", indent, roleName))
		grantTerm := false
		if hasGranted {
			grantTerm = fc.compileFrom(grantedEdge.To, indent+"  ", nextVisited, depth+1, inCatch, b)
		}
		denyTerm := false
		if hasDenied {
			if grantTerm {
				b.WriteString(indent + "}\n")
				denyTerm = fc.compileFrom(deniedEdge.To, indent, nextVisited, depth+1, inCatch, b)
				return denyTerm
			}
			b.WriteString(indent + "} else {\n")
			denyTerm = fc.compileFrom(deniedEdge.To, indent+"  ", nextVisited, depth+1, inCatch, b)
		}
		b.WriteString(indent + "}\n")
		return hasGranted && hasDenied && grantTerm && denyTerm

	case "switch":
		var cases []struct {
			ID        string `json:"id"`
			Condition string `json:"condition"`
		}
		_ = json.Unmarshal([]byte(n.Props["cases"]), &cases)
		if len(cases) > 0 {
			fc.needEval = true
			fc.needTruthy = true
			allTerm := true
			for i, c := range cases {
				kw := "if"
				if i > 0 {
					kw = "} else if"
				}
				cond := strings.TrimSpace(c.Condition)
				if cond == "" {
					cond = "false"
				}
				b.WriteString(fmt.Sprintf("%s%s (asTruthy(evalStudioExpr(%q, scope))) {\n", indent, kw, cond))
				if ce, ok := fc.findEdgeByPorts(edges, "case:"+c.ID, c.ID, strconv.Itoa(i)); ok {
					if !fc.compileFrom(ce.To, indent+"  ", nextVisited, depth+1, inCatch, b) {
						allTerm = false
					}
				} else {
					allTerm = false
				}
			}
			if oe, ok := fc.findEdgeByPorts(edges, "otherwise", "default", "out"); ok {
				b.WriteString(indent + "} else {\n")
				if !fc.compileFrom(oe.To, indent+"  ", nextVisited, depth+1, inCatch, b) {
					allTerm = false
				}
			} else {
				allTerm = false
			}
			b.WriteString(indent + "}\n")
			return allTerm
		}

	case "forEach":
		fc.needEval = true
		fc.needIterable = true
		src := strings.TrimSpace(n.Props["source"])
		if src == "" {
			src = "[]"
		}
		seq := fc.nextSeq()
		eachEdge, hasEach := fc.findEdgeByPorts(edges, "each", "out")
		doneEdge, hasDone := fc.findEdgeByPorts(edges, "done")
		b.WriteString(fmt.Sprintf("%sfor (const _item_%d of toIterable(evalStudioExpr(%q, scope))) {\n", indent, seq, src))
		b.WriteString(fmt.Sprintf("%s  %s = { Current: _item_%d, current: _item_%d };\n", indent, propAccess("scope", n.Name), seq, seq))
		if hasEach {
			fc.compileFrom(eachEdge.To, indent+"  ", nextVisited, depth+1, inCatch, b)
		}
		b.WriteString(indent + "}\n")
		if hasDone {
			return fc.compileFrom(doneEdge.To, indent, nextVisited, depth+1, inCatch, b)
		}
		return false

	case "runRepositoryAction":
		fc.emitCalleeCall(n, true, indent, b)

	case "runServerAction":
		fc.emitCalleeCall(n, false, indent, b)

	case "sql":
		fc.emitSQLNode(n, indent, b)

	case "aggregate":
		fc.emitAggregateNode(n, indent, b)

	case "entityAction":
		fc.emitEntityActionNode(n, indent, b)

	case "crypto":
		fc.emitCryptoNode(n, indent, b)

	case "callExternalService", "callServiceOperation":
		fc.emitExternalCallNode(n, indent, b)

	case "startWorkflow":
		fc.emitStartWorkflowNode(n, indent, b)
	}

	if len(edges) > 0 {
		nextEdge := edges[0]
		if outEdge, ok := fc.findEdgeByPorts(edges, "out", ""); ok {
			nextEdge = outEdge
		}
		return fc.compileFrom(nextEdge.To, indent, nextVisited, depth+1, inCatch, b)
	}
	return false
}

func (fc *flowCompileCtx) emitAssignment(a ir.IRAssignment, indent string, b *strings.Builder) {
	fc.needEval = true
	valExpr := strings.TrimSpace(a.Value)
	if valExpr == "" {
		valExpr = `""`
	}
	seq := fc.nextSeq()
	b.WriteString(fmt.Sprintf("%sconst _val_%d = evalStudioExpr(%q, scope);\n", indent, seq, valExpr))

	if out, ok := fc.outputByID[a.VariableID]; ok {
		cName := ir.ToCamel(out.Name)
		scopeRef := propAccess("scope", out.Name)
		if a.Field != "" {
			fc.needSetScope = true
			b.WriteString(fmt.Sprintf("%ssetScopePath(scope, %q, %q, _val_%d);\n", indent, out.Name, a.Field, seq))
			b.WriteString(fmt.Sprintf("%soutput.%s = %s as typeof output.%s;\n", indent, cName, scopeRef, cName))
		} else {
			b.WriteString(fmt.Sprintf("%soutput.%s = _val_%d as typeof output.%s;\n", indent, cName, seq, cName))
			b.WriteString(fmt.Sprintf("%s%s = _val_%d;\n", indent, scopeRef, seq))
		}
		return
	}

	if loc, ok := fc.localByID[a.VariableID]; ok {
		cName := ir.ToCamel(loc.Name)
		scopeRef := propAccess("scope", loc.Name)
		if a.Field != "" {
			fc.needSetScope = true
			b.WriteString(fmt.Sprintf("%ssetScopePath(scope, %q, %q, _val_%d);\n", indent, loc.Name, a.Field, seq))
			b.WriteString(fmt.Sprintf("%s%s = %s as typeof %s;\n", indent, cName, scopeRef, cName))
		} else {
			b.WriteString(fmt.Sprintf("%s%s = _val_%d as typeof %s;\n", indent, cName, seq, cName))
			b.WriteString(fmt.Sprintf("%s%s = _val_%d;\n", indent, scopeRef, seq))
		}
		return
	}

	root := a.VariableID
	if p, ok := fc.paramByID[a.VariableID]; ok {
		root = p.Name
	} else if root == "" {
		root = "Output"
	}
	fc.needSetScope = true
	b.WriteString(fmt.Sprintf("%ssetScopePath(scope, %q, %s, _val_%d);\n", indent, root, optionalQuoted(a.Field), seq))
}

func optionalQuoted(s string) string {
	if strings.TrimSpace(s) == "" {
		return "undefined"
	}
	return fmt.Sprintf("%q", s)
}

func (fc *flowCompileCtx) emitCalleeCall(n ir.IRNode, targetIsRepo bool, indent string, b *strings.Builder) {
	actionID := n.Props["actionId"]
	var callee ir.IRFlow
	var ok bool
	if targetIsRepo {
		callee, ok = fc.proj.FindRepositoryAction(actionID)
	} else {
		callee, ok = fc.proj.FindServerAction(actionID)
	}

	seq := fc.nextSeq()
	b.WriteString(fmt.Sprintf("%sconst _in_%d: Record<string, unknown> = {};\n", indent, seq))
	for k, expr := range n.Props {
		if !strings.HasPrefix(k, "in:") || strings.TrimSpace(expr) == "" {
			continue
		}
		fc.needEval = true
		paramID := strings.TrimPrefix(k, "in:")
		keyName := paramID
		if ok {
			for _, in := range callee.Inputs {
				if in.ID == paramID {
					keyName = ir.ToCamel(in.Name)
					break
				}
			}
		}
		b.WriteString(fmt.Sprintf("%s%s = evalStudioExpr(%q, scope);\n", indent, propAccess(fmt.Sprintf("_in_%d", seq), keyName), expr))
	}

	if ok && callee.ID != fc.flow.ID {
		fnName := ir.ToCamel(callee.Name)
		var importJS string
		l := layoutFor(fc.proj)
		if targetIsRepo {
			importJS = l.jsPath(l.repoActionPath(fc.proj, callee))
			if !fc.isRepo {
				fc.needInMemDB = true
			}
		} else {
			importJS = l.jsPath(l.logicActionPath(fc.proj, callee))
		}
		fc.calleeRefs[fnName] = calleeRef{fnName: fnName, importJS: importJS}
		b.WriteString(fmt.Sprintf("%sconst _stub_%d = ctx?.stubs?.[%q];\n", indent, seq, actionID))
		if targetIsRepo {
			dbExpr := "db"
			if !fc.isRepo {
				dbExpr = fmt.Sprintf("(ctx?.db ?? new InMemoryDatabase())")
			}
			b.WriteString(fmt.Sprintf("%sconst _res_%d = _stub_%d ? await _stub_%d(_in_%d) : await %s(%s, _in_%d as Parameters<typeof %s>[1], ctx);\n",
				indent, seq, seq, seq, seq, fnName, dbExpr, seq, fnName))
		} else {
			b.WriteString(fmt.Sprintf("%sconst _res_%d = _stub_%d ? await _stub_%d(_in_%d) : await %s(_in_%d as Parameters<typeof %s>[0], ctx);\n",
				indent, seq, seq, seq, seq, fnName, seq, fnName))
		}
	} else {
		b.WriteString(fmt.Sprintf("%sconst _stub_%d = ctx?.stubs?.[%q];\n", indent, seq, actionID))
		b.WriteString(fmt.Sprintf("%sconst _res_%d = _stub_%d ? await _stub_%d(_in_%d) : {};\n", indent, seq, seq, seq, seq))
	}
	b.WriteString(fmt.Sprintf("%s%s = _res_%d;\n", indent, propAccess("scope", n.Name), seq))
	if ok {
		for k, target := range n.Props {
			if !strings.HasPrefix(k, "out:") || strings.TrimSpace(target) == "" {
				continue
			}
			outParamID := strings.TrimPrefix(k, "out:")
			outCamel := outParamID
			outRawName := outParamID
			for _, op := range callee.Outputs {
				if op.ID == outParamID {
					outCamel = ir.ToCamel(op.Name)
					outRawName = op.Name
					break
				}
			}
			resRec := fmt.Sprintf("(_res_%d as Record<string, unknown>)", seq)
			valExpr := fmt.Sprintf("(%s ?? %s)", propAccess(resRec, outCamel), propAccess(resRec, outRawName))
			parts := strings.SplitN(strings.TrimSpace(target), ".", 2)
			rawTarget := parts[0]
			root := rawTarget
			if p, foundParam := fc.paramByID[rawTarget]; foundParam {
				root = p.Name
			}
			field := ""
			if len(parts) == 2 {
				field = parts[1]
			}
			fc.needSetScope = true
			b.WriteString(fmt.Sprintf("%ssetScopePath(scope, %q, %s, %s);\n", indent, root, optionalQuoted(field), valExpr))
			for _, out := range fc.flow.Outputs {
				if out.ID == rawTarget || strings.EqualFold(out.Name, root) {
					cName := ir.ToCamel(out.Name)
					b.WriteString(fmt.Sprintf("%soutput.%s = %s as typeof output.%s;\n", indent, cName, propAccess("scope", out.Name), cName))
				}
			}
		}
	}
}

func isJSIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '$'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isAlpha {
			return false
		}
		if !isAlpha && !isDigit {
			return false
		}
	}
	return true
}

func propAccess(obj, key string) string {
	if isJSIdent(key) {
		return obj + "." + key
	}
	return fmt.Sprintf("%s[%q]", obj, key)
}

func (fc *flowCompileCtx) emitSQLNode(n ir.IRNode, indent string, b *strings.Builder) {
	seq := fc.nextSeq()
	sqlLit := formatSQLLiteral(n.Props["sql"])
	dbExpr := fc.dbVarExpr(indent, seq, b)
	b.WriteString(fmt.Sprintf("%sconst _q_%d = await %s.query(%s, []);\n", indent, seq, dbExpr, sqlLit))
	b.WriteString(fmt.Sprintf("%s%s = { rows: _q_%d.rows, list: _q_%d.rows, count: _q_%d.rowCount, current: _q_%d.rows[0] ?? null, empty: _q_%d.rowCount === 0 };\n",
		indent, propAccess("scope", n.Name), seq, seq, seq, seq, seq))
}

func (fc *flowCompileCtx) emitAggregateNode(n ir.IRNode, indent string, b *strings.Builder) {
	seq := fc.nextSeq()
	table := "dual"
	if ent, ok := fc.proj.FindEntity(n.Props["entityId"]); ok {
		table = ent.TableName
	}
	dbExpr := fc.dbVarExpr(indent, seq, b)
	b.WriteString(fmt.Sprintf("%sconst _q_%d = await %s.query(%q, []);\n", indent, seq, dbExpr, "SELECT * FROM "+table))
	b.WriteString(fmt.Sprintf("%s%s = { list: _q_%d.rows, rows: _q_%d.rows, count: _q_%d.rowCount, current: _q_%d.rows[0] ?? null, empty: _q_%d.rowCount === 0 };\n",
		indent, propAccess("scope", n.Name), seq, seq, seq, seq, seq))
}

func (fc *flowCompileCtx) emitEntityActionNode(n ir.IRNode, indent string, b *strings.Builder) {
	seq := fc.nextSeq()
	table := "records"
	if ent, ok := fc.proj.FindEntity(n.Props["entityId"]); ok {
		table = ent.TableName
	}
	action := strings.ToLower(strings.TrimSpace(n.Props["action"]))
	filterExpr := strings.TrimSpace(n.Props["filter"])
	paramsExpr := "[]"
	whereClause := "1 = 0"
	if filterExpr != "" {
		fc.needEval = true
		paramsExpr = fmt.Sprintf("[evalStudioExpr(%q, scope)]", filterExpr)
		whereClause = "id = $1"
	}

	sql := "SELECT * FROM " + table + " LIMIT 1"
	switch action {
	case "list":
		sql = "SELECT * FROM " + table
		paramsExpr = "[]"
	case "get", "getforupdate":
		if filterExpr != "" {
			sql = "SELECT * FROM " + table + " WHERE id = $1 LIMIT 1"
		}
	case "create", "createorupdate":
		sql = "INSERT INTO " + table + " DEFAULT VALUES RETURNING *"
		paramsExpr = "[]"
	case "update":
		sql = "UPDATE " + table + " SET updated_at = CURRENT_TIMESTAMP WHERE " + whereClause + " RETURNING *"
	case "delete", "deletepermanently":
		sql = "DELETE FROM " + table + " WHERE " + whereClause + " RETURNING *"
	}
	dbExpr := fc.dbVarExpr(indent, seq, b)
	b.WriteString(fmt.Sprintf("%sconst _q_%d = await %s.query(%q, %s);\n", indent, seq, dbExpr, sql, paramsExpr))
	b.WriteString(fmt.Sprintf("%s%s = { rows: _q_%d.rows, count: _q_%d.rowCount, record: _q_%d.rows[0] ?? null, id: (_q_%d.rows[0] as Record<string, unknown> | undefined)?.id ?? \"\", found: _q_%d.rowCount > 0 };\n",
		indent, propAccess("scope", n.Name), seq, seq, seq, seq, seq))
}

func (fc *flowCompileCtx) dbVarExpr(indent string, seq int, b *strings.Builder) string {
	if fc.isRepo {
		return "db"
	}
	fc.needInMemDB = true
	b.WriteString(fmt.Sprintf("%sconst _db_%d = ctx?.db ?? new InMemoryDatabase();\n", indent, seq))
	return fmt.Sprintf("_db_%d", seq)
}

func (fc *flowCompileCtx) emitCryptoNode(n ir.IRNode, indent string, b *strings.Builder) {
	fc.needCrypto = true
	seq := fc.nextSeq()
	op := strings.TrimSpace(n.Props["operation"])
	if op == "" {
		op = "hash"
	}
	alg := strings.TrimSpace(n.Props["algorithm"])
	inputExpr := "undefined"
	if raw := strings.TrimSpace(n.Props["input"]); raw != "" {
		fc.needEval = true
		inputExpr = fmt.Sprintf("evalStudioExpr(%q, scope)", raw)
	}
	hashExpr := "undefined"
	if raw := strings.TrimSpace(n.Props["hash"]); raw != "" {
		fc.needEval = true
		hashExpr = fmt.Sprintf("evalStudioExpr(%q, scope)", raw)
	}
	secretExpr := "undefined"
	if env, ok := fc.proj.FindEnvVar(n.Props["secretEnvId"]); ok {
		fc.needENV = true
		secretExpr = fmt.Sprintf("String(ENV.%s ?? %q)", strings.ToUpper(ir.ToSnake(env.Name)), "dev-secret")
	}
	expSec, _ := strconv.Atoi(strings.TrimSpace(n.Props["expiresIn"]))
	if expSec <= 0 {
		expSec = 3600
	}
	b.WriteString(fmt.Sprintf("%sconst _crypto_%d = executeCrypto({ operation: %q, algorithm: %q, input: %s, hash: %s, secret: %s, expiresIn: %d });\n",
		indent, seq, op, alg, inputExpr, hashExpr, secretExpr, expSec))
	b.WriteString(fmt.Sprintf("%s%s = _crypto_%d;\n", indent, propAccess("scope", n.Name), seq))
}

func (fc *flowCompileCtx) emitExternalCallNode(n ir.IRNode, indent string, b *strings.Builder) {
	fc.needTrace = true
	seq := fc.nextSeq()
	urlExpr := fmt.Sprintf("%q", strings.TrimSpace(n.Props["url"]))
	if rawURL := strings.TrimSpace(n.Props["url"]); rawURL != "" && (strings.HasPrefix(rawURL, `"`) || strings.HasPrefix(rawURL, `'`)) {
		fc.needEval = true
		urlExpr = fmt.Sprintf("String(evalStudioExpr(%q, scope) ?? \"\")", rawURL)
	}
	b.WriteString(fmt.Sprintf("%sconst _ext_%d = await fetch(%s, { headers: { ...outboundTraceHeaders(), \"Content-Type\": \"application/json\" } });\n", indent, seq, urlExpr))
	b.WriteString(fmt.Sprintf("%s%s = { ok: _ext_%d.ok, status: _ext_%d.status, body: await _ext_%d.json().catch(() => undefined) };\n", indent, propAccess("scope", n.Name), seq, seq, seq))
}

func (fc *flowCompileCtx) emitStartWorkflowNode(n ir.IRNode, indent string, b *strings.Builder) {
	wfName := n.Props["workflowId"]
	if wf, ok := fc.proj.FindWorkflow(wfName); ok {
		wfName = wf.Name
	}
	b.WriteString(fmt.Sprintf("%s%s = ctx?.workflowEngine ? await ctx.workflowEngine.startRun(%q, { ...input }) : { workflowName: %q, started: true };\n",
		indent, propAccess("scope", n.Name), wfName, wfName))
}

func emitServerAction(proj ir.IRProject, filePath string, act ir.IRFlow) string {
	return compileFlowAction(proj, filePath, act, false)
}

func emitRepoAction(proj ir.IRProject, filePath string, ra ir.IRFlow) string {
	return compileFlowAction(proj, filePath, ra, true)
}

func formatSQLLiteral(sql string) string {
	trimmed := strings.TrimSpace(sql)
	if trimmed == "" {
		return `"SELECT 1"`
	}
	if strings.Contains(trimmed, "\n") {
		return "`" + strings.ReplaceAll(trimmed, "`", "'") + "`"
	}
	return fmt.Sprintf("%q", trimmed)
}

func parseStatusCode(raw string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 100 || n > 599 {
		return fallback
	}
	return n
}
