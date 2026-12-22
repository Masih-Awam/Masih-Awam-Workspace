package studio

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestPatternCatalogAndBuilders(t *testing.T) {
	cat := PatternCatalog()
	if len(cat) < 10 {
		t.Fatalf("expected at least 10 patterns, got %d", len(cat))
	}
	for _, meta := range cat {
		root, err := BuildPatternWidget(meta.ID, []string{"DashboardPage"}, "HomeScreen")
		if err != nil {
			t.Fatalf("BuildPatternWidget(%q) failed: %v", meta.ID, err)
		}
		if strField(root, "id") == "" || strField(root, "name") == "" {
			t.Fatalf("pattern %q returned invalid root: %+v", meta.ID, root)
		}
		named := CollectNamedWidgets(root)
		if len(named) == 0 {
			t.Fatalf("pattern %q produced no named widgets", meta.ID)
		}
	}
	if _, err := BuildPatternWidget("unknown-pattern", nil, ""); err == nil {
		t.Fatalf("expected error for unknown patternId")
	}
}

func TestEveryPatternValidatesCleanly(t *testing.T) {
	for _, meta := range PatternCatalog() {
		root, err := BuildPatternWidget(meta.ID, nil, "scr-home")
		if err != nil {
			t.Fatalf("BuildPatternWidget(%q) failed: %v", meta.ID, err)
		}
		doc := map[string]any{
			"elements": []any{
				map[string]any{"id": "dt", "kind": "designTokens", "name": "Tokens", "stylePreset": "shadcn"},
				map[string]any{"id": "st1", "kind": "structure", "name": "FormDraft", "layer": "data", "attributes": []any{map[string]any{"name": "value", "dataType": "text"}}},
				map[string]any{
					"id": "ca1", "kind": "clientAction", "name": "InitApp",
					"nodes": []any{
						map[string]any{"id": "n1", "type": "start", "name": "Start"},
						map[string]any{"id": "n2", "type": "feedbackMessage", "name": "Toast", "props": map[string]any{"message": `"Ready"`}},
						map[string]any{"id": "n3", "type": "end", "name": "End"},
					},
					"edges": []any{
						map[string]any{"from": "n1", "port": "out", "to": "n2"},
						map[string]any{"from": "n2", "port": "out", "to": "n3"},
					},
				},
				map[string]any{
					"id": "scr-home", "kind": "screen", "name": "Home", "route": "/",
					"widgets": []any{root},
				},
			},
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatalf("marshal %q: %v", meta.ID, err)
		}
		diags := ValidateProject(domain.Project{
			ID:   "pat-" + meta.ID,
			Name: "Pattern " + meta.ID,
			Kind: "frontend",
			Data: string(raw),
		})
		for _, d := range diags {
			if d.Severity == "error" {
				t.Fatalf("pattern %q produced validation error: %+v", meta.ID, d)
			}
		}
	}
}

func TestInsertPatternScaffoldsStructureAndLocals(t *testing.T) {
	doc := map[string]any{
		"elements": []any{
			map[string]any{"id": "dt", "kind": "designTokens", "name": "Tokens", "stylePreset": "shadcn"},
			map[string]any{
				"id": "ca1", "kind": "clientAction", "name": "InitApp",
				"nodes": []any{
					map[string]any{"id": "n1", "type": "start", "name": "Start"},
					map[string]any{"id": "n2", "type": "feedbackMessage", "name": "Toast", "props": map[string]any{"message": `"Ready"`}},
					map[string]any{"id": "n3", "type": "end", "name": "End"},
				},
				"edges": []any{
					map[string]any{"from": "n1", "port": "out", "to": "n2"},
					map[string]any{"from": "n2", "port": "out", "to": "n3"},
				},
			},
			map[string]any{
				"id": "scr-login", "kind": "screen", "name": "Login", "route": "/login",
				"widgets": []any{},
			},
		},
	}

	if _, err := MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-login",
		Action:      "insert_pattern",
		PatternID:   "login-screen",
	}); err != nil {
		t.Fatalf("first insert_pattern failed: %v", err)
	}
	if _, err := MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-login",
		Action:      "insert_pattern",
		PatternID:   "login-screen",
	}); err != nil {
		t.Fatalf("second insert_pattern failed: %v", err)
	}

	elements := sliceOfMaps(doc["elements"])
	structCount := 0
	var structID string
	var attrNames []string
	for _, el := range elements {
		if strField(el, "kind") == "structure" && strField(el, "name") == "LoginFormDraft" {
			structCount++
			structID = strField(el, "id")
			if strField(el, "layer") != "logic" {
				t.Fatalf("expected LoginFormDraft layer=logic, got %q", strField(el, "layer"))
			}
			for _, attr := range sliceOfMaps(el["attributes"]) {
				attrNames = append(attrNames, strField(attr, "name"))
			}
		}
	}
	if structCount != 1 {
		t.Fatalf("expected 1 LoginFormDraft structure, got %d", structCount)
	}
	if len(attrNames) != 2 || attrNames[0] != "Email" || attrNames[1] != "Password" {
		t.Fatalf("expected [Email Password] attributes, got %v", attrNames)
	}

	var scr map[string]any
	for _, el := range elements {
		if strField(el, "id") == "scr-login" {
			scr = el
			break
		}
	}
	locals := sliceOfMaps(scr["locals"])
	if len(locals) != 1 || strField(locals[0], "name") != "LoginFormDraft" || strField(locals[0], "refStructureId") != structID {
		t.Fatalf("unexpected screen locals: %+v (want LoginFormDraft -> %s)", locals, structID)
	}

	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal doc: %v", err)
	}
	diags := ValidateProject(domain.Project{
		ID:   "pat-scaffold-login",
		Name: "Login Scaffold",
		Kind: "frontend",
		Data: string(raw),
	})
	for _, d := range diags {
		if d.Severity == "error" {
			t.Fatalf("unexpected validation error: %+v", d)
		}
	}
}

// Every widget a built-in pattern emits must be a type Studio's frontend knows (WIDGET_DEFS), otherwise the
// workspace crashes on open (e.g. the old "table" type: "Cannot read properties of undefined (reading 'fields')").
func TestEveryPatternUsesKnownWidgetTypes(t *testing.T) {
	var walk func(node map[string]any, pattern string)
	walk = func(node map[string]any, pattern string) {
		typ := strField(node, "type")
		if !slices.Contains(KnownWidgetTypes, typ) {
			t.Fatalf("pattern %q emits unknown widget type %q (widget %q)", pattern, typ, strField(node, "name"))
		}
		if kids, ok := node["children"].([]any); ok {
			for _, k := range kids {
				if m, ok := k.(map[string]any); ok {
					walk(m, pattern)
				}
			}
		}
	}
	for _, meta := range PatternCatalog() {
		root, err := BuildPatternWidget(meta.ID, nil, "scr-home")
		if err != nil {
			t.Fatalf("BuildPatternWidget(%q) failed: %v", meta.ID, err)
		}
		walk(root, meta.ID)
	}
}
