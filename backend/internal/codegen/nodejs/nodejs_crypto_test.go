package nodejs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

func TestGeneratedPasswordVerificationHasNoPlaceholderAndIncludesRegressionTests(t *testing.T) {
	files, err := Generate(ir.IRProject{
		ID:          "crypto-check",
		Name:        "Crypto Check",
		Slug:        "crypto-check",
		Kind:        "backend",
		StackID:     "nodejs",
		FrameworkID: "express",
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	exprTS := byPath["src/infra/expr.ts"]
	if exprTS == "" {
		t.Fatal("expected src/infra/expr.ts to be generated")
	}
	for _, forbidden := range []string{`inputText !== "Wrong"`, `inputText.length >= 8`} {
		if strings.Contains(exprTS, forbidden) {
			t.Fatalf("src/infra/expr.ts still contains placeholder verification %q", forbidden)
		}
	}
	if !strings.Contains(exprTS, "argon2Sync") {
		t.Fatal("expected src/infra/expr.ts to import and use argon2Sync")
	}

	infraTestTS := byPath["tests/infra/infra.test.ts"]
	if infraTestTS == "" {
		t.Fatal("expected tests/infra/infra.test.ts to be generated")
	}
	for _, want := range []string{`algorithm: "argon2id"`, `badScrypt`, `badArgon`, `$argon2i$`} {
		if !strings.Contains(infraTestTS, want) {
			t.Fatalf("expected tests/infra/infra.test.ts to contain %q", want)
		}
	}
}

func TestGeneratedCryptoRuntimePasswordVerification(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node binary not available")
	}

	goPassword := "CorrectHorseBatteryStaple!99"
	goHash, err := security.HashPassword(goPassword)
	if err != nil {
		t.Fatalf("security.HashPassword: %v", err)
	}

	tmpDir := t.TempDir()
	exprPath := filepath.Join(tmpDir, "expr.ts")
	if err := os.WriteFile(exprPath, []byte(emitNodeInfraExpr()), 0o600); err != nil {
		t.Fatalf("write expr.ts: %v", err)
	}

	runnerScript := `
import assert from "node:assert/strict";
import { pathToFileURL } from "node:url";

const exprUrl = pathToFileURL(process.argv[2]).href;
const goHash = process.argv[3];
const goPassword = process.argv[4];
const { executeCrypto } = await import(exprUrl);

// 1. Go-generated Argon2id PHC hash verification (positive + negative)
const goOk = executeCrypto({ operation: "verifyPassword", input: goPassword, hash: goHash });
assert.deepEqual(goOk, { valid: true, value: true });

for (const wrong of ["AnotherLongPassword123!", "Wrong", ""]) {
  const res = executeCrypto({ operation: "verifyPassword", input: wrong, hash: goHash });
  assert.deepEqual(res, { valid: false, value: false }, "expected wrong password to fail: " + wrong);
}

// 2. Node-generated Argon2id PHC hash verification
const nodePassword = "NodeGeneratedPass!42";
const nodeHashed = executeCrypto({ operation: "hashPassword", algorithm: "argon2id", input: nodePassword });
assert.equal(typeof nodeHashed.hash, "string");
assert.match(String(nodeHashed.hash), /^\$argon2id\$v=19\$m=65536,t=3,p=2\$/);
assert.deepEqual(
  executeCrypto({ operation: "verifyPassword", input: nodePassword, hash: nodeHashed.hash }),
  { valid: true, value: true },
);
assert.deepEqual(
  executeCrypto({ operation: "verifyPassword", input: "WrongLongPassword!42", hash: nodeHashed.hash }),
  { valid: false, value: false },
);

// 3. Scrypt hash verification (positive + negative + malformed)
const scryptPass = "ScryptPass!99";
const scryptHashed = executeCrypto({ operation: "hashPassword", input: scryptPass });
assert.deepEqual(
  executeCrypto({ operation: "verifyPassword", input: scryptPass, hash: scryptHashed.hash }),
  { valid: true, value: true },
);
assert.deepEqual(
  executeCrypto({ operation: "verifyPassword", input: "WrongScryptPass!99", hash: scryptHashed.hash }),
  { valid: false, value: false },
);
for (const badScrypt of ["", "nosalt", "salt:nothex", "salt:abcd", "a:b:c"]) {
  assert.deepEqual(
    executeCrypto({ operation: "verifyPassword", input: scryptPass, hash: badScrypt }),
    { valid: false, value: false },
    "expected malformed scrypt hash to fail: " + badScrypt,
  );
}

// 4. Malformed and unsupported Argon2id / $ hashes must fail closed without throwing
const badArgonHashes = [
  "$argon2i$v=19$m=65536,t=3,p=2$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
  "$argon2d$v=19$m=65536,t=3,p=2$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
  "$argon2id$v=16$m=65536,t=3,p=2$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
  "$argon2id$v=19$m=4294967295,t=3,p=2$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
  "$argon2id$v=19$m=8,t=3,p=2$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
  "$argon2id$v=19$m=65536,t=0,p=2$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
  "$argon2id$v=19$m=65536,t=999,p=2$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
  "$argon2id$v=19$m=65536,t=3,p=0$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
  "$argon2id$v=19$m=65536,t=3,p=256$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
  "$argon2id$v=19$m=65536,t=3,p=2$!!$!!",
  "$argon2id$v=19$m=65536,t=3,p=2$aIArD+rnBm0999tu+BkvCQ==$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w=",
  "$argon2id$v=19$m=65536,t=3,p=2$c2hvcnQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
  "$argon2id$v=19$m=65536,t=3,p=2$aIArD+rnBm0999tu+BkvCQ$",
  "$argon2id$v=19$m=65536,t=3,p=2",
  "$2b$10$abcdefghijklmnopqrstuv",
];
for (const badHash of badArgonHashes) {
  assert.deepEqual(
    executeCrypto({ operation: "verifyPassword", input: goPassword, hash: badHash }),
    { valid: false, value: false },
    "expected malformed/unsupported hash to fail closed: " + badHash,
  );
}

process.stdout.write(String(nodeHashed.hash));
`
	runnerPath := filepath.Join(tmpDir, "verify_crypto.mjs")
	if err := os.WriteFile(runnerPath, []byte(runnerScript), 0o600); err != nil {
		t.Fatalf("write verify_crypto.mjs: %v", err)
	}

	cmd := exec.Command(nodeBin, runnerPath, exprPath, goHash, goPassword)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node runtime crypto verification failed: %v\noutput:\n%s", err, string(out))
	}

	nodeHash := strings.TrimSpace(string(out))
	if !security.VerifyPassword(nodeHash, "NodeGeneratedPass!42") {
		t.Fatalf("expected Go security.VerifyPassword to accept Node-generated Argon2id hash %q", nodeHash)
	}
	if security.VerifyPassword(nodeHash, "WrongLongPassword!42") {
		t.Fatalf("expected Go security.VerifyPassword to reject wrong password for hash %q", nodeHash)
	}
}
