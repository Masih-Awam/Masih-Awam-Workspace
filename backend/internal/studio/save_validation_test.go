package studio

import (
	"strings"
	"testing"
)

func TestIsHardStructuralError(t *testing.T) {
	hardCodes := []string{
		"invalid_document", "invalid_project_id", "missing_name",
		"missing_element_id", "duplicate_element_id", "unknown_element_kind",
		"dangling_folder_ref", "duplicate_element_name", "dangling_entity_ref",
		"dangling_flow_edge", "invalid_edge_port", "invalid_action_ref",
		"invalid_link_target", "invalid_server_action_target",
		"invalid_repository_action_target", "invalid_navigate_target",
		"invalid_assignment", "invalid_variable_type", "invalid_variable_value",
		"reverse_layer_dependency", "invalid_layer_structure", "invalid_parameter_type",
	}
	for _, code := range hardCodes {
		if !IsHardStructuralError(code) {
			t.Errorf("IsHardStructuralError(%q) = false, want true", code)
		}
	}

	nonHardCodes := []string{
		"",
		"empty_flow",
		"unused_element",
		"missing_description",
		"unknown_future_code",
	}
	for _, code := range nonHardCodes {
		if IsHardStructuralError(code) {
			t.Errorf("IsHardStructuralError(%q) = true, want false", code)
		}
	}
}

func TestPartitionSaveDiagnostics(t *testing.T) {
	diags := []Diagnostic{
		{Severity: "error", Code: "dangling_folder_ref", Pointer: "/elements/0/folderId", Detail: "missing folder"},
		{Severity: "error", Code: "soft_incomplete_rule", Pointer: "/elements/1", Detail: "incomplete draft"},
		{Severity: "warning", Code: "dangling_folder_ref", Pointer: "/elements/2", Detail: "warning with hard code"},
		{Severity: "warning", Code: "unused_element", Pointer: "/elements/3", Detail: "unused"},
	}

	hard, draft, warnCount := PartitionSaveDiagnostics(diags)
	if len(hard) != 1 || hard[0].Code != "dangling_folder_ref" || hard[0].Severity != "error" {
		t.Fatalf("unexpected hard diagnostics: %+v", hard)
	}
	if len(draft) != 3 {
		t.Fatalf("len(draft) = %d, want 3 (%+v)", len(draft), draft)
	}
	if warnCount != 2 {
		t.Fatalf("warnCount = %d, want 2", warnCount)
	}
}

func TestFormatHardValidationError(t *testing.T) {
	few := []Diagnostic{
		{Code: "dangling_folder_ref", Pointer: "/elements/0/folderId", Detail: "missing folder"},
		{Code: "duplicate_element_id", Pointer: "/elements/1/id", Detail: "duplicate id"},
	}
	msg := FormatHardValidationError(few).Error()
	if !strings.Contains(msg, "validation rejected (2 hard error(s)):") {
		t.Fatalf("unexpected header: %s", msg)
	}
	if !strings.Contains(msg, "[dangling_folder_ref] /elements/0/folderId: missing folder") {
		t.Fatalf("missing first diagnostic: %s", msg)
	}
	if strings.Contains(msg, "more)") {
		t.Fatalf("unexpected truncation for 2 errors: %s", msg)
	}

	many := []Diagnostic{
		{Code: "c1", Pointer: "/p1", Detail: "d1"},
		{Code: "c2", Pointer: "/p2", Detail: "d2"},
		{Code: "c3", Pointer: "/p3", Detail: "d3"},
		{Code: "c4", Pointer: "/p4", Detail: "d4"},
		{Code: "c5", Pointer: "/p5", Detail: "d5"},
	}
	msgMany := FormatHardValidationError(many).Error()
	if !strings.Contains(msgMany, "validation rejected (5 hard error(s)):") {
		t.Fatalf("unexpected header for many: %s", msgMany)
	}
	if !strings.Contains(msgMany, "(+2 more)") {
		t.Fatalf("expected (+2 more) suffix: %s", msgMany)
	}
	if strings.Contains(msgMany, "[c4]") {
		t.Fatalf("4th error should be truncated: %s", msgMany)
	}
}
