package react

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

// The structural tokens of the Design Tokens: how thick borders are, how deep shadows are, how much a surface blurs what is
// behind it, and how dense controls are. Each one sets a CSS variable, and the rules below make the data-slot hooks of the
// components follow them. The same rules are written by the Studio (apps/src/domain/design-system.ts) and tested against
// the same cases (testdata/structural-cases.json), so the preview and the generated app cannot differ.

var (
	// What a length or a shadow may be made of: no braces, semicolons, quotes, at-signs or backslashes, so a value cannot
	// close the rule it is written into.
	cssValue     = regexp.MustCompile(`(?i)^[a-z0-9#%.,()\s/+*-]{1,200}$`)
	cssForbidden = regexp.MustCompile(`(?i)url\s*\(|expression\s*\(|/\*|\*/`)
	densityValue = regexp.MustCompile(`^\d+(\.\d+)?$`)
	presetName   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
)

type structuralToken struct {
	variable  string
	value     func(*ir.IRDesignTokens) string
	isDensity bool
}

var structuralTokens = []structuralToken{
	{variable: "--ds-border-width", value: func(t *ir.IRDesignTokens) string { return t.BorderWidth }},
	{variable: "--ds-shadow-card", value: func(t *ir.IRDesignTokens) string { return t.ShadowCard }},
	{variable: "--ds-shadow-control", value: func(t *ir.IRDesignTokens) string { return t.ShadowControl }},
	{variable: "--ds-backdrop-blur", value: func(t *ir.IRDesignTokens) string { return t.BackdropBlur }},
	{variable: "--ds-density", value: func(t *ir.IRDesignTokens) string { return t.Density }, isDensity: true},
}

func safeStructuralValue(raw string, density bool) (string, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", false
	}
	if density {
		n, err := strconv.ParseFloat(value, 64)
		if err != nil || !densityValue.MatchString(value) || n < 0.5 || n > 2 {
			return "", false
		}
		return strconv.FormatFloat(n, 'f', -1, 64), true
	}
	if !cssValue.MatchString(value) || cssForbidden.MatchString(value) {
		return "", false
	}
	return value, true
}

// structuralVariables is the variables a Design Tokens sets, in the order they are written.
func structuralVariables(tokens *ir.IRDesignTokens) [][2]string {
	if tokens == nil {
		return nil
	}
	var out [][2]string
	for _, t := range structuralTokens {
		if v, ok := safeStructuralValue(t.value(tokens), t.isDensity); ok {
			out = append(out, [2]string{t.variable, v})
		}
	}
	return out
}

// stylePresetOf is the style name for `data-style`, or "" when it is empty or not made of lowercase letters, digits and dashes.
func stylePresetOf(tokens *ir.IRDesignTokens) string {
	if tokens == nil {
		return ""
	}
	name := strings.TrimSpace(tokens.StylePreset)
	if presetName.MatchString(name) {
		return name
	}
	return ""
}

// structuralCSS is the rules that make the data-slot hooks follow the structural variables. A rule is written only for a
// token that is set, so a Design Tokens that sets none produces no CSS. They are not in a layer, so they win over the
// utility classes a component carries.
func structuralCSS(tokens *ir.IRDesignTokens) string {
	set := map[string]bool{}
	for _, kv := range structuralVariables(tokens) {
		set[kv[0]] = true
	}
	var rules []string
	rule := func(selector string, declarations ...string) {
		if len(declarations) == 0 {
			return
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s {\n", selector)
		for _, d := range declarations {
			fmt.Fprintf(&b, "  %s\n", d)
		}
		b.WriteString("}")
		rules = append(rules, b.String())
	}
	if set["--ds-border-width"] {
		rule(`[data-slot="card"], [data-slot="button"], [data-slot="input"], [data-slot="table"], [data-slot="badge"]`, "border-width: var(--ds-border-width);")
	}
	if set["--ds-shadow-card"] {
		rule(`[data-slot="card"]`, "box-shadow: var(--ds-shadow-card);")
	}
	if set["--ds-shadow-control"] {
		rule(`[data-slot="button"], [data-slot="input"]`, "box-shadow: var(--ds-shadow-control);")
	}
	if set["--ds-backdrop-blur"] {
		rule(`[data-slot="card"], [data-slot="sidebar"], [data-slot="nav"]`, "-webkit-backdrop-filter: blur(var(--ds-backdrop-blur));", "backdrop-filter: blur(var(--ds-backdrop-blur));")
	}
	if set["--ds-density"] {
		rule(`[data-slot="input"]:not(textarea), [data-slot="button"]:not(:has(> svg:only-child))`, "height: calc(2.25rem * var(--ds-density));")
		rule(`[data-slot="table"] :is(th, td)`, "padding-block: calc(0.5rem * var(--ds-density));")
	}
	if len(rules) == 0 {
		return ""
	}
	return "/* Structural tokens (Design Tokens): the data-slot hooks. */\n" + strings.Join(rules, "\n") + "\n"
}
