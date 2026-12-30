package sandboxd

import "fmt"

// Reviewed managed language SDK pins. Versions are chosen from upstream evidence:
//   - Go 1.27.5 is the latest stable patch release and satisfies gopls v0.25.0's
//     minimum Go 1.27.0 toolchain requirement (go.dev/dl JSON metadata).
//   - Rust 1.101.0 (dist date 2026-12-24) is the pinned stable toolchain paired with
//     the reviewed rust-analyzer 2026-12-21 / v0.3.3162 standalone release.
//
// Digests are recorded from the official go.dev/dl JSON metadata and
// static.rust-lang.org/dist/channel-rust-stable.toml manifest.
const (
	pinnedGoSDKVersion   = "1.27.5"
	pinnedGoSDKArchive   = "go1.27.5"
	pinnedRustSDKVersion = "1.101.0"
	rustSDKDistDate      = "2026-12-24"
	rustSDKBuildDate     = "2026-12-22"
)

type rustSDKAsset struct {
	Kind  string // rustc | cargo | rust-std | rust-src | rustfmt | clippy
	Asset pinnedAsset
}

var goSDKArchivePins = map[string]pinnedAsset{
	"linux/amd64/tar.gz": {
		Platform: "linux/amd64", Name: "go1.27.5.linux-amd64.tar.gz",
		URL:    "https://go.dev/dl/go1.27.5.linux-amd64.tar.gz",
		SHA256: "174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91",
		Size:   70771336,
	},
	"darwin/amd64/tar.gz": {
		Platform: "darwin/amd64", Name: "go1.27.5.darwin-amd64.tar.gz",
		URL:    "https://go.dev/dl/go1.27.5.darwin-amd64.tar.gz",
		SHA256: "830cfc7aa9cac957f03908131bee2a0e0e5d5b22f1596e2b5dcdd8740e1ee597",
		Size:   71849432,
	},
	"windows/amd64/zip": {
		Platform: "windows/amd64", Name: "go1.27.5.windows-amd64.zip",
		URL:    "https://go.dev/dl/go1.27.5.windows-amd64.zip",
		SHA256: "d32fac0b088b92c35df5c230fd5e8a71f3b68c5196c5c53dd349cbcb989e1847",
		Size:   79174232,
	},
}

func goSDKArchivePin(goos, goarch string) (pinnedAsset, error) {
	ext := "tar.gz"
	if goos == "windows" {
		ext = "zip"
	}
	pin, ok := goSDKArchivePins[goos+"/"+goarch+"/"+ext]
	if !ok || len(pin.SHA256) != 64 || !validSHA256Hex(pin.SHA256) {
		return pinnedAsset{}, fmt.Errorf("%w: no reviewed Go SDK archive pin for %s/%s", ErrTrustPinMissing, goos, goarch)
	}
	return pin, nil
}

var rustSDKTargets = map[string]string{
	"linux/amd64":   "x86_64-unknown-linux-gnu",
	"darwin/amd64":  "x86_64-apple-darwin",
	"windows/amd64": "x86_64-pc-windows-msvc",
}

