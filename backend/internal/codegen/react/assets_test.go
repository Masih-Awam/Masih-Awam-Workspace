package react

import (
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestAssetsBecomePublicFilesAndModelData(t *testing.T) {
	raw := `{"name":"Racik","kind":"frontend","elements":[
		{"id":"a1","kind":"asset","name":"Logo","assetKind":"image","fileName":"logo.png","dataUrl":"data:image/png;base64,iVBORw0KGgo="},
		{"id":"a2","kind":"asset","name":"Hero","assetKind":"image","url":"https://example.com/hero.jpg"}]}`
	proj, err := ir.ParseProjectJSON("p1", raw)
	if err != nil {
		t.Fatal(err)
	}
	files, err := Generate(proj)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]string{}
	encoding := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
		encoding[f.Path] = f.Encoding
	}
	if encoding["public/assets/logo.png"] != "base64" {
		t.Fatalf("an uploaded asset must be a binary file under public/assets, files: %v", encoding)
	}
	model := byPath["src/model.ts"]
	if !strings.Contains(model, `"url": "assets/logo.png"`) && !strings.Contains(model, `"url":"assets/logo.png"`) {
		t.Fatalf("model.ts must point at the bundled file:\n%s", model)
	}
	if !strings.Contains(model, "https://example.com/hero.jpg") {
		t.Fatal("an asset kept at an address keeps that address")
	}
}

func TestStorageKeyAssetURLsAreRewrittenInModelTS(t *testing.T) {
	proj := ir.IRProject{
		ID:   "p1",
		Name: "Lusion",
		Kind: "frontend",
		Assets: []ir.IRAsset{
			{
				ID:         "a1",
				Name:       "HeroImg",
				Kind:       "image",
				FileName:   "hero.png",
				StorageKey: "uuid-123-hero.png",
				Data:       []byte("fakepng"),
			},
		},
		ClientVariables: []ir.IRParam{
			{
				ID:       "v1",
				Name:     "projects",
				DataType: "text",
				Value:    `[{"title":"Oak","image":"/api/v1/projects/p1/assets/uuid-123-hero.png"}]`,
			},
		},
		MotionScript: "const { THREE } = libs;",
		Screens: []ir.IRScreen{
			{
				ID:    "s1",
				Name:  "Home",
				Route: "/",
				Widgets: []ir.IRWidget{
					{
						ID:   "w1",
						Type: "container",
						Name: "Hero3D",
						Props: map[string]string{
							"domId": "hero-3d",
						},
					},
				},
			},
		},
	}
	model := emitReactModelTS(proj)
	if strings.Contains(model, "/api/v1/projects/p1/assets/uuid-123-hero.png") {
		t.Fatalf("expected storageKey URL to be rewritten in model.ts:\n%s", model)
	}
	if !strings.Contains(model, "assets/hero.png") {
		t.Fatalf("expected rewritten relative assets/hero.png in model.ts:\n%s", model)
	}
	html := emitReactIndexHTML(proj)
	if !strings.Contains(html, `<script src="motion-libs.js"></script>`) {
		t.Fatalf("expected the Three.js loader script in index.html:\n%s", html)
	}
}
