package studio

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
)

var (
	dvIntegerRe        = regexp.MustCompile(`^-?\d+$`)
	dvDecimalRe        = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	dvEmailRe          = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	dvPhoneRe          = regexp.MustCompile(`^\+?[\d\s\-()]{3,}$`)
	dvDateRe           = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
	dvTimeRe           = regexp.MustCompile(`^(\d{2}):(\d{2})(?::(\d{2}))?$`)
	dvDateTimeRe       = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2}(?::\d{2})?)$`)
	transientClientVar = regexp.MustCompile(`(?i)(modal|dialog|drawer|menu|open|active|selected|tab|slide|step|form|input|draft|submitted|loading|error|contact|catalog)`)
)

var exprWordOperators = map[string]bool{
	"and": true,
	"or":  true,
	"not": true,
}

var exprBuiltins = map[string]bool{
	"Length": true, "Substr": true, "Index": true, "Trim": true, "ToUpper": true, "ToLower": true, "Replace": true,
	"Lower": true, "Upper": true, "Contains": true, "StartsWith": true, "EndsWith": true,
	"Substring": true, "Split": true, "Join": true,
	"IntegerToText": true, "TextToInteger": true, "TextToDecimal": true, "DecimalToText": true, "BooleanToText": true,
	"ToNumber": true, "Round": true, "Floor": true, "Ceil": true, "Abs": true,
	"Min": true, "Max": true, "Mod": true, "Now": true, "Today": true, "CurrDate": true, "CurrDateTime": true,
	"ListLength": true, "ListAppend": true, "ListRemoveAt": true,
	"ListSetAt": true, "ListFind": true, "ListFindIndex": true,
	"ListFilter": true, "ListMap": true, "ListAny": true,
	"If": true, "Coalesce": true, "IsEmail": true, "NullIdentifier": true,
}

var widgetExprPropsByType = map[string][]string{
	"text":       {"text", "visible"},
	"expression": {"value", "visible"},
	"image":      {"src", "alt", "visible"},
	"video":      {"src", "poster", "ariaLabel", "visible"},
	"button":     {"label", "icon", "enabled", "pressed", "ariaLabel", "visible"},
	"link":       {"label", "visible"},
	"input":      {"placeholder", "visible"},
	"icon":       {"name", "visible"},
	"dialog":     {"open", "visible"},
	"list":       {"source", "emptyText", "visible"},
	"if":         {"condition", "visible"},
	"container":  {"visible", "ariaLabel"},
	"form":       {"visible", "ariaLabel"},
	"svg":        {"visible", "ariaLabel"},
}

type actionInputSpec struct {
	id   string
	name string
}

func validateTrueChangeParity(elements []map[string]any, diags *[]Diagnostic) {
	actionInputs := map[string][]actionInputSpec{}
	actionNames := map[string]string{}
	sharedClientActions := map[string]bool{}
	ownedActionsCount := map[string]int{}
	ownerParamIDsByOwner := map[string]map[string]bool{}
	domIDs := map[string]bool{}

	for _, el := range elements {
		kind := strField(el, "kind")
		if kind == "clientAction" || kind == "serverAction" {
			id := strField(el, "id")
			var specs []actionInputSpec
			for _, inp := range sliceOfMaps(el["inputs"]) {
				specs = append(specs, actionInputSpec{id: strField(inp, "id"), name: strField(inp, "name")})
			}
			actionInputs[id] = specs
			actionNames[id] = strField(el, "name")
			if kind == "clientAction" {
				ownerID := strings.TrimSpace(strField(el, "ownerId"))
				if ownerID == "" {
					sharedClientActions[id] = true
				} else {
					ownedActionsCount[ownerID]++
				}
			}
		}
		if kind == "screen" || kind == "block" {
			collectDomIDs(sliceOfMaps(el["widgets"]), domIDs)
			paramIDs := map[string]bool{}
			for _, group := range []string{"inputs", "locals"} {
				for _, p := range sliceOfMaps(el[group]) {
					if pid := strField(p, "id"); pid != "" {
						paramIDs[pid] = true
					}
				}
			}
			ownerParamIDsByOwner[strField(el, "id")] = paramIDs
		}
	}

	for i, el := range elements {
		ptr := fmt.Sprintf("/elements/%d", i)
		kind := strField(el, "kind")
		name := strField(el, "name")

		switch kind {
		case "entity":
			validateEntityDefaultValues(el, ptr, name, diags)
		case "clientVariable":
			if transientClientVar.MatchString(name) {
				*diags = append(*diags, Diagnostic{
					Severity: "warning",
					Pointer:  ptr + "/name",
					Code:     "transient_state_in_client_variable",
					Detail:   fmt.Sprintf("Client Variable %q looks like transient UI/form state persisted in localStorage. Move it to a Screen/Block Local Variable unless it must persist globally across sessions.", name),
					Hint:     "Reserve Client Variables for cross-session preferences (e.g. Language, Theme). Declare transient UI state in screen.locals or block.locals.",
				})
			}
		case "clientAction", "serverAction", "repositoryAction", "workflow":
			validateFlowParamTypes(el, ptr, name, diags)
			if kind == "clientAction" {
				validateClientActionHasParameters(el, ptr, name, ownerParamIDsByOwner, diags)
			}
		case "screen", "block":
			kindLabel := "Screen"
			if kind == "block" {
				kindLabel = "Block"
			}
			validateFlowParamTypes(el, ptr, name, diags)
			widgets := sliceOfMaps(el["widgets"])
			interactive := validateWidgetsParity(widgets, ptr+"/widgets", name, kindLabel, actionInputs, actionNames, sharedClientActions, domIDs, diags)
			if interactive && len(sliceOfMaps(el["inputs"])) == 0 && len(sliceOfMaps(el["locals"])) == 0 {
				*diags = append(*diags, Diagnostic{
					Severity: "warning",
					Pointer:  ptr,
					Code:     "screen_missing_parameters",
					Detail:   fmt.Sprintf("%s %q has interactive widgets but declares no Input Parameters or Local Variables (\"No parameters.\"). Declare %s Local Variables or Input Parameters so UI state is explicit and tracked.", kindLabel, name, kindLabel),
					Hint:     "Declare transient UI state in screen.locals/block.locals or route inputs in screen.inputs/block.inputs.",
				})
			}
			if interactive && ownedActionsCount[strField(el, "id")] == 0 {
				*diags = append(*diags, Diagnostic{
					Severity: "warning",
					Pointer:  ptr,
					Code:     "screen_missing_owned_actions",
					Detail:   fmt.Sprintf("%s %q has interactive widgets but no %s Actions. Bind widget events to owned %s Actions (ownerId) so handlers are tracked under %s.", kindLabel, name, kindLabel, kindLabel, name),
					Hint:     "Create owned clientActions (logic_upsert_flow with ownerId = screen/block ID) and bind widget events to them.",
				})
			}
		}
	}
}

func collectDomIDs(widgets []map[string]any, out map[string]bool) {
	for _, w := range widgets {
		if props, ok := w["props"].(map[string]any); ok {
			if domID := strings.TrimSpace(strField(props, "domId")); domID != "" {
				out[domID] = true
			}
		}
		if children := sliceOfMaps(w["children"]); len(children) > 0 {
			collectDomIDs(children, out)
		}
	}
}

func validateEntityDefaultValues(el map[string]any, ptr, entityName string, diags *[]Diagnostic) {
	for ai, attr := range sliceOfMaps(el["attributes"]) {
		defVal := strField(attr, "defaultValue")
		if defVal == "" {
			continue
		}
		colName := strField(attr, "name")
		dataType := strField(attr, "dataType")
		length := int64Field(attr, "length")
		if msg := defaultValueProblem(dataType, defVal, length); msg != "" {
			*diags = append(*diags, Diagnostic{
				Severity: "error",
				Pointer:  fmt.Sprintf("%s/attributes/%d/defaultValue", ptr, ai),
				Code:     "invalid_default_value",
				Detail:   fmt.Sprintf("Column %q of %s: %s", colName, entityName, msg),
				Hint:     "Fix the column default value so it matches its dataType (e.g. 'True'/'False' for boolean, whole digits for integer).",
			})
		}
	}
}

func defaultValueProblem(dataType, value string, length int64) string {
	switch dataType {
	case "binary", "identifier", "structure", "record", "list", "environment":
		return fmt.Sprintf("%s columns cannot have a default value.", dataType)
	case "text":
		if length > 0 && int64(len(value)) > length {
			return fmt.Sprintf("The default value is longer than the column length (%d).", length)
		}
	case "email":
		if !dvEmailRe.MatchString(value) {
			return "The default value is not a valid email address."
		}
	case "phoneNumber":
		if !dvPhoneRe.MatchString(value) {
			return "The default value is not a valid phone number."
		}
	case "integer", "longInteger":
		if !dvIntegerRe.MatchString(value) {
			return "The default value is not a whole number."
		}
	case "decimal", "currency":
		if !dvDecimalRe.MatchString(value) {
			return "The default value is not a number."
		}
	case "boolean":
		if value != "True" && value != "False" {
			return "The default value must be True or False."
		}
	case "date":
		if !dvDateRe.MatchString(value) {
			return "The default value is not a valid date."
		}
		if _, err := time.Parse("2006-01-02", value); err != nil {
			return "The default value is not a valid date."
		}
	case "time":
		m := dvTimeRe.FindStringSubmatch(value)
		if m == nil || m[1] > "23" || m[2] > "59" || (m[3] != "" && m[3] > "59") {
			return "The default value is not a valid time."
		}
	case "dateTime":
		m := dvDateTimeRe.FindStringSubmatch(value)
		if m == nil {
			return "The default value is not a valid date and time."
		}
		if _, err := time.Parse("2006-01-02", m[1]); err != nil {
			return "The default value is not a valid date and time."
		}
	}
	return ""
}

func validateFlowParamTypes(el map[string]any, ptr, flowName string, diags *[]Diagnostic) {
	for _, group := range []string{"inputs", "outputs", "locals"} {
		for pi, p := range sliceOfMaps(el[group]) {
			dt := strField(p, "dataType")
			valid := dt == "structure"
			if dt == "list" {
				if item, ok := p["item"].(map[string]any); ok && strField(item, "dataType") == "structure" {
					valid = true
				}
			}
			if !valid {
				*diags = append(*diags, Diagnostic{
					Severity: "error",
					Pointer:  fmt.Sprintf("%s/%s/%d", ptr, group, pi),
					Code:     "invalid_parameter_type",
					Detail:   fmt.Sprintf("Parameter %q of %s must be a Structure, or a List of a Structure, even for a single value.", strField(p, "name"), flowName),
					Hint:     "Define a Structure under Structures and reference it here instead of a primitive type.",
				})
			}
		}
	}
}

func validateWidgetsParity(widgets []map[string]any, basePtr, ownerName, kindLabel string, actionInputs map[string][]actionInputSpec, actionNames map[string]string, sharedClientActions, domIDs map[string]bool, diags *[]Diagnostic) bool {
	interactive := false
	for i, w := range widgets {
		ptr := fmt.Sprintf("%s/%d", basePtr, i)
		wtype := strField(w, "type")
		wname := strField(w, "name")
		if wtype == "input" {
			interactive = true
		}
		if props, ok := w["props"].(map[string]any); ok {
			if exprKeys, has := widgetExprPropsByType[wtype]; has {
				for _, key := range exprKeys {
					val := strings.TrimSpace(strField(props, key))
					if val == "" {
						continue
					}
					if (wtype == "image" || wtype == "video") && (key == "src" || key == "poster") && isBareMediaURL(val) {
						continue
					}
					if bad := expressionProblemGo(val); bad != "" {
						*diags = append(*diags, Diagnostic{
							Severity: "error",
							Pointer:  ptr + "/props/" + key,
							Code:     "invalid_widget_expression",
							Detail:   fmt.Sprintf("%s in %s: %s does not read right. %s", wname, ownerName, key, bad),
							Hint:     `Wrap literal text in double quotes (e.g. "studio@koesia.it" or "Atelier Koesia") or use a valid expression.`,
						})
					}
				}
			}
			for _, eventProp := range []string{"onClick", "onSubmit"} {
				targetID := strings.TrimSpace(strField(props, eventProp))
				if targetID == "" {
					continue
				}
				interactive = true
				if sharedClientActions[targetID] {
					*diags = append(*diags, Diagnostic{
						Severity: "warning",
						Pointer:  ptr + "/props/" + eventProp,
						Code:     "widget_calls_shared_action_directly",
						Detail:   fmt.Sprintf("Widget %q %s calls shared Client Action %q directly. Bind UI events to a %s Action (ownerId) that delegates to %q so parameters and handlers are tracked under %s.", wname, eventProp, actionNames[targetID], kindLabel, actionNames[targetID], ownerName),
						Hint:     "Create an owned Screen/Block Action (logic_upsert_flow with ownerId) and call the shared Client Action inside it if needed.",
					})
				}
			}
			if onClick := strings.TrimSpace(strField(props, "onClick")); onClick != "" {
				if specs, exists := actionInputs[onClick]; exists && len(specs) > 0 {
					var missing []string
					for _, spec := range specs {
						if strings.TrimSpace(strField(props, "in:"+spec.id)) == "" && strings.TrimSpace(strField(props, "in:"+spec.name)) == "" {
							missing = append(missing, "in:"+spec.name)
						}
					}
					if len(missing) > 0 {
						*diags = append(*diags, Diagnostic{
							Severity: "warning",
							Pointer:  ptr + "/props/onClick",
							Code:     "onclick_parameterized_action",
							Detail:   fmt.Sprintf("Widget %q onClick calls %q which expects %d input(s) (%s missing).", wname, actionNames[onClick], len(specs), strings.Join(missing, ", ")),
							Hint:     "Pass each input via widget props (e.g. \"in:slug\": '\"k-up\"') or use a 0-input clientAction.",
						})
					}
				}
			}
			if href := strings.TrimSpace(strField(props, "href")); strings.HasPrefix(href, "#") && len(href) > 1 {
				targetID := href[1:]
				if !domIDs[targetID] {
					*diags = append(*diags, Diagnostic{
						Severity: "warning",
						Pointer:  ptr + "/props/href",
						Code:     "anchor_missing_dom_id",
						Detail:   fmt.Sprintf("Widget %q links to %q, but no widget declares props.domId = %q.", wname, href, targetID),
						Hint:     "Set props.domId on the target section container so smooth-scroll anchor links work in the browser.",
					})
				}
			}
		}
		if children := sliceOfMaps(w["children"]); len(children) > 0 {
			if validateWidgetsParity(children, ptr+"/children", ownerName, kindLabel, actionInputs, actionNames, sharedClientActions, domIDs, diags) {
				interactive = true
			}
		}
	}
	return interactive
}

func isBareMediaURL(val string) bool {
	lower := strings.ToLower(strings.TrimSpace(val))
	return strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "/") ||
		strings.HasPrefix(lower, "data:") ||
		strings.HasPrefix(lower, "assets/")
}

type exprTok struct {
	kind string
	text string
}

func expressionProblemGo(source string) string {
	runes := []rune(source)
	var toks []exprTok
	i := 0
	for i < len(runes) {
		c := runes[i]
		if unicode.IsSpace(c) {
			i++
		} else if c == '"' || c == '\'' {
			i++
			closed := false
			for i < len(runes) {
				if runes[i] == c {
					if i+1 < len(runes) && runes[i+1] == c {
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return "Text is missing its closing quote."
			}
			toks = append(toks, exprTok{kind: "string"})
		} else if c >= '0' && c <= '9' {
			j := i
			for j < len(runes) && ((runes[j] >= '0' && runes[j] <= '9') || runes[j] == '.') {
				j++
			}
			toks = append(toks, exprTok{kind: "number"})
			i = j
		} else if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_' {
			j := i
			for j < len(runes) && ((runes[j] >= 'A' && runes[j] <= 'Z') || (runes[j] >= 'a' && runes[j] <= 'z') || (runes[j] >= '0' && runes[j] <= '9') || runes[j] == '_' || runes[j] == '.') {
				j++
			}
			word := strings.TrimSuffix(string(runes[i:j]), ".")
			if exprWordOperators[strings.ToLower(word)] {
				toks = append(toks, exprTok{kind: "op", text: strings.ToLower(word)})
			} else {
				toks = append(toks, exprTok{kind: "name", text: word})
			}
			i += len([]rune(word))
		} else if c == '(' {
			toks = append(toks, exprTok{kind: "open", text: "("})
			i++
		} else if c == ')' {
			toks = append(toks, exprTok{kind: "close", text: ")"})
			i++
		} else if c == ',' {
			toks = append(toks, exprTok{kind: "comma", text: ","})
			i++
		} else if i+1 < len(runes) && (string(runes[i:i+2]) == "<>" || string(runes[i:i+2]) == "<=" || string(runes[i:i+2]) == ">=") {
			toks = append(toks, exprTok{kind: "op", text: string(runes[i : i+2])})
			i += 2
		} else if strings.ContainsRune("+-*/=<>", c) {
			toks = append(toks, exprTok{kind: "op", text: string(c)})
			i++
		} else {
			return fmt.Sprintf("Unexpected %q.", string(c))
		}
	}

	open := 0
	for idx, tok := range toks {
		if tok.kind == "open" {
			open++
		} else if tok.kind == "close" {
			open--
			if open < 0 {
				return `A ")" has no "(" before it.`
			}
		} else if tok.kind == "name" && idx+1 < len(toks) && toks[idx+1].kind == "open" && !exprBuiltins[tok.text] {
			return fmt.Sprintf("%s() is not a function.", tok.text)
		}
	}
	if open > 0 {
		return `A ")" is missing.`
	}
	return ""
}

func validateClientActionHasParameters(el map[string]any, ptr, flowName string, ownerParamIDsByOwner map[string]map[string]bool, diags *[]Diagnostic) {
	if len(sliceOfMaps(el["inputs"])) > 0 || len(sliceOfMaps(el["outputs"])) > 0 || len(sliceOfMaps(el["locals"])) > 0 {
		return
	}
	ownerID := strings.TrimSpace(strField(el, "ownerId"))
	ownerParams := ownerParamIDsByOwner[ownerID]
	mutatesNonOwnerState := false
	sharedStatefulOrBranching := false
	for _, node := range sliceOfMaps(el["nodes"]) {
		nt := strField(node, "type")
		if nt == "assign" {
			for _, a := range sliceOfMaps(node["assignments"]) {
				vid := strings.TrimSpace(strField(a, "variableId"))
				if vid != "" && !ownerParams[vid] {
					mutatesNonOwnerState = true
				}
			}
		}
		if ownerID == "" && (nt == "assign" || nt == "if" || nt == "switch" || nt == "forEach" || nt == "callServiceOperation") {
			sharedStatefulOrBranching = true
		}
	}
	if !mutatesNonOwnerState && !sharedStatefulOrBranching {
		return
	}
	*diags = append(*diags, Diagnostic{
		Severity: "warning",
		Pointer:  ptr,
		Code:     "action_no_parameters",
		Detail:   fmt.Sprintf("Client Action %q bypasses parameters (\"No parameters.\") while mutating state or branching. Declare explicit Input, Output, or Local parameters so data flow is tracked.", flowName),
		Hint:     "Add inputs, outputs, or locals to the Client Action (or assign only to the owning Screen/Block's locals).",
	})
}
