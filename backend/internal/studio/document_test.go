package studio

import (
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestParseDocumentAndBuildOutline(t *testing.T) {
	if _, err := ParseDocument(""); err != ErrInvalidDocument {
		t.Fatalf("expected ErrInvalidDocument for empty input, got %v", err)
	}
	if _, err := ParseDocument("{bad json"); err != ErrInvalidDocument {
		t.Fatalf("expected ErrInvalidDocument for invalid json, got %v", err)
	}

	p := domain.Project{
		ID:      "app-1",
		Name:    "Orders",
		Kind:    "backend",
		StackID: "nodejs",
		Data: `{
			"id":"app-1","name":"Orders","description":"Order API","kind":"backend","stackId":"nodejs","frameworkId":"express",
			"version":3,"updatedAt":1700000000000,"schemas":["public"],
			"folders":[{"id":"f1","scope":"logic","name":"Auth"}],
			"elements":[
				{"id":"e1","kind":"entity","name":"User","folderId":"f1"},
				{"id":"a1","kind":"serverAction","name":"Login"}
			]
		}`,
	}

	outline, err := BuildOutline(p)
	if err != nil {
		t.Fatalf("BuildOutline failed: %v", err)
	}
	if outline.Version != 3 || outline.FrameworkID != "express" || len(outline.Folders) != 1 || len(outline.Elements) != 2 {
		t.Fatalf("unexpected outline: %+v", outline)
	}
	if outline.CountsByKind["entity"] != 1 || outline.CountsByKind["serverAction"] != 1 {
		t.Fatalf("unexpected countsByKind: %+v", outline.CountsByKind)
	}

	el, err := GetElement(p, "a1")
	if err != nil {
		t.Fatalf("GetElement failed: %v", err)
	}
	if el["name"] != "Login" {
		t.Fatalf("unexpected element: %+v", el)
	}
	if _, err := GetElement(p, "missing"); err != ErrElementNotFound {
		t.Fatalf("expected ErrElementNotFound, got %v", err)
	}
	if _, err := GetElement(domain.Project{Data: "bad"}, "a1"); err != ErrInvalidDocument {
		t.Fatalf("expected ErrInvalidDocument, got %v", err)
	}
	if _, err := BuildOutline(domain.Project{Data: "bad"}); err != ErrInvalidDocument {
		t.Fatalf("expected ErrInvalidDocument, got %v", err)
	}
}

func TestValidateProject(t *testing.T) {
	// Invalid JSON
	diags := ValidateProject(domain.Project{ID: "p1", Name: "P1", Data: "{"})
	if len(diags) != 1 || diags[0].Code != "invalid_document" {
		t.Fatalf("expected invalid_document, got %+v", diags)
	}

	// Clean valid project
	clean := domain.Project{
		ID:   "p-ok",
		Name: "Clean",
		Data: `{
			"folders":[{"id":"f1","scope":"data","name":"Core"}],
			"elements":[
				{"id":"ent-user","kind":"entity","name":"User","folderId":"f1","attributes":[]},
				{"id":"ent-order","kind":"entity","name":"Order","attributes":[{"name":"userId","dataType":"identifier","refEntityId":"ent-user"}]},
				{"id":"act-1","kind":"serverAction","name":"CreateOrder","nodes":[{"id":"n1","type":"start"},{"id":"n2","type":"end"}],"edges":[{"from":"n1","to":"n2"}]}
			]
		}`,
	}
	if got := ValidateProject(clean); len(got) != 0 {
		t.Fatalf("expected 0 diagnostics for clean project, got %+v", got)
	}

	// Anchor/mock links (#, #docs) are valid in frontend screens without a screenId
	anchorProj := domain.Project{
		ID:   "anchor-proj",
		Name: "Anchor Proj",
		Data: `{
			"elements":[
				{"id":"dt","kind":"designTokens","name":"Tokens","stylePreset":"linear","colors":{"primary":"#5E6AD2"},"darkColors":{"background":"#08090A"}},
				{"id":"scr-home","kind":"screen","name":"Home","route":"/","access":"anyone","widgets":[
					{"id":"lnk-docs","type":"link","name":"DocsLink","props":{"label":"\"Docs\"","href":"#docs"}},
					{"id":"lnk-mock","type":"link","name":"MockLink","props":{"label":"\"Security\"","href":"#"}},
					{"id":"sec-docs","type":"container","name":"DocsSection","props":{"domId":"docs"}}
				]}
			]
		}`,
	}
	if got := ValidateProject(anchorProj); len(got) != 0 {
		t.Fatalf("expected 0 diagnostics for # anchor links, got %+v", got)
	}

	// Project with multiple errors and warnings
	broken := domain.Project{
		ID:   "-bad",
		Name: "   ",
		Data: `{
			"folders":[{"id":"f1","scope":"data","name":"Core"}],
			"elements":[
				{"id":"","kind":"unknownKind","name":"Bad"},
				{"id":"dup","kind":"entity","name":"A","folderId":"missing-folder","attributes":[{"name":"ref","dataType":"identifier","refEntityId":"missing-ent"}]},
				{"id":"dup","kind":"serverAction","name":"B","nodes":[{"id":"n1"}],"edges":[{"from":"n1","to":"n99"}]}
			]
		}`,
	}
	diags = ValidateProject(broken)
	codes := map[string]bool{}
	for _, d := range diags {
		codes[d.Code] = true
	}
	for _, want := range []string{
		"invalid_project_id",
		"missing_name",
		"missing_element_id",
		"unknown_element_kind",
		"duplicate_element_id",
		"dangling_folder_ref",
		"dangling_entity_ref",
		"missing_flow_node_type",
	} {
		if !codes[want] {
			t.Fatalf("expected diagnostic %q in %+v", want, diags)
		}
	}

	// Design system parity warnings (component_classes_override + hardcoded_color_class)
	dsViolation := domain.Project{
		ID:   "ds-warn",
		Name: "DS Warn",
		Data: `{
			"prototypeCss": ".bad { background: rgba(120,130,255,.2); }",
			"elements":[
				{"id":"dt1","kind":"designTokens","name":"Tokens"},
				{"id":"c1","kind":"uiComponent","name":"Card","widget":"container","classes":"rounded border"},
				{"id":"s1","kind":"screen","name":"Home","route":"/","widgets":[
					{"id":"w1","type":"container","name":"Wrapper","classes":"flex bg-[#f5f5f5]","children":[
						{"id":"w2","type":"container","name":"CardUse","componentId":"c1","classes":"bg-white p-4"}
					]}
				]}
			]
		}`,
	}
	dsDiags := ValidateProject(dsViolation)
	dsCodes := map[string]bool{}
	for _, d := range dsDiags {
		dsCodes[d.Code] = true
	}
	if !dsCodes["component_classes_override"] || !dsCodes["hardcoded_color_class"] || !dsCodes["hardcoded_prototype_css_color"] {
		t.Fatalf("expected component_classes_override, hardcoded_color_class, and hardcoded_prototype_css_color, got %+v", dsDiags)
	}

	// Clean Design System usage produces 0 diagnostics
	dsClean := domain.Project{
		ID:   "ds-clean",
		Name: "DS Clean",
		Data: `{
			"elements":[
				{"id":"dt1","kind":"designTokens","name":"Tokens"},
				{"id":"c1","kind":"uiComponent","name":"Card","widget":"container","classes":"rounded border"},
				{"id":"s1","kind":"screen","name":"Home","route":"/","widgets":[
					{"id":"w1","type":"container","name":"Wrapper","classes":"flex bg-background text-foreground","children":[
						{"id":"w2","type":"container","name":"CardUse","componentId":"c1"}
					]}
				]}
			]
		}`,
	}
	if got := ValidateProject(dsClean); len(got) != 0 {
		t.Fatalf("expected 0 diagnostics for clean design system usage, got %+v", got)
	}

	// Strict flow & link parity checks
	strictBroken := domain.Project{
		ID:   "strict-broken",
		Name: "Strict Broken",
		Kind: "frontend",
		Data: `{
			"elements":[
				{"id":"blk1","kind":"block","name":"Nav","widgets":[
					{"id":"c1","type":"container","name":"NavItem","props":{"navigate":"/dashboard"}},
					{"id":"l1","type":"link","name":"BadLink","props":{"screenId":"missing-scr"}}
				]},
				{"id":"ca1","kind":"clientAction","name":"GoDash","nodes":[
					{"id":"n1","type":"start","name":"Start"},
					{"id":"n2","type":"navigate","name":"Nav","props":{"screen":"/dashboard"}},
					{"id":"n3","type":"feedbackMessage","name":"Toast","props":{"messageType":"success"}},
					{"id":"n5","type":"assign","name":"BadAssign","assignments":[{"target":"v1","value":"v1"}]},
					{"id":"n4","type":"end","name":"End"}
				],"edges":[
					{"from":"n1","port":"next","to":"n2"},
					{"from":"n2","port":"out","to":"n3"},
					{"from":"n3","port":"out","to":"n5"},
					{"from":"n5","port":"out","to":"n4"}
				]}
			]
		}`,
	}
	strictDiags := ValidateProject(strictBroken)
	strictCodes := map[string]bool{}
	for _, d := range strictDiags {
		strictCodes[d.Code] = true
	}
	for _, want := range []string{
		"no_screens",
		"unsupported_navigate_prop",
		"invalid_link_target",
		"missing_link_label",
		"invalid_navigate_target",
		"missing_feedback_message",
		"invalid_assignment",
		"invalid_edge_port",
	} {
		if !strictCodes[want] {
			t.Fatalf("expected diagnostic %q in %+v", want, strictDiags)
		}
	}
}

func TestEmptyExternalServiceGraphIsEditableDraft(t *testing.T) {
	project := domain.Project{
		ID:   "p-service-draft",
		Name: "Service Draft",
		Kind: "backend",
		Data: `{"elements":[{"id":"ext-1","kind":"externalService","name":"Payments","protocol":"rest","address":"https://","nodes":[],"edges":[]}]}`,
	}
	diagnostics := ValidateProject(project)
	hard, drafts, _ := PartitionSaveDiagnostics(diagnostics)
	if len(hard) != 0 {
		t.Fatalf("empty external service flow must remain an editable draft: hard diagnostics = %+v", hard)
	}
	foundDraft := false
	for _, diagnostic := range drafts {
		if diagnostic.Code == "incomplete_external_service_flow" && diagnostic.Severity == "warning" {
			foundDraft = true
		}
	}
	if !foundDraft {
		t.Fatalf("expected external-service draft warning, got %+v", diagnostics)
	}
}

func TestValidateProjectFontsAndDataLogicParity(t *testing.T) {
	// Font loopholes + missing Data/Logic/Button/Input wiring
	broken := domain.Project{
		ID:   "font-logic-broken",
		Name: "Font Logic Broken",
		Kind: "frontend",
		Data: `{
			"prototypeCss": ".x { font-family: 'Space Grotesk', sans-serif; }",
			"fontStylesheets": ["https://fonts.googleapis.com/css2?family=Space+Grotesk:wght@400&family=JetBrains+Mono:wght@400"],
			"elements":[
				{"id":"dt","kind":"designTokens","name":"Tokens","stylePreset":"linear","darkColors":{"background":"#08090A"},"fonts":{"sans":"'Space Grotesk', sans-serif"}},
				{"id":"ca-empty","kind":"clientAction","name":"EmptyFlow","nodes":[{"id":"s","type":"start"},{"id":"e","type":"end"}],"edges":[{"from":"s","to":"e"}]},
				{"id":"scr-1","kind":"screen","name":"Home","route":"/","widgets":[
					{"id":"t1","type":"text","name":"Mono","classes":"font-mono font-['Space_Grotesk']","props":{"text":"\"Hi\""}},
					{"id":"b1","type":"button","name":"UnwiredBtn","props":{"label":"\"Studio\"","domId":"sora-mode-studio"}},
					{"id":"b2","type":"button","name":"BadRefBtn","props":{"label":"\"Bad\"","onClick":"non-existent-action"}},
					{"id":"i1","type":"input","name":"UnboundInput","props":{"placeholder":"\"Email\""}}
				]}
			]
		}`,
	}
	diags := ValidateProject(broken)
	codes := map[string]bool{}
	for _, d := range diags {
		codes[d.Code] = true
	}
	for _, want := range []string{
		"non_design_system_font",
		"hardcoded_prototype_css_font",
		"undeclared_font_stylesheet",
		"hardcoded_font_class",
		"undeclared_font_class",
		"missing_data_layer",
		"empty_logic_flow",
		"unwired_button",
		"invalid_action_ref",
		"unbound_form_input",
	} {
		if !codes[want] {
			t.Fatalf("expected diagnostic %q in %+v", want, diags)
		}
	}

	// Missing logic layer when only data exists
	noLogic := domain.Project{
		ID:   "no-logic",
		Name: "No Logic",
		Kind: "frontend",
		Data: `{
			"elements":[
				{"id":"dt","kind":"designTokens","name":"Tokens","stylePreset":"linear","darkColors":{"background":"#08090A"},"fonts":{"sans":"'Inter', sans-serif","mono":"'JetBrains Mono', monospace"}},
				{"id":"st1","kind":"structure","name":"ModeState","layer":"data","attributes":[{"name":"mode","dataType":"text"}]},
				{"id":"v1","kind":"clientVariable","name":"Mode","dataType":"structure","refStructureId":"st1","value":"{\"mode\":\"studio\"}"},
				{"id":"scr-1","kind":"screen","name":"Home","route":"/","widgets":[
					{"id":"t1","type":"text","name":"Spec","classes":"font-mono","props":{"text":"\"24 Hz\""}},
					{"id":"i1","type":"input","name":"ModeInput","props":{"variable":"Mode.mode"}}
				]}
			]
		}`,
	}
	noLogicDiags := ValidateProject(noLogic)
	noLogicCodes := map[string]bool{}
	for _, d := range noLogicDiags {
		noLogicCodes[d.Code] = true
	}
	if !noLogicCodes["missing_logic_layer"] {
		t.Fatalf("expected missing_logic_layer in %+v", noLogicDiags)
	}
}

func TestValidateProjectStudioUIParity(t *testing.T) {
	if got := SanitizeIdentifierName("APEX Engine V8 Twin-Turbo"); got != "APEX_Engine_V8_Twin_Turbo" {
		t.Fatalf("unexpected SanitizeIdentifierName: %q", got)
	}
	if got := SanitizeIdentifierName("3D Car"); got != "Asset_3D_Car" {
		t.Fatalf("unexpected SanitizeIdentifierName prefix: %q", got)
	}

	broken := domain.Project{
		ID:   "ui-parity-broken",
		Name: "UI Parity Broken",
		Kind: "frontend",
		Data: `{
			"elements":[
				{"id":"dt","kind":"designTokens","name":"Tokens","stylePreset":"linear","darkColors":{"background":"#08090A"}},
				{"id":"st1","kind":"structure","name":"PartSpec","layer":"data","attributes":[{"name":"name","dataType":"text"}]},
				{"id":"a1","kind":"asset","name":"Bad Asset Name","fileName":"car.jpg"},
				{"id":"v1","kind":"clientVariable","name":"SimpleTextVar","dataType":"text","value":"hi"},
				{"id":"v2","kind":"clientVariable","name":"BadListVar","dataType":"list","value":"{\"not\":\"array\"}"},
				{"id":"v3","kind":"clientVariable","name":"DuplicateVar","dataType":"structure","refStructureId":"st1","value":"{}"},
				{"id":"v4","kind":"clientVariable","name":"duplicatevar","dataType":"structure","refStructureId":"st1","value":"{}"},
				{"id":"st-logic","kind":"structure","name":"LogicOnly","layer":"logic","attributes":[{"name":"ok","dataType":"boolean"}]},
				{"id":"st-repo","kind":"structure","name":"RepoOnly","layer":"repository","attributes":[{"name":"rowId","dataType":"text"}]},
				{"id":"st-data-bad","kind":"structure","name":"DataBad","layer":"data","value":"{\"x\":1}","attributes":[{"name":"nested","dataType":"structure","refStructureId":"st-logic"}]},
				{"id":"st-logic-bad","kind":"structure","name":"LogicBad","layer":"logic","attributes":[{"name":"repoRef","dataType":"structure","refStructureId":"st-repo"}]},
				{"id":"v5","kind":"clientVariable","name":"BackwardsVar","dataType":"structure","refStructureId":"st-logic","value":"{}","attributes":[{"name":"inline","dataType":"text"}]},
				{"id":"ra-bad","kind":"repositoryAction","name":"RepoBad","nodes":[
					{"id":"rn1","type":"start","name":"Start"},
					{"id":"rn2","type":"runServerAction","name":"CallSrv","props":{"actionId":"sa1"}},
					{"id":"rn3","type":"end","name":"End"}
				],"edges":[{"from":"rn1","port":"out","to":"rn2"},{"from":"rn2","port":"out","to":"rn3"}]},
				{"id":"ca1","kind":"clientAction","name":"Act1","nodes":[
					{"id":"n1","type":"start","name":"Start"},
					{"id":"n2","type":"feedbackMessage","name":"Toast","props":{"message":"\"Ok\""}},
					{"id":"n3","type":"end","name":"End"},
					{"id":"n4","type":"feedbackMessage","name":"OrphanToast","props":{"message":"\"Orphan\""}}
				],"edges":[{"from":"n1","port":"out","to":"n2"},{"from":"n2","port":"out","to":"n3"}]},
				{"id":"scr1","kind":"screen","name":"Home","route":"/","widgets":[]}
			]
		}`,
	}
	diags := ValidateProject(broken)
	codes := map[string]bool{}
	for _, d := range diags {
		codes[d.Code] = true
	}
	for _, want := range []string{
		"invalid_element_name",
		"duplicate_element_name",
		"invalid_variable_type",
		"invalid_variable_value",
		"structure_has_data",
		"variable_has_inline_schema",
		"invalid_structure_layer",
		"reverse_layer_dependency",
		"orphan_flow_node",
	} {
		if !codes[want] {
			t.Fatalf("expected diagnostic %q in %+v", want, diags)
		}
	}
}

func TestValidateProjectPlugAndPlayDialogAndFeedbackProps(t *testing.T) {
	proj := domain.Project{
		ID:   "plug-and-play-valid",
		Name: "Plug And Play Valid",
		Kind: "frontend",
		Data: `{
			"elements":[
				{"id":"dt","kind":"designTokens","name":"Tokens","stylePreset":"shadcn"},
				{"id":"st1","kind":"structure","name":"UiState","layer":"data","attributes":[{"name":"ok","dataType":"boolean"}]},
				{"id":"ca1","kind":"clientAction","name":"InitHome","nodes":[
					{"id":"n1","type":"start","name":"Start"},
					{"id":"n2","type":"feedbackMessage","name":"Toast","props":{"message":"\"Ready\""}},
					{"id":"n3","type":"end","name":"End"}
				],"edges":[{"from":"n1","port":"out","to":"n2"},{"from":"n2","port":"out","to":"n3"}]},
				{"id":"scr1","kind":"screen","name":"Home","route":"/","widgets":[
					{"id":"b1","type":"button","name":"OpenModalBtn","props":{"label":"\"Open\"","openDialogId":"my-modal"}},
					{"id":"b2","type":"button","name":"CloseModalBtn","props":{"label":"\"Close\"","closeDialogId":"my-modal"}},
					{"id":"b3","type":"button","name":"FeedbackBtn","props":{"label":"\"Toast\"","feedbackMessage":"Saved!"}},
					{"id":"l1","type":"link","name":"ForgotLink","props":{"label":"\"Forgot?\"","openDialogId":"my-modal"}}
				]}
			]
		}`,
	}
	diags := ValidateProject(proj)
	for _, d := range diags {
		if d.Severity == "error" {
			t.Fatalf("unexpected error diagnostic for plug-and-play dialog/feedback props: %+v", d)
		}
	}
}
