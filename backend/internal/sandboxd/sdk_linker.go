package sandboxd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// RustLinkerInfo describes the vetted native linker environment required to link Rust binaries.
type RustLinkerInfo struct {
	LinkerPath   string
	BinDirs      []string
	IncludeDirs  []string
	LibDirs      []string
	ReadOnlyDirs []string
}

// Env returns bounded INCLUDE/LIB entries for the resolved MSVC/Windows SDK (empty on Unix).
func (i RustLinkerInfo) Env() []string {
	var env []string
	if len(i.IncludeDirs) > 0 {
		env = append(env, "INCLUDE="+strings.Join(i.IncludeDirs, ";"))
	}
	if len(i.LibDirs) > 0 {
		env = append(env, "LIB="+strings.Join(i.LibDirs, ";"))
	}
	return env
}

// ResolveRustLinkerEnvironment returns the vetted linker path, PATH bin dirs, INCLUDE/LIB
// environment, and read-only roots needed by sandboxed Rust workloads.
func ResolveRustLinkerEnvironment(goos, goarch string) (RustLinkerInfo, error) {
	return resolveRustLinkerInfo(goos, goarch)
}

// RustLinker returns the verified native linker path for the platform.
func RustLinker(goos, goarch string) (string, error) { return findRustLinker(goos, goarch) }

// findRustLinker locates the native linker required for the supported Rust target.
func findRustLinker(goos, goarch string) (string, error) {
	info, err := resolveRustLinkerInfo(goos, goarch)
	if err != nil {
		return "", err
	}
	return info.LinkerPath, nil
}

func resolveRustLinkerInfo(goos, goarch string) (RustLinkerInfo, error) {
	if goos != "windows" && goarch != "amd64" {
		return RustLinkerInfo{}, fmt.Errorf("%w: Rust SDK is only supported on AMD64", ErrMissingPrerequisite)
	}
	switch goos {
	case "linux":
		for _, name := range []string{"cc", "gcc", "clang"} {
			if p, err := exec.LookPath(name); err == nil {
				dir := filepath.Dir(p)
				return RustLinkerInfo{LinkerPath: p, BinDirs: []string{dir}, ReadOnlyDirs: []string{dir}}, nil
			}
		}
		return RustLinkerInfo{}, fmt.Errorf("%w: native C linker not found (install gcc or clang; required to link Rust binaries)", ErrMissingPrerequisite)
	case "darwin":
		for _, p := range []string{"/usr/bin/cc", "/usr/bin/clang", "/usr/bin/ld"} {
			if executableFile(p) {
				return RustLinkerInfo{LinkerPath: p, BinDirs: []string{filepath.Dir(p)}}, nil
			}
		}
		return RustLinkerInfo{}, fmt.Errorf("%w: macOS Command Line Tools linker not found; run `xcode-select --install` (required to link Rust binaries)", ErrMissingPrerequisite)
	case "windows":
		return resolveWindowsMSVCLinkerInfo()
	default:
		return RustLinkerInfo{}, fmt.Errorf("%w: Rust SDK linker detection unsupported on %s/%s", ErrToolchainUnsupportedPlatform, goos, goarch)
	}
}

// resolveWindowsMSVCLinkerInfo locates a genuine Visual Studio MSVC linker plus the matching
// Windows SDK include/lib roots using only standard installation layouts (never forwarding
// arbitrary host LIB/INCLUDE/PATH).
func resolveWindowsMSVCLinkerInfo() (RustLinkerInfo, error) {
	programFiles := strings.TrimSpace(os.Getenv("ProgramFiles"))
	if programFiles == "" {
		programFiles = `C:\Program Files`
	}
	programFilesX86 := strings.TrimSpace(os.Getenv("ProgramFiles(x86)"))
	if programFilesX86 == "" {
		programFilesX86 = `C:\Program Files (x86)`
	}
	vsRoots := []string{
		filepath.Join(programFiles, "Microsoft Visual Studio"),
		filepath.Join(programFilesX86, "Microsoft Visual Studio"),
	}
	type msvcInstall struct {
		root    string
		linker  string
		include string
		lib     string
		version string
		edition string
	}
	var installs []msvcInstall
	for _, root := range vsRoots {
		for _, edition := range []string{"2022", "2019"} {
			for _, product := range []string{"BuildTools", "Community", "Professional", "Enterprise", "Preview"} {
				base := filepath.Join(root, edition, product, "VC", "Tools", "MSVC")
				versions, err := os.ReadDir(base)
				if err != nil {
					continue
				}
				var names []string
				for _, v := range versions {
					if v.IsDir() {
						names = append(names, v.Name())
					}
				}
				sort.Sort(sort.Reverse(sort.StringSlice(names)))
				for _, v := range names {
					vcRoot := filepath.Join(base, v)
					linker := filepath.Join(vcRoot, "bin", "Hostx64", "x64", "link.exe")
					includeDir := filepath.Join(vcRoot, "include")
					libDir := filepath.Join(vcRoot, "lib", "x64")
					if executableFile(linker) && dirExists(includeDir) && dirExists(libDir) {
						installs = append(installs, msvcInstall{
							root: vcRoot, linker: linker, include: includeDir, lib: libDir,
							version: v, edition: edition + "/" + product,
						})
					}
				}
			}
		}
	}
	if len(installs) == 0 {
		return RustLinkerInfo{}, fmt.Errorf("%w: Visual Studio Build Tools MSVC linker (link.exe) with C++ include/lib not found; install the official Visual Studio Build Tools with the Desktop development with C++ workload, then retry", ErrMissingPrerequisite)
	}
	sdkInclude, sdkLib, sdkRoot, err := resolveWindowsSDKRoots(programFiles, programFilesX86)
	if err != nil {
		return RustLinkerInfo{}, err
	}
	msvc := installs[0]
	info := RustLinkerInfo{
		LinkerPath:  msvc.linker,
		BinDirs:     []string{filepath.Dir(msvc.linker)},
		IncludeDirs: []string{msvc.include, filepath.Join(sdkInclude, "ucrt"), filepath.Join(sdkInclude, "um"), filepath.Join(sdkInclude, "shared")},
		LibDirs:     []string{msvc.lib, filepath.Join(sdkLib, "ucrt", "x64"), filepath.Join(sdkLib, "um", "x64")},
		ReadOnlyDirs: []string{
			msvc.root,
			filepath.Join(sdkRoot, "Include"),
			filepath.Join(sdkRoot, "Lib"),
		},
	}
	for _, d := range info.BinDirs {
		info.ReadOnlyDirs = append(info.ReadOnlyDirs, d)
	}
	return info, nil
}

