// Package studio provides the canonical Go domain engine for inspecting, mutating,
// validating, and broadcasting workspace project documents with parity to the Studio UI.
package studio

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

var (
	hardcodedColorClassPattern = regexp.MustCompile(`\b(?:bg|text|border|ring|outline|fill|stroke|from|via|to|shadow|divide|decoration|accent|caret)-(?:\[(?:#[0-9a-fA-F]{3,8}|rgba?\([^)]+\)|hsla?\([^)]+\)|oklch\([^)]+\)|oklab\([^)]+\))\](?:/\d+)?|(?:white|black|(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d{2,3}(?:/\d+)?)\b)`)
	hardcodedCSSColorPattern   = regexp.MustCompile(`(?i)(?:#[0-9a-fA-F]{3,8}\b|\b(?:rgba?|hsla?|oklch|oklab)\s*\()`)
	hardcodedFontClassPattern  = regexp.MustCompile(`\bfont-\[`)
	fontMonoClassPattern       = regexp.MustCompile(`\bfont-mono\b`)
	fontSerifClassPattern      = regexp.MustCompile(`\bfont-serif\b`)
	cssAtFontRulePattern       = regexp.MustCompile(`(?i)@(?:font-face|import)\b`)
	cssFontFamilyPattern       = regexp.MustCompile(`(?i)font-family\s*:\s*([^;}\n]+)`)
	identifierPattern          = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
	nonIdentCharsPattern       = regexp.MustCompile(`[^A-Za-z0-9_]+`)
	multiUnderscorePattern     = regexp.MustCompile(`_+`)
)

func hasHardcodedStyleColor(v any) bool {
	switch val := v.(type) {
	case string:
		return hardcodedCSSColorPattern.MatchString(val)
	case map[string]any:
		for _, child := range val {
			if hasHardcodedStyleColor(child) {
				return true
			}
		}
	case []any:
		for _, child := range val {
			if hasHardcodedStyleColor(child) {
				return true
			}
		}
	}
	return false
}

var (
	ErrInvalidDocument      = errors.New("invalid project document")
	ErrElementNotFound      = errors.New("element not found")
	ErrVersionConflict      = errors.New("project version conflict")
	ErrFolderDepthExceeded  = errors.New("folder depth exceeds maximum of 2 levels")
	ErrConfirmationRequired = errors.New("explicit confirmation required")
	ErrHardcodedColor       = errors.New("hardcoded color is not allowed")
	ErrHardcodedFont        = errors.New("hardcoded font is not allowed")
)

// CanonicalDesignSystemFonts lists the allowed Design System font families (matching theme-presets.ts + system/generic fallbacks).
var CanonicalDesignSystemFonts = map[string]bool{
	"plus jakarta sans":  true,
	"public sans":        true,
	"inter":              true,
	"dm sans":            true,
	"geist":              true,
	"outfit":             true,
	"poppins":            true,
	"roboto":             true,
	"manrope":            true,
	"source serif 4":     true,
	"lora":               true,
	"playfair display":   true,
	"merriweather":       true,
	"instrument serif":   true,
	"geist mono":         true,
	"jetbrains mono":     true,
	"fira code":          true,
	"ibm plex mono":      true,
	"space mono":         true,
	"segoe ui variable":  true,
	"segoe ui":           true,
	"system-ui":          true,
	"-apple-system":      true,
	"blinkmacsystemfont": true,
	"sans-serif":         true,
	"serif":              true,
	"monospace":          true,
	"ui-sans-serif":      true,
	"ui-serif":           true,
	"ui-monospace":       true,
}

func primaryFontFamily(stack string) string {
	first, _, _ := strings.Cut(stack, ",")
	return strings.ToLower(strings.Trim(strings.TrimSpace(first), `"'`))
}

