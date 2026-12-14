package httpapi

import "testing"

func TestExtractRuntimeEnvs(t *testing.T) {
	raw := `{
		"kind": "fullstack",
		"elements": [
			{"kind": "siteProperty", "name": "PUBLIC_API_URL", "visibility": "public", "value": "https://api.example.com"},
			{"kind": "siteProperty", "name": "INTERNAL_PORT", "visibility": "private", "value": "4100"},
			{"kind": "siteProperty", "name": "JwtSecret", "visibility": "secret", "value": "synthetic-jwt-secret-value"},
			{"kind": "siteProperty", "name": "LEGACY_TOKEN", "value": "synthetic-legacy-token"}
		]
	}`

	allEnv, publicEnv := extractRuntimeEnvs(raw)

	if len(publicEnv) != 1 || publicEnv["PUBLIC_API_URL"] != "https://api.example.com" {
		t.Fatalf("expected only PUBLIC_API_URL in publicEnv, got %+v", publicEnv)
	}
	for _, hidden := range []string{"INTERNAL_PORT", "JwtSecret", "JWT_SECRET", "LEGACY_TOKEN"} {
		if _, ok := publicEnv[hidden]; ok {
			t.Fatalf("did not expect %q in publicEnv", hidden)
		}
	}

	if allEnv["INTERNAL_PORT"] != "4100" || allEnv["JwtSecret"] != "synthetic-jwt-secret-value" || allEnv["JWT_SECRET"] != "synthetic-jwt-secret-value" || allEnv["LEGACY_TOKEN"] != "synthetic-legacy-token" {
		t.Fatalf("expected backend allEnv to retain private/secret values and UPPER_SNAKE alias, got %+v", allEnv)
	}
}

func TestExtractRuntimeEnvsLegacyFrontendFailsClosed(t *testing.T) {
	raw := `{
		"kind": "frontend",
		"elements": [
			{"kind": "siteProperty", "name": "HR_BACKEND_URL", "visibility": "public", "value": "/api/v1/runtime/hr-be"},
			{"kind": "siteProperty", "name": "UNCLASSIFIED_OPAQUE_ENDPOINT", "value": "CANARY_UNCLASSIFIED_9911"},
			{"kind": "siteProperty", "name": "API_KEY", "value": "synthetic-key"}
		]
	}`
	_, publicEnv := extractRuntimeEnvs(raw)
	if publicEnv["HR_BACKEND_URL"] != "/api/v1/runtime/hr-be" {
		t.Fatalf("expected explicit public HR_BACKEND_URL in publicEnv, got %+v", publicEnv)
	}
	for _, hidden := range []string{"UNCLASSIFIED_OPAQUE_ENDPOINT", "API_KEY"} {
		if _, ok := publicEnv[hidden]; ok {
			t.Fatalf("expected unclassified %q to fail closed out of publicEnv", hidden)
		}
	}
}
