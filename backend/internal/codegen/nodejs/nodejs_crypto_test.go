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
const goOk = await executeCrypto({ operation: "verifyPassword", input: goPassword, hash: goHash });
assert.deepEqual(goOk, { valid: true, value: true });

for (const wrong of ["AnotherLongPassword123!", "Wrong", ""]) {
  const res = await executeCrypto({ operation: "verifyPassword", input: wrong, hash: goHash });
  assert.deepEqual(res, { valid: false, value: false }, "expected wrong password to fail: " + wrong);
}

// 2. Default hashPassword uses Argon2id (OWASP primary) and verifies correctly
const nodePassword = "NodeGeneratedPass!42";
const defaultHashed = await executeCrypto({ operation: "hashPassword", input: nodePassword });
assert.equal(typeof defaultHashed.hash, "string");
assert.match(String(defaultHashed.hash), /^\$argon2id\$v=19\$m=65536,t=3,p=2\$/);
assert.deepEqual(
  await executeCrypto({ operation: "verifyPassword", input: nodePassword, hash: defaultHashed.hash }),
  { valid: true, value: true },
);
assert.deepEqual(
  await executeCrypto({ operation: "verifyPassword", input: "WrongLongPassword!42", hash: defaultHashed.hash }),
  { valid: false, value: false },
);

const nodeHashed = await executeCrypto({ operation: "hashPassword", algorithm: "argon2id", input: nodePassword });
assert.match(String(nodeHashed.hash), /^\$argon2id\$v=19\$m=65536,t=3,p=2\$/);

