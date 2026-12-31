package execbroker

import "testing"

func TestCargoLockRejectsQuotedSourceAndMalformedTOML(t *testing.T) {
	for _, src := range []string{
		"[[package]]\nname = \"x\"\n\"source\" = \"registry+https://github.com/rust-lang/crates.io-index\"\n",
		"[[package]]\nname = \"x\"\n'source' = \"git+https://evil.example/repo\"\n",
		"package = [{ name = \"x\", source = \"registry+https://github.com/rust-lang/crates.io-index\" }]\n",
		"[[package]]\nname = \"x\"\nsource = \"sparse+https://index.crates.io/\"\n",
	} {
		if got := validateCargoLockSemantic(src); got == "" {
			t.Fatalf("expected external source to be denied for:\n%s", src)
		}
	}
	if got := validateCargoLockSemantic("[[package]]\nname = \"local\"\nversion = \"0.1.0\"\n"); got != "" {
		t.Fatalf("expected local-only lock to pass, got %q", got)
	}
	if got := validateCargoLockSemantic("[[package]\nname = \"broken\""); got == "" {
		t.Fatal("expected malformed TOML lock to fail closed")
	}
}
