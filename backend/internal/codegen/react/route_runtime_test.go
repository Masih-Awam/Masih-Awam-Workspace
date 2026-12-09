package react

import (
	"strings"
	"testing"
)

// A generated app must carry the shared address grammar and use it to find a screen, not compare strings.
func TestGeneratedRuntimeCarriesDynamicRouting(t *testing.T) {
	var route, app, locate string
	for _, f := range runtimeFiles() {
		switch f.Path {
		case "src/shared/runtime/route.ts":
			route = f.Content
		case "src/shared/runtime/app.tsx":
			app = f.Content
		case "src/shared/runtime/locate.ts":
			locate = f.Content
		}
	}
	if route == "" || app == "" {
		t.Fatalf("runtime must ship route.ts and app.tsx")
	}
	for _, want := range []string{"export function matchRoute", "export function buildPath", "export function routeValueProblem"} {
		if !strings.Contains(route, want) {
			t.Errorf("route.ts is missing %q", want)
		}
	}
	for _, want := range []string{"locate(model, path)", "buildPath(screen.route", "data-route-problem"} {
		if !strings.Contains(app, want) {
			t.Errorf("app.tsx must use %q", want)
		}
	}
	if !strings.Contains(locate, "matchRoute(") {
		t.Errorf("locate.ts must find screens with matchRoute")
	}
	if strings.Contains(app, "screen.route === path") {
		t.Errorf("app.tsx still compares addresses as plain strings")
	}
}
