package studio

import (
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// CreateProjectInput holds parameters for creating a new workspace project.
type CreateProjectInput struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Description   string         `json:"description,omitempty"`
	Kind          string         `json:"kind"`
	StackID       string         `json:"stackId"`
	FrameworkID   string         `json:"frameworkId,omitempty"`
	AuthoringMode string         `json:"authoringMode,omitempty"`
	ColorID       string         `json:"colorId,omitempty"`
	Database      map[string]any `json:"database,omitempty"`
}

// UpdateSettingsInput holds mutable top-level project settings.
type UpdateSettingsInput struct {
	Name                *string           `json:"name,omitempty"`
	Description         *string           `json:"description,omitempty"`
	ColorID             *string           `json:"colorId,omitempty"`
	Schemas             []string          `json:"schemas,omitempty"`
	Redis               any               `json:"redis,omitempty"`
	Database            map[string]any    `json:"database,omitempty"`
	FontStylesheets     []string          `json:"fontStylesheets,omitempty"`
	PrototypeCSS        *string           `json:"prototypeCss,omitempty"`
	MotionScript        *string           `json:"motionScript,omitempty"`
	DependencyOverrides map[string]string `json:"dependencyOverrides,omitempty"`
}

// ManageFolderInput describes a folder create/rename/delete operation.
type ManageFolderInput struct {
	Action   string `json:"action"` // "create" | "rename" | "delete"
	FolderID string `json:"folderId,omitempty"`
	Scope    string `json:"scope,omitempty"`
	ParentID string `json:"parentId,omitempty"`
	Name     string `json:"name,omitempty"`
}

// ManageImportInput describes an import add/remove operation for tables or services.
type ManageImportInput struct {
	Action    string `json:"action"` // "add_table" | "remove_table" | "add_service" | "remove_service"
	ProjectID string `json:"projectId"`
	TargetID  string `json:"targetId"` // entityId or serviceId
	FolderID  string `json:"folderId,omitempty"`
}

// VersionOf returns the document's OCC version (defaulting to 1 if missing or <= 0).
func VersionOf(doc map[string]any) int64 {
	if doc == nil {
		return 1
	}
	v := int64Field(doc, "version")
	if v <= 0 {
		return 1
	}
	return v
}

// BumpVersion checks expected (when non-nil) against the current version, increments
// the document's version, updates updatedAt, and returns the new version.
func BumpVersion(doc map[string]any, expected *int64) (int64, error) {
	if doc == nil {
		return 0, ErrInvalidDocument
	}
	current := VersionOf(doc)
	if expected != nil && *expected != current {
		return 0, ErrVersionConflict
	}
	next := current + 1
	now := time.Now().UTC()
	doc["version"] = next
	doc["updatedAt"] = now.UnixMilli()
	return next, nil
}

// EncodeProject marshals doc back into a domain.Project ready for persistence,
// preserving server-controlled ownership metadata from existing.
func EncodeProject(doc map[string]any, existing domain.Project) (*domain.Project, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	if existing.OwnerID != "" {
		doc["ownerId"] = existing.OwnerID
	}
	encoded, err := json.Marshal(doc)
	if err != nil {
		return nil, ErrInvalidDocument
	}
	now := time.Now().UTC()
	name := strings.TrimSpace(strField(doc, "name"))
	if name == "" {
		name = existing.Name
	}
	kind := strField(doc, "kind")
	if kind == "" {
		kind = existing.Kind
	}
	stackID := strField(doc, "stackId")
	if stackID == "" {
		stackID = existing.StackID
	}
	ownerID := existing.OwnerID
	if ownerID == "" {
		ownerID = strField(doc, "ownerId")
	}
	return &domain.Project{
		ID:            existing.ID,
		Name:          name,
		Kind:          kind,
		StackID:       stackID,
		AuthoringMode: domain.NormalizeAuthoringMode(strField(doc, "authoringMode")),
		OwnerID:       ownerID,
		Data:          string(encoded),
		CreatedAt:     existing.CreatedAt,
		UpdatedAt:     now,
	}, nil
}

