package studio

import (
	"fmt"
	"strings"
)

// IsHardStructuralError reports whether a validation diagnostic code represents
// a structural invariant violation that must hard-reject a project save.
func IsHardStructuralError(code string) bool {
	switch code {
	case "invalid_document", "invalid_project_id", "missing_name",
		"missing_element_id", "duplicate_element_id", "unknown_element_kind",
		"dangling_folder_ref", "duplicate_element_name", "dangling_entity_ref", "invalid_entity_reference_type",
		"dangling_flow_edge", "invalid_edge_port", "invalid_action_ref",
		"invalid_flow_kind", "missing_flow_node_id", "duplicate_flow_node_id",
		"missing_flow_node_type", "unknown_flow_node_type", "invalid_flow_layer",
		"flow_self_loop", "invalid_flow_edge_target", "duplicate_flow_edge_id",
		"duplicate_flow_out_port", "invalid_flow_graph",
		"invalid_link_target", "invalid_server_action_target",
		"invalid_repository_action_target", "invalid_navigate_target",
		"invalid_assignment", "invalid_variable_type", "invalid_variable_value",
		"reverse_layer_dependency", "invalid_layer_structure", "invalid_parameter_type":
		return true
	default:
		return false
	}
}

// PartitionSaveDiagnostics splits validation diagnostics into hard structural
// errors (which reject saves) and draft diagnostics (warnings and non-hard
// errors that are permitted while editing incomplete drafts).
func PartitionSaveDiagnostics(diags []Diagnostic) (hard, draft []Diagnostic, warnCount int) {
	for _, d := range diags {
		if d.Severity == "error" && IsHardStructuralError(d.Code) {
			hard = append(hard, d)
			continue
		}
		draft = append(draft, d)
		if d.Severity == "warning" {
			warnCount++
		}
	}
	return hard, draft, warnCount
}

// FormatHardValidationError formats hard structural validation diagnostics into
// a concise summary error message showing up to three diagnostics.
func FormatHardValidationError(hard []Diagnostic) error {
	const maxShown = 3
	parts := make([]string, 0, min(len(hard), maxShown))
	for i := 0; i < len(hard) && i < maxShown; i++ {
		parts = append(parts, fmt.Sprintf("[%s] %s: %s", hard[i].Code, hard[i].Pointer, hard[i].Detail))
	}
	if len(hard) > maxShown {
		parts = append(parts, fmt.Sprintf("(+%d more)", len(hard)-maxShown))
	}
	return fmt.Errorf("validation rejected (%d hard error(s)): %s", len(hard), strings.Join(parts, "; "))
}
