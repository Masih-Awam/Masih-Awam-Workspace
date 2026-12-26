package github

import (
	"strings"
	"testing"
)

func TestScanContentFindingsPositiveAndFalsePositive(t *testing.T) {
	// False positive: minified JS containing coincidental "AKIA" without 16-char alphanumeric suffix.
	minified := []byte(`!function(){var a="AKIA_NOT_A_KEY",b="ghp_short",c="AKIA123";console.log(a,b,c)}();`)
	if findings := ScanContentFindings("dist/bundle.min.js", minified, "outgoing"); len(findings) != 0 {
		t.Fatalf("expected zero findings on coincidental AKIA/short token, got %+v", findings)
	}

	// Positive AWS Access Key ID + GitHub PAT + PEM private key: must detect, classify as block, and redact.
	rawAWS := "AKIA" + "IOSFODNN7EXAMPLE"
	rawGH := "ghp_" + "1234567890abcdef1234567890abcdef1234"
	payload := []byte("line1=ok\naws=" + rawAWS + "\ngh=" + rawGH + "\n-----BEGIN OPENSSH PRIVATE KEY-----\n")
	findings := ScanContentFindings("config.txt", payload, "outgoing")
	if len(findings) != 3 {
		t.Fatalf("expected 3 findings, got %d: %+v", len(findings), findings)
	}
	for _, f := range findings {
		if f.Severity != "block" || f.Category != "secret" || f.Scope != "outgoing" {
			t.Fatalf("unexpected finding metadata: %+v", f)
		}
		if f.Line <= 1 {
			t.Fatalf("expected accurate line > 1, got %+v", f)
		}
		if strings.Contains(f.RedactedSnippet, rawAWS) || strings.Contains(f.RedactedSnippet, rawGH) {
			t.Fatalf("redacted snippet leaked raw secret: %q", f.RedactedSnippet)
		}
	}

	// .secret filename is a reviewable portability warning, not a high-confidence secret block.
	secFile := ScanContentFindings("notes.secret", []byte("plain notes"), "outgoing")
	if len(secFile) != 1 || secFile[0].Severity != "warn" {
		t.Fatalf("expected warn severity for .secret file, got %+v", secFile)
	}
}