// SanitizeIdentifierName converts arbitrary display names into valid Studio identifiers (^[A-Za-z][A-Za-z0-9_]*$).
func SanitizeIdentifierName(raw string) string {
	s := nonIdentCharsPattern.ReplaceAllString(strings.TrimSpace(raw), "_")
	s = multiUnderscorePattern.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_")
	if s == "" {
		return "AssetItem"
	}
	if s[0] < 'A' || (s[0] > 'Z' && s[0] < 'a') || s[0] > 'z' {
		s = "Asset_" + s
	}
	return s
}

// ValidateDesignSystemFontStack ensures a designTokens.fonts entry starts with a canonical Design System font family.
func ValidateDesignSystemFontStack(stack string) error {
	fam := primaryFontFamily(stack)
	if fam == "" || !CanonicalDesignSystemFonts[fam] {
		return fmt.Errorf("%w: %q is not a canonical Design System font (use Plus Jakarta Sans, Inter, DM Sans, Geist, Instrument Serif, JetBrains Mono, etc.)", ErrHardcodedFont, stack)
	}
	return nil
}

// ValidateCSSNoHardcodedFonts rejects @font-face, @import, and raw font-family declarations in CSS so Design System tokens remain the single source of truth.
func ValidateCSSNoHardcodedFonts(css string) error {
	if cssAtFontRulePattern.MatchString(css) {
		return fmt.Errorf("%w in CSS: @font-face and @import are forbidden; configure fonts via ui_update_design_tokens", ErrHardcodedFont)
	}
	for _, m := range cssFontFamilyPattern.FindAllStringSubmatch(css, -1) {
		val := strings.ToLower(strings.TrimSpace(m[1]))
		if strings.HasPrefix(val, "var(--font-") || val == "inherit" || val == "initial" || val == "unset" {
			continue
		}
		return fmt.Errorf("%w in CSS: font-family %q must use var(--font-sans|serif|mono), not hardcoded font names", ErrHardcodedFont, strings.TrimSpace(m[1]))
	}
	return nil
}

func extractDeclaredFontFamilies(fonts map[string]any) map[string]bool {
	out := map[string]bool{}
	for _, v := range fonts {
		if s, ok := v.(string); ok {
			if fam := primaryFontFamily(s); fam != "" {
				out[fam] = true
			}
		}
	}
	return out
}

// ValidateFontStylesheetURL ensures Google Fonts stylesheet URLs only load canonical Design System fonts (and match designTokens.fonts when set).
func ValidateFontStylesheetURL(rawURL string, declaredFonts map[string]any) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("%w: invalid font stylesheet URL %q", ErrHardcodedFont, rawURL)
	}
	families := u.Query()["family"]
	if len(families) == 0 {
		return nil
	}
	declared := extractDeclaredFontFamilies(declaredFonts)
	for _, f := range families {
		name, _, _ := strings.Cut(f, ":")
		fam := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(name, "+", " ")))
		if fam == "" || !CanonicalDesignSystemFonts[fam] {
			return fmt.Errorf("%w: fontStylesheets loads non-Design-System font %q", ErrHardcodedFont, name)
		}
		if len(declared) > 0 && !declared[fam] {
			return fmt.Errorf("%w: fontStylesheets loads %q which is not declared in designTokens.fonts", ErrHardcodedFont, name)
		}
	}
	return nil
}

// ValidateCSSNoHardcodedColors rejects raw hex/rgb/rgba/hsl/oklch literals in CSS so Design System tokens remain the single source of truth.
func ValidateCSSNoHardcodedColors(css string) error {
	if hardcodedCSSColorPattern.MatchString(css) {
		return fmt.Errorf("%w in CSS: use var(--primary), var(--background), var(--card), var(--border), var(--foreground), or color-mix(in srgb, var(--primary) 25%%, transparent)", ErrHardcodedColor)
	}
	return nil
}

// KnownElementKinds lists all 22 Studio element kinds from apps/src/domain/model.ts.
var KnownElementKinds = []string{
	"entity",
	"entityDiagram",
	"sqlQuery",
	"structure",
	"siteProperty",
	"serverVariable",
	"clientVariable",
	"sessionVariable",
	"serverAction",
	"workflow",
	"repositoryAction",
	"clientAction",
	"exposedService",
	"externalService",
	"role",
	"screen",
	"block",
	"uiComponent",
	"designTokens",
	"asset",
	"timer",
	"testSuite",
}

