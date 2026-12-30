package sandboxd

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

// Reviewed exact targets and upstream pins for the single Workspace dependency catalog.
// Any update requires a reviewed manifest change with upstream release/security evidence.
const (
	rustAnalyzerReleaseTag  = "2026-12-21"
	rustAnalyzerVersion     = "0.3.3162"
	pinnedTSLSPVersion      = "4.3.3"
	pinnedTSVersion         = "5.8.3"
	pinnedGoplsVersion      = "v0.25.0"
	pinnedVideoVersion      = "4.0.551"
	pinnedPlaywrightVersion = "1.66.1"
	chromeHeadlessShellRev  = "158.0.8127.2"
	minGoplsGoVersion       = "1.27.0"
	maxLSPBinaryBytes       = 160 << 20
	maxLSPProbeOutputBytes  = 16 << 10
	maxVideoBrowserZipBytes = 400 << 20
	maxVideoExtractedBytes  = 700 << 20
)

type pinnedAsset struct {
	Platform   string
	Name       string
	URL        string
	SHA256     string
	Size       int64
	MD5        string
	Generation string
}

// nodeArchivePins maps "<goos>/<goarch>/<ext>" to the reviewed official archive digest.
// Digests are recorded from the official Node.js v26.15.1 SHASUMS256.txt during manifest review.
var nodeArchivePins = map[string]pinnedAsset{
	"linux/amd64/tar.xz":  {Platform: "linux/x64", Name: "node-v26.15.1-linux-x64.tar.xz", URL: "https://nodejs.org/dist/v26.15.1/node-v26.15.1-linux-x64.tar.xz", SHA256: "382e7f8a496c242fcfa2063d23d7904cb5b0629a6cb059e26548f047511e41ae"},
	"linux/arm64/tar.xz":  {Platform: "linux/arm64", Name: "node-v26.15.1-linux-arm64.tar.xz", URL: "https://nodejs.org/dist/v26.15.1/node-v26.15.1-linux-arm64.tar.xz", SHA256: "47740c479c839dec174bfffccda8207540211c4d33031759fa168472f2fa6420"},
	"darwin/amd64/tar.gz": {Platform: "darwin/x64", Name: "node-v26.15.1-darwin-x64.tar.gz", URL: "https://nodejs.org/dist/v26.15.1/node-v26.15.1-darwin-x64.tar.gz", SHA256: "e03baed9ebdf74d98987bff133984d3546458ace517fe6669c6e995ff0c61a32"},
	"darwin/arm64/tar.gz": {Platform: "darwin/arm64", Name: "node-v26.15.1-darwin-arm64.tar.gz", URL: "https://nodejs.org/dist/v26.15.1/node-v26.15.1-darwin-arm64.tar.gz", SHA256: "61736b6519adcc3142aba5a7cffe0763cd750f96b58a27ea4c95f109d9fe6515"},
	"windows/amd64/zip":   {Platform: "win-x64", Name: "node-v26.15.1-win-x64.zip", URL: "https://nodejs.org/dist/v26.15.1/node-v26.15.1-win-x64.zip", SHA256: "d2547f11d5f9b9d227c73ae32ce7c47ea9acfdf1fe77421268909c5e0c37de1e", Size: 41382715},
}

// rustAnalyzerAssets maps the reviewed upstream release asset name to its published SHA-256 digest
// (retrieved from the GitHub release tag API for 2026-12-21 / v0.3.3162).
var rustAnalyzerAssets = map[string]pinnedAsset{
	"rust-analyzer-x86_64-unknown-linux-gnu.gz":  {Platform: "linux/amd64", Name: "rust-analyzer-x86_64-unknown-linux-gnu.gz", URL: "https://github.com/rust-lang/rust-analyzer/releases/download/2026-12-21/rust-analyzer-x86_64-unknown-linux-gnu.gz", SHA256: "bd94a6cf8f3487179a19b5d3f398670ea21054b0e27c75ca69fae6f2dbd6c84c", Size: 15782390},
	"rust-analyzer-x86_64-apple-darwin.gz":       {Platform: "darwin/amd64", Name: "rust-analyzer-x86_64-apple-darwin.gz", URL: "https://github.com/rust-lang/rust-analyzer/releases/download/2026-12-21/rust-analyzer-x86_64-apple-darwin.gz", SHA256: "fab6a5fbfcfd6acfd5367de920f25b2cc48a2be6fb20eb3e6a15afdd1db04bd1", Size: 15263093},
	"rust-analyzer-aarch64-unknown-linux-gnu.gz": {Platform: "linux/arm64", Name: "rust-analyzer-aarch64-unknown-linux-gnu.gz", URL: "https://github.com/rust-lang/rust-analyzer/releases/download/2026-12-21/rust-analyzer-aarch64-unknown-linux-gnu.gz", SHA256: "4f541d0f7a0d2960bceb84429d4bf572ae50bc5aca9dc05034cb5529e3ab257d", Size: 15277638},
	"rust-analyzer-aarch64-apple-darwin.gz":      {Platform: "darwin/arm64", Name: "rust-analyzer-aarch64-apple-darwin.gz", URL: "https://github.com/rust-lang/rust-analyzer/releases/download/2026-12-21/rust-analyzer-aarch64-apple-darwin.gz", SHA256: "eb71f5344cb3ab3c91ebd392390388d829c82fe2629a421871cc7247534aad7d", Size: 14555362},
	"rust-analyzer-x86_64-pc-windows-msvc.zip": {
		Platform: "windows/amd64", Name: "rust-analyzer-x86_64-pc-windows-msvc.zip",
		URL:    "https://github.com/rust-lang/rust-analyzer/releases/download/2026-12-21/rust-analyzer-x86_64-pc-windows-msvc.zip",
		SHA256: "7017954a289487bf62a7d72a95f122ad70278a24bbbb8914b30492bb73ab7138",
		Size:   18325094,
	},
}

