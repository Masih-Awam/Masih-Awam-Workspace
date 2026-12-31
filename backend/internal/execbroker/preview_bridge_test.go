package execbroker

import (
	"strings"
	"testing"
)

func TestPreviewBridgeScriptRestrictsSourceAndTargetOrigin(t *testing.T) {
	script := previewBridgeScript("https://workspace.example")
	if strings.Contains(script, `,"*")`) || strings.Contains(script, `, "*"`) {
		t.Fatalf("bridge must never post to wildcard target origin: %s", script)
	}
	for _, want := range []string{
		"e.source!==window.parent",
		`"https://workspace.example"`,
		"e.origin!==targetOrigin",
		"window.parent.postMessage",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("bridge script missing %q: %s", want, script)
		}
	}
	// Malicious origin strings are JSON/HTML-escaped and cannot break out of the script element.
	escaped := previewBridgeScript(`https://a.example</script><script>alert(1)</script>`)
	if strings.Contains(escaped, "</script><script>") || strings.Contains(escaped, `,"*")`) {
		t.Fatalf("parent origin was not safely escaped: %s", escaped)
	}
}
