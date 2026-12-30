package sandboxd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func createFakeWindowsMSVC(t *testing.T) (programFiles, programFilesX86 string) {
	t.Helper()
	programFiles = t.TempDir()
	programFilesX86 = t.TempDir()
	vc := filepath.Join(programFiles, "Microsoft Visual Studio", "2022", "BuildTools", "VC", "Tools", "MSVC", "14.40.33807")
	for _, dir := range []string{
		filepath.Join(vc, "bin", "Hostx64", "x64"),
		filepath.Join(vc, "include"),
		filepath.Join(vc, "lib", "x64"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(vc, "bin", "Hostx64", "x64", "link.exe"), []byte("fake-linker"), 0o755); err != nil {
		t.Fatal(err)
	}
	sdkVer := "10.0.22621.0"
	kits := filepath.Join(programFilesX86, "Windows Kits", "10")
	for _, dir := range []string{
		filepath.Join(kits, "Include", sdkVer, "ucrt"),
		filepath.Join(kits, "Include", sdkVer, "um"),
		filepath.Join(kits, "Include", sdkVer, "shared"),
		filepath.Join(kits, "Lib", sdkVer, "ucrt", "x64"),
		filepath.Join(kits, "Lib", sdkVer, "um", "x64"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return programFiles, programFilesX86
}

func TestResolveWindowsRustLinkerEnvironment(t *testing.T) {
	pf, pf86 := createFakeWindowsMSVC(t)
	t.Setenv("ProgramFiles", pf)
	t.Setenv("ProgramFiles(x86)", pf86)
	// Arbitrary host LIB/INCLUDE/PATH values must not be forwarded or consulted.
	t.Setenv("LIB", "C:\\untrusted\\lib")
	t.Setenv("INCLUDE", "C:\\untrusted\\include")
	t.Setenv("PATH", "/untrusted/bin")
	info, err := resolveRustLinkerInfo("windows", "amd64")
	if err != nil {
		t.Fatalf("resolveWindowsRustLinkerEnvironment: %v", err)
	}
	if !strings.HasSuffix(info.LinkerPath, filepath.Join("Hostx64", "x64", "link.exe")) {
		t.Fatalf("unexpected linker path: %s", info.LinkerPath)
	}
	if len(info.IncludeDirs) != 4 || len(info.LibDirs) != 3 {
		t.Fatalf("unexpected include/lib dirs: include=%v lib=%v", info.IncludeDirs, info.LibDirs)
	}
	env := strings.Join(info.Env(), "\n")
	if !strings.Contains(env, "INCLUDE="+strings.Join(info.IncludeDirs, ";")) || !strings.Contains(env, "LIB="+strings.Join(info.LibDirs, ";")) {
		t.Fatalf("missing bounded INCLUDE/LIB env: %s", env)
	}
	if strings.Contains(env, "untrusted") {
		t.Fatalf("forwarded untrusted host env: %s", env)
	}
	foundSdkInc := false
	for _, d := range info.IncludeDirs {
		if strings.Contains(d, "Windows Kits") && strings.HasSuffix(d, "ucrt") {
			foundSdkInc = true
		}
	}
	if !foundSdkInc {
		t.Fatalf("Windows SDK ucrt include missing: %v", info.IncludeDirs)
	}
	if len(info.ReadOnlyDirs) == 0 {
		t.Fatal("missing bounded read roots for sandbox mounts")
	}
	// Missing Windows SDK must fail with actionable prerequisite, not a false ready.
	if err := os.RemoveAll(filepath.Join(pf86, "Windows Kits")); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveRustLinkerInfo("windows", "amd64"); !errors.Is(err, ErrMissingPrerequisite) || !strings.Contains(strings.ToLower(err.Error()), "windows") || !strings.Contains(strings.ToLower(err.Error()), "sdk") {
		t.Fatalf("expected actionable Windows SDK prerequisite error, got %v", err)
	}
}

func TestResolveWindowsRustLinkerMissingBuildTools(t *testing.T) {
	t.Setenv("ProgramFiles", t.TempDir())
	t.Setenv("ProgramFiles(x86)", t.TempDir())
	_, err := resolveRustLinkerInfo("windows", "amd64")
	if !errors.Is(err, ErrMissingPrerequisite) || !strings.Contains(strings.ToLower(err.Error()), "visual studio build tools") {
		t.Fatalf("expected actionable Visual Studio Build Tools prerequisite error, got %v", err)
	}
}
