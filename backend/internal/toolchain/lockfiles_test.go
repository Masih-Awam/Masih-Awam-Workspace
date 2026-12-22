package toolchain

import (
	"errors"
	"strings"
	"testing"
)

func TestEmbeddedLockfilesAllCombinationsMatchPackageJSON_MA12(t *testing.T) {
	combos := [][]string{
		nil,
		{ProfileBackend},
		{ProfileFrontend},
		{ProfileFullstack},
		{ProfileBackend, ProfileFrontend},
		{ProfileBackend, ProfileFullstack},
		{ProfileFrontend, ProfileFullstack},
		{ProfileBackend, ProfileFrontend, ProfileFullstack},
	}

	for _, profiles := range combos {
		key, err := LockfileKey(profiles)
		if err != nil {
			t.Fatalf("LockfileKey(%v): %v", profiles, err)
		}
		t.Run(key, func(t *testing.T) {
			lockBytes, err := LockfileForProfiles(profiles)
			if err != nil {
				t.Fatalf("LockfileForProfiles(%v): %v", profiles, err)
			}
			groups, err := PackagesForProfiles(profiles)
			if err != nil {
				t.Fatalf("PackagesForProfiles(%v): %v", profiles, err)
			}
			pkgJSON := "{\n  \"name\": \"masih-awam-toolchain-nodejs\",\n  \"private\": true,\n  \"dependencies\": {\n" +
				PackageJSONDeps(true, groups...) +
				"\n  }\n}\n"
			if err := VerifyLockfileMatchesPackageJSON([]byte(pkgJSON), lockBytes); err != nil {
				t.Fatalf("VerifyLockfileMatchesPackageJSON(%s) failed: %v", key, err)
			}
		})
	}
}

func TestVerifyLockfileMatchesPackageJSONRejectsMismatch_MA12(t *testing.T) {
	pkgJSON := `{"name":"masih-awam-toolchain-nodejs","private":true,"dependencies":{"typescript":"5.8.3"}}`

	// Version mismatch in root dependencies
	badVer := `{"name":"masih-awam-toolchain-nodejs","lockfileVersion":3,"packages":{"":{"dependencies":{"typescript":"5.7.0"}},"node_modules/typescript":{"version":"5.7.0","integrity":"sha512-abc"}}}`
	if err := VerifyLockfileMatchesPackageJSON([]byte(pkgJSON), []byte(badVer)); !errors.Is(err, ErrLockfileMismatch) {
		t.Fatalf("expected ErrLockfileMismatch on version mismatch, got %v", err)
	}

	// Missing integrity
	noIntegrity := `{"name":"masih-awam-toolchain-nodejs","lockfileVersion":3,"packages":{"":{"dependencies":{"typescript":"5.8.3"}},"node_modules/typescript":{"version":"5.8.3"}}}`
	if err := VerifyLockfileMatchesPackageJSON([]byte(pkgJSON), []byte(noIntegrity)); !errors.Is(err, ErrLockfileMismatch) {
		t.Fatalf("expected ErrLockfileMismatch on missing integrity, got %v", err)
	}

	// Unsupported lockfile version
	oldLock := `{"name":"masih-awam-toolchain-nodejs","lockfileVersion":2,"packages":{"":{"dependencies":{"typescript":"5.8.3"}}}}`
	if err := VerifyLockfileMatchesPackageJSON([]byte(pkgJSON), []byte(oldLock)); !errors.Is(err, ErrLockfileMismatch) {
		t.Fatalf("expected ErrLockfileMismatch on lockfileVersion 2, got %v", err)
	}
}

func TestMergeProfilesAndUnknownError_MA18(t *testing.T) {
	merged, err := MergeProfiles([]string{"backend"}, []string{"fullstack", "frontend", "backend"})
	if err != nil {
		t.Fatalf("MergeProfiles: %v", err)
	}
	want := "backend,frontend,fullstack"
	if got := strings.Join(merged, ","); got != want {
		t.Fatalf("MergeProfiles got %q, want %q", got, want)
	}

	if _, err := MergeProfiles([]string{"backend"}, []string{"invalid"}); !errors.Is(err, ErrUnknownProfile) {
		t.Fatalf("expected ErrUnknownProfile, got %v", err)
	}
}
