package studio

import (
	"errors"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestUpsertEntityDiagramLifecycleAndPartialUpdate(t *testing.T) {
	if _, err := UpsertEntityDiagram(nil, EntityDiagramInput{Name: "ERD"}); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("expected ErrInvalidDocument, got %v", err)
	}
	doc := map[string]any{"elements": []any{}}
	if _, err := UpsertEntityDiagram(doc, EntityDiagramInput{}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject when name missing on create, got %v", err)
	}
	if _, err := UpsertEntityDiagram(doc, EntityDiagramInput{
		Name: "Bad",
		RelationshipRoutes: map[string]RelationshipRoute{
			"r1": {Axis: "z", Offset: 12},
		},
	}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for invalid axis, got %v", err)
	}

	el, err := UpsertEntityDiagram(doc, EntityDiagramInput{
		ID:       "diag-1",
		Name:     "Main ERD",
		FolderID: strPtr("fld-db"),
		Positions: map[string]DiagramPoint{
			"ent-user": {X: 100, Y: 200},
		},
		SchemaPositions: map[string]map[string]DiagramPoint{
			"__overview__": {"ent-user": {X: 10, Y: 20}},
		},
		RelationshipRoutes: map[string]RelationshipRoute{
			"rel-1": {Axis: "x", Offset: 48},
		},
	})
	if err != nil {
		t.Fatalf("UpsertEntityDiagram create failed: %v", err)
	}
	if strField(el, "kind") != "entityDiagram" || strField(el, "id") != "diag-1" || strField(el, "folderId") != "fld-db" {
		t.Fatalf("unexpected diagram element: %+v", el)
	}

	// Partial update: rename only -> preserves folderId, positions, schemaPositions, relationshipRoutes
	updated, err := UpsertEntityDiagram(doc, EntityDiagramInput{
		ID:   "diag-1",
		Name: "Renamed ERD",
	})
	if err != nil {
		t.Fatalf("UpsertEntityDiagram partial rename failed: %v", err)
	}
	if strField(updated, "name") != "Renamed ERD" || strField(updated, "folderId") != "fld-db" {
		t.Fatalf("expected name updated and folderId preserved, got %+v", updated)
	}
	if updated["positions"] == nil || updated["schemaPositions"] == nil || updated["relationshipRoutes"] == nil {
		t.Fatalf("expected layout maps preserved on partial update, got %+v", updated)
	}

	// Clear folderId with empty string pointer and auto-generate ID on new diagram
	cleared, err := UpsertEntityDiagram(doc, EntityDiagramInput{
		ID:       "diag-1",
		FolderID: strPtr(""),
	})
	if err != nil {
		t.Fatalf("UpsertEntityDiagram clear folderId failed: %v", err)
	}
	if _, exists := cleared["folderId"]; exists {
		t.Fatalf("expected folderId cleared, got %+v", cleared)
	}

	auto, err := UpsertEntityDiagram(doc, EntityDiagramInput{Name: "Auto ERD"})
	if err != nil || strField(auto, "id") == "" {
		t.Fatalf("expected generated id on create, got el=%+v err=%v", auto, err)
	}
}

func TestUpsertSqlQueryLifecycleAndPartialUpdate(t *testing.T) {
	if _, err := UpsertSqlQuery(nil, SqlQueryInput{Name: "Q"}); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("expected ErrInvalidDocument, got %v", err)
	}
	doc := map[string]any{"elements": []any{}}
	if _, err := UpsertSqlQuery(doc, SqlQueryInput{}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject when name missing on create, got %v", err)
	}

	sqlText := "SELECT id, email FROM users"
	schema := "public"
	readOnly := true
	el, err := UpsertSqlQuery(doc, SqlQueryInput{
		ID:       "q-users",
		Name:     "List Users",
		FolderID: strPtr("fld-q"),
		SQL:      &sqlText,
		Schema:   &schema,
		ReadOnly: &readOnly,
	})
	if err != nil {
		t.Fatalf("UpsertSqlQuery create failed: %v", err)
	}
	if strField(el, "kind") != "sqlQuery" || strField(el, "sql") != sqlText || el["readOnly"] != true {
		t.Fatalf("unexpected sqlQuery element: %+v", el)
	}

	// Partial update: set readOnly=false only -> preserves name, folderId, sql, schema
	roFalse := false
	updated, err := UpsertSqlQuery(doc, SqlQueryInput{
		ID:       "q-users",
		ReadOnly: &roFalse,
	})
	if err != nil {
		t.Fatalf("UpsertSqlQuery partial update failed: %v", err)
	}
	if strField(updated, "name") != "List Users" || strField(updated, "sql") != sqlText || strField(updated, "schema") != "public" || strField(updated, "folderId") != "fld-q" || updated["readOnly"] != false {
		t.Fatalf("expected partial update to preserve omitted fields, got %+v", updated)
	}

	// Clear optional folderId and schema
	cleared, err := UpsertSqlQuery(doc, SqlQueryInput{
		ID:       "q-users",
		FolderID: strPtr(""),
		Schema:   strPtr(""),
	})
	if err != nil {
		t.Fatalf("UpsertSqlQuery clear optionals failed: %v", err)
	}
	if _, hasFolder := cleared["folderId"]; hasFolder {
		t.Fatalf("expected folderId cleared, got %+v", cleared)
	}
	if _, hasSchema := cleared["schema"]; hasSchema {
		t.Fatalf("expected schema cleared, got %+v", cleared)
	}

	auto, err := UpsertSqlQuery(doc, SqlQueryInput{Name: "Auto Query"})
	if err != nil || strField(auto, "id") == "" || strField(auto, "sql") != "" {
		t.Fatalf("expected generated id and empty default sql, got el=%+v err=%v", auto, err)
	}
}
