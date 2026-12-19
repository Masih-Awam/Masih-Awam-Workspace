package httpapi

import (
	"context"
	"net"
	"testing"
)

func TestValidatePublicHTTPSURL_RejectsUnsafeTargets(t *testing.T) {
	ctx := context.Background()
	rejected := []string{
		"",
		"http://linear.app",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"https://user:pass@linear.app",
		"https://localhost",
		"https://sub.localhost/test",
		"https://printer.local",
		"https://metadata.google.internal",
		"https://127.0.0.1",
		"https://169.254.169.254/latest/meta-data",
		"https://100.99.88.53:8787",
		"https://10.0.0.1",
		"https://172.16.0.1",
		"https://192.168.1.1",
		"https://[::1]",
		"https://[fc00::1]",
		"https://[fe80::1]",
	}
	for _, raw := range rejected {
		if _, err := validatePublicHTTPSURL(ctx, raw); err == nil {
			t.Errorf("expected validatePublicHTTPSURL(%q) to fail, but it succeeded", raw)
		}
	}
}

func TestIsPublicIP(t *testing.T) {
	public := []string{"1.1.1.1", "93.184.216.34", "2606:4700:4700::1111"}
	for _, s := range public {
		if !isPublicIP(net.ParseIP(s)) {
			t.Errorf("expected %s to be public", s)
		}
	}
	nonPublic := []string{"127.0.0.1", "10.0.0.1", "100.64.0.1", "100.99.88.53", "169.254.169.254", "192.168.1.1", "::1", "fc00::1", "fe80::1"}
	for _, s := range nonPublic {
		if isPublicIP(net.ParseIP(s)) {
			t.Errorf("expected %s to be non-public", s)
		}
	}
}

func TestSummarizeRenderedDOM(t *testing.T) {
	sample := `<!doctype html><html><head><title>Linear Demo</title></head><body>
		<header><nav><button aria-haspopup="menu">Product</button></nav></header>
		<section><h1>Plan and build</h1><img src="https://cdn.example.com/hero.webp" alt="Product hero" loading="lazy"><svg viewBox="0 0 10 10"></svg></section>
		<section><h2>Agents</h2><video src="demo.mp4"></video><canvas></canvas><div role="tablist"></div></section>
		<footer><p>Copyright</p></footer>
	</body></html>`
	out := summarizeRenderedDOM(sample)
	if out["title"] != "Linear Demo" {
		t.Fatalf("unexpected title: %v", out["title"])
	}
	if out["imageCount"] != 1 || out["videoCount"] != 1 || out["canvasCount"] != 1 || out["svgCount"] != 1 {
		t.Fatalf("unexpected media counts: %+v", out)
	}
	sections, ok := out["sections"].([]map[string]any)
	if !ok || len(sections) != 4 {
		t.Fatalf("expected 4 sections, got %+v", out["sections"])
	}
	images, ok := out["images"].([]map[string]any)
	if !ok || len(images) != 1 || images[0]["src"] != "https://cdn.example.com/hero.webp" {
		t.Fatalf("unexpected images: %+v", out["images"])
	}
	if _, ok := out["visualEffects"].(map[string]any); !ok {
		t.Fatalf("expected visualEffects map in output, got %+v", out["visualEffects"])
	}
}
