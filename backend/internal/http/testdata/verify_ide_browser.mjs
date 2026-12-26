import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import process from "node:process";

const baseUrl = process.env.MAWAM_BASE_URL;
const sessionCookie = process.env.MAWAM_SESSION_COOKIE;
const mcpToken = process.env.MAWAM_MCP_TOKEN;
const outDir = process.env.SCREENSHOT_DIR || "/tmp/mawam-ide-screenshots";
const chromeBin = "/home/farismnrr/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome";

if (!baseUrl || !sessionCookie || !mcpToken) {
  console.error("Missing MAWAM_BASE_URL, MAWAM_SESSION_COOKIE, or MAWAM_MCP_TOKEN");
  process.exit(1);
}

fs.mkdirSync(outDir, { recursive: true });
const userDataDir = fs.mkdtempSync("/tmp/mawam-chrome-");

const chrome = spawn(
  chromeBin,
  [
    "--headless=new",
    "--no-sandbox",
    "--disable-gpu",
    "--remote-debugging-port=0",
    `--user-data-dir=${userDataDir}`,
    "--window-size=1440,900",
    "about:blank",
  ],
  { stdio: ["ignore", "pipe", "pipe"] },
);

let wsUrl = "";
await new Promise((resolve, reject) => {
  const timer = setTimeout(() => reject(new Error("Timed out waiting for Chrome DevTools WS")), 10000);
  const onData = (chunk) => {
    const text = chunk.toString();
    const match = /DevTools listening on (ws:\/\/[^\s]+)/.exec(text);
    if (match) {
      wsUrl = match[1];
      clearTimeout(timer);
      resolve();
    }
  };
  chrome.stderr.on("data", onData);
  chrome.stdout.on("data", onData);
  chrome.on("exit", (code) => {
    clearTimeout(timer);
    reject(new Error(`Chrome exited early with code ${code}`));
  });
});

const targetsRes = await fetch(wsUrl.replace("ws://", "http://").replace(/\/devtools\/browser\/.*/, "/json/list"));
const targets = await targetsRes.json();
const pageTarget = targets.find((t) => t.type === "page") || targets[0];
const ws = new WebSocket(pageTarget.webSocketDebuggerUrl);

let msgId = 0;
const pending = new Map();
const consoleErrors = [];
const pageErrors = [];

ws.addEventListener("message", (ev) => {
  const data = JSON.parse(ev.data);
  if (data.id && pending.has(data.id)) {
    const { resolve, reject } = pending.get(data.id);
    pending.delete(data.id);
    if (data.error) reject(new Error(data.error.message));
    else resolve(data.result);
  } else if (data.method === "Runtime.consoleAPICalled" && data.params?.type === "error") {
    consoleErrors.push(JSON.stringify(data.params.args));
  } else if (data.method === "Runtime.exceptionThrown") {
    pageErrors.push(JSON.stringify(data.params.exceptionDetails));
  }
});

await new Promise((resolve) => ws.addEventListener("open", resolve));

function cdp(method, params = {}) {
  const id = ++msgId;
  return new Promise((resolve, reject) => {
    pending.set(id, { resolve, reject });
    ws.send(JSON.stringify({ id, method, params }));
  });
}

async function evalJS(expression) {
  const res = await cdp("Runtime.evaluate", {
    expression,
    awaitPromise: true,
    returnByValue: true,
  });
  if (res.exceptionDetails) {
    throw new Error(`JS exception: ${JSON.stringify(res.exceptionDetails)}`);
  }
  return res.result?.value;
}

