package launch

import (
	"net/url"
	"strings"
)

// DesktopBootstrapPath is the inert same-origin document loaded into the
// native window before any native navigation policy is installed. It contains
// no project code, scripts, remote resources, or privileged desktop bridge.
const DesktopBootstrapPath = "/api/v1/desktop/bootstrap"

// IsDesktopBootstrapURL reports whether raw is the inert desktop bootstrap URL
// document (independent of query string).
func IsDesktopBootstrapURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	return u.Path == DesktopBootstrapPath
}

func normalizedOrigin(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	return scheme + "://" + strings.ToLower(u.Host), true
}

// IsTrustedMainFrameURL reports whether raw is a first-party HTTP(S) URL on
// the verified loopback origin. It is used by native WebView policy hooks to
// allow top-level navigation and bridge injection only on that origin.
func IsTrustedMainFrameURL(trustedOrigin, raw string) bool {
	expected, ok := normalizedOrigin(trustedOrigin)
	if !ok {
		return false
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	return scheme+"://"+strings.ToLower(u.Host) == expected
}

// IsTrustedSubframeURL allows first-party subframe documents plus the opaque
// blank/data/blob/srcdoc frames used by sandboxed previews. It never permits a
// third-party HTTP(S) origin or javascript: navigation.
func IsTrustedSubframeURL(trustedOrigin, raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if IsTrustedMainFrameURL(trustedOrigin, trimmed) {
		return true
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "about", "data", "blob":
		return true
	default:
		return false
	}
}

// BridgeMessageOriginAllowed applies the platform-native bridge origin policy.
// Darwin reports main-frame identity; Windows reports both the posting-frame
// source and top-level source and therefore requires both to be first-party.
// Linux rejects the generic Wails raw bridge entirely (it uses a dedicated
// top-frame-only native message channel with a per-launch secret name).
func BridgeMessageOriginAllowed(goos, expectedOrigin, origin, topOrigin string, isMainFrame bool) bool {
	switch goos {
	case "darwin":
		return IsAllowedBridgeOrigin(expectedOrigin, origin, topOrigin, isMainFrame, true)
	case "windows":
		if origin == "" || topOrigin == "" {
			return false
		}
		return IsTrustedMainFrameURL(expectedOrigin, origin) && IsTrustedMainFrameURL(expectedOrigin, topOrigin)
	default:
		return false
	}
}
