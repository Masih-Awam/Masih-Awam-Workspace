package ir

import "strings"

// EnvVisibility classifies where a siteProperty / environment variable may be exposed.
type EnvVisibility string

const (
	EnvVisibilityPublic  EnvVisibility = "public"
	EnvVisibilityPrivate EnvVisibility = "private"
	EnvVisibilitySecret  EnvVisibility = "secret"
)

var secretEnvKeywords = []string{
	"SECRET",
	"PASSWORD",
	"PASS",
	"TOKEN",
	"KEY",
	"PRIVATE",
	"CREDENTIAL",
	"DSN",
	"AUTH",
}

// IsSecretEnvName reports whether an environment variable name looks like a secret.
func IsSecretEnvName(name string) bool {
	upper := strings.ToUpper(strings.TrimSpace(name))
	if upper == "" {
		return false
	}
	for _, kw := range secretEnvKeywords {
		if strings.Contains(upper, kw) {
			return true
		}
	}
	return false
}

// NormalizeEnvVisibility resolves explicit or legacy environment variable visibility.
// Legacy/unclassified variables fail closed across all project kinds (including frontend):
// secret-like names become "secret", and all other unclassified variables default to "private"
// so no sensitive value is ever exposed to client bundles or public env without explicit "public" approval.
// Ref: OWASP Secrets Management Cheat Sheet; Vite Env Variables & Modes (VITE_ public opt-in).
func NormalizeEnvVisibility(raw, name, projectKind string) EnvVisibility {
	_ = projectKind
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(EnvVisibilityPublic):
		return EnvVisibilityPublic
	case string(EnvVisibilityPrivate):
		return EnvVisibilityPrivate
	case string(EnvVisibilitySecret):
		return EnvVisibilitySecret
	}
	if IsSecretEnvName(name) {
		return EnvVisibilitySecret
	}
	return EnvVisibilityPrivate
}

// IsPublic reports whether the environment variable is safe for frontend bundles and public runtime env.
func (ev IREnvVar) IsPublic() bool {
	return ev.Visibility == EnvVisibilityPublic
}

// IsPrivate reports whether the environment variable is internal non-secret backend configuration.
func (ev IREnvVar) IsPrivate() bool {
	return ev.Visibility == EnvVisibilityPrivate
}

// IsSecret reports whether the environment variable holds a sensitive secret.
func (ev IREnvVar) IsSecret() bool {
	return ev.Visibility == EnvVisibilitySecret
}