async function waitFor(fnExpr, timeoutMs = 10000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    const ok = await evalJS(fnExpr);
    if (ok) return ok;
    await new Promise((r) => setTimeout(r, 150));
  }
  const panelText = await evalJS(`document.querySelector("[aria-label='Execution and diagnostics panel']")?.innerText || ""`).catch(() => "");
  const dialogText = await evalJS(`document.querySelector("[role='dialog']")?.innerText || ""`).catch(() => "");
  const pageURL = await evalJS(`window.location.href`).catch(() => "");
  const bodyHead = await evalJS(`(document.body?.innerText || "").slice(0, 500)`).catch(() => "");
  throw new Error(`Timed out waiting for: ${fnExpr}\nURL: ${pageURL}\nBody: ${bodyHead}\nDialog: ${dialogText}\nPanel text: ${panelText}`);
}

async function screenshot(name) {
  const { data } = await cdp("Page.captureScreenshot", { format: "png" });
  const filePath = path.join(outDir, name);
  fs.writeFileSync(filePath, Buffer.from(data, "base64"));
  console.log(`SCREENSHOT: ${filePath}`);
}

try {
  await cdp("Page.enable");
  await cdp("Runtime.enable");
  await cdp("Network.enable");
  await cdp("Emulation.setDeviceMetricsOverride", {
    width: 1440,
    height: 900,
    deviceScaleFactor: 1,
    mobile: false,
  });

  const u = new URL(baseUrl);
  await cdp("Network.setCookie", {
    name: "mawam_session",
    value: sessionCookie,
    domain: u.hostname,
    path: "/",
    httpOnly: true,
  });

  // 1. Projects page
  await cdp("Page.navigate", { url: `${baseUrl}/projects` });
  await waitFor(`document.body?.innerText?.includes("Projects") && document.body?.innerText?.includes("New Project")`);
  console.log("STEP 1 PASS: Projects page loaded");

  // 2. Low-Code read-only IDE + draft snapshot generation
  await cdp("Page.navigate", { url: `${baseUrl}/projects/lc-browser-1/code` });
  await waitFor(`document.body?.innerText?.includes("Low-Code (Read-Only)") && document.body?.innerText?.includes("Generate Draft Snapshot")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Generate Draft Snapshot")).click()`);
  await waitFor(`document.body?.innerText?.includes("package.json")`);
  await screenshot("01-lowcode-ide-readonly.png");
  console.log("STEP 2 PASS: Low-Code draft snapshot generated and inspected read-only");

  // 3. Create blank High-Code project via Wizard
  await cdp("Page.navigate", { url: `${baseUrl}/projects` });
  await waitFor(`document.body?.innerText?.includes("New Project")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("New Project")).click()`);
  await waitFor(`document.body?.innerText?.includes("High-Code Workspace")`);
  await evalJS(`Array.from(document.querySelectorAll("[role='radio']")).find(el => el.textContent.includes("High-Code Workspace")).click()`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.trim() === "Continue").click()`);
  // Database step (optional DB toggle check, keep default SQLite) -> Continue to Details
  await waitFor(`document.body?.innerText?.includes("Include project database")`);
  await evalJS(`(() => {
    const cb = document.querySelector("[role='checkbox']");
    if (cb) { cb.click(); cb.click(); }
  })()`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.trim() === "Continue").click()`);
  await waitFor(`document.getElementById("project-name") !== null`);
  await evalJS(`(() => {
    const input = document.getElementById("project-name");
    input.focus();
    const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value").set;
    setter.call(input, "Browser HighCode Demo");
    input.dispatchEvent(new Event("input", { bubbles: true }));
    input.dispatchEvent(new Event("change", { bubbles: true }));
  })()`);
  await waitFor(`!Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Create & Open"))?.disabled`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Create & Open")).click()`);
  await waitFor(`document.body?.innerText?.includes("High-Code") && document.body?.innerText?.includes("README.md")`);
  console.log("STEP 3 PASS: Created blank High-Code project via Wizard and opened Shared IDE");

  const hcUrl = await evalJS(`window.location.href`);
  const hcProjectId = hcUrl.split("/projects/")[1].split("/")[0];

  // 4. Edit README.md, save (r2), reload, verify persistence
  await waitFor(`document.querySelector("[data-testid='ide-code-editor'] .cm-content") !== null`);
  await evalJS(`(() => {
    const cm = document.querySelector("[data-testid='ide-code-editor'] .cm-content");
    cm.focus();
    document.execCommand("insertText", false, "\\nEdited in browser.");
  })()`);
  await waitFor(`!document.querySelector("[data-testid='ide-save-all']").disabled`);
  await evalJS(`document.querySelector("[data-testid='ide-save-all']").click()`);
  await waitFor(`document.querySelector("[data-testid='ide-revision-badge']")?.textContent?.includes("r2")`);
  await cdp("Page.reload", { ignoreCache: true });
  await waitFor(`document.body?.innerText?.includes("Edited in browser.")`);
  await screenshot("02-highcode-saved-reloaded.png");
  console.log("STEP 4 PASS: High-Code edit saved (r2) and persisted across reload");

  // 5. Dirty-buffer preservation + Save blocked while conflict unresolved
  await evalJS(`(() => {
    const cm = document.querySelector("[data-testid='ide-code-editor'] .cm-content");
    cm.focus();
    document.execCommand("insertText", false, "\\nUNSAVED_LOCAL_LINE");
  })()`);

  const mcpRes = await fetch(`${baseUrl}/mcp`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Accept: "application/json, text/event-stream",
      Authorization: `Bearer ${mcpToken}`,
    },
    body: JSON.stringify({
      jsonrpc: "2.0",
      id: 1,
      method: "tools/call",
      params: {
        name: "source_apply_changeset",
        arguments: {
          projectId: hcProjectId,
          expectedRevision: 2,
          message: "MCP concurrent edit",
          ops: [{ op: "upsert", path: "README.md", content: "# Concurrent MCP Update\\nFrom MCP r3\\n" }],
        },
      },
    }),
  });
  if (!mcpRes.ok) {
    throw new Error(`MCP call failed: ${mcpRes.status} ${await mcpRes.text()}`);
  }

  await waitFor(`document.body?.innerText?.includes("Conflict: remote updated to r3") && document.body?.innerText?.includes("UNSAVED_LOCAL_LINE")`);
  const saveDisabledDuringConflict = await evalJS(`document.querySelector("[data-testid='ide-save-all']").disabled`);
  if (!saveDisabledDuringConflict) {
    throw new Error("Expected Save button to be disabled while conflict is unresolved");
  }
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("View Diff")).click()`);
  await waitFor(`document.querySelector("[data-testid='ide-diff-view']") !== null`);
  await screenshot("03-highcode-conflict-diff.png");
  console.log("STEP 5 PASS: Concurrent MCP edit preserved dirty buffer, blocked Save, and rendered Diff view");

  // 6. Close diff, resolve conflict, verify History & Revert to r4
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Close Diff")).click()`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Reload Remote")).click()`);
  await waitFor(`document.body?.innerText?.includes("From MCP r3")`);

  await evalJS(`document.querySelector("button[aria-label='Revision History']").click()`);
  await waitFor(`document.body?.innerText?.includes("MCP concurrent edit")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Revert")).click()`);
  await waitFor(`document.body?.innerText?.includes("Confirm Revert")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Confirm Revert")).click()`);
  await waitFor(`document.querySelector("[data-testid='ide-revision-badge']")?.textContent?.includes("r4")`);
  await screenshot("04-highcode-reverted.png");
  console.log("STEP 6 PASS: History and Revert to r4 verified");

  // 7. Milestone 4: Commit Go module + Makefile + test + undefined symbol, verify Makefile Task, automatic LSP diagnostics, and Settings Scoped Grants
  const goRes = await fetch(`${baseUrl}/mcp`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Accept: "application/json, text/event-stream",
      Authorization: `Bearer ${mcpToken}`,
    },
    body: JSON.stringify({
      jsonrpc: "2.0",
      id: 2,
      method: "tools/call",
      params: {
        name: "source_apply_changeset",
        arguments: {
          projectId: hcProjectId,
          expectedRevision: 4,
          message: "Add Go files and Makefile for M4 task & automatic LSP browser check",
          ops: [
            { op: "upsert", path: "Makefile", content: ".PHONY: test\ntest: ## Run Go tests\n\tgo test ./...\n" },
            { op: "upsert", path: "go.mod", content: "module example.com/browserm4\n\ngo 1.22\n" },
            { op: "upsert", path: "app.go", content: "package browserm4\n\nfunc Ok() int {\n\treturn 1\n}\n" },
            { op: "upsert", path: "ok_test.go", content: "package browserm4\n\nimport \"testing\"\n\nfunc TestBrowserSandboxOK(t *testing.T) {}\n" },
          ],
        },
      },
    }),
  });
  if (!goRes.ok) {
    throw new Error(`MCP Go setup failed: ${goRes.status} ${await goRes.text()}`);
  }
  await waitFor(`document.querySelector("[data-testid='ide-revision-badge']")?.textContent?.includes("r5")`);

  // Open Terminal & Diagnostics panel and execute Makefile target inside strict sandbox
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Terminal & Diagnostics")).click()`);
  await waitFor(`document.querySelector("[aria-label='Execution and diagnostics panel']") !== null`);
  await waitFor(`document.querySelector("button[aria-label='Run make test']") !== null`, 10000);
  await evalJS(`document.querySelector("button[aria-label='Run make test']").click()`);
  await waitFor(`document.body?.innerText?.includes("succeeded")`, 25000);

  // Open app.go, introduce an unsaved undefined symbol, and verify automatic LSP diagnostics in Problems
  await evalJS(`document.querySelector("button[aria-label='Explorer']").click()`);
  await waitFor(`document.body?.innerText?.includes("app.go")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.trim() === "app.go").click()`);
  await waitFor(`document.body?.innerText?.includes("func Ok()")`);
  await evalJS(`(() => {
    const cm = document.querySelector("[data-testid='ide-code-editor'] .cm-content");
    cm.focus();
    document.execCommand("insertText", false, "\\nfunc Broken() int { return undefinedSymbol }\\n");
  })()`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Problems")).click()`);
  await waitFor(`document.body?.innerText?.includes("undefinedSymbol") && document.body?.innerText?.includes("error")`, 15000);

  await screenshot("05-m4-jobs-lsp.png");

  // Verify Scoped Execution Grants in Workspace Settings (Issue + Expiry + Revoke)
  await evalJS(`(() => {
    const trigger = document.querySelector("button[aria-label='Account menu']");
    trigger.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true }));
    trigger.click();
  })()`);
  await waitFor(`Array.from(document.querySelectorAll("[role='menuitem']")).some(el => el.textContent.includes("Workspace Settings"))`, 5000);
  await evalJS(`Array.from(document.querySelectorAll("[role='menuitem']")).find(el => el.textContent.includes("Workspace Settings")).click()`);
  await waitFor(`document.body?.innerText?.includes("Scoped Execution Grants") && !Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Start Dev Session (15m)"))?.disabled`, 10000);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Start Dev Session (15m)")).click()`);
  await waitFor(`document.body?.innerText?.includes("active") && document.body?.innerText?.includes("exp ") && Array.from(document.querySelectorAll("button")).some(b => b.textContent.trim() === "Revoke")`, 10000);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.trim() === "Revoke").click()`);
  await waitFor(`document.body?.innerText?.includes("revoked")`, 10000);
  await evalJS(`document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }))`);
  await waitFor(`!document.querySelector("[role='dialog']")`, 5000);

  // Verify IDE Project Switch back to Low-Code project and return
  await evalJS(`document.querySelector("button[aria-label='Select project']")?.click()`);
  await waitFor(`document.body?.innerText?.includes("LC Browser Demo")`, 5000);
  await evalJS(`Array.from(document.querySelectorAll("[role='option']")).find(o => o.textContent.includes("LC Browser Demo"))?.click()`);
  await waitFor(`document.body?.innerText?.includes("Low-Code (Read-Only)")`, 10000);
  console.log("STEP 7 PASS: M4 Makefile sandbox task, automatic gopls diagnostics, Settings Scoped Grants, and project switch verified in Chromium");

  // 8. M5 Preview, Viewport Switcher, Agentation Pick Bridge, Opaque Origin Check, and OpenAPI Contract Verify
  const fsProjectId = "browser-m5-fullstack";
  await cdp("Page.navigate", { url: `${baseUrl}/projects` });
  await waitFor(`document.body?.innerText?.includes("New Project")`);
  const createFsRes = await evalJS(`fetch("/api/v1/projects", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ id: "${fsProjectId}", name: "Browser M5 FullStack", kind: "general", stackId: "fullstack_offline", authoringMode: "highcode", colorId: "blue", elements: [] })
  }).then(r => ({ ok: r.ok, status: r.status }))`);
  if (!createFsRes.ok) {
    throw new Error(`Failed to create FullStack fixture: ${JSON.stringify(createFsRes)}`);
  }
  await cdp("Page.navigate", { url: `${baseUrl}/projects/${fsProjectId}/code` });
  await waitFor(`document.body?.innerText?.includes("PREVIEW") && document.body?.innerText?.includes("API")`, 15000);

  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.trim() === "PREVIEW").click()`);
  await waitFor(`document.body?.innerText?.includes("Start Preview")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Start Preview")).click()`);
  await waitFor(`document.querySelector("iframe[title='Isolated project preview']")?.dataset?.loaded === "true"`, 15000);
  const iframeInfo = await evalJS(`(() => {
    const f = document.querySelector("iframe[title='Isolated project preview']");
    return { sandbox: f?.getAttribute("sandbox"), src: f?.getAttribute("src") };
  })()`);
  if (iframeInfo.sandbox !== "allow-scripts allow-forms") {
    throw new Error(`Unexpected preview iframe sandbox attribute: ${iframeInfo.sandbox}`);
  }
  await evalJS(`document.querySelector("button[aria-label='Mobile viewport']").click()`);
  await evalJS(`document.querySelector("button[aria-label='Fullscreen preview']").click()`);
  await waitFor(`document.querySelector("button[aria-label='Exit fullscreen']") !== null`);
  await evalJS(`document.querySelector("button[aria-label='Exit fullscreen']").click()`);

  // Verify API contract check & Verify & Publish negative gate
  const m5Url = await evalJS(`window.location.href`);
  const m5ProjectId = m5Url.split("/projects/")[1].split("/")[0];

  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.trim() === "API").click()`);
  await waitFor(`document.body?.innerText?.includes("OpenAPI 3.1.0") && document.body?.innerText?.includes("Verify OpenAPI Contract")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Verify OpenAPI Contract")).click()`);
  await waitFor(`document.body?.innerText?.includes("PASS")`, 10000);

  // Verify & Publish tab check (M6): fullstack_offline (<90% cov) shows failed & denies Publish button
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Terminal & Diagnostics")).click()`);
  await waitFor(`document.body?.innerText?.includes("Verify & Publish")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Verify & Publish")).click()`);
  await waitFor(`document.body?.innerText?.includes("Run Trusted Verify")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Run Trusted Verify")).click()`);
  await waitFor(`document.body?.innerText?.includes("failed") && document.body?.innerText?.includes("TRUSTED_VERIFIED")`, 20000);
  const hasPublishOnFail = await evalJS(`Array.from(document.querySelectorAll("button")).some(b => b.textContent.includes("Publish Verified"))`);
  if (hasPublishOnFail) {
    throw new Error("Expected Publish Verified button to be hidden/denied when verification failed");
  }
  await screenshot("06-m5-preview-api.png");

  // Direct top-level navigation to preview proxy URL MUST be forced into opaque origin ("null") by response CSP sandbox
  const previewPath = iframeInfo.src.split("?")[0];
  await cdp("Page.navigate", { url: `${baseUrl}${previewPath}` });
  await waitFor(`document.body?.innerText?.includes("Preview Action")`);
  const directOrigin = await evalJS(`window.origin`);
  if (directOrigin !== "null") {
    throw new Error(`Expected direct preview URL to have opaque origin 'null', got ${directOrigin}`);
  }

  // Create a supported CLI project (>90% diagnostic coverage), verify fail-closed blocked promotion -> direct publish 422 -> Export ZIP 200 in Chromium
  const cliProjectId = "browser-m6-cli";
  await cdp("Page.navigate", { url: `${baseUrl}/projects` });
  await waitFor(`document.body?.innerText?.includes("New Project")`);
  const createRes = await evalJS(`fetch("/api/v1/projects", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ id: "${cliProjectId}", name: "Browser M6 CLI", kind: "general", stackId: "cli", authoringMode: "highcode", colorId: "blue", elements: [] })
  }).then(r => ({ ok: r.ok, status: r.status }))`);
  if (!createRes.ok) {
    throw new Error(`Failed to create CLI project: ${JSON.stringify(createRes)}`);
  }
  await cdp("Page.navigate", { url: `${baseUrl}/projects/${cliProjectId}/code` });
  await waitFor(`document.body?.innerText?.includes("Terminal & Diagnostics") && document.body?.innerText?.includes("r1")`, 15000);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Terminal & Diagnostics")).click()`);
  await waitFor(`document.body?.innerText?.includes("Verify & Publish")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Verify & Publish")).click()`);
  await waitFor(`document.body?.innerText?.includes("No trusted verification receipts yet for r1")`);
  await evalJS(`(() => {
    const btn = Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Run Trusted Verify"));
    if (!btn) throw new Error("Run Trusted Verify button missing");
    btn.click();
  })()`);
  await waitFor(`document.body?.innerText?.includes("blocked") && document.body?.innerText?.includes("TRUSTED_VERIFIED")`, 45000);
  const hasPublishWhenBlocked = await evalJS(`Array.from(document.querySelectorAll("button")).some(b => b.textContent.includes("Publish Verified"))`);
  if (hasPublishWhenBlocked) {
    throw new Error("Expected Publish Verified button to be hidden/denied under fail-closed restricted release");
  }
  const directPubDeny = await evalJS(`fetch("/api/v1/projects/${cliProjectId}/ide/verify/receipts").then(r => r.json()).then(d => {
    const rid = d.receipts?.[0]?.id || "";
    return fetch("/api/v1/projects/${cliProjectId}/ide/publish", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ receiptId: rid })
    }).then(pr => pr.status);
  })`);
  if (directPubDeny !== 422) {
    throw new Error(`Expected direct POST /ide/publish to return 422 under fail-closed release, got ${directPubDeny}`);
  }
  const expStatus = await evalJS(`fetch("/api/v1/projects/${cliProjectId}/ide/export.zip").then(r => ({ ok: r.ok, status: r.status, sha: r.headers.get("X-Export-SHA256") }))`);
  if (!expStatus.ok || expStatus.status !== 200 || !expStatus.sha) {
    throw new Error(`Expected export.zip 200 with X-Export-SHA256, got ${JSON.stringify(expStatus)}`);
  }
  console.log("STEP 8 PASS: M5 isolated Preview iframe, opaque direct origin, mobile viewport, fullscreen toggle, OpenAPI contract verify, fail-closed M6 Publish denial (422), and Export ZIP (200) verified in Chromium (Agentation UI removed per frozen UX scope)");

  if (consoleErrors.length > 0 || pageErrors.length > 0) {
    throw new Error(`Browser errors detected: console=${JSON.stringify(consoleErrors)} page=${JSON.stringify(pageErrors)}`);
  }
} finally {
  ws.close();
  chrome.kill("SIGKILL");
  fs.rmSync(userDataDir, { recursive: true, force: true });
}
