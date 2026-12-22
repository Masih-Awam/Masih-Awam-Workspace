package studio

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestCreateAndBumpVersion(t *testing.T) {
	if _, err := CreateProjectDocument(CreateProjectInput{Name: "Bad", Kind: "backend", StackID: "rust"}); err != domain.ErrUnsupportedStack {
		t.Fatalf("expected ErrUnsupportedStack, got %v", err)
	}
	if _, err := CreateProjectDocument(CreateProjectInput{ID: "-bad", Name: "X", Kind: "frontend", StackID: "react"}); err != domain.ErrInvalidProject {
		t.Fatalf("expected ErrInvalidProject for bad id, got %v", err)
	}
	if _, err := CreateProjectDocument(CreateProjectInput{ID: "ok-1", Name: "   ", Kind: "frontend", StackID: "react"}); err != domain.ErrInvalidProject {
		t.Fatalf("expected ErrInvalidProject for empty name, got %v", err)
	}

	p, err := CreateProjectDocument(CreateProjectInput{
		Name:        "Shop API",
		Description: "E-commerce",
		Kind:        "backend",
		StackID:     "nodejs",
		FrameworkID: "express",
	})
	if err != nil {
		t.Fatalf("CreateProjectDocument failed: %v", err)
	}
	if p.ID == "" || p.Name != "Shop API" {
		t.Fatalf("unexpected project: %+v", p)
	}

	feProj, err := CreateProjectDocument(CreateProjectInput{
		ID:      "fe-seed",
		Name:    "Frontend Seeded",
		Kind:    "frontend",
		StackID: "react",
	})
	if err != nil {
		t.Fatalf("CreateProjectDocument frontend failed: %v", err)
	}
	if comps, err := ListComponents(*feProj); err != nil || len(comps) == 0 {
		t.Fatalf("expected seeded uiComponents for frontend project, got %+v (err=%v)", comps, err)
	}

	doc, err := ParseDocument(p.Data)
	if err != nil {
		t.Fatalf("ParseDocument failed: %v", err)
	}
	if VersionOf(doc) != 1 {
		t.Fatalf("expected initial version 1, got %d", VersionOf(doc))
	}
	beDB, _ := doc["database"].(map[string]any)
	if beDB == nil || beDB["engine"] != "sqlite" || beDB["database"] != "data/app.db" {
		t.Fatalf("expected backend project to default to sqlite data/app.db, got %#v", doc["database"])
	}

	fsProj, err := CreateProjectDocument(CreateProjectInput{
		ID:      "fs-seed",
		Name:    "Fullstack Seeded",
		Kind:    "fullstack",
		StackID: "nextjs",
	})
	if err != nil {
		t.Fatalf("CreateProjectDocument fullstack failed: %v", err)
	}
	fsDoc, err := ParseDocument(fsProj.Data)
	if err != nil {
		t.Fatalf("ParseDocument fullstack failed: %v", err)
	}
	fsDB, _ := fsDoc["database"].(map[string]any)
	if fsDB == nil || fsDB["engine"] != "sqlite" || fsDB["database"] != "data/app.db" {
		t.Fatalf("expected fullstack project to default to sqlite data/app.db, got %#v", fsDoc["database"])
	}

	feDoc, err := ParseDocument(feProj.Data)
	if err != nil {
		t.Fatalf("ParseDocument frontend failed: %v", err)
	}
	if _, hasDB := feDoc["database"]; hasDB {
		t.Fatalf("expected frontend project to have no database, got %#v", feDoc["database"])
	}

	wrong := int64(99)
	if _, err := BumpVersion(doc, &wrong); err != ErrVersionConflict {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}
	right := int64(1)
	next, err := BumpVersion(doc, &right)
	if err != nil || next != 2 {
		t.Fatalf("expected version 2, got %d (err=%v)", next, err)
	}

	if _, err := BumpVersion(nil, nil); err != ErrInvalidDocument {
		t.Fatalf("expected ErrInvalidDocument for nil doc, got %v", err)
	}
	if VersionOf(nil) != 1 {
		t.Fatalf("expected VersionOf(nil) == 1")
	}
}

