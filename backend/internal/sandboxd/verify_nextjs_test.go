package sandboxd

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func TestVerifyNodeJSUsesNextProductionBuildAndPreview(t *testing.T) {
	stateDir := t.TempDir()
	ts, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	nodeScript := `#!/bin/sh
script="$1"
grep -Fq 'spawn(nextCmd[0], [...nextCmd.slice(1), "start"' "$script" || exit 31
grep -Fq 'NEXT_MODE ? ORIGIN + appRoute' "$script" || exit 32
grep -Fq 'fetch(ORIGIN + "/api/health",' "$script" || exit 33
echo 'MAWAM_BROWSER_RESULT {"ok":true,"viewports":["1440x900","390x844"],"routes":["/items/1"],"errors":[]}'
`
	setupFakeVideoToolchain(t, ts, nodeScript)
	nodeDir := ts.stackDir("nodejs")
	nm := filepath.Join(nodeDir, "node_modules")
	if err := os.MkdirAll(filepath.Join(nm, ".bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nm, ".package-lock.json"), []byte(`{"lockfileVersion":3,"packages":{"node_modules/next":{"version":"15.5.4"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nodeDir, "runtime", "bin", "npm"), []byte("#!/bin/sh\nprintf '%s' '{\"metadata\":{\"vulnerabilities\":{\"total\":0}},\"vulnerabilities\":{}}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	nextBin := filepath.Join(ts.stackDir("nodejs"), "node_modules", ".bin", "next")
	if err := os.WriteFile(nextBin, []byte("#!/bin/sh\nif [ \"$1\" != build ]; then exit 41; fi\nmkdir -p .next\nprintf 'next build ran\\n' >.next/BUILD_ID\necho 'next build ran'\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	options := ts.verifyOptions("nextjs", []string{"/items/:id"})
	result, err := VerifyNodeJS(context.Background(), ts.stackDir("nodejs"), []toolchain.File{
		{Path: "package.json", Content: `{"name":"inventory","scripts":{"build":"next build","start":"next start"},"dependencies":{"next":"15.5.4"}}`},
		{Path: "src/app/[[...slug]]/page.tsx", Content: "export default function Page() { return <main><h1>Inventory</h1></main>; }\n"},
		{Path: "logo.png", Content: base64.StdEncoding.EncodeToString([]byte("png")), Encoding: "base64"},
	}, options)
	if err != nil {
		t.Fatalf("VerifyNodeJS: %v", err)
	}
	if !result.OK || result.Browser == nil || !result.Browser.OK {
		t.Fatalf("Next.js production verification failed: %+v", result)
	}
	if len(result.Steps) < 6 || result.Steps[4].Name != "Next.js Production Build" || !strings.Contains(result.Steps[4].Output, "next build ran") {
		t.Fatalf("expected a real Next.js production build step, got %+v", result.Steps)
	}
	if result.Steps[5].Name != "Playwright Browser Check" || !result.Steps[5].OK {
		t.Fatalf("expected Playwright to check the Next.js preview, got %+v", result.Steps[5])
	}
}
