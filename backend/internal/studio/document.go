// Package studio provides the canonical Go domain engine for inspecting, mutating,
// validating, and broadcasting workspace project documents with parity to the Studio UI.
package studio

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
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
func ValidateProject(p domain.Project) []Diagnostic {
	doc, err := ParseDocument(p.Data)
	if err != nil {
		return []Diagnostic{{
			Severity: "error",
			Pointer:  "/",
			Code:     "invalid_document",
			Detail:   "Project data is not valid JSON.",
			Hint:     "Ensure the project document is a valid JSON object.",
		}}
	}

	var diags []Diagnostic
	if !domain.ValidProjectID(p.ID) {
		diags = append(diags, Diagnostic{
			Severity: "error",
			Pointer:  "/id",
			Code:     "invalid_project_id",
			Detail:   fmt.Sprintf("Project ID %q does not match required format.", p.ID),
			Hint:     "Use alphanumeric characters, hyphens, or underscores starting with an alphanumeric character.",
		})
	}
	if strings.TrimSpace(p.Name) == "" {
		diags = append(diags, Diagnostic{
			Severity: "error",
			Pointer:  "/name",
			Code:     "missing_name",
			Detail:   "Project name must not be empty.",
			Hint:     "Set a non-empty project name using project_update_settings.",
		})
	}

	folderIDs := make(map[string]bool)
	for _, f := range sliceOfMaps(doc["folders"]) {
		if fid := strField(f, "id"); fid != "" {
			folderIDs[fid] = true
		}
	}

	elements := sliceOfMaps(doc["elements"])
	elementIDs := make(map[string]bool, len(elements))
	entityIDs := make(map[string]bool)
	structures := make(map[string]string)
	screenIDs := make(map[string]bool)
	actionIDs := make(map[string]bool)
	serverActionIDs := make(map[string]bool)
	repoActionIDs := make(map[string]bool)
	blockHandlers := make(map[string]bool)
	seenNames := make(map[string]map[string]bool)
	dataCount := 0
	logicCount := 0
	hasDesignTokens := false
	hasStylePreset := false
	hasDarkColors := false
	var declaredFonts map[string]any

	for i, el := range elements {
		id := strField(el, "id")
		kind := strField(el, "kind")
		ptr := fmt.Sprintf("/elements/%d", i)
		if kind == "designTokens" {
			hasDesignTokens = true
			if strings.TrimSpace(strField(el, "stylePreset")) != "" {
				hasStylePreset = true
			}
			if dc, ok := el["darkColors"].(map[string]any); ok && len(dc) > 0 {
				hasDarkColors = true
			}
			if fm, ok := el["fonts"].(map[string]any); ok {
				declaredFonts = fm
				for fk, fv := range fm {
					if s, ok := fv.(string); ok && strings.TrimSpace(s) != "" {
						if err := ValidateDesignSystemFontStack(s); err != nil {
							diags = append(diags, Diagnostic{
								Severity: "error",
								Pointer:  fmt.Sprintf("%s/fonts/%s", ptr, fk),
								Code:     "non_design_system_font",
								Detail:   err.Error(),
								Hint:     "Choose a canonical Design System font in ui_update_design_tokens (e.g. Plus Jakarta Sans, Inter, DM Sans, Geist, Instrument Serif, JetBrains Mono).",
							})
						}
					}
				}
			}
		}

		if id == "" {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Pointer:  ptr + "/id",
				Code:     "missing_element_id",
				Detail:   "Element is missing an id.",
				Hint:     "Assign a unique identifier to every element.",
			})
		} else if elementIDs[id] {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Pointer:  ptr + "/id",
				Code:     "duplicate_element_id",
				Detail:   fmt.Sprintf("Duplicate element id %q.", id),
				Hint:     "Ensure every element in the project has a unique id.",
			})
		} else {
			elementIDs[id] = true
		}

		if !slices.Contains(KnownElementKinds, kind) {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Pointer:  ptr + "/kind",
				Code:     "unknown_element_kind",
				Detail:   fmt.Sprintf("Unknown element kind %q.", kind),
				Hint:     "Use one of the 22 canonical Studio element kinds.",
			})
		}

		if fid := strField(el, "folderId"); fid != "" && !folderIDs[fid] {
			diags = append(diags, Diagnostic{
				Severity: "warning",
				Pointer:  ptr + "/folderId",
				Code:     "dangling_folder_ref",
				Detail:   fmt.Sprintf("Element %q references missing folderId %q.", id, fid),
				Hint:     "Move the element to an existing folder or top level via project_manage_folders.",
			})
		}

		if kind != "testSuite" && kind != "designTokens" {
			elName := strings.TrimSpace(strField(el, "name"))
			if !identifierPattern.MatchString(elName) {
				diags = append(diags, Diagnostic{
					Severity: "error",
					Pointer:  ptr + "/name",
					Code:     "invalid_element_name",
					Detail:   fmt.Sprintf("Element %q (%s) must start with a letter and contain only letters, digits, and underscores.", elName, kind),
					Hint:     "Use a valid identifier without spaces or hyphens (e.g. ApexEngineV8).",
				})
			} else {
				if seenNames[kind] == nil {
					seenNames[kind] = make(map[string]bool)
				}
				lowerName := strings.ToLower(elName)
				if seenNames[kind][lowerName] {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Pointer:  ptr + "/name",
						Code:     "duplicate_element_name",
						Detail:   fmt.Sprintf("Duplicate %s name %q.", kind, elName),
						Hint:     "Give every element of the same kind a unique identifier name.",
					})
				}
				seenNames[kind][lowerName] = true
			}
		}

		if kind == "entity" && id != "" {
			entityIDs[id] = true
		}
		if kind == "structure" && id != "" {
			layer := strings.TrimSpace(strField(el, "layer"))
			if layer == "" {
				layer = "logic"
			}
			structures[id] = layer
		}
		if kind == "screen" && id != "" {
			screenIDs[id] = true
		}
		switch kind {
		case "entity", "structure", "clientVariable", "serverVariable", "sessionVariable":
			dataCount++
		case "clientAction", "serverAction", "workflow":
			logicCount++
			if id != "" {
				actionIDs[id] = true
			}
			if kind == "serverAction" && id != "" {
				serverActionIDs[id] = true
			}
		case "repositoryAction":
			if id != "" {
				repoActionIDs[id] = true
			}
		case "block":
			for _, h := range sliceOfMaps(el["handlers"]) {
				if hn := strField(h, "name"); hn != "" {
					blockHandlers[hn] = true
				}
				if hid := strField(h, "id"); hid != "" {
					blockHandlers[hid] = true
				}
			}
		}
	}

	if strings.EqualFold(p.Kind, "frontend") && len(screenIDs) == 0 {
		diags = append(diags, Diagnostic{
			Severity: "warning",
			Pointer:  "/elements",
			Code:     "no_screens",
			Detail:   "Frontend project has no screens yet.",
			Hint:     "Create at least one screen with ui_upsert_screen before finishing.",
		})
	}
	if strings.EqualFold(p.Kind, "frontend") && len(screenIDs) > 0 {
		if dataCount == 0 {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Pointer:  "/elements",
				Code:     "missing_data_layer",
				Detail:   "Frontend project with screens has no Data models or variables.",
				Hint:     "Define Data structures/variables via data_upsert_structure, data_upsert_entity, or data_upsert_variable.",
			})
		}
		if logicCount == 0 {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Pointer:  "/elements",
				Code:     "missing_logic_layer",
				Detail:   "Frontend project with screens has no Logic flows.",
				Hint:     "Define interactive clientAction/serverAction flows via logic_upsert_flow and wire them to buttons/inputs.",
			})
		}
	}
	if hasDesignTokens && strings.EqualFold(p.Kind, "frontend") && !hasStylePreset {
		diags = append(diags, Diagnostic{
			Severity: "warning",
			Pointer:  "/elements",
			Code:     "missing_style_preset",
			Detail:   "Design tokens do not specify a stylePreset.",
			Hint:     "Set stylePreset (shadcn, fluent, material, apple, linear, brutalist, or avalonia) via ui_update_design_tokens.",
		})
	}
	if hasDesignTokens && strings.EqualFold(p.Kind, "frontend") && !hasDarkColors {
		diags = append(diags, Diagnostic{
			Severity: "warning",
			Pointer:  "/elements",
			Code:     "missing_dark_colors",
			Detail:   "Design tokens do not define darkColors.",
			Hint:     "Set darkColors in ui_update_design_tokens so Dark Mode has proper surfaces and contrast.",
		})
	}

	if protoCSS, _ := doc["prototypeCss"].(string); protoCSS != "" {
		if hardcodedCSSColorPattern.MatchString(protoCSS) {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Pointer:  "/prototypeCss",
				Code:     "hardcoded_prototype_css_color",
				Detail:   "prototypeCss contains hardcoded hex/rgb/hsl colors instead of Design System CSS variables.",
				Hint:     "Replace hardcoded colors with var(--primary), var(--background), var(--card), var(--border), var(--foreground), or color-mix(in srgb, var(--primary) 25%, transparent).",
			})
		}
		if err := ValidateCSSNoHardcodedFonts(protoCSS); err != nil {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Pointer:  "/prototypeCss",
				Code:     "hardcoded_prototype_css_font",
				Detail:   err.Error(),
				Hint:     "Remove @font-face/@import and raw font-family rules from prototypeCss; configure fonts via ui_update_design_tokens.",
			})
		}
	}
	for fi, fsURL := range strSliceField(doc, "fontStylesheets") {
		if err := ValidateFontStylesheetURL(fsURL, declaredFonts); err != nil {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Pointer:  fmt.Sprintf("/fontStylesheets/%d", fi),
				Code:     "undeclared_font_stylesheet",
				Detail:   err.Error(),
				Hint:     "Only load canonical Design System fonts declared in designTokens.fonts.",
			})
		}
	}

	hasMonoFont := false
	hasSerifFont := false
	if declaredFonts != nil {
		if m, ok := declaredFonts["mono"].(string); ok && strings.TrimSpace(m) != "" {
			hasMonoFont = true
		}
		if s, ok := declaredFonts["serif"].(string); ok && strings.TrimSpace(s) != "" {
			hasSerifFont = true
		}
	}

	// Second pass: cross-element references (entity attribute refs, flow edges).
	for i, el := range elements {
		kind := strField(el, "kind")
		ptr := fmt.Sprintf("/elements/%d", i)

		if kind == "entity" {
			for ai, attr := range sliceOfMaps(el["attributes"]) {
				if strField(attr, "dataType") == "identifier" {
					ref := strField(attr, "refEntityId")
					if ref != "" && !entityIDs[ref] {
						diags = append(diags, Diagnostic{
							Severity: "error",
							Pointer:  fmt.Sprintf("%s/attributes/%d/refEntityId", ptr, ai),
							Code:     "dangling_entity_ref",
							Detail:   fmt.Sprintf("Attribute %q references missing entity %q.", strField(attr, "name"), ref),
							Hint:     "Create the target entity or update refEntityId to a valid entity id.",
						})
					}
				}
			}
		}

		if kind == "structure" {
			if strings.TrimSpace(strField(el, "value")) != "" || len(sliceOfMaps(el["records"])) > 0 || len(sliceOfMaps(el["sampleRecords"])) > 0 {
				diags = append(diags, Diagnostic{
					Severity: "error",
					Pointer:  ptr,
					Code:     "structure_has_data",
					Detail:   fmt.Sprintf("Structure %q must define schema only (no data values or records).", strField(el, "name")),
					Hint:     "Keep structures schema-only; store actual data in a clientVariable, sessionVariable, serverVariable, or entity.",
				})
			}
			stLayer := strings.TrimSpace(strField(el, "layer"))
			if stLayer == "" {
				stLayer = "logic"
			}
			for aIdx, rawAttr := range sliceOfMaps(el["attributes"]) {
				attrDT := strings.TrimSpace(strField(rawAttr, "dataType"))
				refID := strings.TrimSpace(strField(rawAttr, "refStructureId"))
				if attrDT == "list" {
					if item, ok := rawAttr["item"].(map[string]any); ok && strField(item, "dataType") == "structure" {
						refID = strings.TrimSpace(strField(item, "refStructureId"))
					}
				}
				if refID != "" {
					if refLayer, exists := structures[refID]; exists {
						allowed := (stLayer == "data" && refLayer == "data") ||
							(stLayer == "logic" && (refLayer == "data" || refLayer == "logic")) ||
							(stLayer == "repository" && refLayer == "repository")
						if !allowed {
							diags = append(diags, Diagnostic{
								Severity: "error",
								Pointer:  fmt.Sprintf("%s/attributes/%d", ptr, aIdx),
								Code:     "invalid_structure_layer",
								Detail:   fmt.Sprintf("%s structure %q field %q references a %s structure; reverse/cross-layer dependency is forbidden (flow: Data => Logic => Interface).", strings.ToUpper(stLayer[:1])+stLayer[1:], strField(el, "name"), strField(rawAttr, "name"), refLayer),
								Hint:     "Fix the structure layer or reference a structure from an allowed lower/same layer.",
							})
						}
					}
				}
			}
		}

		if kind == "clientVariable" || kind == "serverVariable" || kind == "sessionVariable" || kind == "siteProperty" {
			if len(sliceOfMaps(el["attributes"])) > 0 {
				diags = append(diags, Diagnostic{
					Severity: "error",
					Pointer:  ptr + "/attributes",
					Code:     "variable_has_inline_schema",
					Detail:   fmt.Sprintf("Variable %q cannot define inline structure attributes.", strField(el, "name")),
					Hint:     "Define schema fields in a Data Structure (layer: \"data\"), not inline on a variable.",
				})
			}
		}

		if kind == "clientVariable" || kind == "serverVariable" || kind == "sessionVariable" {
			dt := strings.TrimSpace(strField(el, "dataType"))
			switch dt {
			case "structure":
				refStruct := strings.TrimSpace(strField(el, "refStructureId"))
				layer, ok := structures[refStruct]
				if refStruct == "" || !ok {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Pointer:  ptr + "/refStructureId",
						Code:     "invalid_variable_type",
						Detail:   fmt.Sprintf("Variable %q (dataType: structure) must reference an existing Data structure via refStructureId.", strField(el, "name")),
						Hint:     "Create a Data structure via data_upsert_structure (layer: \"data\") and pass its ID in refStructureId.",
					})
				} else if layer != "data" {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Pointer:  ptr + "/refStructureId",
						Code:     "invalid_variable_type",
						Detail:   fmt.Sprintf("Variable %q references a %s structure; only Data structures are allowed (flow: Data => Logic => Interface).", strField(el, "name"), layer),
						Hint:     "Reference a structure with layer: \"data\".",
					})
				}
			case "text", "integer", "longInteger", "decimal", "currency", "boolean", "date", "time", "dateTime", "email", "phoneNumber", "binary", "identifier":
				// Primitive variables (like Environments) are valid without a backing structure.
			case "list":
				item, _ := el["item"].(map[string]any)
				itemDT := strField(item, "dataType")
				if item == nil || itemDT == "" {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Pointer:  ptr + "/item",
						Code:     "invalid_variable_type",
						Detail:   fmt.Sprintf("Variable %q (dataType: list) must specify item.dataType (primitive or \"structure\" with layer: \"data\").", strField(el, "name")),
						Hint:     "Set item: {dataType: \"text\"} or {dataType: \"structure\", refStructureId: \"<data-structure-id>\"}.",
					})
				} else if itemDT == "structure" {
					itemStruct := strings.TrimSpace(strField(item, "refStructureId"))
					layer, ok := structures[itemStruct]
					if itemStruct == "" || !ok || layer != "data" {
						diags = append(diags, Diagnostic{
							Severity: "error",
							Pointer:  ptr + "/item",
							Code:     "invalid_variable_type",
							Detail:   fmt.Sprintf("Variable %q (dataType: list) must specify item.refStructureId pointing to an existing Data structure (layer: \"data\").", strField(el, "name")),
							Hint:     "Set item.refStructureId to an existing Data structure (layer: \"data\").",
						})
					}
				}
			default:
				diags = append(diags, Diagnostic{
					Severity: "error",
					Pointer:  ptr + "/dataType",
					Code:     "invalid_variable_type",
					Detail:   fmt.Sprintf("Variable %q has unsupported dataType %q.", strField(el, "name"), dt),
					Hint:     "Use a primitive dataType (text, integer, boolean, etc.), \"structure\" (layer: \"data\"), or \"list\".",
				})
			}
			if rawVal := strings.TrimSpace(strField(el, "value")); rawVal != "" && (dt == "structure" || dt == "list") {
				var parsed any
				if err := json.Unmarshal([]byte(rawVal), &parsed); err != nil {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Pointer:  ptr + "/value",
						Code:     "invalid_variable_value",
						Detail:   fmt.Sprintf("Variable %q starting value is not valid JSON.", strField(el, "name")),
						Hint:     "Provide a valid JSON object (for structure) or JSON array (for list).",
					})
				} else if _, isArr := parsed.([]any); dt == "list" && !isArr {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Pointer:  ptr + "/value",
						Code:     "invalid_variable_value",
						Detail:   fmt.Sprintf("Variable %q (list) starting value must be a JSON array.", strField(el, "name")),
						Hint:     "Wrap initial list rows in a JSON array [...].",
					})
				} else if _, isObj := parsed.(map[string]any); dt == "structure" && !isObj {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Pointer:  ptr + "/value",
						Code:     "invalid_variable_value",
						Detail:   fmt.Sprintf("Variable %q (structure) starting value must be a JSON object.", strField(el, "name")),
						Hint:     "Use a JSON object {...} for structure initial value.",
					})
				}
			}
		}

		if kind == "serverAction" || kind == "repositoryAction" || kind == "clientAction" || kind == "workflow" {
			nodeIDs := make(map[string]bool)
			nodeTypes := make(map[string]string)
			actionNodeCount := 0
			for ni, n := range sliceOfMaps(el["nodes"]) {
				nid := strField(n, "id")
				ntype := strField(n, "type")
				if nid != "" {
					nodeIDs[nid] = true
					nodeTypes[nid] = ntype
				}
				if ntype != "" && ntype != "start" && ntype != "end" {
					actionNodeCount++
				}
				if kind == "repositoryAction" && (ntype == "runServerAction" || ntype == "runClientAction" || ntype == "navigate" || ntype == "triggerEvent" || ntype == "feedbackMessage") {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Pointer:  fmt.Sprintf("%s/nodes/%d/type", ptr, ni),
						Code:     "reverse_layer_dependency",
						Detail:   fmt.Sprintf("Repository action %q node %q (%s) cannot consume upper Logic/Interface layers (flow: Data => Repository => Logic => Interface).", strField(el, "name"), strField(n, "name"), ntype),
						Hint:     "Move orchestration or UI actions to a Server Action or Client Action.",
					})
				}
				if (kind == "serverAction" || kind == "workflow") && (ntype == "runClientAction" || ntype == "navigate" || ntype == "triggerEvent") {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Pointer:  fmt.Sprintf("%s/nodes/%d/type", ptr, ni),
						Code:     "reverse_layer_dependency",
						Detail:   fmt.Sprintf("%s %q node %q (%s) cannot consume upper Client/Interface layers (flow: Data => Logic => Interface).", kind, strField(el, "name"), strField(n, "name"), ntype),
						Hint:     "Server Logic must not invoke Client Actions, Screen navigation, or Block events.",
					})
				}
				props, _ := n["props"].(map[string]any)
				if ntype == "navigate" {
					targetID, _ := props["screenId"].(string)
					if targetID == "" || !screenIDs[targetID] {
						diags = append(diags, Diagnostic{
							Severity: "error",
							Pointer:  fmt.Sprintf("%s/nodes/%d/props/screenId", ptr, ni),
							Code:     "invalid_navigate_target",
							Detail:   fmt.Sprintf("Navigate node %q has missing or unknown screenId %q.", strField(n, "name"), targetID),
							Hint:     "Set props.screenId to an existing screen element ID (not a route path).",
						})
					}
				}
				if ntype == "feedbackMessage" {
					msg, _ := props["message"].(string)
					if strings.TrimSpace(msg) == "" {
						diags = append(diags, Diagnostic{
							Severity: "error",
							Pointer:  fmt.Sprintf("%s/nodes/%d/props/message", ptr, ni),
							Code:     "missing_feedback_message",
							Detail:   fmt.Sprintf("FeedbackMessage node %q is missing props.message.", strField(n, "name")),
							Hint:     "Set props.message to a quoted string expression (e.g. '\"Saved!\"').",
						})
					}
				}
				if ntype == "assign" {
					for ai, a := range sliceOfMaps(n["assignments"]) {
						if strings.TrimSpace(strField(a, "variableId")) == "" || strings.TrimSpace(strField(a, "value")) == "" {
							diags = append(diags, Diagnostic{
								Severity: "error",
								Pointer:  fmt.Sprintf("%s/nodes/%d/assignments/%d", ptr, ni, ai),
								Code:     "invalid_assignment",
								Detail:   fmt.Sprintf("Assign node %q has an assignment missing variableId or value.", strField(n, "name")),
								Hint:     "Each assignment in an assign node must set variableId (element/local ID, NOT 'target') and value (expression).",
							})
						}
					}
				}
				if ntype == "sql" && strings.TrimSpace(strField(props, "sql")) == "" {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Pointer:  fmt.Sprintf("%s/nodes/%d/props/sql", ptr, ni),
						Code:     "missing_sql_query",
						Detail:   fmt.Sprintf("SQL node %q in %s %q is missing props.sql.", strField(n, "name"), kind, strField(el, "name")),
						Hint:     "Set props.sql to a valid SQL query (NOT props.query).",
					})
				}
				if ntype == "runServerAction" {
					targetID := strings.TrimSpace(strField(props, "actionId"))
					if targetID == "" || !serverActionIDs[targetID] {
						diags = append(diags, Diagnostic{
							Severity: "error",
							Pointer:  fmt.Sprintf("%s/nodes/%d/props/actionId", ptr, ni),
							Code:     "invalid_server_action_target",
							Detail:   fmt.Sprintf("RunServerAction node %q in %s %q must reference a serverAction (got %q).", strField(n, "name"), kind, strField(el, "name"), targetID),
							Hint:     "Set props.actionId to an existing serverAction ID, or use type \"runRepositoryAction\" when calling a repositoryAction.",
						})
					}
				}
				if ntype == "runRepositoryAction" {
					targetID := strings.TrimSpace(strField(props, "actionId"))
					if targetID == "" || !repoActionIDs[targetID] {
						diags = append(diags, Diagnostic{
							Severity: "error",
							Pointer:  fmt.Sprintf("%s/nodes/%d/props/actionId", ptr, ni),
							Code:     "invalid_repository_action_target",
							Detail:   fmt.Sprintf("RunRepositoryAction node %q in %s %q must reference a repositoryAction (got %q).", strField(n, "name"), kind, strField(el, "name"), targetID),
							Hint:     "Set props.actionId to an existing repositoryAction ID.",
						})
					}
				}
			}
			if kind == "repositoryAction" {
				for _, sec := range []string{"inputs", "outputs", "locals"} {
					for pi, param := range sliceOfMaps(el[sec]) {
						refID := strings.TrimSpace(strField(param, "refStructureId"))
						if refID != "" && structures[refID] != "" && structures[refID] != "repository" {
							diags = append(diags, Diagnostic{
								Severity: "error",
								Pointer:  fmt.Sprintf("%s/%s/%d/refStructureId", ptr, sec, pi),
								Code:     "invalid_layer_structure",
								Detail:   fmt.Sprintf("Parameter %q of repositoryAction %q uses a %s structure (%s). Repository can only use Repository structures.", strField(param, "name"), strField(el, "name"), structures[refID], refID),
								Hint:     "Use a structure with layer: \"repository\".",
							})
						}
					}
				}
			}
			if strings.EqualFold(p.Kind, "frontend") && actionNodeCount == 0 {
				diags = append(diags, Diagnostic{
					Severity: "error",
					Pointer:  ptr + "/nodes",
					Code:     "empty_logic_flow",
					Detail:   fmt.Sprintf("Logic flow %q has no action nodes between start and end.", strField(el, "name")),
					Hint:     "Add at least one real node (assign, feedbackMessage, navigate, if, callExternalService, callServiceOperation) between start and end.",
				})
			}
			for ei, edge := range sliceOfMaps(el["edges"]) {
				from := strField(edge, "from")
				to := strField(edge, "to")
				port := strField(edge, "port")
				if !nodeIDs[from] || !nodeIDs[to] {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Pointer:  fmt.Sprintf("%s/edges/%d", ptr, ei),
						Code:     "dangling_flow_edge",
						Detail:   fmt.Sprintf("Flow edge %q -> %q references a missing node.", from, to),
						Hint:     "Ensure both 'from' and 'to' refer to existing node IDs in the flow.",
					})
				}
				fromType := nodeTypes[from]
				if port == "next" && fromType != "if" && fromType != "switch" && fromType != "forEach" {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Pointer:  fmt.Sprintf("%s/edges/%d/port", ptr, ei),
						Code:     "invalid_edge_port",
						Detail:   fmt.Sprintf("Flow edge from %q uses unsupported port \"next\".", from),
						Hint:     "Use port \"out\" for linear flow edges (\"true\"/\"false\" for if, \"each\"/\"done\" for forEach).",
					})
				}
			}
			// Reachability check matching Studio UI validate-flow.ts
			adj := make(map[string][]string)
			for _, edge := range sliceOfMaps(el["edges"]) {
				from := strField(edge, "from")
				to := strField(edge, "to")
				if from != "" && to != "" {
					adj[from] = append(adj[from], to)
				}
			}
			reachable := make(map[string]bool)
			var queue []string
			for _, n := range sliceOfMaps(el["nodes"]) {
				ntype := strField(n, "type")
				nid := strField(n, "id")
				if nid != "" && (ntype == "start" || ntype == "exceptionHandler") {
					reachable[nid] = true
					queue = append(queue, nid)
				}
			}
			for len(queue) > 0 {
				curr := queue[0]
				queue = queue[1:]
				for _, nxt := range adj[curr] {
					if !reachable[nxt] {
						reachable[nxt] = true
						queue = append(queue, nxt)
					}
				}
			}
			for ni, n := range sliceOfMaps(el["nodes"]) {
				nid := strField(n, "id")
				ntype := strField(n, "type")
				if nid != "" && ntype != "comment" && !reachable[nid] {
					diags = append(diags, Diagnostic{
						Severity: "warning",
						Pointer:  fmt.Sprintf("%s/nodes/%d", ptr, ni),
						Code:     "orphan_flow_node",
						Detail:   fmt.Sprintf("Node %q in %q is not connected to the flow.", strField(n, "name"), strField(el, "name")),
						Hint:     "Connect every node along a path from Start, or remove unused nodes.",
					})
				}
			}
			diags = append(diags, validateFlowLayout(el, ptr)...)
		}
		if kind == "screen" || kind == "block" {
			validateWidgetTreeParity(sliceOfMaps(el["widgets"]), ptr+"/widgets", p.Kind, hasDesignTokens, hasMonoFont, hasSerifFont, screenIDs, actionIDs, blockHandlers, &diags)
		}
	}

	validateTestSuites(elements, &diags)
	validateTrueChangeParity(elements, &diags)
	return diags
}

