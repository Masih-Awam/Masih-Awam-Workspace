package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

func TestOutboundAIContextRedactsSecretsInActiveAndReferenceFallbacks(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	connect(t, e, f, "/projects")

	stripeCanary := "sk_live_" + "CanaryStripeKey1234567890"
	canaries := []string{
		"CANARY_JWT_SECRET_999111_VALUE",
		"CANARY_PRIVATE_WEBHOOK_888222",
		"CANARY_LEGACY_DB_PASS_777333",
		"CANARY_TOPLEVEL_MASTER_666444",
		"CANARY_UNKNOWN_CRED_555555",
		"CANARY_AUTH_TOKEN_444666",
		"CANARY_DSN_PASS_333777",
		"CANARY_FLOW_ASSIGN_222888",
		stripeCanary,
	}

	backendDoc := `{
		"secrets": {"masterKey": "CANARY_TOPLEVEL_MASTER_666444"},
		"elements": [
			{"id":"sp-jwt","kind":"siteProperty","name":"JwtSecret","dataType":"text","visibility":"secret","value":"CANARY_JWT_SECRET_999111_VALUE"},
			{"id":"sp-priv","kind":"siteProperty","name":"InternalWebhookUrl","dataType":"text","visibility":"private","value":"https://internal.svc/hook?token=CANARY_PRIVATE_WEBHOOK_888222"},
			{"id":"sp-legacy","kind":"siteProperty","name":"DatabasePassword","dataType":"text","value":"CANARY_LEGACY_DB_PASS_777333"},
			{"id":"sp-pub","kind":"siteProperty","name":"AppTitle","dataType":"text","visibility":"public","value":"Masih Awam Demo"},
			{"id":"ent-1","kind":"entity","name":"Orders","trackTimes":true,"attributes":[{"id":"a1","name":"Total","dataType":"decimal"}]},
			{"id":"act-1","kind":"serverAction","name":"SyncOrders","nodes":[
				{"id":"n1","type":"assign","name":"SetSecret","assignments":[{"variableId":"sp-jwt","value":"CANARY_FLOW_ASSIGN_222888"}]},
				{"id":"n2","type":"query","name":"RunDB","props":{"dsn":"postgres://admin:CANARY_DSN_PASS_333777@db.internal:5432/app","note":"` + stripeCanary + `"}}
			]},
			{"id":"svc-1","kind":"exposedService","name":"OrdersApi","address":"/api/v1","rawCredentials":"CANARY_UNKNOWN_CRED_555555","auth":{"type":"jwt","secretEnv":"JwtSecret","token":"CANARY_AUTH_TOKEN_444666"},"operations":[{"id":"op-1","name":"ListOrders","method":"GET","route":"/orders","actionId":"act-1"}]}
		]
	}`

	frontendRefDoc := `{
		"elements": [
			{"id":"fe-sp-sec","kind":"siteProperty","name":"ClientApiSecret","dataType":"text","visibility":"secret","value":"CANARY_FE_REF_SECRET_111999"},
			{"id":"fe-sp-pub","kind":"siteProperty","name":"PublicBrandName","dataType":"text","visibility":"public","value":"Toko Berkah"},
			{"id":"fe-var-tok","kind":"clientVariable","name":"AuthToken","dataType":"text","value":"CANARY_FE_VAR_TOKEN_000888"},
			{"id":"fe-sc-1","kind":"screen","name":"Dashboard","route":"/dashboard","widgets":[]}
		]
	}`

	seedProject(t, e, "be-sec", "backend", backendDoc)
	seedProject(t, e, "fe-ref", "frontend", frontendRefDoc)
	seedProject(t, e, "fe-active", "frontend", `{"elements":[{"id":"s1","kind":"screen","name":"Home","route":"/","widgets":[]}]}`)

	origin := map[string]string{"Origin": issuer}

	// 1. Active backend project fallback + frontend reference project.
	r := e.apiCall("POST", "/api/ai/messages", `{"content":"Review backend","mode":"chat","project_id":"be-sec","reference_project_ids":["fe-ref"]}`, origin)
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("active backend + fe ref: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	sentBytes, _ := json.Marshal(f.lastChat)
	f.mu.Unlock()
	sentStr := string(sentBytes)

	for _, c := range append(canaries, "CANARY_FE_REF_SECRET_111999", "CANARY_FE_VAR_TOKEN_000888") {
		if strings.Contains(sentStr, c) {
			t.Fatalf("canary secret %q leaked in outbound AI payload:\n%s", c, sentStr)
		}
	}
	for _, want := range []string{"JwtSecret", "InternalWebhookUrl", "DatabasePassword", "AppTitle", "Masih Awam Demo", "[REDACTED]", "OrdersApi", "ClientApiSecret", "PublicBrandName", "Toko Berkah", "AuthToken"} {
		if !strings.Contains(sentStr, want) {
			t.Fatalf("expected non-secret metadata %q in outbound AI payload:\n%s", want, sentStr)
		}
	}

	// 2. Active frontend project referencing backend project (exercises referenceSnapshotFor fallback).
	r = e.apiCall("POST", "/api/ai/messages", `{"content":"Connect FE to BE","mode":"chat","project_id":"fe-active","reference_project_ids":["be-sec"]}`, origin)
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("active fe + be ref: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	refBytes, _ := json.Marshal(f.lastChat["reference_snapshots"])
	f.mu.Unlock()
	refStr := string(refBytes)

	for _, c := range canaries {
		if strings.Contains(refStr, c) {
			t.Fatalf("canary secret %q leaked in reference_snapshots:\n%s", c, refStr)
		}
	}
	for _, want := range []string{"JwtSecret", "InternalWebhookUrl", "DatabasePassword", "AppTitle", "Masih Awam Demo", "[REDACTED]", "OrdersApi"} {
		if !strings.Contains(refStr, want) {
			t.Fatalf("expected metadata %q in reference_snapshots:\n%s", want, refStr)
		}
	}
}

func TestFrontendSummaryRedactsSecretsWhileKeepingNamesAndTypes(t *testing.T) {
	raw := `{
		"elements": [
			{"id":"sp-1","kind":"siteProperty","name":"PublicApiBase","dataType":"text","visibility":"public","value":"https://api.example.com"},
			{"id":"sp-2","kind":"siteProperty","name":"StripeSecretKey","dataType":"text","visibility":"secret","value":"CANARY_FE_STRIPE_KEY"},
			{"id":"sp-3","kind":"siteProperty","name":"InternalEndpoint","dataType":"text","visibility":"private","value":"CANARY_FE_INTERNAL_URL"},
			{"id":"cv-1","kind":"clientVariable","name":"SessionToken","dataType":"text","value":"CANARY_SESSION_TOKEN"},
			{"id":"cv-2","kind":"sessionVariable","name":"UserNote","dataType":"text","value":"Authorization Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abc123def456"},
			{"id":"cv-3","kind":"clientVariable","name":"FilterMode","dataType":"text","value":"active"},
			{"id":"act-1","kind":"clientAction","name":"UpdateToken","nodes":[
				{"id":"n1","type":"assign","name":"WriteTok","assignments":[{"variableId":"cv-1","value":"CANARY_ASSIGN_TOKEN"}]}
			]}
		]
	}`

	sum := httpapi.FrontendSummaryFor(raw, "proj-fe")
	if !json.Valid([]byte(sum)) {
		t.Fatalf("expected valid JSON, got: %s", sum)
	}
	for _, canary := range []string{"CANARY_FE_STRIPE_KEY", "CANARY_FE_INTERNAL_URL", "CANARY_SESSION_TOKEN", "CANARY_ASSIGN_TOKEN", "eyJhbGciOiJIUzI1NiJ9"} {
		if strings.Contains(sum, canary) {
			t.Fatalf("canary %q leaked in FrontendSummaryFor:\n%s", canary, sum)
		}
	}
	for _, want := range []string{"PublicApiBase", "https://api.example.com", "StripeSecretKey", "InternalEndpoint", "SessionToken", "FilterMode", "active", "[REDACTED]"} {
		if !strings.Contains(sum, want) {
			t.Fatalf("expected %q in FrontendSummaryFor:\n%s", want, sum)
		}
	}
}

func TestUIUXSnapshotRedactsEmbeddedCredentialsInHTMLAndShell(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	connect(t, e, f, "/projects")

	screenStripeCanary := "sk_live_" + "CanaryScreenKey999888777"
	doc := `{
		"uiuxShell": "<header data-dsn=\"postgres://user:CANARY_SHELL_DSN@db.local:5432/prod\">App</header>",
		"elements": [
			{"kind":"screen","name":"Home","route":"/","html":"<script>const k='` + screenStripeCanary + `'; fetch('/api',{headers:{Authorization:'Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ1c2VyMSJ9.sig1234567890'}})</script><p>Hello</p>"}
		]
	}`
	seedProject(t, e, "uiux-sec", "uiux", doc)

	r := e.apiCall("POST", "/api/ai/messages", `{"content":"Polish UI","mode":"uiux","project_id":"uiux-sec"}`, map[string]string{"Origin": issuer})
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("uiux message: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	sentBytes, _ := json.Marshal(f.lastChat["snapshot"])
	f.mu.Unlock()
	sentStr := string(sentBytes)

	for _, canary := range []string{"CANARY_SHELL_DSN", screenStripeCanary, "eyJhbGciOiJIUzI1NiJ9"} {
		if strings.Contains(sentStr, canary) {
			t.Fatalf("canary %q leaked in UI/UX snapshot:\n%s", canary, sentStr)
		}
	}
	if !strings.Contains(sentStr, "Hello") || !strings.Contains(sentStr, "[REDACTED]") {
		t.Fatalf("expected normal HTML content and [REDACTED] placeholder in UI/UX snapshot:\n%s", sentStr)
	}
}
