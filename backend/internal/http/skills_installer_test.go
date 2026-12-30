package httpapi_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

func TestSkillsSafeInstallerEndpointAndManifest(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	listResp := e.apiCall("GET", "/api/v1/skills", "", nil)
	if listResp.StatusCode != 200 {
		t.Fatalf("manifest status %d", listResp.StatusCode)
	}
	var manifest struct {
		InstallerURL    string `json:"installerUrl"`
		InstallerSHA256 string `json:"installerSha256"`
		InstallerReq    string `json:"installerRequires"`
	}
	if err := json.Unmarshal([]byte(readBody(listResp)), &manifest); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(manifest.InstallerURL, "/api/v1/skills/installer.mjs") || len(manifest.InstallerSHA256) != 64 || !strings.Contains(manifest.InstallerReq, "Node.js") {
		t.Fatalf("manifest missing installer metadata: %+v", manifest)
	}
	scriptResp := e.apiCall("GET", "/api/v1/skills/installer.mjs", "", nil)
	raw, err := io.ReadAll(scriptResp.Body)
	_ = scriptResp.Body.Close()
	if err != nil || scriptResp.StatusCode != 200 {
		t.Fatalf("installer endpoint failed: status=%d err=%v", scriptResp.StatusCode, err)
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != manifest.InstallerSHA256 || scriptResp.Header.Get("X-Installer-SHA256") != manifest.InstallerSHA256 {
		t.Fatalf("installer digest mismatch")
	}
	text := string(raw)
	for _, want := range []string{"mawam-skills-manifest", "bundleDigest", "X-Bundle-SHA256", "case-fold", "symlink", "rollback"} {
		if !strings.Contains(text, want) {
			t.Fatalf("installer script missing expected safety behavior %q", want)
		}
	}
	if strings.Contains(text, "<generate-token-in-workspace-settings>") || strings.Contains(text, "tar -xzf") {
		t.Fatalf("installer script embeds unsafe/raw extraction or placeholder secret")
	}
}
