package workspace_e2e_test

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

type catalogRegistryManifest struct {
	WidgetPrimitives []string               `json:"widgetPrimitives"`
	ComponentAliases []string               `json:"componentAliases"`
	FlowNodes        []catalogFlowNodeEntry `json:"flowNodes"`
}

type catalogFlowNodeEntry struct {
	ID          string   `json:"id"`
	Category    string   `json:"category"`
	Layers      []string `json:"layers"`
	HasInput    bool     `json:"hasInput"`
	Ports       []string `json:"ports"`
	InPalette   bool     `json:"inPalette"`
	BlockOnly   bool     `json:"blockOnly"`
	NeedsServer bool     `json:"needsServerLogic"`
	Protocol    string   `json:"protocol"`
}

// The shared manifest is also read by apps/test/domain/catalog-registry-parity.test.ts.
// This compares the live Go catalogs with the stable cross-language contract in testdata.
func TestGoCatalogMatchesSharedTypeScriptRegistryManifest(t *testing.T) {
	want := readCatalogRegistryManifest(t)
	got := liveGoCatalogManifest(t)
	if !catalogRegistryManifestsEqual(got, want) {
		t.Fatalf("live Go catalog differs from the shared TypeScript contract (Go: %d primitives, %d aliases, %d flow nodes; manifest: %d, %d, %d)",
			len(got.WidgetPrimitives), len(got.ComponentAliases), len(got.FlowNodes),
			len(want.WidgetPrimitives), len(want.ComponentAliases), len(want.FlowNodes))
	}
}

func TestGoCatalogParityCheckDetectsMissingManifestEntry(t *testing.T) {
	want := readCatalogRegistryManifest(t)
	got := liveGoCatalogManifest(t)
	if len(want.FlowNodes) == 0 {
		t.Fatal("shared manifest has no flow nodes")
	}
	want.FlowNodes = slices.Clone(want.FlowNodes[:len(want.FlowNodes)-1])
	if catalogRegistryManifestsEqual(got, want) {
		t.Fatal("parity check accepted a manifest with a missing flow node")
	}
}

func readCatalogRegistryManifest(t *testing.T) catalogRegistryManifest {
	t.Helper()
	data, err := os.ReadFile("testdata/catalog-registry-parity.json")
	if err != nil {
		t.Fatalf("read catalog registry manifest: %v", err)
	}
	var manifest catalogRegistryManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("decode catalog registry manifest: %v", err)
	}
	return manifest
}

func liveGoCatalogManifest(t *testing.T) catalogRegistryManifest {
	t.Helper()
	var got catalogRegistryManifest
	for _, entry := range studio.WidgetCatalog() {
		switch entry.Kind {
		case "primitive":
			got.WidgetPrimitives = append(got.WidgetPrimitives, entry.ID)
		case "component_alias":
			got.ComponentAliases = append(got.ComponentAliases, entry.ID)
		default:
			t.Fatalf("unexpected Go widget catalog kind %q for %q", entry.Kind, entry.ID)
		}
	}
	for _, entry := range studio.FlowNodeCatalog() {
		got.FlowNodes = append(got.FlowNodes, catalogFlowNodeEntry{
			ID: entry.ID, Category: entry.Category, Layers: entry.Layers, HasInput: entry.HasInput != nil && *entry.HasInput,
			Ports: entry.Ports, InPalette: entry.InPalette != nil && *entry.InPalette, BlockOnly: entry.BlockOnly,
			NeedsServer: entry.NeedsServer, Protocol: entry.Protocol,
		})
	}
	slices.Sort(got.WidgetPrimitives)
	slices.Sort(got.ComponentAliases)
	slices.SortFunc(got.FlowNodes, func(a, b catalogFlowNodeEntry) int { return strings.Compare(a.ID, b.ID) })
	return got
}

func catalogRegistryManifestsEqual(got, want catalogRegistryManifest) bool {
	return slices.Equal(got.WidgetPrimitives, want.WidgetPrimitives) &&
		slices.Equal(got.ComponentAliases, want.ComponentAliases) &&
		reflect.DeepEqual(got.FlowNodes, want.FlowNodes)
}
