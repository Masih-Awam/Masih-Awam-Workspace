package nexus

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateURL(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"https://nexus.example.com", "https://nexus.example.com"},
		{"  https://nexus.example.com/  ", "https://nexus.example.com"},
		{"http://localhost:8080/sub/", "http://localhost:8080/sub"},
	}
	for _, tc := range valid {
		got, err := ValidateURL(tc.in)
		if err != nil {
			t.Fatalf("ValidateURL(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ValidateURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalid := []struct {
		in      string
		wantSub string
	}{
		{"", "running Masih Awam Nexus"},
		{"nexus.example.com", "absolute http(s)"},
		{"ftp://nexus.example.com", "absolute http(s)"},
		{"https://user@nexus.example.com", "absolute http(s)"},
		{"https://nexus.example.com?foo=bar", "without query or fragment"},
		{"https://nexus.example.com#frag", "without query or fragment"},
		{"https://github.com/farismnrr/Masih-Awam-Nexus", "not a repository link"},
		{"https://gitlab.com/org/nexus", "not a repository link"},
		{"http://metadata.google.internal", "metadata endpoint"},
		{"http://169.254.169.254/latest", "link-local"},
	}
	for _, tc := range invalid {
		got, err := ValidateURL(tc.in)
		if err == nil {
			t.Fatalf("ValidateURL(%q) = %q, want error containing %q", tc.in, got, tc.wantSub)
		}
		if !strings.Contains(err.Error(), tc.wantSub) {
			t.Fatalf("ValidateURL(%q) error = %q, want substring %q", tc.in, err.Error(), tc.wantSub)
		}
	}
}

func TestSavedConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "nexus.json")

	// Missing file returns empty config without error.
	empty, err := LoadSavedConfig(path)
	if err != nil {
		t.Fatalf("LoadSavedConfig missing: %v", err)
	}
	if empty.URL != "" || empty.ClientID != "" {
		t.Fatalf("expected empty config, got %+v", empty)
	}

	want := SavedConfig{URL: "https://nexus.masihawam.com", ClientID: "workspace-prod"}
	if err := SaveConfig(path, want); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode = %o, want 0600", info.Mode().Perm())
	}

	got, err := LoadSavedConfig(path)
	if err != nil {
		t.Fatalf("LoadSavedConfig: %v", err)
	}
	if got != want {
		t.Fatalf("LoadSavedConfig = %+v, want %+v", got, want)
	}
}

func TestLoadSavedConfigRejectsCorruptOrUnsafeFile(t *testing.T) {
	dir := t.TempDir()
	badJSON := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badJSON, []byte(`{not-json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSavedConfig(badJSON); err == nil {
		t.Fatal("expected error for malformed json")
	}

	repoURL := filepath.Join(dir, "repo.json")
	if err := os.WriteFile(repoURL, []byte(`{"nexusUrl":"https://github.com/farismnrr/Masih-Awam-Nexus"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSavedConfig(repoURL); err == nil {
		t.Fatal("expected error for repository URL in saved config")
	}
}
