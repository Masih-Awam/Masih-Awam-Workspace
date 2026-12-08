package sandboxd

import (
	"net/http"
	"strings"
)

// SandboxTokenHeader carries the internal sandbox daemon bearer secret on runtime proxy requests
// so application-level Authorization headers can pass through undisturbed.
const SandboxTokenHeader = "X-Sandbox-Token"

// RunnerTokenHeader carries the internal runner worker secret on delegated runtime proxy requests.
const RunnerTokenHeader = "X-Runner-Token"

var hopByHopHeaders = []string{
	"Connection",
	"Keep-Alive",
	"Proxy-Authenticate",
	"Proxy-Authorization",
	"Te",
	"Trailer",
	"Transfer-Encoding",
	"Upgrade",
}

var internalProxyHeaders = []string{
	SandboxTokenHeader,
	RunnerTokenHeader,
	"Forwarded",
	"X-Forwarded-For",
	"X-Forwarded-Host",
	"X-Forwarded-Proto",
	"X-Forwarded-Port",
	"X-Real-Ip",
}

func isRuntimeProxyPath(p string) bool {
	rest, ok := strings.CutPrefix(p, "/v1/runtime/")
	if !ok {
		return false
	}
	idx := strings.IndexByte(rest, '/')
	if idx <= 0 {
		return false
	}
	tail := rest[idx:]
	return tail == "/proxy" || strings.HasPrefix(tail, "/proxy/")
}

func isWorkspaceCookieName(name string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), "mawam_")
}

// filterAppCookies parses Cookie header values and removes Workspace session/CSRF cookies.
func filterAppCookies(cookieVals []string) string {
	if len(cookieVals) == 0 {
		return ""
	}
	parsed := (&http.Request{Header: http.Header{"Cookie": cookieVals}}).Cookies()
	if len(parsed) == 0 {
		return ""
	}
	out := &http.Request{Header: make(http.Header)}
	for _, c := range parsed {
		if c.Name == "" || isWorkspaceCookieName(c.Name) {
			continue
		}
		out.AddCookie(c)
	}
	return out.Header.Get("Cookie")
}

// stripHopByHopHeaders removes RFC 9110 hop-by-hop headers and any headers nominated via Connection.
func stripHopByHopHeaders(h http.Header) {
	for _, conn := range h.Values("Connection") {
		for _, field := range strings.Split(conn, ",") {
			if name := strings.TrimSpace(field); name != "" {
				h.Del(name)
			}
		}
	}
	for _, name := range hopByHopHeaders {
		h.Del(name)
	}
}

func stripInternalProxyHeaders(h http.Header) {
	for _, name := range internalProxyHeaders {
		h.Del(name)
	}
}