// 3. Versioned OWASP scrypt (explicit algorithm: "scrypt") + legacy scrypt backward compatibility
const scryptPass = "ScryptPass!99";
const scryptHashed = await executeCrypto({ operation: "hashPassword", algorithm: "scrypt", input: scryptPass });
assert.match(String(scryptHashed.hash), /^\$scrypt\$ln=17,r=8,p=1\$/);
assert.deepEqual(
  await executeCrypto({ operation: "verifyPassword", input: scryptPass, hash: scryptHashed.hash }),
  { valid: true, value: true },
);
assert.deepEqual(
  await executeCrypto({ operation: "verifyPassword", input: "WrongScryptPass!99", hash: scryptHashed.hash }),
  { valid: false, value: false },
);
const { scryptSync } = await import("node:crypto");
const legacySalt = "00112233445566778899aabbccddeeff";
const legacyHash = legacySalt + ":" + scryptSync(scryptPass, legacySalt, 64).toString("hex");
assert.deepEqual(
  await executeCrypto({ operation: "verifyPassword", input: scryptPass, hash: legacyHash }),
  { valid: true, value: true },
);
assert.deepEqual(
  await executeCrypto({ operation: "verifyPassword", input: "WrongScryptPass!99", hash: legacyHash }),
  { valid: false, value: false },
);
await assert.rejects(() => executeCrypto({ operation: "hashPassword", algorithm: "md5", input: scryptPass }));
for (const badScrypt of [
  "",
  "nosalt",
  "salt:nothex",
  "salt:abcd",
  "a:b:c",
  "$scrypt$ln=10,r=8,p=1$aIArD+rnBm0999tu+BkvCQ$NXA1/GbxvsiOMRvfRcHXeu89eXV2fS4TCbnQHjCg06w",
  "$scrypt$ln=17,r=8,p=1$!!$!!",
]) {
  assert.deepEqual(
    await executeCrypto({ operation: "verifyPassword", input: scryptPass, hash: badScrypt }),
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
    await executeCrypto({ operation: "verifyPassword", input: goPassword, hash: badHash }),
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

func TestGeneratedJWTHardeningAndRegressionTests(t *testing.T) {
	files, err := Generate(ir.IRProject{
		ID:          "jwt-check",
		Name:        "JWT Check",
		Slug:        "jwt-check",
		Kind:        "backend",
		StackID:     "nodejs",
		FrameworkID: "express",
		Environments: []ir.IREnvVar{
			{ID: "ev-jwt", Name: "JWT_SECRET", DataType: "Text", Value: "test-secret"},
			{ID: "ev-public", Name: "PUBLIC_HINT", DataType: "Text", Value: "public-val", Visibility: ir.EnvVisibilityPublic},
		},
		ServerActions: []ir.IRFlow{
			{
				ID:   "sa-jwt",
				Name: "IssueAndCheckToken",
				Nodes: []ir.IRNode{
					{ID: "start", Type: "start"},
					{
						ID:   "sign",
						Type: "crypto",
						Name: "Signed",
						Props: map[string]string{
							"operation":   "signJwt",
							"algorithm":   "HS256",
							"input":       "\"u1\"",
							"secretEnvId": "ev-jwt",
							"expiresIn":   "120",
						},
					},
					{
						ID:   "verify",
						Type: "crypto",
						Name: "Verified",
						Props: map[string]string{
							"operation":      "verifyJwt",
							"algorithm":      "HS256",
							"input":          "Signed.token",
							"secretEnvId":    "ev-jwt",
							"requiredClaims": "role, tenantId",
						},
					},
					{
						ID:   "signPublic",
						Type: "crypto",
						Name: "SignedPublic",
						Props: map[string]string{
							"operation":   "signJwt",
							"algorithm":   "HS256",
							"input":       "\"u1\"",
							"secretEnvId": "ev-public",
							"expiresIn":   "120",
						},
					},
					{ID: "end", Type: "end"},
				},
				Edges: []ir.IREdge{
					{From: "start", To: "sign"},
					{From: "sign", To: "verify"},
					{From: "verify", To: "signPublic"},
					{From: "signPublic", To: "end"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	exprTS := byPath["src/infra/expr.ts"]
	if strings.Contains(exprTS, "dev-secret") {
		t.Fatal("src/infra/expr.ts must not contain hardcoded dev-secret fallback")
	}
	for _, want := range []string{`"jose"`, "SignJWT", "jwtVerify", "algorithms", "requiredClaims", "protectedHeader.typ"} {
		if !strings.Contains(exprTS, want) {
			t.Fatalf("expected src/infra/expr.ts to contain %q", want)
		}
	}

	if !strings.Contains(byPath["package.json"], `"jose"`) {
		t.Fatalf("expected package.json to declare jose dependency, got:\n%s", byPath["package.json"])
	}

	var actionTS string
	for path, content := range byPath {
		if strings.HasSuffix(path, "issue-and-check-token.action.ts") {
			actionTS = content
			break
		}
	}
	if actionTS == "" {
		t.Fatal("expected compiled server action file to be generated")
	}
	if strings.Contains(actionTS, "dev-secret") {
		t.Fatalf("compiled flow must not contain dev-secret fallback:\n%s", actionTS)
	}
	if !strings.Contains(actionTS, "await executeCrypto(") {
		t.Fatalf("expected compiled flow to await executeCrypto, got:\n%s", actionTS)
	}
	if !strings.Contains(actionTS, "secret: ENV.JWT_SECRET") {
		t.Fatalf("expected compiled flow to pass ENV.JWT_SECRET for secret env, got:\n%s", actionTS)
	}
	if strings.Contains(actionTS, "ENV.PUBLIC_HINT") {
		t.Fatalf("compiled flow must not use public env var as crypto secret:\n%s", actionTS)
	}
	if !strings.Contains(actionTS, "secret: undefined") {
		t.Fatalf("expected compiled flow to fail closed (secret: undefined) when secretEnvId is public:\n%s", actionTS)
	}
	if !strings.Contains(actionTS, `requiredClaims: ["role","tenantId"]`) {
		t.Fatalf("expected compiled flow to forward requiredClaims from crypto node:\n%s", actionTS)
	}

	for _, envFile := range []string{".env", ".env.example"} {
		content := byPath[envFile]
		if !strings.Contains(content, "JWT_SECRET=\n") || strings.Contains(content, "JWT_SECRET=test-secret") {
			t.Fatalf("expected %s to mask JWT_SECRET, got:\n%s", envFile, content)
		}
	}
	var envTS string
	for path, content := range byPath {
		if strings.HasSuffix(path, "/env.ts") {
			envTS = content
			break
		}
	}
	if !strings.Contains(envTS, `process.env.JWT_SECRET ?? ""`) || strings.Contains(envTS, "test-secret") {
		t.Fatalf("expected generated env.ts to omit fallback literal for JWT_SECRET, got:\n%s", envTS)
	}

	infraTestTS := byPath["tests/infra/infra.test.ts"]
	for _, want := range []string{"signJwt", "verifyJwt", "requiredClaims", `algorithm: "none"`, `typ: "at+jwt"`, "too-short-secret"} {
		if !strings.Contains(infraTestTS, want) {
			t.Fatalf("expected tests/infra/infra.test.ts to contain %q", want)
		}
	}
}

func TestGeneratedCryptoRuntimeJWTVerification(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node binary not available")
	}
	npmBin, err := exec.LookPath("npm")
	if err != nil {
		t.Skip("npm binary not available")
	}

	tmpDir := t.TempDir()
	pkgJSON := `{"name":"jwt-runtime-check","private":true,"type":"module","dependencies":{"jose":"latest"}}`
	if err := os.WriteFile(filepath.Join(tmpDir, "package.json"), []byte(pkgJSON), 0o600); err != nil {
		t.Fatalf("write package.json: %v", err)
	}
	exprPath := filepath.Join(tmpDir, "expr.ts")
	if err := os.WriteFile(exprPath, []byte(emitNodeInfraExpr()), 0o600); err != nil {
		t.Fatalf("write expr.ts: %v", err)
	}

	installCmd := exec.Command(npmBin, "install", "--no-audit", "--no-fund", "--silent")
	installCmd.Dir = tmpDir
	if out, err := installCmd.CombinedOutput(); err != nil {
		t.Skipf("npm install jose unavailable in this environment: %v\noutput:\n%s", err, string(out))
	}

	runnerScript := `
import assert from "node:assert/strict";
import { pathToFileURL } from "node:url";
import { SignJWT } from "jose";

const exprUrl = pathToFileURL(process.argv[2]).href;
const { executeCrypto } = await import(exprUrl);

const secret = "runtime-jwt-signing-secret-at-least-32-bytes";
const secret512 = "runtime-jwt-signing-secret-hs512-at-least-64-bytes-long-0123456789";
const key = new TextEncoder().encode(secret);

// 1. Missing/blank/short secrets must fail closed on both signJwt and verifyJwt
for (const badSecret of [undefined, "", "   "]) {
  await assert.rejects(
    () => executeCrypto({ operation: "signJwt", input: { sub: "u1" }, secret: badSecret, expiresIn: 60 }),
    /secret is required/i,
  );
  assert.deepEqual(
    await executeCrypto({ operation: "verifyJwt", input: "a.b.c", secret: badSecret }),
    { valid: false, payload: null },
  );
}
for (const [alg, minBytes] of [["HS256", 32], ["HS384", 48], ["HS512", 64]]) {
  const shortSecret = "x".repeat(minBytes - 1);
  await assert.rejects(
    () => executeCrypto({ operation: "signJwt", algorithm: alg, input: { sub: "u1" }, secret: shortSecret, expiresIn: 60 }),
    new RegExp("at least " + minBytes + " bytes", "i"),
  );
  assert.deepEqual(
    await executeCrypto({ operation: "verifyJwt", algorithm: alg, input: "a.b.c", secret: shortSecret }),
    { valid: false, payload: null },
  );
}

// 2. Positive HS256 & HS512 sign + verify with issuer, audience, subject, typ, and requiredClaims
const signed256 = await executeCrypto({
  operation: "signJwt",
  algorithm: "HS256",
  input: { role: "admin" },
  secret,
  expiresIn: 120,
  typ: "at+jwt",
  issuer: "urn:masihawam:auth",
  audience: "urn:masihawam:api",
  subject: "user-123",
});
assert.equal(typeof signed256.token, "string");

const verified256 = await executeCrypto({
  operation: "verifyJwt",
  algorithm: "HS256",
  input: signed256.token,
  secret,
  typ: "at+jwt",
  issuer: "urn:masihawam:auth",
  audience: "urn:masihawam:api",
  subject: "user-123",
  requiredClaims: ["role"],
});
assert.equal(verified256.valid, true);
assert.equal(verified256.payload.sub, "user-123");
assert.equal(verified256.payload.role, "admin");

const signed512 = await executeCrypto({
  operation: "signJwt",
  algorithm: "HS512",
  input: { sub: "u512" },
  secret: secret512,
  expiresIn: 60,
});
const verified512 = await executeCrypto({
  operation: "verifyJwt",
  algorithms: ["HS512"],
  input: signed512.token,
  secret: secret512,
});
assert.equal(verified512.valid, true);
assert.equal(verified512.payload.sub, "u512");

// 3. Wrong secret & tampered signature rejected
assert.deepEqual(
  await executeCrypto({
    operation: "verifyJwt",
    input: signed256.token,
    secret: "different-secret-value-at-least-32-bytes-long",
    typ: "at+jwt",
  }),
  { valid: false, payload: null },
);
const parts = String(signed256.token).split(".");
const origSigBytes = Buffer.from(parts[2], "base64url");
const tamperedSigBytes = Buffer.from(origSigBytes);
tamperedSigBytes[0] ^= 0xff;
assert.notDeepEqual(tamperedSigBytes, origSigBytes);
const tamperedSig = tamperedSigBytes.toString("base64url");
assert.deepEqual(
  await executeCrypto({
    operation: "verifyJwt",
    input: parts[0] + "." + parts[1] + "." + tamperedSig,
    secret,
    typ: "at+jwt",
  }),
  { valid: false, payload: null },
);

// 4. Unsupported algorithms and algorithm mismatch rejected
for (const badAlg of ["none", "NONE", "RS256", "HS128"]) {
  await assert.rejects(
    () => executeCrypto({ operation: "signJwt", algorithm: badAlg, input: { sub: "u1" }, secret, expiresIn: 60 }),
    /Unsupported JWT signing algorithm/i,
  );
  assert.deepEqual(
    await executeCrypto({ operation: "verifyJwt", algorithm: badAlg, input: signed256.token, secret, typ: "at+jwt" }),
    { valid: false, payload: null },
  );
}
assert.deepEqual(
  await executeCrypto({ operation: "verifyJwt", algorithm: "HS256", input: signed512.token, secret }),
  { valid: false, payload: null },
);
// RFC 8725 §3.1: single symmetric key must be pinned to exactly one algorithm.
assert.deepEqual(
  await executeCrypto({ operation: "verifyJwt", algorithms: ["HS256", "HS384"], input: signed256.token, secret: secret512 }),
  { valid: false, payload: null },
);
assert.deepEqual(
  await executeCrypto({ operation: "verifyJwt", algorithm: "HS256", algorithms: ["HS384"], input: signed256.token, secret: secret512 }),
  { valid: false, payload: null },
);
assert.deepEqual(
  await executeCrypto({ operation: "verifyJwt", algorithms: [], input: signed256.token, secret }),
  { valid: false, payload: null },
);

const algNoneHeader = Buffer.from(JSON.stringify({ alg: "none", typ: "JWT" })).toString("base64url");
const algNonePayload = Buffer.from(JSON.stringify({ sub: "u1", iat: Math.floor(Date.now() / 1000), exp: Math.floor(Date.now() / 1000) + 60 })).toString("base64url");
assert.deepEqual(
  await executeCrypto({ operation: "verifyJwt", input: algNoneHeader + "." + algNonePayload + ".", secret }),
  { valid: false, payload: null },
);

// 5. Expired, future nbf, missing exp/iat, wrong typ/iss/aud/requiredClaims rejected
const now = Math.floor(Date.now() / 1000);
const expiredJwt = await new SignJWT({ sub: "u1" }).setProtectedHeader({ alg: "HS256", typ: "JWT" }).setIssuedAt(now - 120).setExpirationTime(now - 60).sign(key);
const futureNbfJwt = await new SignJWT({ sub: "u1" }).setProtectedHeader({ alg: "HS256", typ: "JWT" }).setIssuedAt(now).setNotBefore(now + 300).setExpirationTime(now + 600).sign(key);
const noExpJwt = await new SignJWT({ sub: "u1" }).setProtectedHeader({ alg: "HS256", typ: "JWT" }).setIssuedAt(now).sign(key);
const noIatJwt = await new SignJWT({ sub: "u1" }).setProtectedHeader({ alg: "HS256", typ: "JWT" }).setExpirationTime(now + 60).sign(key);

for (const badPolicyJwt of [expiredJwt, futureNbfJwt, noExpJwt, noIatJwt]) {
  assert.deepEqual(
    await executeCrypto({ operation: "verifyJwt", input: badPolicyJwt, secret }),
    { valid: false, payload: null },
  );
}

assert.deepEqual(
  await executeCrypto({ operation: "verifyJwt", input: signed256.token, secret, typ: "JWT" }),
  { valid: false, payload: null },
);
assert.deepEqual(
  await executeCrypto({ operation: "verifyJwt", input: signed256.token, secret, typ: "at+jwt", issuer: "urn:wrong" }),
  { valid: false, payload: null },
);
assert.deepEqual(
  await executeCrypto({ operation: "verifyJwt", input: signed256.token, secret, typ: "at+jwt", audience: "urn:wrong" }),
  { valid: false, payload: null },
);
assert.deepEqual(
  await executeCrypto({ operation: "verifyJwt", input: signed256.token, secret, typ: "at+jwt", requiredClaims: ["nonexistent"] }),
  { valid: false, payload: null },
);

// 6. Malformed tokens must fail closed without throwing
for (const malformed of ["", "abc", "a.b", "a.b.c.d", "!!!.!!!.!!!", null, 12345]) {
  assert.deepEqual(
    await executeCrypto({ operation: "verifyJwt", input: malformed, secret }),
    { valid: false, payload: null },
  );
}
`
	runnerPath := filepath.Join(tmpDir, "verify_jwt.mjs")
	if err := os.WriteFile(runnerPath, []byte(runnerScript), 0o600); err != nil {
		t.Fatalf("write verify_jwt.mjs: %v", err)
	}

	cmd := exec.Command(nodeBin, runnerPath, exprPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("node runtime JWT verification failed: %v\noutput:\n%s", err, string(out))
	}
}