// CreateProjectDocument validates inputs and constructs a canonical initial domain.Project.
func CreateProjectDocument(in CreateProjectInput) (*domain.Project, error) {
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = "proj-" + uuid.NewString()[:8]
	}
	if !domain.ValidProjectID(id) {
		return nil, domain.ErrInvalidProject
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 200 {
		return nil, domain.ErrInvalidProject
	}
	if !domain.ValidAuthoringMode(strings.TrimSpace(in.AuthoringMode)) {
		return nil, domain.ErrInvalidProject
	}
	mode := domain.NormalizeAuthoringMode(strings.TrimSpace(in.AuthoringMode))
	kind := strings.TrimSpace(in.Kind)
	stackID := strings.TrimSpace(in.StackID)
	if stackID == "" || len(stackID) > 64 {
		return nil, domain.ErrInvalidProject
	}
	frameworkID := strings.TrimSpace(in.FrameworkID)
	if mode == domain.AuthoringModeHighCode {
		if err := domain.ValidateHighCodeStack(kind, stackID); err != nil {
			return nil, err
		}
	} else {
		if !domain.ValidProjectKind(kind) {
			return nil, domain.ErrInvalidProject
		}
		if err := domain.ValidateAvailableStack(kind, stackID, frameworkID); err != nil {
			return nil, err
		}
	}
	colorID := strings.TrimSpace(in.ColorID)
	if colorID == "" {
		colorID = "blue"
	}

	now := time.Now().UTC()
	elements := []any{}
	if mode == domain.AuthoringModeLowCode && (kind == "frontend" || kind == "fullstack") {
		elements = defaultFrontendElements()
	}
	doc := map[string]any{
		"id":            id,
		"name":          name,
		"description":   strings.TrimSpace(in.Description),
		"kind":          kind,
		"stackId":       stackID,
		"authoringMode": mode,
		"colorId":       colorID,
		"version":       int64(1),
		"updatedAt":     now.UnixMilli(),
		"folders":       []any{},
		"elements":      elements,
	}
	if frameworkID != "" {
		doc["frameworkId"] = frameworkID
	}
	if mode == domain.AuthoringModeLowCode && (kind == "backend" || kind == "fullstack" || kind == "database") {
		if len(in.Database) > 0 {
			doc["database"] = in.Database
		} else if db := defaultDatabaseForKind(kind, stackID); db != nil {
			doc["database"] = db
		}
	}
	encoded, err := json.Marshal(doc)
	if err != nil {
		return nil, domain.ErrInvalidProject
	}
	return &domain.Project{
		ID:            id,
		Name:          name,
		Kind:          kind,
		StackID:       stackID,
		AuthoringMode: mode,
		Data:          string(encoded),
		CreatedAt:     now,
		UpdatedAt:     now,
	}, nil
}

func defaultDatabaseForKind(kind, stackID string) map[string]any {
	if kind != "backend" && kind != "fullstack" && kind != "database" {
		return nil
	}
	engine := "sqlite"
	if kind == "database" && stackID != "" {
		engine = stackID
	}
	host := ""
	port := 0
	database := "data/app.db"
	schema := ""
	switch engine {
	case "postgres":
		host = "localhost"
		port = 5432
		database = ""
		schema = "public"
	case "mysql", "mariadb":
		host = "localhost"
		port = 3306
		database = ""
	}
	return map[string]any{
		"engine":   engine,
		"host":     host,
		"port":     port,
		"database": database,
		"schema":   schema,
		"username": "",
		"ssl": map[string]any{
			"mode":  "disable",
			"files": map[string]any{},
		},
	}
}