func resolveWindowsSDKRoots(programFiles, programFilesX86 string) (includeDir, libDir, sdkRoot string, err error) {
	kitsRoots := []string{
		filepath.Join(programFilesX86, "Windows Kits", "10"),
		filepath.Join(programFiles, "Windows Kits", "10"),
	}
	for _, root := range kitsRoots {
		incRoot := filepath.Join(root, "Include")
		libRoot := filepath.Join(root, "Lib")
		entries, rdErr := os.ReadDir(incRoot)
		if rdErr != nil {
			continue
		}
		var versions []string
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			ver := e.Name()
			if dirExists(filepath.Join(incRoot, ver, "ucrt")) &&
				dirExists(filepath.Join(incRoot, ver, "um")) &&
				dirExists(filepath.Join(incRoot, ver, "shared")) &&
				dirExists(filepath.Join(libRoot, ver, "ucrt", "x64")) &&
				dirExists(filepath.Join(libRoot, ver, "um", "x64")) {
				versions = append(versions, ver)
			}
		}
		if len(versions) == 0 {
			continue
		}
		sort.Sort(sort.Reverse(sort.StringSlice(versions)))
		ver := versions[0]
		return filepath.Join(incRoot, ver), filepath.Join(libRoot, ver), root, nil
	}
	return "", "", "", fmt.Errorf("%w: Windows 10/11 SDK (ucrt/um headers and x64 libs) not found under Windows Kits; install the official Windows SDK via Visual Studio Build Tools", ErrMissingPrerequisite)
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func (s *ToolchainStore) checkRustLinker(goos, goarch string) error {
	_, err := s.rustLinker(goos, goarch)
	return err
}

func (s *ToolchainStore) rustLinker(goos, goarch string) (RustLinkerInfo, error) {
	if s.rustLinkerInfoFunc != nil {
		return s.rustLinkerInfoFunc(goos, goarch)
	}
	if s.rustLinkerFunc != nil {
		p, err := s.rustLinkerFunc(goos, goarch)
		if err != nil {
			return RustLinkerInfo{}, err
		}
		dir := filepath.Dir(p)
		return RustLinkerInfo{LinkerPath: p, BinDirs: []string{dir}, ReadOnlyDirs: []string{dir}}, nil
	}
	return resolveRustLinkerInfo(goos, goarch)
}

func (s *ToolchainStore) rustLinkerPath(goos, goarch string) (string, error) {
	info, err := s.rustLinker(goos, goarch)
	if err != nil {
		return "", err
	}
	return info.LinkerPath, nil
}

func rustSDKEnvWithLinker(dir, home, tmp, cargoHome string, linker RustLinkerInfo) []string {
	ensurePlatformHomeDirs(home)
	pathDirs := []string{filepath.Join(dir, "bin")}
	pathDirs = append(pathDirs, linker.BinDirs...)
	if runtime.GOOS != "windows" {
		pathDirs = append(pathDirs, "/usr/bin", "/bin")
	}
	env := []string{"PATH=" + sandboxPathEnv(pathDirs...)}
	env = append(env, platformRuntimeEnv(home, tmp)...)
	env = append(env,
		"LANG=C.UTF-8",
		"NO_COLOR=1",
		"CARGO_HOME="+cargoHome,
		"RUSTUP_HOME="+filepath.Join(home, ".rustup-disabled"),
		"RUST_SRC_PATH="+filepath.Join(dir, "lib", "rustlib", "src", "rust", "library"),
		"CARGO_NET_OFFLINE=true",
	)
	env = append(env, linker.Env()...)
	return env
}
