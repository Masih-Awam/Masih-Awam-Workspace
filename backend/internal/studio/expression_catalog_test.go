package studio

import "testing"

func TestExpressionCatalogMirrorsCanonicalFunctionsAndOperators(t *testing.T) {
	cat := ExpressionCatalog()
	expectedGroups := map[string]int{
		"Text":          7,
		"Math":          5,
		"Date and Time": 5,
		"Conversion":    5,
		"Logic":         3,
	}
	if len(cat.Groups) != len(expectedGroups) {
		t.Fatalf("expected %d groups, got %d", len(expectedGroups), len(cat.Groups))
	}
	for _, g := range cat.Groups {
		want, ok := expectedGroups[g.Title]
		if !ok {
			t.Fatalf("unexpected group %q", g.Title)
		}
		if len(g.Items) != want {
			t.Fatalf("group %q: expected %d items, got %d", g.Title, want, len(g.Items))
		}
	}
	if len(cat.Operators) != 13 {
		t.Fatalf("expected 13 operators, got %d", len(cat.Operators))
	}
	if cat.Operators[len(cat.Operators)-1].Label != "not" || cat.Operators[len(cat.Operators)-1].Insert != "not " {
		t.Fatalf("unexpected last operator: %+v", cat.Operators[len(cat.Operators)-1])
	}
}

func TestWidgetCatalogIncludesResponsiveViewportSchema(t *testing.T) {
	widgets := WidgetCatalog()
	if len(widgets) == 0 {
		t.Fatal("WidgetCatalog returned empty slice")
	}
	for _, w := range widgets {
		if w.ResponsiveSchema == nil {
			t.Fatalf("widget %q missing ResponsiveSchema", w.ID)
		}
		if len(w.ResponsiveSchema.Viewports) != 3 {
			t.Fatalf("widget %q expected 3 viewports, got %+v", w.ID, w.ResponsiveSchema.Viewports)
		}
		if w.ResponsiveSchema.Variants["desktop"] != "" || w.ResponsiveSchema.Variants["tablet"] != "tablet:" || w.ResponsiveSchema.Variants["mobile"] != "mobile:" {
			t.Fatalf("widget %q unexpected variants: %+v", w.ID, w.ResponsiveSchema.Variants)
		}
		if len(w.ResponsiveSchema.StyleKeys) < 25 {
			t.Fatalf("widget %q expected full BlockStyle keys, got %d", w.ID, len(w.ResponsiveSchema.StyleKeys))
		}
	}
}
