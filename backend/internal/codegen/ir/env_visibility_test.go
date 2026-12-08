package ir

import "testing"

func TestNormalizeEnvVisibility(t *testing.T) {
	cases := []struct {
		name        string
		raw         string
		envName     string
		projectKind string
		want        EnvVisibility
	}{
		{name: "explicit public", raw: "public", envName: "JWT_SECRET", projectKind: "backend", want: EnvVisibilityPublic},
		{name: "explicit private trimmed", raw: " Private ", envName: "APP_URL", projectKind: "frontend", want: EnvVisibilityPrivate},
		{name: "explicit secret", raw: "SECRET", envName: "APP_ENV", projectKind: "frontend", want: EnvVisibilitySecret},
		{name: "legacy secret name on frontend fails closed", raw: "", envName: "API_TOKEN", projectKind: "frontend", want: EnvVisibilitySecret},
		{name: "legacy secret name on backend fails closed", raw: "", envName: "JwtSecret", projectKind: "backend", want: EnvVisibilitySecret},
		{name: "legacy dsn name fails closed", raw: "", envName: "PRIMARY_DSN", projectKind: "backend", want: EnvVisibilitySecret},
		{name: "legacy frontend non-secret fails closed to private", raw: "", envName: "HR_BACKEND_URL", projectKind: "frontend", want: EnvVisibilityPrivate},
		{name: "explicit frontend public is public", raw: "public", envName: "HR_BACKEND_URL", projectKind: "frontend", want: EnvVisibilityPublic},
		{name: "legacy backend non-secret defaults private", raw: "", envName: "APP_ENV", projectKind: "backend", want: EnvVisibilityPrivate},
		{name: "legacy fullstack non-secret defaults private", raw: "", envName: "APP_ENV", projectKind: "fullstack", want: EnvVisibilityPrivate},
		{name: "unknown visibility fails closed", raw: "internal", envName: "APP_ENV", projectKind: "backend", want: EnvVisibilityPrivate},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeEnvVisibility(tc.raw, tc.envName, tc.projectKind)
			if got != tc.want {
				t.Fatalf("NormalizeEnvVisibility(%q, %q, %q) = %q, want %q", tc.raw, tc.envName, tc.projectKind, got, tc.want)
			}
		})
	}
}

func TestIREnvVarHelpers(t *testing.T) {
	pub := IREnvVar{Visibility: EnvVisibilityPublic}
	priv := IREnvVar{Visibility: EnvVisibilityPrivate}
	sec := IREnvVar{Visibility: EnvVisibilitySecret}

	if !pub.IsPublic() || pub.IsPrivate() || pub.IsSecret() {
		t.Fatalf("unexpected helper results for public env: %+v", pub)
	}
	if priv.IsPublic() || !priv.IsPrivate() || priv.IsSecret() {
		t.Fatalf("unexpected helper results for private env: %+v", priv)
	}
	if sec.IsPublic() || sec.IsPrivate() || !sec.IsSecret() {
		t.Fatalf("unexpected helper results for secret env: %+v", sec)
	}
}
