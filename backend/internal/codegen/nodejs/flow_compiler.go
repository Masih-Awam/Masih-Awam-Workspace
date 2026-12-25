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
	needProbe    bool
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
		fmt.Fprintf(&inputFields, "  %s?: %s;\n", ir.ToCamel(in.Name), tsType)
	}

	var outputFields strings.Builder
	var outputDefaults strings.Builder
	for _, out := range flow.Outputs {
		tsType, defExpr, imps := resolveParamTS(proj, filePath, "", out, usedSymbols)
		typeImports = append(typeImports, imps...)
		name := ir.ToCamel(out.Name)
		fmt.Fprintf(&outputFields, "  %s: %s;\n", name, tsType)
		fmt.Fprintf(&outputDefaults, "    %s: %s,\n", name, defExpr)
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
				fmt.Fprintf(&scopeInits, "  %s = input.%s ?? %s;\n", propAccess("scope", in.Name), camel, propAccess("_rawIn", in.Name))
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
		fmt.Fprintf(&localDecls, "  let %s: %s = %s;\n", varName, tsType, defExpr)
		fmt.Fprintf(&scopeInits, "  %s = %s;\n", propAccess("scope", loc.Name), varName)
	}

	var tryBody strings.Builder
	tryTerminated := false
	if startNode, ok := fc.findStartNode("start"); ok {
		fc.needProbe = true
		fmt.Fprintf(&tryBody, "    probeFlowNode(%q, %q);\n", fc.flow.ID, startNode.ID)
		firstEdges := fc.edgesByFrom[startNode.ID]
		if len(firstEdges) > 0 {
			tryTerminated = fc.compileFrom(firstEdges[0].To, "    ", map[string]bool{startNode.ID: true}, 0, false, &tryBody)
		}
	}

	var catchBody strings.Builder
	catchTerminated := false
	if ehNode, ok := fc.findStartNode("exceptionHandler"); ok {
		fc.needProbe = true
		fmt.Fprintf(&catchBody, "    probeFlowNode(%q, %q);\n", fc.flow.ID, ehNode.ID)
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
		fmt.Fprintf(&b, "import { %s } from %q;\n", strings.Join(dbSpecs, ", "), dbImport)

		errImport := ir.RelativeImport(filePath, l.jsPath(l.repoErrorsPath()))
		var errSpecs []string
		if fc.needErrClass {
			errSpecs = append(errSpecs, "RepositoryError")
		}
		if fc.needToErr || !catchTerminated {
			errSpecs = append(errSpecs, "toRepositoryError")
		}
		if len(errSpecs) > 0 {
			fmt.Fprintf(&b, "import { %s } from %q;\n", strings.Join(errSpecs, ", "), errImport)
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
			fmt.Fprintf(&b, "import { %s } from %q;\n", strings.Join(errSpecs, ", "), errImport)
		}
		if fc.needInMemDB {
			dbImport := ir.RelativeImport(filePath, l.jsPath(l.dbPath()))
			fmt.Fprintf(&b, "import { InMemoryDatabase } from %q;\n", dbImport)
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
	if fc.needProbe {
		infraSpecs = append(infraSpecs, "probeFlowEdge", "probeFlowNode")
	}
	sort.Strings(infraSpecs)
	fmt.Fprintf(&b, "import { %s } from %q;\n", strings.Join(infraSpecs, ", "), infraImport)

	if fc.needENV {
		envImport := ir.RelativeImport(filePath, l.jsPath(l.envPath()))
		fmt.Fprintf(&b, "import { ENV } from %q;\n", envImport)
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
			fmt.Fprintf(&b, "import { %s } from %q;\n", ref.fnName, rel)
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
		fmt.Fprintf(&b, "export async function %s(db: DatabasePort, input: %sInput = {}, ctx?: ActionExecutionContext): Promise<%sOutput> {\n", ir.ToCamel(flow.Name), pascal, pascal)
		b.WriteString("  void db;\n")
	} else {
		fmt.Fprintf(&b, "export async function %s(input: %sInput = {}, ctx?: ActionExecutionContext): Promise<%sOutput> {\n", ir.ToCamel(flow.Name), pascal, pascal)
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
	fc.needProbe = true
	fmt.Fprintf(b, "%sprobeFlowNode(%q, %q);\n", indent, fc.flow.ID, nodeID)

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
		fmt.Fprintf(b, "%sthrow new %s(%q, %s, %d, %s);\n", indent, errClass, code, msgExpr, status, causeExpr)
		return true

	case "httpResponse":
		status := parseStatusCode(n.Props["status"], 200)
		bodyExpr := "undefined"
		if rawBody := strings.TrimSpace(n.Props["body"]); rawBody != "" {
			fc.needEval = true
			bodyExpr = fmt.Sprintf("evalStudioExpr(%q, scope)", rawBody)
		}
		fmt.Fprintf(b, "%sscope._httpResponse = { status: %d, body: %s };\n", indent, status, bodyExpr)
		for _, out := range fc.flow.Outputs {
			cName := ir.ToCamel(out.Name)
			if cName == "status" || cName == "statusCode" {
				fmt.Fprintf(b, "%soutput.%s = %d;\n", indent, cName, status)
			} else if cName == "body" && bodyExpr != "undefined" {
				fmt.Fprintf(b, "%soutput.%s = %s as typeof output.%s;\n", indent, cName, bodyExpr, cName)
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
			fmt.Fprintf(b, "%slogger.%s(String(evalStudioExpr(%q, scope) ?? %q), { action: %q%s });\n", indent, method, rawMsg, rawMsg, fc.flow.Name, extraMeta)
		} else {
			fmt.Fprintf(b, "%slogger.%s(%q, { action: %q%s });\n", indent, method, rawMsg, fc.flow.Name, extraMeta)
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
		fmt.Fprintf(b, "%sif (asTruthy(evalStudioExpr(%q, scope))) {\n", indent, cond)
		trueTerm := false
		if hasTrue {
			fmt.Fprintf(b, "%s  probeFlowEdge(%q, %q, %q);\n", indent, fc.flow.ID, nodeID, trueEdge.Port)
			trueTerm = fc.compileFrom(trueEdge.To, indent+"  ", nextVisited, depth+1, inCatch, b)
		}
		falseTerm := false
		if hasFalse {
			if trueTerm {
				b.WriteString(indent + "}\n")
				fmt.Fprintf(b, "%sprobeFlowEdge(%q, %q, %q);\n", indent, fc.flow.ID, nodeID, falseEdge.Port)
				falseTerm = fc.compileFrom(falseEdge.To, indent, nextVisited, depth+1, inCatch, b)
				return falseTerm
			}
			b.WriteString(indent + "} else {\n")
			fmt.Fprintf(b, "%s  probeFlowEdge(%q, %q, %q);\n", indent, fc.flow.ID, nodeID, falseEdge.Port)
			falseTerm = fc.compileFrom(falseEdge.To, indent+"  ", nextVisited, depth+1, inCatch, b)
		}
		b.WriteString(indent + "}\n")
		return hasTrue && hasFalse && trueTerm && falseTerm

	case "checkRole":
		roleName := fc.proj.RoleNameByID(n.Props["roleId"])
		grantedEdge, hasGranted := fc.findEdgeByPorts(edges, "granted", "allow", "true", "out")
		deniedEdge, hasDenied := fc.findEdgeByPorts(edges, "denied", "deny", "false")
		fmt.Fprintf(b, "%sif ((ctx?.roles ?? []).includes(%q)) {\n", indent, roleName)
		grantTerm := false
		if hasGranted {
			fmt.Fprintf(b, "%s  probeFlowEdge(%q, %q, %q);\n", indent, fc.flow.ID, nodeID, grantedEdge.Port)
			grantTerm = fc.compileFrom(grantedEdge.To, indent+"  ", nextVisited, depth+1, inCatch, b)
		}
		denyTerm := false
		if hasDenied {
			if grantTerm {
				b.WriteString(indent + "}\n")
				fmt.Fprintf(b, "%sprobeFlowEdge(%q, %q, %q);\n", indent, fc.flow.ID, nodeID, deniedEdge.Port)
				denyTerm = fc.compileFrom(deniedEdge.To, indent, nextVisited, depth+1, inCatch, b)
				return denyTerm
			}
			b.WriteString(indent + "} else {\n")
			fmt.Fprintf(b, "%s  probeFlowEdge(%q, %q, %q);\n", indent, fc.flow.ID, nodeID, deniedEdge.Port)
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
				fmt.Fprintf(b, "%s%s (asTruthy(evalStudioExpr(%q, scope))) {\n", indent, kw, cond)
				if ce, ok := fc.findEdgeByPorts(edges, "case:"+c.ID, c.ID, strconv.Itoa(i)); ok {
					fmt.Fprintf(b, "%s  probeFlowEdge(%q, %q, %q);\n", indent, fc.flow.ID, nodeID, ce.Port)
					if !fc.compileFrom(ce.To, indent+"  ", nextVisited, depth+1, inCatch, b) {
						allTerm = false
					}
				} else {
					allTerm = false
				}
			}
			if oe, ok := fc.findEdgeByPorts(edges, "otherwise", "default", "out"); ok {
				b.WriteString(indent + "} else {\n")
				fmt.Fprintf(b, "%s  probeFlowEdge(%q, %q, %q);\n", indent, fc.flow.ID, nodeID, oe.Port)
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
		fmt.Fprintf(b, "%sfor (const _item_%d of toIterable(evalStudioExpr(%q, scope))) {\n", indent, seq, src)
		fmt.Fprintf(b, "%s  %s = { Current: _item_%d, current: _item_%d };\n", indent, propAccess("scope", n.Name), seq, seq)
		if hasEach {
			fmt.Fprintf(b, "%s  probeFlowEdge(%q, %q, %q);\n", indent, fc.flow.ID, nodeID, eachEdge.Port)
			fc.compileFrom(eachEdge.To, indent+"  ", nextVisited, depth+1, inCatch, b)
		}
		b.WriteString(indent + "}\n")
		if hasDone {
			fmt.Fprintf(b, "%sprobeFlowEdge(%q, %q, %q);\n", indent, fc.flow.ID, nodeID, doneEdge.Port)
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
