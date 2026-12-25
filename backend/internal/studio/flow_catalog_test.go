package studio

import (
	"slices"
	"strings"
	"testing"
)

func TestFlowNodeCatalogCompleteness(t *testing.T) {
	wantCore := []string{
		"start", "end", "assign", "if", "switch", "forEach",
		"raiseException", "exceptionHandler",
		"runServerAction", "runClientAction", "runRepositoryAction",
		"entityAction", "aggregate", "sql",
		"navigate", "feedbackMessage", "runLater", "checkRole", "crypto",
		"wait", "humanApproval", "startWorkflow", "triggerEvent",
		"callServiceOperation", "callExternalService",
		"jsonSerialize", "jsonDeserialize",
		"httpInformational", "httpResponse", "log", "comment",
	}
	wantService := []string{
		"restService", "grpcService", "mcpService", "httpStreamService",
		"websocketService", "mqttService", "amqpService",
	}

	catalog := FlowNodeCatalog()
	if len(catalog) != len(wantCore)+len(wantService) {
		t.Fatalf("expected %d flow nodes (31 core + 7 service), got %d", len(wantCore)+len(wantService), len(catalog))
	}

	byID := make(map[string]CatalogEntry, len(catalog))
	for _, entry := range catalog {
		if _, dup := byID[entry.ID]; dup {
			t.Fatalf("duplicate flow node ID in catalog: %q", entry.ID)
		}
		if entry.Kind != "flow_node" {
			t.Fatalf("expected kind=flow_node for %q, got %q", entry.ID, entry.Kind)
		}
		byID[entry.ID] = entry
	}

	if _, bogus := byID["httpRequest"]; bogus {
		t.Fatalf("bogus legacy ID httpRequest must not be present in FlowNodeCatalog")
	}
	if aliases := LegacyFlowNodeAliases["httpRequest"]; len(aliases) == 0 {
		t.Fatalf("expected LegacyFlowNodeAliases mapping for httpRequest")
	}

	for _, id := range append(slices.Clone(wantCore), wantService...) {
		if _, ok := byID[id]; !ok {
			t.Errorf("missing canonical flow node %q in FlowNodeCatalog", id)
		}
		if _, ok := LookupFlowNodeDef(id); !ok {
			t.Errorf("LookupFlowNodeDef failed for %q", id)
		}
	}

	// Verify exact canonical ports for branching/async nodes (aligned 1:1 with apps/src/domain/flow-nodes.ts)
	portChecks := []struct {
		node string
		want []string
	}{
		{"checkRole", []string{"denied", "granted"}},
		{"runLater", []string{"scheduled", "exhausted"}},
		{"humanApproval", []string{"approved", "rejected"}},
		{"if", []string{"true", "false"}},
		{"forEach", []string{"each", "done"}},
		{"switch", []string{"otherwise"}},
		{"end", []string{}},
		{"comment", []string{}},
	}
	for _, tc := range portChecks {
		def, ok := LookupFlowNodeDef(tc.node)
		if !ok {
			t.Fatalf("missing node %q", tc.node)
		}
		if !slices.Equal(def.Ports, tc.want) {
			t.Errorf("node %q ports: got %v, want %v", tc.node, def.Ports, tc.want)
		}
	}

	if !IsValidFlowNodePort("checkRole", "denied") || !IsValidFlowNodePort("checkRole", "granted") {
		t.Fatalf("expected checkRole denied/granted ports valid")
	}
	if IsValidFlowNodePort("checkRole", "out") {
		t.Fatalf("expected checkRole 'out' port invalid")
	}
	if !IsValidFlowNodePort("switch", "otherwise") || IsValidFlowNodePort("switch", "case:vip") {
		t.Fatalf("expected only the static switch otherwise port to be valid without node properties")
	}
	if ports := FlowNodePorts(FlowNodeInput{Type: "switch", Props: map[string]string{"cases": `[{"id":"vip","condition":"isVip"}]`}}); !slices.Equal(ports, []string{"case:vip", "otherwise"}) {
		t.Fatalf("switch ports should follow its cases: %v", ports)
	}
	if IsValidFlowNodePort("unknownNode", "out") || IsValidFlowNodePort("if", "") {
		t.Fatalf("expected unknown node and empty port invalid")
	}

	// Verify aggregate discovery uses the current Studio query property names and serialized shapes.
	agg, ok := LookupFlowNodeDef("aggregate")
	if !ok {
		t.Fatalf("missing aggregate node")
	}
	for _, field := range []string{"entityId", "alias", "joins", "filters", "sorts", "metrics", "groupBy", "maxRecords", "offset", "distinct", "includeDeleted"} {
		if agg.PropertySchema[field] == "" {
			t.Errorf("aggregate PropertySchema missing %q", field)
		}
	}
	for _, field := range []string{"sources", "output", "limit"} {
		if _, exists := agg.PropertySchema[field]; exists {
			t.Errorf("aggregate PropertySchema advertises unsupported property %q", field)
		}
	}
	for field, required := range map[string][]string{
		"joins":   {"JSON-encoded", "joinType", "'INNER'|'LEFT'|'RIGHT'", "onLeft", "onRight"},
		"filters": {"JSON-encoded", "column", "valueExpr"},
		"metrics": {"JSON-encoded", "'COUNT'|'SUM'|'AVG'|'MIN'|'MAX'", "column"},
		"sorts":   {"JSON-encoded", "column", "direction: 'ASC'|'DESC'"},
	} {
		for _, fragment := range required {
			if !strings.Contains(agg.PropertySchema[field], fragment) {
				t.Errorf("aggregate %s schema %q missing %q", field, agg.PropertySchema[field], fragment)
			}
		}
	}
}

