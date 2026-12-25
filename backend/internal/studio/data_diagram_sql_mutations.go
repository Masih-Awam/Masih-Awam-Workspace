package studio

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// DiagramPoint is an x/y coordinate on an entity relationship diagram canvas.
type DiagramPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// RelationshipRoute stores visual-only relationship connector routing on an entityDiagram.
type RelationshipRoute struct {
	Axis   string  `json:"axis"` // "x" | "y"
	Offset float64 `json:"offset"`
}

// EntityDiagramInput creates or partially updates an entityDiagram element (LC-04).
type EntityDiagramInput struct {
	ID                 string                             `json:"id,omitempty"`
	Name               string                             `json:"name,omitempty"`
	FolderID           *string                            `json:"folderId,omitempty"`
	Positions          map[string]DiagramPoint            `json:"positions,omitempty"`
	SchemaPositions    map[string]map[string]DiagramPoint `json:"schemaPositions,omitempty"`
	RelationshipRoutes map[string]RelationshipRoute       `json:"relationshipRoutes,omitempty"`
}

// SqlQueryInput creates or partially updates a standalone sqlQuery element (LC-09).
type SqlQueryInput struct {
	ID       string  `json:"id,omitempty"`
	Name     string  `json:"name,omitempty"`
	FolderID *string `json:"folderId,omitempty"`
	SQL      *string `json:"sql,omitempty"`
	Schema   *string `json:"schema,omitempty"`
	ReadOnly *bool   `json:"readOnly,omitempty"`
}

// UpsertEntityDiagram creates or partially updates an entityDiagram element (LC-04).
// Omitted optional fields are preserved when updating an existing diagram element.
func UpsertEntityDiagram(doc map[string]any, in EntityDiagramInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	id := strings.TrimSpace(in.ID)
	existing := findElementByIDAndKind(doc, id, "entityDiagram")
	name := strings.TrimSpace(in.Name)
	if existing == nil && name == "" {
		return nil, fmt.Errorf("%w: entityDiagram name is required", domain.ErrInvalidProject)
	}
	if id == "" {
		id = uuid.NewString()
	}

	var el map[string]any
	if existing != nil {
		el = cloneMap(existing)
	} else {
		el = map[string]any{
			"id":        id,
			"kind":      "entityDiagram",
			"positions": map[string]any{},
		}
	}
	if name != "" {
		el["name"] = name
	}
	if in.FolderID != nil {
		f := strings.TrimSpace(*in.FolderID)
		if f == "" {
			delete(el, "folderId")
		} else {
			el["folderId"] = f
		}
	}
	if in.Positions != nil {
		el["positions"] = encodePointMap(in.Positions)
	}
	if in.SchemaPositions != nil {
		sp := make(map[string]any, len(in.SchemaPositions))
		for scope, pts := range in.SchemaPositions {
			sp[scope] = encodePointMap(pts)
		}
		el["schemaPositions"] = sp
	}
	if in.RelationshipRoutes != nil {
		routes := make(map[string]any, len(in.RelationshipRoutes))
		for relID, route := range in.RelationshipRoutes {
			axis := strings.TrimSpace(route.Axis)
			if axis != "x" && axis != "y" {
				return nil, fmt.Errorf("%w: invalid relationshipRoutes[%q].axis %q (expected \"x\" or \"y\")", domain.ErrInvalidProject, relID, route.Axis)
			}
			routes[relID] = map[string]any{
				"axis":   axis,
				"offset": route.Offset,
			}
		}
		el["relationshipRoutes"] = routes
	}

	upsertElement(doc, el)
	return el, nil
}

// UpsertSqlQuery creates or partially updates a standalone sqlQuery element (LC-09).
// Omitted optional fields are preserved when updating an existing query element.
func UpsertSqlQuery(doc map[string]any, in SqlQueryInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	id := strings.TrimSpace(in.ID)
	existing := findElementByIDAndKind(doc, id, "sqlQuery")
	name := strings.TrimSpace(in.Name)
	if existing == nil && name == "" {
		return nil, fmt.Errorf("%w: sqlQuery name is required", domain.ErrInvalidProject)
	}
	if id == "" {
		id = uuid.NewString()
	}

	var el map[string]any
	if existing != nil {
		el = cloneMap(existing)
	} else {
		el = map[string]any{
			"id":   id,
			"kind": "sqlQuery",
			"sql":  "",
		}
	}
	if name != "" {
		el["name"] = name
	}
	if in.FolderID != nil {
		f := strings.TrimSpace(*in.FolderID)
		if f == "" {
			delete(el, "folderId")
		} else {
			el["folderId"] = f
		}
	}
	if in.SQL != nil {
		el["sql"] = *in.SQL
	}
	if in.Schema != nil {
		s := strings.TrimSpace(*in.Schema)
		if s == "" {
			delete(el, "schema")
		} else {
			el["schema"] = s
		}
	}
	if in.ReadOnly != nil {
		el["readOnly"] = *in.ReadOnly
	}

	upsertElement(doc, el)
	return el, nil
}

func encodePointMap(pts map[string]DiagramPoint) map[string]any {
	out := make(map[string]any, len(pts))
	for k, p := range pts {
		out[k] = map[string]any{"x": p.X, "y": p.Y}
	}
	return out
}
