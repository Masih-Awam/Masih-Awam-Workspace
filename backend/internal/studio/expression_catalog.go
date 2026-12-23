package studio

// ExpressionCatalogItem describes a single built-in expression function or operator.
// Mirrors apps/src/domain/expression-catalog.ts CatalogItem.
type ExpressionCatalogItem struct {
	Label  string `json:"label"`
	Insert string `json:"insert"`
	Type   string `json:"type,omitempty"`
}

// ExpressionCatalogGroup groups related built-in expression functions.
type ExpressionCatalogGroup struct {
	Title string                  `json:"title"`
	Items []ExpressionCatalogItem `json:"items"`
}

// ExpressionCatalogData contains all built-in expression function groups and operators.
type ExpressionCatalogData struct {
	Groups    []ExpressionCatalogGroup `json:"groups"`
	Operators []ExpressionCatalogItem  `json:"operators"`
}

func exprFn(name, args string) ExpressionCatalogItem {
	sig := name + "(" + args + ")"
	return ExpressionCatalogItem{Label: sig, Insert: sig}
}

// ExpressionCatalog returns the canonical built-in functions and operators mirrored from
// apps/src/domain/expression-catalog.ts (LC-38).
func ExpressionCatalog() ExpressionCatalogData {
	return ExpressionCatalogData{
		Groups: []ExpressionCatalogGroup{
			{
				Title: "Text",
				Items: []ExpressionCatalogItem{
					exprFn("Length", "Text"),
					exprFn("Substr", "Text, Start, Length"),
					exprFn("Index", "Text, Search"),
					exprFn("Trim", "Text"),
					exprFn("ToUpper", "Text"),
					exprFn("ToLower", "Text"),
					exprFn("Replace", "Text, Find, ReplaceWith"),
				},
			},
			{
				Title: "Math",
				Items: []ExpressionCatalogItem{
					exprFn("Abs", "Number"),
					exprFn("Round", "Number, Decimals"),
					exprFn("Min", "A, B"),
					exprFn("Max", "A, B"),
					exprFn("Mod", "A, B"),
				},
			},
			{
				Title: "Date and Time",
				Items: []ExpressionCatalogItem{
					exprFn("CurrDate", ""),
					exprFn("CurrDateTime", ""),
					exprFn("AddDays", "Date, Days"),
					exprFn("DiffDays", "From, To"),
					exprFn("NewDate", "Year, Month, Day"),
				},
			},
			{
				Title: "Conversion",
				Items: []ExpressionCatalogItem{
					exprFn("IntegerToText", "Value"),
					exprFn("TextToInteger", "Text"),
					exprFn("TextToDecimal", "Text"),
					exprFn("DecimalToText", "Value"),
					exprFn("BooleanToText", "Value"),
				},
			},
			{
				Title: "Logic",
				Items: []ExpressionCatalogItem{
					exprFn("If", "Condition, WhenTrue, WhenFalse"),
					exprFn("IsEmail", "Text"),
					exprFn("NullIdentifier", ""),
				},
			},
		},
		Operators: []ExpressionCatalogItem{
			{Label: "=", Insert: " = "},
			{Label: "<>", Insert: " <> "},
			{Label: "<", Insert: " < "},
			{Label: ">", Insert: " > "},
			{Label: "<=", Insert: " <= "},
			{Label: ">=", Insert: " >= "},
			{Label: "+", Insert: " + "},
			{Label: "-", Insert: " - "},
			{Label: "*", Insert: " * "},
			{Label: "/", Insert: " / "},
			{Label: "and", Insert: " and "},
			{Label: "or", Insert: " or "},
			{Label: "not", Insert: "not "},
		},
	}
}
