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
  throw new Error(`Timed out waiting for: ${fnExpr}\nPanel text: ${panelText}`);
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
  await waitFor(`document.getElementById("project-name") !== null`);
  await evalJS(`(() => {
    const input = document.getElementById("project-name");
    const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value").set;
    setter.call(input, "Browser HighCode Demo");
    input.dispatchEvent(new Event("input", { bubbles: true }));
  })()`);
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

  // 7. Milestone 4: Commit Go module + test + undefined symbol, verify Capabilities, Sandbox Job, and explicit LSP diagnostics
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
          message: "Add Go files for M4 job & LSP browser check",
          ops: [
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

  // Open Run & Diagnostics panel and inspect Capabilities & LSP
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Run & Diagnostics")).click()`);
  await waitFor(`document.querySelector("[aria-label='Execution and diagnostics panel']") !== null`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Capabilities & LSP")).click()`);
  await waitFor(`document.body?.innerText?.includes("go: supported") && document.body?.innerText?.includes("rust-analyzer: blocked")`);

  // Explicitly start go_test inside strict sandbox
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.trim() === "go_test").click()`);
  await waitFor(`document.body?.innerText?.includes("succeeded") && document.body?.innerText?.includes("WORKSPACE_SANDBOX_DEV")`, 25000);

  // Open app.go, introduce an unsaved undefined symbol, and explicitly opt in to supervised LSP
  await evalJS(`document.querySelector("button[aria-label='Explorer']").click()`);
  await waitFor(`document.body?.innerText?.includes("app.go")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.trim() === "app.go").click()`);
  await waitFor(`document.body?.innerText?.includes("func Ok()")`);
  await evalJS(`(() => {
    const cm = document.querySelector("[data-testid='ide-code-editor'] .cm-content");
    cm.focus();
    document.execCommand("insertText", false, "\\nfunc Broken() int { return undefinedSymbol }\\n");
  })()`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Enable LSP")).click()`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Problems")).click()`);
  await waitFor(`document.body?.innerText?.includes("undefinedSymbol") && document.body?.innerText?.includes("error")`, 15000);

  // Verify Owner Grant/Session Management UI (credential selector + issue dev_session + audit + revoke)
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Grants")).click()`);
  await waitFor(`document.body?.innerText?.includes("Start Dev Session") && (document.querySelector("select[aria-label='Target agent credential']")?.value || "").startsWith("mcp:")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Start Dev Session")).click()`);
  await waitFor(`document.body?.innerText?.includes("dev_session") && document.body?.innerText?.includes("mcp:") && document.body?.innerText?.includes("active") && document.body?.innerText?.includes("issued")`, 10000);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.trim() === "Revoke").click()`);
  await waitFor(`document.body?.innerText?.includes("revoked")`, 10000);

  await screenshot("05-m4-jobs-lsp.png");
  console.log("STEP 7 PASS: M4 capabilities, sandboxed go_test job, gopls diagnostics, and owner Grants UI verified in Chromium");

  // 8. M5 Preview, Viewport Switcher, Agentation Pick Bridge, Opaque Origin Check, and OpenAPI Contract Verify
  await cdp("Page.navigate", { url: `${baseUrl}/projects` });
  await waitFor(`document.body?.innerText?.includes("New Project")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("New Project")).click()`);
  await waitFor(`document.body?.innerText?.includes("High-Code Workspace")`);
  await evalJS(`Array.from(document.querySelectorAll("[role='radio']")).find(el => el.textContent.includes("High-Code Workspace")).click()`);
  await evalJS(`Array.from(document.querySelectorAll("[role='radio'] [role='radio'], [aria-label='High-Code starter'] button, [aria-label='High-Code starter'] [role='radio']")).find(el => el.textContent.includes("Offline Full-Stack")).click()`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.trim() === "Continue").click()`);
  await waitFor(`document.getElementById("project-name") !== null`);
  await evalJS(`(() => {
    const input = document.getElementById("project-name");
    const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value").set;
    setter.call(input, "Browser M5 FullStack");
    input.dispatchEvent(new Event("input", { bubbles: true }));
  })()`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Create & Open")).click()`);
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

  // Exercise real Pick Element inside the opaque-origin preview iframe via CDP mouse click
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Pick Element")).click()`);
  await new Promise((r) => setTimeout(r, 150));
  const box = await evalJS(`(() => {
    const r = document.querySelector("iframe[title='Isolated project preview']").getBoundingClientRect();
    return { x: Math.round(r.left + r.width / 2), y: Math.round(r.top + 120) };
  })()`);
  await cdp("Input.dispatchMouseEvent", { type: "mouseMoved", x: box.x, y: box.y });
  await cdp("Input.dispatchMouseEvent", { type: "mousePressed", x: box.x, y: box.y, button: "left", buttons: 1, clickCount: 1 });
  await new Promise((r) => setTimeout(r, 50));
  await cdp("Input.dispatchMouseEvent", { type: "mouseReleased", x: box.x, y: box.y, button: "left", buttons: 0, clickCount: 1 });
  try {
    await waitFor(`document.body?.innerText?.includes("dom_pick")`, 5000);
  } catch (e) {
    const dbg = await evalJS(`JSON.stringify({ box: ${JSON.stringify(box)}, hasBtn: !!document.querySelector("button")?.innerText, body: document.body?.innerText?.slice(0, 500) })`);
    throw new Error(`${e.message}\nDEBUG: ${dbg}\nCONSOLE: ${JSON.stringify(consoleErrors)}`);
  }

  await evalJS(`(() => {
    const inp = document.querySelector("input[aria-label='Annotation comment']");
    const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value").set;
    setter.call(inp, "Browser DOM pick check");
    inp.dispatchEvent(new Event("input", { bubbles: true }));
  })()`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Add Annotation")).click()`);
  await waitFor(`document.body?.innerText?.includes("Browser DOM pick check")`);

  // MCP agent reads annotation, commits r2 edit, restarts preview, and resolves with evidence
  const m5Url = await evalJS(`window.location.href`);
  const m5ProjectId = m5Url.split("/projects/")[1].split("/")[0];
  const annListRes = await fetch(`${baseUrl}/mcp`, {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json, text/event-stream", Authorization: `Bearer ${mcpToken}` },
    body: JSON.stringify({ jsonrpc: "2.0", id: 10, method: "tools/call", params: { name: "source_annotations_list", arguments: { projectId: m5ProjectId, status: "open" } } }),
  });
  const annListText = await annListRes.text();
  const annMatch = annListText.match(/ann-[a-f0-9-]+/);
  if (!annMatch) {
    throw new Error(`Expected open annotation from MCP list, got: ${annListText}`);
  }
  // MCP reads annotation, edits actual rendered server.mjs at r2, restarts preview, verifies rendered UI change, THEN resolves annotation
  const readSrvRes = await fetch(`${baseUrl}/mcp`, {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json, text/event-stream", Authorization: `Bearer ${mcpToken}` },
    body: JSON.stringify({ jsonrpc: "2.0", id: 101, method: "tools/call", params: { name: "source_read", arguments: { projectId: m5ProjectId, path: "server.mjs" } } }),
  });
  const readSrvText = await readSrvRes.text();
  const srvJsonMatch = readSrvText.match(/"content"\s*:\s*"((?:\\.|[^"\\])*)"/);
  if (!srvJsonMatch) {
    throw new Error(`Could not read server.mjs via MCP: ${readSrvText}`);
  }
  const origSrv = JSON.parse(`"${srvJsonMatch[1]}"`);
  const fixedSrv = origSrv.replace("Preview Action", "Fixed Preview Action");
  await fetch(`${baseUrl}/mcp`, {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json, text/event-stream", Authorization: `Bearer ${mcpToken}` },
    body: JSON.stringify({
      jsonrpc: "2.0", id: 11, method: "tools/call",
      params: { name: "source_apply_changeset", arguments: { projectId: m5ProjectId, expectedRevision: 1, message: "Fix rendered UI button", ops: [{ op: "upsert", path: "server.mjs", content: fixedSrv }] } },
    }),
  });

  // Restart preview at r2 BEFORE resolving annotation
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Stop Preview")).click()`);
  await waitFor(`document.body?.innerText?.includes("Start Preview")`, 10000);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Start Preview")).click()`);
  await waitFor(`document.body?.innerText?.includes("running · r2")`, 15000);

  // Verify the rendered fix in preview proxy BEFORE resolving annotation
  const r2PreviewPath = iframeInfo.src.split("?")[0];
  const verifyHtml = await evalJS(`fetch(${JSON.stringify(r2PreviewPath)}).then(r => r.text())`);
  if (!verifyHtml.includes("Fixed Preview Action")) {
    throw new Error(`Expected r2 preview proxy to render 'Fixed Preview Action', got: ${verifyHtml.slice(0, 300)}`);
  }

  // NOW resolve the dom_pick annotation with r2 evidence and assert MCP resolution succeeds
  const resolveRes = await fetch(`${baseUrl}/mcp`, {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json, text/event-stream", Authorization: `Bearer ${mcpToken}` },
    body: JSON.stringify({
      jsonrpc: "2.0", id: 12, method: "tools/call",
      params: { name: "source_annotation_update", arguments: { projectId: m5ProjectId, annotationId: annMatch[0], status: "resolved", resolvedRevision: 2, resolutionNote: "Verified Fixed Preview Action at r2" } },
    }),
  });
  const resolveText = await resolveRes.text();
  if (!resolveRes.ok || resolveText.includes(`"isError":true`) || !resolveText.includes("resolved")) {
    throw new Error(`Expected MCP annotation resolution to succeed, got status=${resolveRes.status} body=${resolveText}`);
  }

  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.trim() === "API").click()`);
  await waitFor(`document.body?.innerText?.includes("OpenAPI 3.1.0") && document.body?.innerText?.includes("Verify OpenAPI Contract")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Verify OpenAPI Contract")).click()`);
  await waitFor(`document.body?.innerText?.includes("PASS")`, 10000);

  // Verify & Publish tab check (M6): fullstack_offline (<90% cov) shows failed & denies Publish button
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Run & Diagnostics")).click()`);
  await waitFor(`document.body?.innerText?.includes("Verify & Publish")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Verify & Publish")).click()`);
  await waitFor(`document.body?.innerText?.includes("Run Trusted Verify")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Run Trusted Verify")).click()`);
  await waitFor(`document.body?.innerText?.includes("failed") && document.body?.innerText?.includes("TRUSTED_VERIFIED")`, 20000);
  const hasPublishOnFail = await evalJS(`Array.from(document.querySelectorAll("button")).some(b => b.textContent.includes("Publish Verified"))`);
  if (hasPublishOnFail) {
    throw new Error("Expected Publish Verified button to be hidden/denied when verification failed");
  }
  await screenshot("06-m5-preview-agentation-api.png");

  // Direct top-level navigation to preview proxy URL MUST be forced into opaque origin ("null") by response CSP sandbox
  const previewPath = iframeInfo.src.split("?")[0];
  await cdp("Page.navigate", { url: `${baseUrl}${previewPath}` });
  await waitFor(`document.body?.innerText?.includes("Fixed Preview Action")`);
  const directOrigin = await evalJS(`window.origin`);
  if (directOrigin !== "null") {
    throw new Error(`Expected direct preview URL to have opaque origin 'null', got ${directOrigin}`);
  }

  // Create a supported CLI project (>90% aggregate coverage), run Verify -> Publish -> Export ZIP in Chromium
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
  await waitFor(`document.body?.innerText?.includes("Run & Diagnostics") && document.body?.innerText?.includes("r1")`, 15000);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Run & Diagnostics")).click()`);
  await waitFor(`document.body?.innerText?.includes("Verify & Publish")`);
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Verify & Publish")).click()`);
  await waitFor(`document.body?.innerText?.includes("No trusted verification receipts yet for r1")`);
  await evalJS(`(() => {
    const btn = Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Run Trusted Verify"));
    if (!btn) throw new Error("Run Trusted Verify button missing");
    btn.click();
  })()`);
  try {
    await waitFor(`document.body?.innerText?.includes("passed") && document.body?.innerText?.includes("Publish Verified")`, 45000);
  } catch (e) {
    const btnDisabled = await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Run Trusted Verify"))?.disabled`).catch(() => null);
    throw new Error(`${e.message}\nRunTrustedVerifyDisabled=${btnDisabled}`);
  }
  await evalJS(`Array.from(document.querySelectorAll("button")).find(b => b.textContent.includes("Publish Verified")).click()`);
  await waitFor(`document.body?.innerText?.includes("Published r1 (TRUSTED_VERIFIED)")`, 15000);
  const expStatus = await evalJS(`fetch("/api/v1/projects/${cliProjectId}/ide/export.zip").then(r => ({ ok: r.ok, status: r.status, sha: r.headers.get("X-Export-SHA256") }))`);
  if (!expStatus.ok || expStatus.status !== 200 || !expStatus.sha) {
    throw new Error(`Expected export.zip 200 with X-Export-SHA256, got ${JSON.stringify(expStatus)}`);
  }
  console.log("STEP 8 PASS: M5 isolated Preview iframe, opaque direct origin, mobile viewport, Agentation feedback, and OpenAPI contract verify passed in Chromium");

  if (consoleErrors.length > 0 || pageErrors.length > 0) {
    throw new Error(`Browser errors detected: console=${JSON.stringify(consoleErrors)} page=${JSON.stringify(pageErrors)}`);
  }
} finally {
  ws.close();
  chrome.kill("SIGKILL");
  fs.rmSync(userDataDir, { recursive: true, force: true });
}
