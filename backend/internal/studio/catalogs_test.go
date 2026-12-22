package studio

import "testing"

func TestCatalogsNonEmpty(t *testing.T) {
	if len(WidgetCatalog()) == 0 {
		t.Fatal("WidgetCatalog must not be empty")
	}
	if len(FlowNodeCatalog()) == 0 {
		t.Fatal("FlowNodeCatalog must not be empty")
	}
	if len(StackCatalog()) == 0 {
		t.Fatal("StackCatalog must not be empty")
	}
}