func TestWidgetCatalogSeparatesPrimitivesAndAliases(t *testing.T) {
	catalog := WidgetCatalog()
	primitives := map[string]CatalogEntry{}
	aliases := map[string]CatalogEntry{}

	for _, entry := range catalog {
		switch entry.Kind {
		case "primitive":
			if _, dup := primitives[entry.ID]; dup {
				t.Fatalf("duplicate primitive ID %q", entry.ID)
			}
			primitives[entry.ID] = entry
		case "component_alias":
			if _, dup := aliases[entry.ID]; dup {
				t.Fatalf("duplicate component_alias ID %q", entry.ID)
			}
			if entry.PrimitiveType == "" || !slices.Contains(KnownWidgetTypes, entry.PrimitiveType) {
				t.Fatalf("component_alias %q has invalid PrimitiveType %q", entry.ID, entry.PrimitiveType)
			}
			aliases[entry.ID] = entry
		default:
			t.Fatalf("unexpected WidgetCatalog entry kind %q for %q", entry.Kind, entry.ID)
		}
	}

	if len(primitives) != len(KnownWidgetTypes) {
		t.Fatalf("expected %d primitives, got %d", len(KnownWidgetTypes), len(primitives))
	}
	for _, id := range KnownWidgetTypes {
		p, ok := primitives[id]
		if !ok {
			t.Errorf("missing primitive %q in WidgetCatalog", id)
			continue
		}
		if p.IsContainer == nil {
			t.Errorf("primitive %q missing IsContainer", id)
			continue
		}
		wantContainer := slices.Contains(ContainerWidgetTypes, id)
		if *p.IsContainer != wantContainer {
			t.Errorf("primitive %q IsContainer: got %v, want %v", id, *p.IsContainer, wantContainer)
		}
		wantAllowed := "none"
		if wantContainer {
			wantAllowed = "any"
		}
		if p.AllowedChildren != wantAllowed {
			t.Errorf("primitive %q AllowedChildren: got %q, want %q", id, p.AllowedChildren, wantAllowed)
		}
	}

	// Spot-check key primitives explicitly requested by LC-B08
	for _, key := range []string{"form", "list", "if", "blockInstance"} {
		if _, ok := primitives[key]; !ok {
			t.Errorf("expected primitive %q in WidgetCatalog", key)
		}
	}
	if len(aliases) == 0 {
		t.Fatalf("expected shadcn component_alias entries in WidgetCatalog")
	}
	if card, ok := aliases["card"]; !ok || card.PrimitiveType != "container" {
		t.Fatalf("expected card component_alias backed by container, got %+v", card)
	}
}
