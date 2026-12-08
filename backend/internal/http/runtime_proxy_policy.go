package httpapi

import (
	"net/http"
	"path"
	"strings"
)

const sandboxTokenHeader = "X-Sandbox-Token"

func isWorkspaceCookie(name string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), "mawam_")
}

func connectionNominatedHeaders(h http.Header) map[string]bool {
	nominated := make(map[string]bool)
	for _, conn := range h.Values("Connection") {
		for _, field := range strings.Split(conn, ",") {
			if name := strings.TrimSpace(field); name != "" {
				nominated[http.CanonicalHeaderKey(name)] = true
			}
		}
	}
	return nominated
}

func isHopByHopHeader(canon string, connNominated map[string]bool) bool {
	if connNominated[canon] {
		return true
	}
	switch canon {
	case "Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
		"Te", "Trailer", "Transfer-Encoding", "Upgrade":
		return true
	}
	return false
}

func isBlockedRuntimeRequestHeader(canon string, connNominated map[string]bool) bool {
	if isHopByHopHeader(canon, connNominated) {
		return true
	}
	switch canon {
	case "Host", "Content-Length", sandboxTokenHeader,
		"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Forwarded-Port", "X-Real-Ip":
		return true
	}
	return false
}

func isBlockedRuntimeResponseHeader(canon string, connNominated map[string]bool) bool {
	if isHopByHopHeader(canon, connNominated) {
		return true
	}
	if strings.HasPrefix(canon, "Access-Control-Allow-") {
		return true
	}
	switch canon {
	case "Content-Length", "Transfer-Encoding", sandboxTokenHeader,
		"Strict-Transport-Security", "Content-Security-Policy", "Content-Security-Policy-Report-Only",
		"X-Frame-Options", "X-Content-Type-Options", "Referrer-Policy", "Permissions-Policy",
		"Cross-Origin-Opener-Policy", "Cross-Origin-Embedder-Policy", "Cross-Origin-Resource-Policy",
		"Access-Control-Expose-Headers":
		return true
	}
	return false
}

func filterRequestCookies(cookieVals []string) string {
	if len(cookieVals) == 0 {
		return ""
	}
	parsed := (&http.Request{Header: http.Header{"Cookie": cookieVals}}).Cookies()
	if len(parsed) == 0 {
		return ""
	}
	out := &http.Request{Header: make(http.Header)}
	for _, ck := range parsed {
		if ck.Name == "" || isWorkspaceCookie(ck.Name) {
			continue
		}
		out.AddCookie(ck)
	}
	return out.Header.Get("Cookie")
}

// filterRuntimeRequestHeaders enforces the outbound proxy request header and cookie boundary.
func filterRuntimeRequestHeaders(in http.Header) http.Header {
	out := make(http.Header)
	connNominated := connectionNominatedHeaders(in)
	for k, vals := range in {
		canon := http.CanonicalHeaderKey(k)
		if isBlockedRuntimeRequestHeader(canon, connNominated) || canon == "Cookie" {
			continue
		}
		for _, v := range vals {
			out.Add(canon, v)
		}
	}
	if filtered := filterRequestCookies(in.Values("Cookie")); filtered != "" {
		out.Set("Cookie", filtered)
	}
	return out
}

func sanitizeRuntimeSetCookie(raw, projectID string, secureCookies bool) string {
	parsed := (&http.Response{Header: http.Header{"Set-Cookie": []string{raw}}}).Cookies()
	if len(parsed) == 0 {
		return ""
	}
	ck := parsed[0]
	if ck.Name == "" || isWorkspaceCookie(ck.Name) {
		return ""
	}
	ck.Domain = ""
	basePath := "/api/runtime/" + projectID
	if !strings.HasPrefix(ck.Path, "/") {
		ck.Path = basePath
	} else {
		cleaned := path.Clean(ck.Path)
		if cleaned != basePath && !strings.HasPrefix(cleaned, basePath+"/") {
			ck.Path = basePath
		} else {
			ck.Path = cleaned
		}
	}
	if secureCookies {
		ck.Secure = true
	}
	if ck.SameSite == http.SameSiteDefaultMode || (ck.SameSite == http.SameSiteNoneMode && !ck.Secure) {
		ck.SameSite = http.SameSiteLaxMode
	}
	return ck.String()
}

// filterRuntimeResponseHeaders enforces the inbound proxy response header and Set-Cookie isolation policy.
func filterRuntimeResponseHeaders(in http.Header, projectID string, secureCookies bool) http.Header {
	out := make(http.Header)
	connNominated := connectionNominatedHeaders(in)
	for k, vals := range in {
		canon := http.CanonicalHeaderKey(k)
		if isBlockedRuntimeResponseHeader(canon, connNominated) {
			continue
		}
		if canon == "Set-Cookie" {
			for _, raw := range vals {
				if sanitized := sanitizeRuntimeSetCookie(raw, projectID, secureCookies); sanitized != "" {
					out.Add("Set-Cookie", sanitized)
				}
			}
			continue
		}
		for _, v := range vals {
			out.Add(canon, v)
		}
	}
	return out
}
