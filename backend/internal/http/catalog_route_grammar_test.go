package httpapi

import (
	"reflect"
	"testing"
)

func TestCatalogPublishesRouteGrammar(t *testing.T) {
	cat := BuildFrontendCapabilityCatalog(`{}`, "p1")
	if cat.RouteGrammar.Version != 1 || !cat.RouteGrammar.DynamicSegments {
		t.Fatalf("catalog must publish dynamic route support, got %+v", cat.RouteGrammar)
	}
	want := []string{"text", "integer", "longInteger", "decimal", "currency", "boolean", "date", "time", "dateTime", "email", "phoneNumber", "identifier"}
	if !reflect.DeepEqual(cat.RouteGrammar.ParamTypes, want) {
		t.Fatalf("param types drifted from the editor grammar: %v", cat.RouteGrammar.ParamTypes)
	}
}
