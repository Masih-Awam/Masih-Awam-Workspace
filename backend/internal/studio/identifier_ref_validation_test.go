package studio

import (
	"encoding/json"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestValidateProjectIdentifierRefCases(t *testing.T) {
	makeProject := func(attr map[string]any, includeTarget bool) domain.Project {
		elems := []any{}
		if includeTarget {
			elems = append(elems, map[string]any{
				"id": "ent-item", "kind": "entity", "name": "Item",
				"attributes": []any{map[string]any{"id": "ai-id", "name": "id", "dataType": "integer", "primaryKey": true}},
			})
		}
		elems = append(elems, map[string]any{
			"id": "ent-movement", "kind": "entity", "name": "StockMovement",
			"attributes": []any{
				map[string]any{"id": "am-id", "name": "id", "dataType": "integer", "primaryKey": true},
				attr,
			},
		})
		raw, err := json.Marshal(map[string]any{"id": "proj-ref-test", "name": "RefTest", "kind": "fullstack", "stackId": "nextjs", "elements": elems})
		if err != nil {
			t.Fatal(err)
		}
		return domain.Project{
			ID: "proj-ref-test", Name: "RefTest", Kind: "fullstack", StackID: "nextjs",
			Data: string(raw),
		}
	}

	cases := []struct {
		name          string
		attr          map[string]any
		includeTarget bool
		wantCode      string
		wantPointer   string
	}{
		{
			name:          "missing refEntityId",
			attr:          map[string]any{"id": "am-item", "name": "itemId", "dataType": "identifier"},
			includeTarget: true,
			wantCode:      "missing_entity_ref",
			wantPointer:   "/elements/1/attributes/1/refEntityId",
		},
		{
			name:          "empty refEntityId",
			attr:          map[string]any{"id": "am-item", "name": "itemId", "dataType": "identifier", "refEntityId": "   "},
			includeTarget: true,
			wantCode:      "missing_entity_ref",
			wantPointer:   "/elements/1/attributes/1/refEntityId",
		},
		{
			name:          "padded refEntityId",
			attr:          map[string]any{"id": "am-item", "name": "itemId", "dataType": "identifier", "refEntityId": " ent-item "},
			includeTarget: true,
			wantCode:      "dangling_entity_ref",
			wantPointer:   "/elements/1/attributes/1/refEntityId",
		},
		{
			name:          "dangling deleted target",
			attr:          map[string]any{"id": "am-item", "name": "itemId", "dataType": "identifier", "refEntityId": "ent-item"},
			includeTarget: false,
			wantCode:      "dangling_entity_ref",
			wantPointer:   "/elements/0/attributes/1/refEntityId",
		},
		{
			name:          "valid target",
			attr:          map[string]any{"id": "am-item", "name": "itemId", "dataType": "identifier", "refEntityId": "ent-item"},
			includeTarget: true,
			wantCode:      "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diags := ValidateProject(makeProject(tc.attr, tc.includeTarget))
			var found *Diagnostic
			for i := range diags {
				if diags[i].Code == "missing_entity_ref" || diags[i].Code == "dangling_entity_ref" {
					found = &diags[i]
					break
				}
			}
			if tc.wantCode == "" {
				if found != nil {
					t.Fatalf("unexpected ref diagnostic: %+v", *found)
				}
				return
			}
			if found == nil {
				t.Fatalf("expected %s, got diagnostics: %+v", tc.wantCode, diags)
			}
			if found.Code != tc.wantCode || found.Pointer != tc.wantPointer || found.Severity != "error" {
				t.Fatalf("got %+v, want severity=error code=%s pointer=%s", *found, tc.wantCode, tc.wantPointer)
			}
		})
	}
}