// chromeHeadlessShellPins covers the Remotion 4.0.551 tested Chrome Headless Shell revision
// (158.0.8127.2) on the AMD64 release targets. Digests were recorded from the reviewed official
// Chrome for Testing archive; size and SHA-256 are both verified before extraction.
var chromeHeadlessShellPins = map[string]pinnedAsset{
	"linux/amd64": {
		Platform: "linux64", Name: "chrome-headless-shell-linux64.zip",
		URL:        "https://storage.googleapis.com/chrome-for-testing-public/158.0.8127.2/linux64/chrome-headless-shell-linux64.zip",
		SHA256:     "240e3389b065d5b2f7fe3487d7940f5e2f0c52a257d7338cf89f80a6664d407d",
		Size:       131861562,
		MD5:        "geyQLFPMrq78CipDYmfxcQ==",
		Generation: "1793109695136853",
	},
	"darwin/amd64": {
		Platform: "mac-x64", Name: "chrome-headless-shell-mac-x64.zip",
		URL:        "https://storage.googleapis.com/chrome-for-testing-public/158.0.8127.2/mac-x64/chrome-headless-shell-mac-x64.zip",
		SHA256:     "fc75411f42e693cc8f380b840a3d29678c5dafd92a94945d0c6fb1a5d9697ec5",
		Size:       112123268,
		MD5:        "sh+FpHIPioKhIfocZB3zPw==",
		Generation: "1793117450280772",
	},
	"windows/amd64": {
		Platform: "win64", Name: "chrome-headless-shell-win64.zip",
		URL:        "https://storage.googleapis.com/chrome-for-testing-public/158.0.8127.2/win64/chrome-headless-shell-win64.zip",
		SHA256:     "66548abaeeb064c27879f7f67bc0ebdb8e72488626ceb15a390543dbfae1cb5e",
		Size:       128504099,
		MD5:        "PAylnzHPYM0VW3+X6dHbIQ==",
		Generation: "1793110000593572",
	},
}

func nodeArchivePin(goos, goarch, ext string) (pinnedAsset, error) {
	pin, ok := nodeArchivePins[goos+"/"+goarch+"/"+ext]
	if !ok || len(pin.SHA256) != 64 {
		return pinnedAsset{}, fmt.Errorf("%w: no reviewed Node.js archive pin for %s/%s (%s)", ErrTrustPinMissing, goos, goarch, ext)
	}
	if !validSHA256Hex(pin.SHA256) {
		return pinnedAsset{}, fmt.Errorf("%w: invalid Node.js archive pin for %s/%s", ErrInvalidChecksumManifest, goos, goarch)
	}
	return pin, nil
}

func rustAnalyzerAsset(goos, goarch string) (pinnedAsset, error) {
	switch goos + "/" + goarch {
	case "linux/amd64":
		return rustAnalyzerAssets["rust-analyzer-x86_64-unknown-linux-gnu.gz"], nil
	case "linux/arm64":
		return rustAnalyzerAssets["rust-analyzer-aarch64-unknown-linux-gnu.gz"], nil
	case "darwin/arm64":
		return rustAnalyzerAssets["rust-analyzer-aarch64-apple-darwin.gz"], nil
	case "darwin/amd64":
		return rustAnalyzerAssets["rust-analyzer-x86_64-apple-darwin.gz"], nil
	case "windows/amd64":
		return rustAnalyzerAssets["rust-analyzer-x86_64-pc-windows-msvc.zip"], nil
	default:
		return pinnedAsset{}, fmt.Errorf("%w: rust-analyzer standalone binary unsupported on %s/%s", ErrToolchainUnsupportedPlatform, goos, goarch)
	}
}

func chromeHeadlessShellPin(goos, goarch string) (pinnedAsset, error) {
	pin, ok := chromeHeadlessShellPins[goos+"/"+goarch]
	if !ok {
		return pinnedAsset{}, fmt.Errorf("%w: Chrome Headless Shell %s is not pinned for %s/%s", ErrTrustPinMissing, chromeHeadlessShellRev, goos, goarch)
	}
	if len(pin.SHA256) != 64 || !validSHA256Hex(pin.SHA256) {
		return pinnedAsset{}, fmt.Errorf("%w: invalid Chrome Headless Shell digest pin", ErrInvalidChecksumManifest)
	}
	return pin, nil
}

func validSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(strings.ToLower(s))
	return err == nil
}

func verifyFileSHA256(path, expectedHex string) error {
	if len(expectedHex) != 64 || !validSHA256Hex(expectedHex) {
		return fmt.Errorf("%w: missing or malformed SHA-256 trust pin", ErrInvalidChecksumManifest)
	}
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("%w: open archive: %w", ErrToolchainDownload, err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("%w: hash archive: %w", ErrToolchainDownload, err)
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, expectedHex) {
		return fmt.Errorf("%w: SHA-256 mismatch (got %s, want %s)", ErrToolchainChecksum, got, strings.ToLower(expectedHex))
	}
	return nil
}
