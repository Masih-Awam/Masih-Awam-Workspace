package nodejs

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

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
	jwtKeyID := ""
	if env, ok := fc.proj.FindEnvVar(n.Props["secretEnvId"]); ok {
		vis := ir.NormalizeEnvVisibility(string(env.Visibility), env.Name, fc.proj.Kind)
		if vis != ir.EnvVisibilityPublic {
			fc.needENV = true
			envKey := strings.ToUpper(ir.ToSnake(env.Name))
			secretExpr = fmt.Sprintf("ENV.%s", envKey)
			jwtKeyID = envKey
		}
	}
	expSec, _ := strconv.Atoi(strings.TrimSpace(n.Props["expiresIn"]))
	if expSec <= 0 {
		expSec = 3600
	}
	var extraFields strings.Builder
	opLower := strings.ToLower(op)
	if (opLower == "signjwt" || opLower == "verifyjwt") && jwtKeyID != "" {
		extraFields.WriteString(fmt.Sprintf(", keyId: %q", jwtKeyID))
	}
	for _, field := range []string{"typ", "issuer", "audience", "subject"} {
		if val := strings.TrimSpace(n.Props[field]); val != "" {
			extraFields.WriteString(fmt.Sprintf(", %s: %q", field, val))
		}
	}
	if claims := parseRequiredClaimsProp(n.Props["requiredClaims"]); len(claims) > 0 {
		if rawClaims, err := json.Marshal(claims); err == nil {
			extraFields.WriteString(fmt.Sprintf(", requiredClaims: %s", string(rawClaims)))
		}
	}
	b.WriteString(fmt.Sprintf("%sconst _crypto_%d = await executeCrypto({ operation: %q, algorithm: %q, input: %s, hash: %s, secret: %s, expiresIn: %d%s });\n",
		indent, seq, op, alg, inputExpr, hashExpr, secretExpr, expSec, extraFields.String()))
	b.WriteString(fmt.Sprintf("%s%s = _crypto_%d;\n", indent, propAccess("scope", n.Name), seq))
}

// parseRequiredClaimsProp parses either a JSON string array or a comma-separated list of required JWT claims.
func parseRequiredClaimsProp(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var items []string
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
			items = nil
		}
	}
	if items == nil {
		items = strings.Split(trimmed, ",")
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if c := strings.TrimSpace(item); c != "" {
			out = append(out, c)
		}
	}
	return out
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