// rustSDKComponentHashes maps "<target>/<component>" to the reviewed official compressed
// archive SHA-256 digest from static.rust-lang.org/dist/2026-12-24/channel-rust-stable.toml.
var rustSDKComponentHashes = map[string]string{
	"rustc/x86_64-unknown-linux-gnu":    "497c0839ffd7eefce34383e5f49b4eaed0d5b628f07dbf2d83949973210fae56",
	"rustc/x86_64-apple-darwin":         "8d91e7adbff6cbdbdbe5e6a6520f1b6ac6296ed39e4bcb3d3372d6058b5111e3",
	"rustc/x86_64-pc-windows-msvc":      "9531527060ef4ac0af7a7e72555f82b697be75ccb0930876adf3bdbfcd5745aa",
	"cargo/x86_64-unknown-linux-gnu":    "ce12b77796b5b23e6acde90bf349c5b60784eafedbcbfbcf49c45de8b8335cdc",
	"cargo/x86_64-apple-darwin":         "f53800a4532f73440b9371528cdc75131ba66f878b5e085f999d21bab70cb794",
	"cargo/x86_64-pc-windows-msvc":      "9d88f2520fb65d927d376d5511dade17e24135eabc4aa2beab2b663c7c33288e",
	"rust-std/x86_64-unknown-linux-gnu": "fe004d41e7f51c02ab140c5f1e0ce0fbed7a35d616a5161db7d412411ac8e639",
	"rust-std/x86_64-apple-darwin":      "bba247a662899582e62bef41e59aaa21d2d2bac51f23143add845464de280b6c",
	"rust-std/x86_64-pc-windows-msvc":   "97234df794d95805810132e678eedc5e4f27648ba0730f27a5da8c301171f2f0",
	"rustfmt/x86_64-unknown-linux-gnu":  "9f5b985781dcd828f56d578375a1fd236c29d2b409b1aea447ca553dd5f5b2cd",
	"rustfmt/x86_64-apple-darwin":       "c64d061650360b68f9f73da80880abc637af5a08ab2b239af0f9caf43dc69500",
	"rustfmt/x86_64-pc-windows-msvc":    "5fdc6f91fa5b5a113bc846bb42ee8be958dcfcc57bf14f8615560ba1c046e0d9",
	"clippy/x86_64-unknown-linux-gnu":   "d2f9ee7e0828027953da5bd933f8225b5c1e3c59947a176ed47fcd74b7ecdb96",
	"clippy/x86_64-apple-darwin":        "7031b73608a8860be5535b6253a7f63286195a72e6f7126e14b556f0b5028e64",
	"clippy/x86_64-pc-windows-msvc":     "a3be198becf0bd9823eaac61629ef57d257d8a809f47c31ab6b9f8e50418da39",
	"rust-src/universal":                "c9a17b99241893b2a64df1964c3fff8b833a99365c535844237fccb98c118088",
}

// rustSDKAssetsFor returns the reviewed component archives for a platform target.
func rustSDKAssetsFor(goos, goarch string) (string, []rustSDKAsset, error) {
	target, ok := rustSDKTargets[goos+"/"+goarch]
	if !ok {
		return "", nil, fmt.Errorf("%w: Rust SDK is only pinned for Linux, macOS, and Windows AMD64 (got %s/%s)", ErrToolchainUnsupportedPlatform, goos, goarch)
	}
	base := "https://static.rust-lang.org/dist/" + rustSDKDistDate + "/"
	comp := func(kind, filePrefix string, universal bool) (rustSDKAsset, error) {
		key := kind + "/" + target
		if universal {
			key = kind + "/universal"
		}
		sum := rustSDKComponentHashes[key]
		if len(sum) != 64 || !validSHA256Hex(sum) {
			return rustSDKAsset{}, fmt.Errorf("%w: reviewed Rust SDK %s digest missing for %s", ErrTrustPinMissing, kind, target)
		}
		name := filePrefix + "-" + pinnedRustSDKVersion + "-" + target + ".tar.gz"
		if universal {
			name = filePrefix + "-" + pinnedRustSDKVersion + ".tar.gz"
		}
		return rustSDKAsset{Kind: kind, Asset: pinnedAsset{
			Platform: goos + "/" + goarch + "/" + target,
			Name:     name,
			URL:      base + name,
			SHA256:   sum,
		}}, nil
	}
	var out []rustSDKAsset
	for _, spec := range []struct {
		kind, prefix string
		universal    bool
	}{
		{"rustc", "rustc", false},
		{"cargo", "cargo", false},
		{"rust-std", "rust-std", false},
		{"rust-src", "rust-src", true},
		{"rustfmt", "rustfmt", false},
		{"clippy", "clippy", false},
	} {
		asset, err := comp(spec.kind, spec.prefix, spec.universal)
		if err != nil {
			return "", nil, err
		}
		out = append(out, asset)
	}
	return target, out, nil
}