func TestUpdateSettingsFoldersAndImports(t *testing.T) {
	p, err := CreateProjectDocument(CreateProjectInput{
		ID:      "ui-1",
		Name:    "Storefront",
		Kind:    "frontend",
		StackID: "react",
	})
	if err != nil {
		t.Fatalf("CreateProjectDocument failed: %v", err)
	}
	doc, _ := ParseDocument(p.Data)

	newName := "Storefront v2"
	desc := "Updated"
	color := "amber"
	css := ":root{}"
	motion := "console.log(1)"
	if err := UpdateProjectSettings(doc, UpdateSettingsInput{
		Name:            &newName,
		Description:     &desc,
		ColorID:         &color,
		Schemas:         []string{"public", "billing"},
		Redis:           map[string]any{"enabled": true},
		FontStylesheets: []string{"https://fonts.example.com/inter.css"},
		PrototypeCSS:    &css,
		MotionScript:    &motion,
	}); err != nil {
		t.Fatalf("UpdateProjectSettings failed: %v", err)
	}

	emptyName := "  "
	if err := UpdateProjectSettings(doc, UpdateSettingsInput{Name: &emptyName}); err != domain.ErrInvalidProject {
		t.Fatalf("expected ErrInvalidProject for empty name, got %v", err)
	}

	// Folders: level 1 -> level 2 -> level 3 (rejected)
	root, err := ManageFolder(doc, ManageFolderInput{Action: "create", Scope: "interface", Name: "Pages"})
	if err != nil {
		t.Fatalf("create root folder failed: %v", err)
	}
	rootID := root["id"].(string)

	child, err := ManageFolder(doc, ManageFolderInput{Action: "create", Scope: "interface", ParentID: rootID, Name: "Auth"})
	if err != nil {
		t.Fatalf("create child folder failed: %v", err)
	}
	childID := child["id"].(string)

	if _, err := ManageFolder(doc, ManageFolderInput{Action: "create", Scope: "interface", ParentID: childID, Name: "TooDeep"}); err != ErrFolderDepthExceeded {
		t.Fatalf("expected ErrFolderDepthExceeded, got %v", err)
	}

	if _, err := ManageFolder(doc, ManageFolderInput{Action: "rename", FolderID: childID, Name: "Account"}); err != nil {
		t.Fatalf("rename folder failed: %v", err)
	}

	// Add an element inside child folder and verify deleting child promotes it to rootID.
	doc["elements"] = []any{map[string]any{"id": "scr-1", "kind": "screen", "name": "Login", "folderId": childID}}
	if _, err := ManageFolder(doc, ManageFolderInput{Action: "delete", FolderID: childID}); err != nil {
		t.Fatalf("delete folder failed: %v", err)
	}
	els := sliceOfMaps(doc["elements"])
	if els[0]["folderId"] != rootID {
		t.Fatalf("expected element promoted to %q, got %v", rootID, els[0]["folderId"])
	}

	// Imports idempotency + removal
	if err := ManageImport(doc, ManageImportInput{Action: "add_table", ProjectID: "db-1", TargetID: "ent-1"}); err != nil {
		t.Fatalf("add_table failed: %v", err)
	}
	if err := ManageImport(doc, ManageImportInput{Action: "add_table", ProjectID: "db-1", TargetID: "ent-1"}); err != nil {
		t.Fatalf("duplicate add_table failed: %v", err)
	}
	if len(sliceOfMaps(doc["imports"])) != 1 {
		t.Fatalf("expected 1 table import, got %d", len(sliceOfMaps(doc["imports"])))
	}
	if err := ManageImport(doc, ManageImportInput{Action: "remove_table", ProjectID: "db-1", TargetID: "ent-1"}); err != nil {
		t.Fatalf("remove_table failed: %v", err)
	}
	if len(sliceOfMaps(doc["imports"])) != 0 {
		t.Fatalf("expected 0 table imports")
	}

	// Duplicate service import + invalid/missing parameters
	if err := ManageImport(doc, ManageImportInput{Action: "add_service", ProjectID: "be-1", TargetID: "svc-1"}); err != nil {
		t.Fatalf("add_service failed: %v", err)
	}
	if err := ManageImport(doc, ManageImportInput{Action: "add_service", ProjectID: "be-1", TargetID: "svc-1"}); err != nil {
		t.Fatalf("duplicate add_service failed: %v", err)
	}
	if err := ManageImport(doc, ManageImportInput{Action: "remove_service", ProjectID: "be-1", TargetID: "svc-1"}); err != nil {
		t.Fatalf("remove_service failed: %v", err)
	}
	if err := ManageImport(doc, ManageImportInput{Action: "add_table", ProjectID: "", TargetID: "ent-1"}); err != domain.ErrInvalidProject {
		t.Fatalf("expected ErrInvalidProject for empty projectId, got %v", err)
	}
	if err := ManageImport(nil, ManageImportInput{Action: "add_table", ProjectID: "db-1", TargetID: "ent-1"}); err != ErrInvalidDocument {
		t.Fatalf("expected ErrInvalidDocument for nil doc, got %v", err)
	}
	if err := ManageImport(doc, ManageImportInput{Action: "bogus", ProjectID: "be-1", TargetID: "svc-1"}); err != domain.ErrInvalidProject {
		t.Fatalf("expected ErrInvalidProject for bogus import action, got %v", err)
	}

	// Delete root folder promotes child element to top level (no folderId)
	if _, err := ManageFolder(doc, ManageFolderInput{Action: "delete", FolderID: rootID}); err != nil {
		t.Fatalf("delete root folder failed: %v", err)
	}
	if _, hasFolder := sliceOfMaps(doc["elements"])[0]["folderId"]; hasFolder {
		t.Fatalf("expected promoted element to have no folderId")
	}
	if _, err := ManageFolder(doc, ManageFolderInput{Action: "rename", FolderID: "missing", Name: "X"}); err != ErrElementNotFound {
		t.Fatalf("expected ErrElementNotFound on rename missing, got %v", err)
	}
	if _, err := ManageFolder(doc, ManageFolderInput{Action: "delete", FolderID: "missing"}); err != ErrElementNotFound {
		t.Fatalf("expected ErrElementNotFound on delete missing, got %v", err)
	}
	if _, err := ManageFolder(doc, ManageFolderInput{Action: "bogus"}); err != domain.ErrInvalidProject {
		t.Fatalf("expected ErrInvalidProject on bogus folder action, got %v", err)
	}
	if _, err := ManageFolder(nil, ManageFolderInput{Action: "create"}); err != ErrInvalidDocument {
		t.Fatalf("expected ErrInvalidDocument on nil doc, got %v", err)
	}

	// int64Field edge cases & EncodeProject nil check
	if int64Field(map[string]any{"v": int(7)}, "v") != 7 || int64Field(map[string]any{"v": int64(9)}, "v") != 9 || int64Field(map[string]any{"v": json.Number("11")}, "v") != 11 {
		t.Fatal("int64Field failed for int/int64/json.Number")
	}
	if _, err := EncodeProject(nil, *p); err != ErrInvalidDocument {
		t.Fatalf("expected ErrInvalidDocument for nil EncodeProject, got %v", err)
	}

	encoded, err := EncodeProject(doc, *p)
	if err != nil || encoded.Name != "Storefront v2" {
		t.Fatalf("EncodeProject failed: %+v (err=%v)", encoded, err)
	}

	// DeleteElement happy and error cases
	doc["elements"] = []any{map[string]any{"id": "el-del", "kind": "screen", "name": "Tmp"}}
	if rem, err := DeleteElement(doc, "el-del"); err != nil || rem["id"] != "el-del" {
		t.Fatalf("DeleteElement failed: %+v (err=%v)", rem, err)
	}
	if _, err := DeleteElement(doc, "el-del"); err != ErrElementNotFound {
		t.Fatalf("expected ErrElementNotFound, got %v", err)
	}
	if _, err := DeleteElement(nil, "x"); err != ErrInvalidDocument {
		t.Fatalf("expected ErrInvalidDocument, got %v", err)
	}

	badCSS := ".glow { background: rgba(120,130,255,.22); }"
	if err := UpdateProjectSettings(doc, UpdateSettingsInput{PrototypeCSS: &badCSS}); !errors.Is(err, ErrHardcodedColor) {
		t.Fatalf("expected ErrHardcodedColor for prototypeCss rgba, got %v", err)
	}
	badHexCSS := ".card:hover { background: #12141a; }"
	if err := UpdateProjectSettings(doc, UpdateSettingsInput{PrototypeCSS: &badHexCSS}); !errors.Is(err, ErrHardcodedColor) {
		t.Fatalf("expected ErrHardcodedColor for prototypeCss hex, got %v", err)
	}
	goodCSS := ".glow { background: color-mix(in srgb, var(--primary) 22%, transparent); border-color: var(--border); }"
	if err := UpdateProjectSettings(doc, UpdateSettingsInput{PrototypeCSS: &goodCSS}); err != nil {
		t.Fatalf("expected semantic prototypeCss to succeed, got %v", err)
	}
}
