import assert from "node:assert/strict";
import test from "node:test";
import { renderInfoPlist } from "../../scripts/desktop/darwin.mjs";
import { renderWindowsVersionInfo } from "../../scripts/desktop/windows.mjs";
import { packageDesktop } from "../../scripts/desktop/package.mjs";
import { expectedVersionOutput, parsePeSubsystem } from "../../scripts/release/desktop-smoke.mjs";

const REVISION = "d9055a1eed154eea467bc54da741a66e78b385ff";

test("macOS Info.plist and Windows version metadata carry canonical product, bundle id and exact revision", () => {
  const plist = renderInfoPlist({ version: "0.1.1", revision: REVISION });
  assert.match(plist, /<string>Masih Awam Workspace<\/string>/);
  assert.match(plist, /<string>com\.masihawam\.workspace<\/string>/);
  assert.match(plist, /<string>mawam-desktop<\/string>/);
  assert.match(plist, /<string>0\.1\.1<\/string>/);
  assert.match(plist, new RegExp(`<string>${REVISION}</string>`));
  assert.match(plist, /<key>NSAllowsLocalNetworking<\/key>/);

  const info = JSON.parse(renderWindowsVersionInfo({ version: "0.1.1" }));
  assert.equal(info.fixed.file_version, "0.1.1");
  assert.equal(info.info["0409"].ProductName, "Masih Awam Workspace");
  assert.equal(info.info["0409"].CompanyName, "Masih Awam");
  assert.equal(info.info["0000"], undefined);
});

test("desktop smoke helpers parse PE subsystem and version identity", () => {
  const buf = Buffer.alloc(256, 0);
  buf[0] = 0x4d;
  buf[1] = 0x5a;
  buf.writeUInt32LE(0x80, 0x3c);
  buf.write("PE\0\0", 0x80, "ascii");
  buf.writeUInt16LE(2, 0x80 + 24 + 68);
  assert.equal(parsePeSubsystem(buf), 2);
  buf.writeUInt16LE(3, 0x80 + 24 + 68);
  assert.equal(parsePeSubsystem(buf), 3);
  assert.equal(parsePeSubsystem(Buffer.from("not PE")), null);
  assert.equal(expectedVersionOutput("0.1.1", REVISION), `mawam 0.1.1 (commit ${REVISION})`);
});

test("desktop package entry point rejects unsupported platforms and missing inputs", async () => {
  await assert.rejects(
    () => packageDesktop({ platform: "solaris", version: "0.1.1", revision: REVISION, outDir: "/tmp/out" }),
    /unsupported desktop platform/,
  );
  await assert.rejects(() => packageDesktop({ platform: "linux" }), /--platform, --version, --revision and --out-dir/);
});
