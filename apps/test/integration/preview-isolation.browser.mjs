import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import crypto from "node:crypto";
import fs from "node:fs";
import http from "node:http";
import net from "node:net";
import { createRequire } from "node:module";
import os from "node:os";
import path from "node:path";

async function loadPlaywright() {
  try {
    return await import("playwright");
  } catch {
    const require = createRequire(import.meta.url);
    const candidates = [
      process.env.PLAYWRIGHT_MODULE,
      path.resolve(path.dirname(process.execPath), "../lib/node_modules/playwright"),
    ].filter(Boolean);
    for (const candidate of candidates) {
      try {
        return require(candidate);
      } catch {
        // Try next candidate.
      }
    }
    throw new Error("Playwright not found. Install playwright locally or set PLAYWRIGHT_MODULE.");
  }
}

const { chromium } = await loadPlaywright();

const REPO_ROOT = path.resolve(import.meta.dirname, "../../..");
const BACKEND_DIR = path.join(REPO_ROOT, "backend");

function getFreePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.unref();
    srv.on("error", reject);
    srv.listen(0, "127.0.0.1", () => {
      const addr = srv.address();
      const port = typeof addr === "object" && addr ? addr.port : 0;
      srv.close(() => resolve(port));
    });
  });
}

async function waitForHealth(baseUrl, timeoutMs = 30000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const res = await fetch(`${baseUrl}/healthz`);
      if (res.ok) return;
    } catch {
      // Server still starting.
    }
    await new Promise((r) => setTimeout(r, 200));
  }
  throw new Error(`Timed out waiting for ${baseUrl}/healthz`);
}

function createHostAssets(webDir) {
  fs.mkdirSync(webDir, { recursive: true });
  fs.writeFileSync(
    path.join(webDir, "index.html"),
    `<!doctype html>
<html lang="en">
  <head><meta charset="UTF-8" /><title>Preview Isolation Host</title></head>
  <body>
    <h1 id="workspace-secret-heading">Workspace Authenticated DOM</h1>
    <iframe id="preview" src="/api/v1/runtime/_preview-shell" sandbox="allow-scripts" style="width:640px;height:480px;border:0;"></iframe>
    <script src="/host.js"></script>
  </body>
</html>`,
  );
  fs.writeFileSync(
    path.join(webDir, "host.js"),
    `window.__previewMessages = [];
window.__shellReady = false;
window.addEventListener("message", function (event) {
  var frame = document.getElementById("preview");
  if (event.origin !== "null" || !frame || event.source !== frame.contentWindow) return;
  window.__previewMessages.push(event.data);
  if (event.data && event.data.type === "preview-shell-ready") {
    window.__shellReady = true;
  }
});
window.__sendToPreview = function (msg) {
  var frame = document.getElementById("preview");
  if (frame && frame.contentWindow) {
    frame.contentWindow.postMessage(msg, "*");
  }
};`,
  );
}