// UpdateProjectSettings applies partial setting updates onto a parsed project document.
func UpdateProjectSettings(doc map[string]any, in UpdateSettingsInput) error {
	if doc == nil {
		return ErrInvalidDocument
	}
	if in.Name != nil {
		trimmed := strings.TrimSpace(*in.Name)
		if trimmed == "" || len(trimmed) > 200 {
			return domain.ErrInvalidProject
		}
		doc["name"] = trimmed
	}
	if in.Description != nil {
		doc["description"] = strings.TrimSpace(*in.Description)
	}
	if in.ColorID != nil {
		if c := strings.TrimSpace(*in.ColorID); c != "" {
			doc["colorId"] = c
		}
	}
	if in.Schemas != nil {
		doc["schemas"] = in.Schemas
	}
	if in.Redis != nil {
		doc["redis"] = in.Redis
	}
	if in.Database != nil {
		doc["database"] = in.Database
	}
	if in.FontStylesheets != nil {
		cleaned := make([]string, 0, len(in.FontStylesheets))
		for _, raw := range in.FontStylesheets {
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" {
				continue
			}
			u, err := url.ParseRequestURI(trimmed)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return domain.ErrInvalidProject
			}
			if err := ValidateFontStylesheetURL(u.String(), nil); err != nil {
				return err
			}
			cleaned = append(cleaned, u.String())
		}
		doc["fontStylesheets"] = cleaned
	}
	if in.PrototypeCSS != nil {
		if err := ValidateCSSNoHardcodedColors(*in.PrototypeCSS); err != nil {
			return err
		}
		if err := ValidateCSSNoHardcodedFonts(*in.PrototypeCSS); err != nil {
			return err
		}
		doc["prototypeCss"] = *in.PrototypeCSS
	}
	if in.DependencyOverrides != nil {
		cleaned := make(map[string]string)
		for k, v := range in.DependencyOverrides {
			tk, tv := strings.TrimSpace(k), strings.TrimSpace(v)
			if tk != "" && tv != "" {
				cleaned[tk] = tv
			}
		}
		if len(cleaned) == 0 {
			delete(doc, "dependencyOverrides")
		} else {
			doc["dependencyOverrides"] = cleaned
		}
	}
	if in.MotionScript != nil {
		doc["motionScript"] = *in.MotionScript
	}
	return nil
}

// ManageFolder creates, renames, or deletes a folder while enforcing the 2-level depth cap.
func ManageFolder(doc map[string]any, in ManageFolderInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	folders := sliceOfMaps(doc["folders"])

	switch in.Action {
	case "create":
		name := strings.TrimSpace(in.Name)
		scope := strings.TrimSpace(in.Scope)
		if name == "" || scope == "" {
			return nil, domain.ErrInvalidProject
		}
		if in.ParentID != "" {
			var parent map[string]any
			for _, f := range folders {
				if strField(f, "id") == in.ParentID {
					parent = f
					break
				}
			}
			if parent == nil {
				return nil, ErrElementNotFound
			}
			// Max 2 levels: top-level (parentId == "") -> child (parentId != "").
			if strField(parent, "parentId") != "" {
				return nil, ErrFolderDepthExceeded
			}
		}
		id := strings.TrimSpace(in.FolderID)
		if id == "" {
			id = "fld-" + uuid.NewString()[:8]
		}
		created := map[string]any{
			"id":    id,
			"scope": scope,
			"name":  name,
		}
		if in.ParentID != "" {
			created["parentId"] = in.ParentID
		}
		folders = append(folders, created)
		doc["folders"] = toAnySlice(folders)
		return created, nil

	case "rename":
		name := strings.TrimSpace(in.Name)
		if in.FolderID == "" || name == "" {
			return nil, domain.ErrInvalidProject
		}
		for _, f := range folders {
			if strField(f, "id") == in.FolderID {
				f["name"] = name
				doc["folders"] = toAnySlice(folders)
				return f, nil
			}
		}
		return nil, ErrElementNotFound

	case "delete":
		if in.FolderID == "" {
			return nil, domain.ErrInvalidProject
		}
		var target map[string]any
		kept := make([]map[string]any, 0, len(folders))
		for _, f := range folders {
			if strField(f, "id") == in.FolderID {
				target = f
				continue
			}
			kept = append(kept, f)
		}
		if target == nil {
			return nil, ErrElementNotFound
		}
		parentID := strField(target, "parentId")
		// Promote child folders and elements up one level; never delete elements.
		for _, f := range kept {
			if strField(f, "parentId") == in.FolderID {
				if parentID == "" {
					delete(f, "parentId")
				} else {
					f["parentId"] = parentID
				}
			}
		}
		elements := sliceOfMaps(doc["elements"])
		for _, el := range elements {
			if strField(el, "folderId") == in.FolderID {
				if parentID == "" {
					delete(el, "folderId")
				} else {
					el["folderId"] = parentID
				}
			}
		}
		doc["folders"] = toAnySlice(kept)
		doc["elements"] = toAnySlice(elements)
		return target, nil

	default:
		return nil, domain.ErrInvalidProject
	}
}