// ElementSummary is a compact index entry for an element inside a project outline.
type ElementSummary struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	FolderID string `json:"folderId,omitempty"`
}

// FolderSummary describes a Studio folder inside a project outline.
type FolderSummary struct {
	ID       string `json:"id"`
	Scope    string `json:"scope"`
	Name     string `json:"name"`
	ParentID string `json:"parentId,omitempty"`
}

// ProjectOutline provides a token-efficient overview of a workspace project.
type ProjectOutline struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Description  string           `json:"description,omitempty"`
	Kind         string           `json:"kind"`
	StackID      string           `json:"stackId"`
	FrameworkID  string           `json:"frameworkId,omitempty"`
	Version      int64            `json:"version"`
	UpdatedAt    int64            `json:"updatedAt,omitempty"`
	Schemas      []string         `json:"schemas,omitempty"`
	Folders      []FolderSummary  `json:"folders"`
	CountsByKind map[string]int   `json:"countsByKind"`
	Elements     []ElementSummary `json:"elements"`
}

// Diagnostic describes a domain validation error or warning with actionable fix hints.
type Diagnostic struct {
	Severity string `json:"severity"` // "error" | "warning"
	Pointer  string `json:"pointer"`
	Code     string `json:"code"`
	Detail   string `json:"detail"`
	Hint     string `json:"hint,omitempty"`
}

// ParseDocument unmarshals a project's JSON Data string into a mutable map.
func ParseDocument(raw string) (map[string]any, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, ErrInvalidDocument
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil || doc == nil {
		return nil, ErrInvalidDocument
	}
	return doc, nil
}

// BuildOutline extracts a compact ProjectOutline from a persisted domain.Project.
func BuildOutline(p domain.Project) (ProjectOutline, error) {
	doc, err := ParseDocument(p.Data)
	if err != nil {
		return ProjectOutline{}, err
	}

	outline := ProjectOutline{
		ID:           p.ID,
		Name:         p.Name,
		Description:  strField(doc, "description"),
		Kind:         p.Kind,
		StackID:      p.StackID,
		FrameworkID:  strField(doc, "frameworkId"),
		Version:      VersionOf(doc),
		UpdatedAt:    int64Field(doc, "updatedAt"),
		Schemas:      strSliceField(doc, "schemas"),
		Folders:      make([]FolderSummary, 0),
		CountsByKind: make(map[string]int),
		Elements:     make([]ElementSummary, 0),
	}

	for _, f := range sliceOfMaps(doc["folders"]) {
		outline.Folders = append(outline.Folders, FolderSummary{
			ID:       strField(f, "id"),
			Scope:    strField(f, "scope"),
			Name:     strField(f, "name"),
			ParentID: strField(f, "parentId"),
		})
	}

	for _, el := range sliceOfMaps(doc["elements"]) {
		kind := strField(el, "kind")
		outline.CountsByKind[kind]++
		outline.Elements = append(outline.Elements, ElementSummary{
			ID:       strField(el, "id"),
			Kind:     kind,
			Name:     strField(el, "name"),
			FolderID: strField(el, "folderId"),
		})
	}
	return outline, nil
}

// GetElement returns a single element map by ID from a project's JSON document.
func GetElement(p domain.Project, elementID string) (map[string]any, error) {
	doc, err := ParseDocument(p.Data)
	if err != nil {
		return nil, err
	}
	for _, el := range sliceOfMaps(doc["elements"]) {
		if strField(el, "id") == elementID {
			return el, nil
		}
	}
	return nil, ErrElementNotFound
}

// ValidateProject checks structural and referential invariants on a project document.
func strField(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func int64Field(m map[string]any, key string) int64 {
	switch v := m[key].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	case json.Number:
		n, _ := v.Int64()
		return n
	default:
		return 0
	}
}

func strSliceField(m map[string]any, key string) []string {
	raw, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func sliceOfMaps(v any) []map[string]any {
	raw, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}
