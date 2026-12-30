package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestIDEComponentMakefileAndGrantScopeHTTP(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, httpapi.Options{Projects: projStore, ProjectsDir: dir})
	e.signedIn()
	sameOrigin := map[string]string{"Origin": issuer}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", `{"id":"comp-hc","name":"Component HC","kind":"general","stackId":"go","authoringMode":"highcode","colorId":"green","elements":[]}`, sameOrigin); r.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", r.StatusCode, readBody(r))
	}
	csBody := `{
		"expectedRevision": 1,
		"message": "multi component makefiles",
		"ops": [
			{"op":"upsert","path":"Makefile","content":".PHONY: root-test\nroot-test: ## Root\n\t@echo root\n"},
			{"op":"upsert","path":"apps/api/go.mod","content":"module example.com/api\n\ngo 1.27\n"},
			{"op":"upsert","path":"apps/api/Makefile","content":".PHONY: api-test\napi-test: ## API\n\t@echo api\n"},
			{"op":"upsert","path":"apps/web/package.json","content":"{\"name\":\"web\",\"private\":true,\"type\":\"module\"}"},
			{"op":"upsert","path":"apps/web/Makefile","content":".PHONY: web-test\nweb-test: ## Web\n\t@echo web\n"}
		]
	}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/comp-hc/files/changeset", csBody, sameOrigin); r.StatusCode != http.StatusOK {
		t.Fatalf("commit changeset: %d %s", r.StatusCode, readBody(r))
	}
	// Root Makefile preferred default.
	res := e.apiCall(http.MethodGet, "/api/v1/projects/comp-hc/ide/makefile", "", nil)
	body := readBody(res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET makefile root: %d %s", res.StatusCode, body)
	}
	var root execbroker.ProjectMakefileTargets
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		t.Fatal(err)
	}
	if root.File != "Makefile" || len(root.Targets) != 1 || root.Targets[0].Name != "root-test" || len(root.Available) != 3 {
		t.Fatalf("unexpected root discovery: %+v", root)
	}
	// Explicit component selects nested Makefile.
	res = e.apiCall(http.MethodGet, "/api/v1/projects/comp-hc/ide/makefile?component=apps/web", "", nil)
	body = readBody(res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET makefile component: %d %s", res.StatusCode, body)
	}
	var web execbroker.ProjectMakefileTargets
	if err := json.Unmarshal([]byte(body), &web); err != nil {
		t.Fatal(err)
	}
	if web.File != "apps/web/Makefile" || web.Component != "apps/web" || len(web.Targets) != 1 || web.Targets[0].Name != "web-test" {
		t.Fatalf("unexpected component discovery: %+v", web)
	}
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/comp-hc/ide/makefile?component=missing", "", nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown component should be 400, got %d %s", r.StatusCode, readBody(r))
	}
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/comp-hc/ide/makefile?revision=bad", "", nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid revision should be 400, got %d %s", r.StatusCode, readBody(r))
	}

	owner, err := e.svc.Authenticate(ctx, configEmail, configPassword)
	if err != nil {
		t.Fatal(err)
	}
	grantPayload := `{"kind":"dev_session","credentialId":"session:` + owner.ID + `","capability":"sandbox.dev","tasks":["go_test"],"component":"apps/web","ttlSeconds":120}`
	res = e.apiCall(http.MethodPost, "/api/v1/projects/comp-hc/ide/grants", grantPayload, sameOrigin)
	body = readBody(res)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("issue component grant: %d %s", res.StatusCode, body)
	}
	var grant execbroker.ExecutionGrant
	if err := json.Unmarshal([]byte(body), &grant); err != nil {
		t.Fatal(err)
	}
	if grant.Component != "apps/web" {
		t.Fatalf("component scope not persisted: %+v", grant)
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/comp-hc/ide/grants", strings.Replace(grantPayload, `"apps/web"`, `"missing"`, 1), sameOrigin); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown component grant should be 400, got %d %s", r.StatusCode, readBody(r))
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/comp-hc/ide/grants", strings.Replace(grantPayload, `"apps/web"`, `"../escape"`, 1), sameOrigin); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("escaping component grant should be 400, got %d %s", r.StatusCode, readBody(r))
	}
}
