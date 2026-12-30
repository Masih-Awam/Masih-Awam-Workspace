package sandboxd

import "fmt"

func platformSupportFor(stack, goos, goarch string) (bool, string) {
	if stack == "go-sdk" || stack == "rust-sdk" {
		switch goos {
		case "linux", "darwin", "windows":
			if goarch == "amd64" {
				return true, ""
			}
		}
		return false, fmt.Sprintf("Managed %s requires Linux, macOS, or Windows AMD64; current platform %s/%s is unsupported.", stack, goos, goarch)
	}
	switch goos {
	case "linux", "darwin":
		if goarch == "amd64" || goarch == "arm64" {
			return true, ""
		}
	case "windows":
		if goarch == "amd64" {
			return true, ""
		}
		return false, fmt.Sprintf("Managed toolchains on Windows require amd64; current platform %s/%s is unsupported.", goos, goarch)
	}
	return false, fmt.Sprintf("Managed toolchains require Linux or macOS (amd64/arm64) or Windows (amd64); current platform %s/%s is unsupported.", goos, goarch)
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