// ManageImport adds or removes table/service imports idempotently.
func ManageImport(doc map[string]any, in ManageImportInput) error {
	if doc == nil {
		return ErrInvalidDocument
	}
	if strings.TrimSpace(in.ProjectID) == "" || strings.TrimSpace(in.TargetID) == "" {
		return domain.ErrInvalidProject
	}

	switch in.Action {
	case "add_table":
		imports := sliceOfMaps(doc["imports"])
		for _, item := range imports {
			if strField(item, "projectId") == in.ProjectID && strField(item, "entityId") == in.TargetID {
				return nil
			}
		}
		entry := map[string]any{
			"projectId": in.ProjectID,
			"entityId":  in.TargetID,
		}
		if in.FolderID != "" {
			entry["folderId"] = in.FolderID
		}
		doc["imports"] = toAnySlice(append(imports, entry))
		return nil

	case "remove_table":
		imports := sliceOfMaps(doc["imports"])
		kept := make([]map[string]any, 0, len(imports))
		for _, item := range imports {
			if strField(item, "projectId") == in.ProjectID && strField(item, "entityId") == in.TargetID {
				continue
			}
			kept = append(kept, item)
		}
		doc["imports"] = toAnySlice(kept)
		return nil

	case "add_service":
		imports := sliceOfMaps(doc["serviceImports"])
		for _, item := range imports {
			if strField(item, "projectId") == in.ProjectID && strField(item, "serviceId") == in.TargetID {
				return nil
			}
		}
		doc["serviceImports"] = toAnySlice(append(imports, map[string]any{
			"projectId": in.ProjectID,
			"serviceId": in.TargetID,
		}))
		return nil

	case "remove_service":
		imports := sliceOfMaps(doc["serviceImports"])
		kept := make([]map[string]any, 0, len(imports))
		for _, item := range imports {
			if strField(item, "projectId") == in.ProjectID && strField(item, "serviceId") == in.TargetID {
				continue
			}
			kept = append(kept, item)
		}
		doc["serviceImports"] = toAnySlice(kept)
		return nil

	default:
		return domain.ErrInvalidProject
	}
}

// DeleteElement removes a single element by ID from the project document.
func DeleteElement(doc map[string]any, elementID string) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	if strings.TrimSpace(elementID) == "" {
		return nil, domain.ErrInvalidProject
	}
	elements := sliceOfMaps(doc["elements"])
	kept := make([]map[string]any, 0, len(elements))
	var removed map[string]any
	for _, el := range elements {
		if strField(el, "id") == elementID {
			removed = el
			continue
		}
		kept = append(kept, el)
	}
	if removed == nil {
		return nil, ErrElementNotFound
	}
	doc["elements"] = toAnySlice(kept)
	return removed, nil
}

func toAnySlice(items []map[string]any) []any {
	out := make([]any, 0, len(items))
	for _, item := range items {
		out = append(out, item)
	}
	return out
}
