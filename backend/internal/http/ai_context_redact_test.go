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
	r := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Review backend","mode":"chat","project_id":"be-sec","reference_project_ids":["fe-ref"]}`, origin)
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
	r = e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Connect FE to BE","mode":"chat","project_id":"fe-active","reference_project_ids":["be-sec"]}`, origin)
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
			{"id":"cv-3","kind":"clientVariable","name":"FilterMode","dataType":"text","visibility":"public","value":"active"},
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

func TestFrontendSnapshotRedactsEmbeddedCredentialsInHTML(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	connect(t, e, f, "/projects")

	screenStripeCanary := "sk_live_" + "CanaryScreenKey999888777"
	doc := `{
		"elements": [
			{"kind":"screen","name":"Home","route":"/","html":"<script>const k='` + screenStripeCanary + `'; fetch('/api',{headers:{Authorization:'Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ1c2VyMSJ9.sig1234567890'}})</script><p>Hello</p>"}
		]
	}`
	seedProject(t, e, "fe-sec", "frontend", doc)

	r := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Polish UI","mode":"chat","project_id":"fe-sec"}`, map[string]string{"Origin": issuer})
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("frontend message: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	sentBytes, _ := json.Marshal(f.lastChat["snapshot"])
	f.mu.Unlock()
	sentStr := string(sentBytes)

	for _, canary := range []string{screenStripeCanary, "eyJhbGciOiJIUzI1NiJ9"} {
		if strings.Contains(sentStr, canary) {
			t.Fatalf("canary %q leaked in Frontend snapshot:\n%s", canary, sentStr)
		}
	}
	if !strings.Contains(sentStr, "Hello") || !strings.Contains(sentStr, "[REDACTED]") {
		t.Fatalf("expected normal HTML content and [REDACTED] placeholder in Frontend snapshot:\n%s", sentStr)
	}
}

func TestOpaqueSyntheticCanariesAcrossAllRetainedFields(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	connect(t, e, f, "/projects")

	// Opaque, non-pattern synthetic canaries that no regex heuristic can recognize.
	opaqueCanaries := []string{
		"CANARY_ADDR_7f9a",
		"CANARY_URL_QUERY_6c7d",
		"CANARY_HANDLER_8b2c",
		"CANARY_COLOR_3d4e",
		"CANARY_FONT_5f6a",
		"CANARY_RADIUS_1c2d",
		"CANARY_UNCLASSIFIED_VAR_9e0f",
		"CANARY_UNCLASSIFIED_PROP_2b3c",
		"CANARY_NODE_PROP_4a5b",
		"CANARY_ATTR_DEFAULT_7e8f",
		"CANARY_INPUT_DEFAULT_9a1b",
		"CANARY_WIDGET_URL_3c4d",
		"CANARY_WIDGET_BINDING_5e6f",
		"CANARY_SQL_LITERAL_7a8b",
		"CANARY_FLOW_LOCAL_ASSIGN_9c0d",
	}

	backendDoc := `{
		"elements": [
			{"id":"sp-unclass","kind":"siteProperty","name":"BenignEndpointFlag","dataType":"text","value":"CANARY_UNCLASSIFIED_PROP_2b3c"},
			{"id":"sv-unclass","kind":"serverVariable","name":"BenignCacheMode","dataType":"text","value":"CANARY_UNCLASSIFIED_VAR_9e0f"},
			{"id":"ent-1","kind":"entity","name":"Orders","attributes":[{"id":"a1","name":"Code","dataType":"text","defaultValue":"CANARY_ATTR_DEFAULT_7e8f"}]},
			{"id":"q-1","kind":"query","name":"FindOrder","sql":"SELECT id, status FROM orders WHERE api_key = 'CANARY_SQL_LITERAL_7a8b' AND id = $1"},
			{"id":"act-1","kind":"serverAction","name":"CallWebhook","inputs":[{"id":"i1","name":"Label","dataType":"text","defaultValue":"CANARY_INPUT_DEFAULT_9a1b"}],"locals":[{"id":"loc-1","name":"localNote","dataType":"text"}],"nodes":[
				{"id":"n1","type":"externalCall","name":"FetchExt","props":{"url":"https://api.partner.test/v1/hook?api_key=CANARY_URL_QUERY_6c7d","customHeaders":"CANARY_NODE_PROP_4a5b"}},
				{"id":"n2","type":"assign","name":"SetLocal","assignments":[{"variableId":"loc-1","field":"note","value":"\"CANARY_FLOW_LOCAL_ASSIGN_9c0d\""},{"variableId":"loc-2","field":"orderRef","value":"inputs.orderId"}]}
			]},
			{"id":"svc-1","kind":"exposedService","name":"PartnerSvc","address":"https://svc.partner.test/api?token=CANARY_ADDR_7f9a","url":"https://docs.partner.test/spec?secret=CANARY_URL_QUERY_6c7d"}
		]
	}`

	frontendDoc := `{
		"elements": [
			{"id":"dt-1","kind":"designTokens","name":"Tokens","colors":{"primary":"#0016ec","opaque":"CANARY_COLOR_3d4e"},"fonts":{"sans":"Inter, sans-serif","evil":"url(https://evil.test/CANARY_FONT_5f6a)"},"radius":"CANARY_RADIUS_1c2d"},
			{"id":"as-1","kind":"asset","name":"Logo","assetKind":"image","url":"https://cdn.partner.test/logo.png?sig=CANARY_URL_QUERY_6c7d"},
			{"id":"bl-1","kind":"block","name":"HeaderBlock","handlers":{"onInit":"act-1","onEvil":"CANARY_HANDLER_8b2c with spaces"}},
			{"id":"sc-1","kind":"screen","name":"Home","route":"/","handlers":{"onReady":"CANARY_HANDLER_8b2c with spaces"},"widgets":[
				{"id":"w-img","type":"image","name":"HeroImg","props":{"src":"https://cdn.partner.test/img.png?token=CANARY_WIDGET_URL_3c4d","href":"https://app.partner.test/cb?secret=CANARY_WIDGET_URL_3c4d","in:apiKey":"CANARY_WIDGET_BINDING_5e6f","in:title":"\"CANARY_WIDGET_BINDING_5e6f\"","in:subtitle":"state.user.name"}}
			]},
			{"id":"cv-unclass","kind":"clientVariable","name":"OpaqueFlag","dataType":"text","value":"CANARY_UNCLASSIFIED_VAR_9e0f"}
		]
	}`

	seedProject(t, e, "be-opaque", "backend", backendDoc)
	seedProject(t, e, "fe-opaque", "frontend", frontendDoc)

	origin := map[string]string{"Origin": issuer}

	// Active backend + reference frontend
	r1 := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Review","mode":"chat","project_id":"be-opaque","reference_project_ids":["fe-opaque"]}`, origin)
	if r1.StatusCode != 200 {
		t.Fatalf("be-opaque active + fe-opaque ref: %d %s", r1.StatusCode, readBody(r1))
	}
	f.mu.Lock()
	b1, _ := json.Marshal(f.lastChat)
	f.mu.Unlock()
	s1 := string(b1)
	for _, c := range opaqueCanaries {
		if strings.Contains(s1, c) {
			t.Fatalf("opaque canary %q leaked in active backend + ref frontend:\n%s", c, s1)
		}
	}

	// Active frontend + reference backend
	r2 := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Review","mode":"chat","project_id":"fe-opaque","reference_project_ids":["be-opaque"]}`, origin)
	if r2.StatusCode != 200 {
		t.Fatalf("fe-opaque active + be-opaque ref: %d %s", r2.StatusCode, readBody(r2))
	}
	f.mu.Lock()
	b2, _ := json.Marshal(f.lastChat)
	f.mu.Unlock()
	s2 := string(b2)
	for _, c := range opaqueCanaries {
		if strings.Contains(s2, c) {
			t.Fatalf("opaque canary %q leaked in active frontend + ref backend:\n%s", c, s2)
		}
	}
	// Valid structural metadata & safe tokens/references must still be preserved.
	for _, want := range []string{
		"#0016ec",
		"Inter, sans-serif",
		"https://api.partner.test/v1/hook",
		"https://svc.partner.test/api",
		"https://cdn.partner.test/logo.png",
		"https://cdn.partner.test/img.png",
		"https://app.partner.test/cb",
		"state.user.name",
		"inputs.orderId",
		"$1",
	} {
		if !strings.Contains(s1, want) && !strings.Contains(s2, want) {
			t.Fatalf("expected sanitized safe value %q to be preserved", want)
		}
	}
}

func TestDialectSQLAndURLSchemeCanaries(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	if r := connect(t, e, f, "/projects/p1"); r.StatusCode != 303 {
		t.Fatalf("connect: %d", r.StatusCode)
	}

	canaries := []string{
		"CANARY-DOLLAR-UNTAGGED-991",
		"CANARY-DOLLAR-TAGGED-992",
		"CANARY-ESTRING-993",
		"CANARY-BIT-101010",
		"deadbeef9944",
		"CANARY-UNCLOSED-DOLLAR-995",
		"CANARY-JS-SCHEME-996",
		"CANARY-DATA-SCHEME-997",
		"CANARY-CUSTOM-OPAQUE-998",
		"CANARY-SQL-COMMENT-999",
	}

	projData, _ := json.Marshal(map[string]any{
		"elements": []any{
			map[string]any{
				"id": "q-dollar", "kind": "sqlQuery", "name": "DollarQuery",
				"sql": "SELECT $$" + canaries[0] + "$$, $sec$" + canaries[1] + "$sec$, E'it\\'s " + canaries[2] + "', B'" + canaries[3] + "', X'" + canaries[4] + "' -- " + canaries[9] + "\nWHERE id = $1",
			},
			map[string]any{
				"id": "q-unclosed", "kind": "sqlQuery", "name": "UnclosedDollarQuery",
				"sql": "SELECT $unclosed$" + canaries[5],
			},
			map[string]any{
				"id": "svc-opaque-url", "kind": "exposedService", "name": "OpaqueSvc",
				"address": "custom:" + canaries[8],
			},
			map[string]any{
				"id": "svc-safe-url", "kind": "exposedService", "name": "SafeSvc",
				"address": "https://api.safe.test/v1/items?secret=drop",
			},
			map[string]any{
				"id": "scr-schemes", "kind": "screen", "name": "SchemeScreen", "route": "/schemes",
				"root": map[string]any{
					"id": "r1", "type": "Container",
					"children": []any{
						map[string]any{"id": "w1", "type": "Link", "props": map[string]any{"href": "javascript:fetch('https://x.test/" + canaries[6] + "')"}},
						map[string]any{"id": "w2", "type": "Image", "props": map[string]any{"src": "data:text/plain," + canaries[7]}},
						map[string]any{"id": "w3", "type": "Link", "props": map[string]any{"href": "https://api.safe.test/v1/items?secret=drop"}},
					},
				},
			},
		},
	})
	seedProject(t, e, "be-dialect", "backend", string(projData))

	origin := map[string]string{"Origin": issuer}
	resp := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Check SQL","mode":"chat","project_id":"be-dialect"}`, origin)
	if resp.StatusCode != 200 {
		t.Fatalf("dialect ai message: %d %s", resp.StatusCode, readBody(resp))
	}
	f.mu.Lock()
	b, _ := json.Marshal(f.lastChat)
	f.mu.Unlock()
	payload := string(b)
	for _, c := range canaries {
		if strings.Contains(payload, c) {
			t.Fatalf("dialect/URL canary %q leaked in outbound AI payload:\n%s", c, payload)
		}
	}
	if !strings.Contains(payload, "https://api.safe.test/v1/items") {
		t.Fatalf("expected sanitized https URL without query to be preserved:\n%s", payload)
	}

	// MySQL/MariaDB double-quoted literals, backslash escapes, and # comments must be redacted;
	// unknown dialects must omit raw SQL fail-closed.
	mysqlCanary1 := "CANARY-MYSQL-DQ-101"
	mysqlCanary2 := "CANARY-MYSQL-BSLASH-102"
	mysqlCanary3 := "CANARY-MYSQL-HASH-103"
	unknownCanary := "CANARY-UNKNOWN-DIALECT-104"

	mysqlDoc, _ := json.Marshal(map[string]any{
		"database": map[string]any{"engine": "mysql"},
		"elements": []any{
			map[string]any{
				"id": "q-mysql", "kind": "sqlQuery", "name": "MySQLQuery",
				"sql": `SELECT * FROM users WHERE secret = "prefix \"` + mysqlCanary1 + `\"" AND note = 'it\'s ` + mysqlCanary2 + `' # ` + mysqlCanary3,
			},
		},
	})
	unknownDoc, _ := json.Marshal(map[string]any{
		"database": map[string]any{"engine": "oracle"},
		"elements": []any{
			map[string]any{
				"id": "q-oracle", "kind": "sqlQuery", "name": "OracleQuery",
				"sql": "SELECT q'[" + unknownCanary + "]' FROM dual",
			},
		},
	})
	seedProject(t, e, "be-mysql", "backend", string(mysqlDoc))
	seedProject(t, e, "be-oracle", "backend", string(unknownDoc))

	for _, pid := range []string{"be-mysql", "be-oracle"} {
		r := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Check","mode":"chat","project_id":"`+pid+`"}`, origin)
		if r.StatusCode != 200 {
			t.Fatalf("%s ai message: %d %s", pid, r.StatusCode, readBody(r))
		}
		f.mu.Lock()
		rawOut, _ := json.Marshal(f.lastChat)
		f.mu.Unlock()
		outStr := string(rawOut)
		for _, c := range []string{mysqlCanary1, mysqlCanary2, mysqlCanary3, unknownCanary} {
			if strings.Contains(outStr, c) {
				t.Fatalf("%s leaked canary %q:\n%s", pid, c, outStr)
			}
		}
	}
}

// A value given to a secret-named input of a flow step is never shared, as for a widget binding.
func TestFlowStepInputsWithSecretNamesAreRedactedLikeWidgetBindings(t *testing.T) {
	raw := `{"elements":[
	  {"id":"act-1","kind":"clientAction","name":"Login","nodes":[
	    {"id":"n1","type":"callService","name":"Call","props":{
	      "in:ApiKey":"CANARY_STEP_APIKEY_value_1234567890",
	      "in:Password":"CANARY_STEP_PASSWORD_value_123456",
	      "arg:AuthToken":"CANARY_STEP_ARG_TOKEN_value_123456",
	      "out:ClientSecret":"CANARY_STEP_OUT_SECRET_value_12345",
	      "in:Page":"Items.Page",
	      "arg:Limit":"20"}}
	  ]},
	  {"id":"sc-1","kind":"screen","name":"Home","route":"/","widgets":[
	    {"id":"w-1","type":"input","name":"Field","props":{"in:apiKey":"CANARY_WIDGET_APIKEY_value_123456"}}
	  ]}
	]}`
	sum := httpapi.FrontendSummaryFor(raw, "proj-steps")
	for _, canary := range []string{"CANARY_STEP_APIKEY", "CANARY_STEP_PASSWORD", "CANARY_STEP_ARG_TOKEN", "CANARY_STEP_OUT_SECRET", "CANARY_WIDGET_APIKEY"} {
		if strings.Contains(sum, canary) {
			t.Fatalf("canary %q leaked:\n%s", canary, sum)
		}
	}
	// What is not secret is still shared, so the assistant can follow the flow.
	for _, want := range []string{`"in:Page":"Items.Page"`, `"arg:Limit":"20"`, `"in:ApiKey":"[REDACTED]"`, `"arg:AuthToken":"[REDACTED]"`} {
		if !strings.Contains(sum, want) {
			t.Fatalf("expected %s in the summary:\n%s", want, sum)
		}
	}
}