func validateWidgetTreeParity(widgets []map[string]any, basePtr string, projectKind string, hasDesignTokens bool, hasMonoFont bool, hasSerifFont bool, screenIDs map[string]bool, actionIDs map[string]bool, blockHandlers map[string]bool, diags *[]Diagnostic) {
	isFrontend := strings.EqualFold(projectKind, "frontend")
	for i, w := range widgets {
		ptr := fmt.Sprintf("%s/%d", basePtr, i)
		wtype := strField(w, "type")
		compID := strField(w, "componentId")
		classes := strField(w, "classes")
		props, _ := w["props"].(map[string]any)
		if isFrontend && wtype == "button" {
			onClick := strings.TrimSpace(strField(props, "onClick"))
			screenID := strings.TrimSpace(strField(props, "screenId"))
			href := strings.TrimSpace(strField(props, "href"))
			openDialogID := strings.TrimSpace(strField(props, "openDialogId"))
			closeDialogID := strings.TrimSpace(strField(props, "closeDialogId"))
			feedbackMsg := strings.TrimSpace(strField(props, "feedbackMessage"))
			btnType := strings.TrimSpace(strField(props, "type"))
			isShellToggle := strField(props, "sidebarToggle") == "true" || strField(props, "themeToggle") == "true" || strField(props, "navItem") == "true"
			if onClick != "" && !actionIDs[onClick] && !blockHandlers[onClick] {
				*diags = append(*diags, Diagnostic{
					Severity: "error",
					Pointer:  ptr + "/props/onClick",
					Code:     "invalid_action_ref",
					Detail:   fmt.Sprintf("Button %q references missing action %q.", strField(w, "name"), onClick),
					Hint:     "Set props.onClick to an existing clientAction/serverAction ID created via logic_upsert_flow.",
				})
			} else if onClick == "" && screenID == "" && href == "" && openDialogID == "" && closeDialogID == "" && feedbackMsg == "" && !isShellToggle && btnType != "submit" {
				*diags = append(*diags, Diagnostic{
					Severity: "error",
					Pointer:  ptr + "/props/onClick",
					Code:     "unwired_button",
					Detail:   fmt.Sprintf("Button %q has no onClick action, screenId, or href.", strField(w, "name")),
					Hint:     "Wire props.onClick to a real clientAction via logic_upsert_flow (even if domId also drives a 3D canvas), or set props.screenId / props.href.",
				})
			}
		}
		if isFrontend && (wtype == "input" || wtype == "textarea" || wtype == "select" || wtype == "checkbox" || wtype == "switch" || wtype == "radio-group" || wtype == "slider") {
			if strings.TrimSpace(strField(props, "variable")) == "" {
				*diags = append(*diags, Diagnostic{
					Severity: "error",
					Pointer:  ptr + "/props/variable",
					Code:     "unbound_form_input",
					Detail:   fmt.Sprintf("Form input %q (%s) is missing props.variable binding.", strField(w, "name"), wtype),
					Hint:     "Bind props.variable to a Data variable or screen local so user input is captured and usable in Logic.",
				})
			}
		}
		if wtype == "link" {
			screenID, _ := props["screenId"].(string)
			extURL, _ := props["url"].(string)
			href, _ := props["href"].(string)
			openDialogID := strings.TrimSpace(strField(props, "openDialogId"))
			toggleTheme, _ := props["toggleTheme"].(string)
			themeToggle, _ := props["themeToggle"].(string)
			isAnchor := strings.HasPrefix(strings.TrimSpace(href), "#")
			if strings.TrimSpace(extURL) == "" && !isAnchor && openDialogID == "" && toggleTheme != "true" && themeToggle != "true" && (screenID == "" || !screenIDs[screenID]) {
				*diags = append(*diags, Diagnostic{
					Severity: "error",
					Pointer:  ptr + "/props/screenId",
					Code:     "invalid_link_target",
					Detail:   fmt.Sprintf("Link widget %q references missing or unknown screenId %q.", strField(w, "name"), screenID),
					Hint:     "Set props.screenId to an existing screen element ID, props.href to \"#\" or \"#section-id\" for in-page/mock links, or props.url for external links.",
				})
			}
			linkLabel, _ := props["label"].(string)
			if len(sliceOfMaps(w["children"])) == 0 && strings.TrimSpace(linkLabel) == "" {
				*diags = append(*diags, Diagnostic{
					Severity: "error",
					Pointer:  ptr + "/props/label",
					Code:     "missing_link_label",
					Detail:   fmt.Sprintf("Link widget %q has no children and is missing props.label.", strField(w, "name")),
					Hint:     "Link widgets without children must set props.label (quoted expression, e.g. '\"Dashboard\"'), NOT props.text.",
				})
			}
		} else if navProp, _ := props["navigate"].(string); strings.TrimSpace(navProp) != "" {
			*diags = append(*diags, Diagnostic{
				Severity: "warning",
				Pointer:  ptr + "/props/navigate",
				Code:     "unsupported_navigate_prop",
				Detail:   fmt.Sprintf("Widget %q (%s) sets unsupported props.navigate.", strField(w, "name"), wtype),
				Hint:     "Containers/buttons do not use props.navigate; use a link widget with props.screenId or a button with props.onClick referencing a clientAction.",
			})
		}
		if compID != "" && classes != "" {
			*diags = append(*diags, Diagnostic{
				Severity: "warning",
				Pointer:  ptr + "/classes",
				Code:     "component_classes_override",
				Detail:   fmt.Sprintf("Widget %q sets both componentId %q and custom classes, which replaces uiComponent.classes instead of merging.", strField(w, "name"), compID),
				Hint:     "Omit classes on widgets with componentId so they inherit the Design System component styling.",
			})
		}
		if hasDesignTokens && classes != "" && hardcodedColorClassPattern.MatchString(classes) {
			*diags = append(*diags, Diagnostic{
				Severity: "error",
				Pointer:  ptr + "/classes",
				Code:     "hardcoded_color_class",
				Detail:   fmt.Sprintf("Widget %q uses hardcoded color classes (%q) instead of semantic designTokens.", strField(w, "name"), classes),
				Hint:     "Use semantic token classes (bg-background, bg-card, text-foreground, text-muted-foreground, border-border, bg-primary, bg-accent) so designTokens and Light/Dark mode apply.",
			})
		}
		if classes != "" && hardcodedFontClassPattern.MatchString(classes) {
			*diags = append(*diags, Diagnostic{
				Severity: "error",
				Pointer:  ptr + "/classes",
				Code:     "hardcoded_font_class",
				Detail:   fmt.Sprintf("Widget %q uses arbitrary Tailwind font class (%q) instead of Design System fonts.", strField(w, "name"), classes),
				Hint:     "Remove font-[...] classes and configure fonts via ui_update_design_tokens.",
			})
		}
		if hasDesignTokens && classes != "" {
			if !hasMonoFont && fontMonoClassPattern.MatchString(classes) {
				*diags = append(*diags, Diagnostic{
					Severity: "error",
					Pointer:  ptr + "/classes",
					Code:     "undeclared_font_class",
					Detail:   fmt.Sprintf("Widget %q uses font-mono, but designTokens.fonts.mono is not configured.", strField(w, "name")),
					Hint:     "Declare designTokens.fonts.mono via ui_update_design_tokens (e.g. JetBrains Mono) or remove font-mono.",
				})
			}
			if !hasSerifFont && fontSerifClassPattern.MatchString(classes) {
				*diags = append(*diags, Diagnostic{
					Severity: "error",
					Pointer:  ptr + "/classes",
					Code:     "undeclared_font_class",
					Detail:   fmt.Sprintf("Widget %q uses font-serif, but designTokens.fonts.serif is not configured.", strField(w, "name")),
					Hint:     "Declare designTokens.fonts.serif via ui_update_design_tokens (e.g. Instrument Serif) or remove font-serif.",
				})
			}
		}
		if children := sliceOfMaps(w["children"]); len(children) > 0 {
			validateWidgetTreeParity(children, ptr+"/children", projectKind, hasDesignTokens, hasMonoFont, hasSerifFont, screenIDs, actionIDs, blockHandlers, diags)
		}
	}
}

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