async function main() {
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "mawam-preview-e2e-"));
  const webDir = path.join(tmpDir, "web");
  const projectsDir = path.join(tmpDir, "projects");
  const dbPath = path.join(tmpDir, "test.db");
  createHostAssets(webDir);

  const port = await getFreePort();
  const baseUrl = `http://127.0.0.1:${port}`;
  const adminPassword = crypto.randomBytes(18).toString("base64url");
  const sandboxToken = crypto.randomBytes(16).toString("hex");
  let serverProc = null;
  let browser = null;

  // Mock sandbox serving hostile active HTML on /v1/runtime/evil-proj/proxy/ to verify
  // that /api/v1/runtime/:project/* isolates active documents into an opaque origin.
  const mockSandbox = http.createServer((req, res) => {
    if (req.headers["x-sandbox-token"] !== sandboxToken) {
      res.writeHead(401, { "Content-Type": "application/json" });
      res.end('{"error":"unauthorized"}');
      return;
    }
    res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
    res.end(`<!doctype html><html><body>
      <script>
        (async function () {
          var r = { origin: window.origin };
          try { r.topDoc = Boolean(window.top.document.getElementById("workspace-secret-heading")); } catch (e) { r.topDocErr = e.name; }
          try { r.storage = localStorage.getItem("mawam_secret"); } catch (e) { r.storageErr = e.name; }
          try { r.cookie = document.cookie; } catch (e) { r.cookieErr = e.name; }
          try {
            var resp = await fetch(${JSON.stringify(baseUrl + "/api/v1/projects")}, { credentials: "include" });
            r.apiStatus = resp.status;
          } catch (e) {
            r.apiErr = e.name;
          }
          window.__runtimeRouteReport = r;
          var pre = document.createElement("pre");
          pre.id = "runtime-route-report";
          pre.textContent = JSON.stringify(r);
          document.body.appendChild(pre);
        })();
      </script>
    </body></html>`);
  });
  await new Promise((resolve) => mockSandbox.listen(0, "127.0.0.1", resolve));
  const mockSandboxPort = mockSandbox.address().port;

  try {
    serverProc = spawn("go", ["run", "./cmd/server"], {
      cwd: BACKEND_DIR,
      detached: true,
      env: {
        ...process.env,
        PORT: String(port),
        ISSUER: baseUrl,
        ADMIN_PASSWORD: adminPassword,
        DB_DRIVER: "sqlite",
        DB_DSN: dbPath,
        PROJECTS_DIR: projectsDir,
        WEB_DIR: webDir,
        SANDBOX_URL: `http://127.0.0.1:${mockSandboxPort}`,
        SANDBOX_TOKEN: sandboxToken,
      },
      stdio: ["ignore", "pipe", "pipe"],
    });

    let serverLogs = "";
    serverProc.stdout.on("data", (d) => { serverLogs += d.toString(); });
    serverProc.stderr.on("data", (d) => { serverLogs += d.toString(); });

    await waitForHealth(baseUrl).catch((err) => {
      throw new Error(`${err.message}\nServer logs:\n${serverLogs}`);
    });

    const execPath = process.env.CHROME_PATH || process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || undefined;
    browser = await chromium.launch({
      ...(execPath ? { executablePath: execPath } : {}),
      headless: true,
      args: ["--no-sandbox", "--disable-gpu"],
    });

    const context = await browser.newContext();
    const page = await context.newPage();

    // 1. Authenticate as the bootstrapped admin so the browser holds a real HttpOnly mawam_session cookie.
    await page.goto(baseUrl, { waitUntil: "networkidle" });
    const loginStatus = await page.evaluate(async (password) => {
      localStorage.setItem("mawam_secret", "top-secret-workspace-value");
      document.cookie = "workspace_marker=client_secret_cookie; path=/";
      const res = await fetch("/api/v1/login", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email: "admin@masihawam.com", password }),
      });
      return res.status;
    }, adminPassword);
    assert.equal(loginStatus, 204, "Host login should succeed with 204");

    // Verify the authenticated host itself CAN reach /api/v1/projects.
    const hostProjectsStatus = await page.evaluate(async () => {
      const res = await fetch("/api/v1/projects");
      return res.status;
    });
    assert.equal(hostProjectsStatus, 200, "Authenticated host should access /api/v1/projects");

    // Wait for preview-shell-ready
    await page.waitForFunction(() => window.__shellReady === true, { timeout: 10000 });

    // 2. Test isolation: render hostile HTML trying to read top DOM, cookies, storage, and authenticated APIs.
    const attackHtml = `<!doctype html><html><body>
      <div id="probe">Probe</div>
      <script>
        (async function () {
          var report = { origin: window.origin };
          try { report.topDoc = Boolean(window.top.document.getElementById("workspace-secret-heading")); } catch (e) { report.topDocErr = e.name; }
          try { report.parentDoc = Boolean(window.parent.document.getElementById("workspace-secret-heading")); } catch (e) { report.parentDocErr = e.name; }
          try { report.storage = localStorage.getItem("mawam_secret"); } catch (e) { report.storageErr = e.name; }
          try { report.cookie = document.cookie; } catch (e) { report.cookieErr = e.name; }
          try {
            var r = await fetch(${JSON.stringify(baseUrl + "/api/v1/projects")}, { credentials: "include" });
            report.apiStatus = r.status;
          } catch (e) {
            report.apiErr = e.name;
          }
          window.__attackReport = report;
          var el = document.createElement("pre");
          el.id = "attack-report";
          el.textContent = JSON.stringify(report);
          document.body.appendChild(el);
        })();
      </script>
    </body></html>`;

    await page.evaluate((html) => window.__sendToPreview({ type: "render", html }), attackHtml);

    // Wait for inner srcdoc to finish running the probe and ask for snapshot-body.
    await page.waitForTimeout(800);
    await page.evaluate(() => window.__sendToPreview({ type: "preview-snapshot-body" }));
    await page.waitForFunction(
      () => window.__previewMessages.some((m) => m && m.type === "preview-snapshot-body-result"),
      { timeout: 10000 },
    );

    const snapshotMsg = await page.evaluate(() =>
      window.__previewMessages.find((m) => m && m.type === "preview-snapshot-body-result"),
    );
    assert.ok(snapshotMsg && typeof snapshotMsg.html === "string", "Snapshot body should return rendered HTML");
    const match = snapshotMsg.html.match(/<pre id="attack-report">([^<]+)<\/pre>/);
    assert.ok(match, `Expected attack-report in snapshot HTML, got: ${snapshotMsg.html}`);
    const report = JSON.parse(match[1].replace(/&quot;/g, '"').replace(/&amp;/g, "&"));

    assert.equal(report.origin, "null", "Generated preview must run in an opaque 'null' origin");
    assert.equal(report.topDoc, undefined, "Generated preview must not read window.top.document");
    assert.equal(report.topDocErr, "SecurityError", "Accessing window.top.document must throw SecurityError");
    assert.equal(report.parentDoc, undefined, "Generated preview must not read window.parent.document");
    assert.equal(report.parentDocErr, "SecurityError", "Accessing window.parent.document must throw SecurityError");
    assert.equal(report.storage, undefined, "Generated preview must not read Workspace localStorage");
    assert.equal(report.storageErr, "SecurityError", "Accessing localStorage in opaque origin must throw SecurityError");
    assert.ok(!String(report.cookie || "").includes("workspace_marker"), "Generated preview must not read Workspace cookies");
    assert.equal(report.apiStatus, undefined, "Generated preview must not reach Workspace /api/v1/projects");
    assert.ok(report.apiErr, "Fetching Workspace API from preview must fail");

    // 3. Test timeline, animation, and annotation on the isolated preview.
    const interactiveHtml = `<!doctype html><html><body>
      <button id="target-btn" style="width:140px;height:40px;">Save Changes</button>
      <script>
        (function () {
          var t = 0;
          var paused = true;
          var aspect = "16:9";
          window.__mawamTimeline = {
            duration: 6,
            fps: 30,
            aspect: aspect,
            getTime: function () { return t; },
            isPaused: function () { return paused; },
            seek: function (next) { t = next; },
            play: function () { paused = false; },
            pause: function () { paused = true; },
            setAspect: function (a) { aspect = a; this.aspect = a; }
          };
        })();
      </script>
    </body></html>`;

    await page.evaluate((html) => {
      window.__previewMessages = [];
      window.__sendToPreview({ type: "render", html });
    }, interactiveHtml);

    await page.waitForFunction(
      () => window.__previewMessages.some((m) => m && m.type === "preview-timeline-ready"),
      { timeout: 10000 },
    );
    const tlReady = await page.evaluate(() =>
      window.__previewMessages.find((m) => m && m.type === "preview-timeline-ready"),
    );
    assert.equal(tlReady.duration, 6);
    assert.equal(tlReady.fps, 30);
    assert.equal(tlReady.supportsMultiAspect, true);

    await page.evaluate(() => {
      window.__sendToPreview({ type: "preview-timeline-seek", time: 2.5 });
      window.__sendToPreview({ type: "preview-timeline-play" });
      window.__sendToPreview({ type: "preview-timeline-pause" });
      window.__sendToPreview({ type: "annotate-mode", enabled: true });
    });

    await page.waitForFunction(
      () => window.__previewMessages.some((m) => m && m.type === "preview-timeline-tick" && m.time === 2.5),
      { timeout: 5000 },
    );

    // Click inside the nested preview button via Playwright frameLocator.
    const btn = page.frameLocator("#preview").frameLocator("#frame").locator("#target-btn");
    await btn.click();

    await page.waitForFunction(
      () => window.__previewMessages.some((m) => m && m.type === "preview-annotate-pick"),
      { timeout: 5000 },
    );
    const pick = await page.evaluate(() =>
      window.__previewMessages.find((m) => m && m.type === "preview-annotate-pick"),
    );
    assert.equal(pick.target.tag, "button");
    assert.equal(pick.target.id, "target-btn");
    assert.equal(pick.target.text, "Save Changes");
    assert.ok(pick.target.rect.width > 0);

    // 4. Verify generic runtime route (/api/v1/runtime/:project/) isolates active HTML into an opaque origin.
    const runtimePage = await context.newPage();
    const runtimeResp = await runtimePage.goto(`${baseUrl}/api/v1/runtime/evil-proj/`, { waitUntil: "networkidle" });
    assert.ok(runtimeResp, "Expected response from /api/v1/runtime/evil-proj/");
    const runtimeCSPHeader = runtimeResp.headers()["content-security-policy"] || "";
    assert.ok(runtimeCSPHeader.includes("sandbox allow-scripts"), `Expected sandbox allow-scripts in CSP: ${runtimeCSPHeader}`);
    assert.ok(runtimeCSPHeader.includes("form-action 'none'"), `Expected form-action 'none' in CSP: ${runtimeCSPHeader}`);
    assert.ok(!runtimeCSPHeader.includes("allow-same-origin"), `CSP must omit allow-same-origin: ${runtimeCSPHeader}`);

    await runtimePage.waitForSelector("#runtime-route-report", { timeout: 10000 });
    const rtReportText = await runtimePage.locator("#runtime-route-report").textContent();
    const rtReport = JSON.parse(rtReportText || "{}");
    assert.equal(rtReport.origin, "null", "Generic runtime route HTML must run in an opaque 'null' origin");
    assert.equal(rtReport.storage, undefined, "Generic runtime route must not read Workspace localStorage");
    assert.equal(rtReport.storageErr, "SecurityError", "Generic runtime route localStorage must throw SecurityError");
    assert.ok(!String(rtReport.cookie || "").includes("workspace_marker"), "Generic runtime route must not read Workspace cookies");
    assert.equal(rtReport.apiStatus, undefined, "Generic runtime route must not reach Workspace /api/v1/projects");
    assert.ok(rtReport.apiErr, "Fetching Workspace API from generic runtime route must fail");

    console.log("PASS: Browser isolation (preview-shell & generic runtime route), timeline, annotation, and snapshot verified.");
  } finally {
    if (browser) await browser.close();
    await new Promise((resolve) => mockSandbox.close(resolve));
    if (serverProc && serverProc.pid) {
      try { process.kill(-serverProc.pid, "SIGTERM"); } catch {}
    }
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
