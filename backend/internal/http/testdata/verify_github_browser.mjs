import { spawn } from "node:child_process";
import fs from "node:fs";
import process from "node:process";

const baseUrl = process.env.MAWAM_BASE_URL;
const sessionCookie = process.env.MAWAM_SESSION_COOKIE;
const chromeCandidates = [
  "/usr/sbin/google-chrome-stable",
  "/home/farismnrr/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome",
];
const chromeBin = chromeCandidates.find((p) => fs.existsSync(p));

if (!baseUrl || !sessionCookie || !chromeBin) {
  console.error("Missing MAWAM_BASE_URL, MAWAM_SESSION_COOKIE, or Chrome binary");
  process.exit(1);
}

const userDataDir = fs.mkdtempSync("/tmp/mawam-gh-chrome-");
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
    const match = /DevTools listening on (ws:\/\/[^\s]+)/.exec(chunk.toString());
    if (match) {
      wsUrl = match[1];
      clearTimeout(timer);
      resolve();
    }
  };
  chrome.stderr.on("data", onData);
  chrome.stdout.on("data", onData);
});

const targetsRes = await fetch(wsUrl.replace("ws://", "http://").replace(/\/devtools\/browser\/.*/, "/json/list"));
const targets = await targetsRes.json();
const pageTarget = targets.find((t) => t.type === "page") || targets[0];
const ws = new WebSocket(pageTarget.webSocketDebuggerUrl);
await new Promise((resolve, reject) => {
  ws.addEventListener("open", resolve, { once: true });
  ws.addEventListener("error", reject, { once: true });
});

let nextId = 1;
const pending = new Map();
const consoleErrors = [];
let currentPhase = "init";
const phaseRequests = {
  init: [],
  projects_initial: [],
  projects_after_modal: [],
  hc_ide_initial: [],
  hc_ide_after_sc: [],
  lc_studio_initial: [],
  lc_studio_after_sc: [],
};
ws.addEventListener("message", (ev) => {
  const msg = JSON.parse(String(ev.data));
  if (msg.id && pending.has(msg.id)) {
    const { resolve, reject } = pending.get(msg.id);
    pending.delete(msg.id);
    if (msg.error) reject(new Error(msg.error.message));
    else resolve(msg.result);
  } else if (msg.method === "Runtime.exceptionThrown") {
    consoleErrors.push(msg.params?.exceptionDetails?.text || "Runtime exception");
  } else if (msg.method === "Network.requestWillBeSent") {
    const url = msg.params?.request?.url;
    if (url && phaseRequests[currentPhase]) {
      phaseRequests[currentPhase].push(url);
    }
  } else if (msg.method === "Fetch.requestPaused") {
    const reqId = msg.params?.requestId;
    if (reqId) {
      void cdp("Fetch.fulfillRequest", {
        requestId: reqId,
        responseCode: 503,
        responseHeaders: [{ name: "content-type", value: "application/json" }],
        body: Buffer.from(JSON.stringify({ detail: "Injected refresh outage" })).toString("base64"),
      });
    }
  }
});

function assertNoForbiddenRequests(phase, forbiddenSubstrings) {
  const urls = phaseRequests[phase] || [];
  for (const sub of forbiddenSubstrings) {
    const hit = urls.find((u) => u.includes(sub));
    if (hit) {
      throw new Error(`Unexpected eager request in ${phase} matching ${sub}: ${hit}`);
    }
  }
}

function summarizePhase(phase) {
  const urls = phaseRequests[phase] || [];
  const api = urls.filter((u) => u.includes("/api/")).map((u) => new URL(u).pathname);
  const chunks = urls.filter((u) => u.endsWith(".js")).map((u) => new URL(u).pathname.split("/").pop());
  return { total: urls.length, apiCount: api.length, chunkCount: chunks.length, chunks, api };
}

function cdp(method, params = {}) {
  const id = nextId++;
  return new Promise((resolve, reject) => {
    pending.set(id, { resolve, reject });
    ws.send(JSON.stringify({ id, method, params }));
  });
}

async function evalJS(expression) {
  const res = await cdp("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
  if (res.exceptionDetails) throw new Error(JSON.stringify(res.exceptionDetails));
  return res.result?.value;
}

async function waitForText(substr, timeoutMs = 8000) {
  const deadline = Date.now() + timeoutMs;
  let lastBody = "";
  while (Date.now() < deadline) {
    const body = await evalJS("document.body ? document.body.innerText : ''");
    if (typeof body === "string") {
      lastBody = body;
      if (body.includes(substr)) return body;
    }
    await new Promise((r) => setTimeout(r, 150));
  }
  throw new Error(`Timed out waiting for text: ${substr}\nBody tail: ${lastBody.slice(-800)}`);
}

try {
  await cdp("Page.enable");
  await cdp("Runtime.enable");
  await cdp("Network.enable");
  await cdp("Network.setCookie", {
    name: "mawam_session",
    value: sessionCookie,
    url: baseUrl,
    httpOnly: true,
    sameSite: "Lax",
  });

  // 1. Projects page: Import from GitHub button opens modal with alice/demo-app
  currentPhase = "projects_initial";
  await cdp("Page.navigate", { url: `${baseUrl}/projects` });
  await waitForText("Import from GitHub");
  await new Promise((r) => setTimeout(r, 250));
  assertNoForbiddenRequests("projects_initial", ["/mcp-token", "/toolchains", "/github/repos", "/github/installations"]);
  currentPhase = "projects_after_modal";
  await evalJS(`Array.from(document.querySelectorAll('button')).find(b => b.textContent.includes('Import from GitHub')).click()`);
  await waitForText("alice/demo-app");

  // 2. High-Code IDE page: Source Control sidebar opens + staging + real Commit & Push mutation
  currentPhase = "hc_ide_initial";
  await cdp("Page.navigate", { url: `${baseUrl}/projects/hc-browser-1` });
  const deadline = Date.now() + 8000;
  let foundBtn = false;
  while (Date.now() < deadline) {
    foundBtn = await evalJS(`Boolean(document.querySelector('button[aria-label*="Source Control"], button[title*="Source Control"]'))`);
    if (foundBtn) break;
    await new Promise((r) => setTimeout(r, 150));
  }
  if (!foundBtn) {
    const diag = await evalJS(`JSON.stringify({ url: location.href, text: document.body ? document.body.innerText.slice(0, 400) : '' })`);
    throw new Error("Source Control sidebar trigger not found: " + diag);
  }
  await new Promise((r) => setTimeout(r, 250));
  assertNoForbiddenRequests("hc_ide_initial", ["/files/history", "/ide/jobs", "/mcp-token", "/github/history"]);
  currentPhase = "hc_ide_after_sc";
  await evalJS(`document.querySelector('button[aria-label*="Source Control"], button[title*="Source Control"]').click()`);
  const sidebarBody = await waitForText("alice/demo-app");
  if (sidebarBody.includes("ghu_browser_secret_never_leak")) {
    throw new Error("OAuth token leaked into browser DOM");
  }
  await waitForText("README.md");
  // Stage README.md -> persists across sidebar close/reopen -> Local Commit -> Push -> Lazy Graph
  await evalJS(`document.querySelector('button[aria-label="Stage README.md"]').click()`);
  await waitForText("Commit (1)");
  // Close and reopen Source Control sidebar: staged state must persist from backend.
  await evalJS(`document.querySelector('button[aria-label*="Explorer"], button[title*="Explorer"]').click()`);
  await new Promise((r) => setTimeout(r, 150));
  await evalJS(`document.querySelector('button[aria-label*="Source Control"], button[title*="Source Control"]').click()`);
  await waitForText("Commit (1)");

  await evalJS(`(() => {
    const ta = document.querySelector('textarea[placeholder="Message"]');
    const setter = Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, 'value').set;
    setter.call(ta, 'feat: initial commit');
    ta.dispatchEvent(new Event('input', { bubbles: true }));
  })()`);
  await evalJS(`Array.from(document.querySelectorAll('button')).find(b => b.textContent.trim() === 'Commit (1)').click()`);
  await waitForText("Pending Local Commits");
  await waitForText("Push (1)");

  // Graph is collapsed by default -> zero /github/history requests until expanded.
  assertNoForbiddenRequests("hc_ide_after_sc", ["/github/history"]);

  await evalJS(`Array.from(document.querySelectorAll('button')).find(b => b.textContent.trim() === 'Push (1)').click()`);
  await waitForText("r1 · commit_");

  // Expand Source Control Graph -> loads commit history, verifies continuous SVG graph, and loads file diff on demand.
  await evalJS(`Array.from(document.querySelectorAll('button')).find(b => b.textContent.includes('Source Control Graph')).click()`);
  await waitForText("feat: initial commit");
  const hasNode = await evalJS(`Boolean(document.querySelector('[data-testid="git-graph-scroll"] g[data-node-sha="commit_browser_1"]'))`);
  if (!hasNode) {
    throw new Error("Continuous Git Graph node for commit_browser_1 not rendered");
  }
  await evalJS(`Array.from(document.querySelectorAll('button')).find(b => b.textContent.includes('feat: initial commit')).click()`);
  await waitForText("CHANGED FILES (1)");
  await evalJS(`Array.from(document.querySelectorAll('[role="dialog"] button')).find(b => b.textContent.includes('README.md'))?.click()`);
  await waitForText("+# HC Browser");
  await evalJS(`document.querySelector('[role="dialog"] button[aria-label="Close"], [role="dialog"] button:has(svg.lucide-x)')?.click()`);
  await new Promise((r) => setTimeout(r, 200));

  // 2b. Delayed/error refresh while cached status is present -> preserves cached UI + Retry recovers
  await cdp("Fetch.enable", { patterns: [{ urlPattern: "*/api/v1/projects/hc-browser-1/github" }] });
  await evalJS(`document.querySelector('button[title="Fetch & refresh"], button[title="Refresh"]')?.click()`);
  const errBody = await waitForText("Injected refresh outage");
  if (!errBody.includes("alice/demo-app")) {
    throw new Error("Cached GitHub status disappeared on refresh error");
  }
  await cdp("Fetch.disable");
  await evalJS(`Array.from(document.querySelectorAll('button')).find(b => b.textContent.trim() === 'Retry')?.click()`);
  await new Promise((r) => setTimeout(r, 350));
  const recoveredBody = await evalJS("document.body ? document.body.innerText : ''");
  if (recoveredBody.includes("Injected refresh outage")) {
    throw new Error("Refresh error did not clear after Retry");
  }

  // 3. Low-Code Studio page: shared GitHub Source Control trigger opens drawer in Low-Code mode
  currentPhase = "lc_studio_initial";
  await cdp("Page.navigate", { url: `${baseUrl}/projects/lc-browser-1` });
  const lcDeadline = Date.now() + 8000;
  let foundLcBtn = false;
  while (Date.now() < lcDeadline) {
    foundLcBtn = await evalJS(`Boolean(document.querySelector('[data-testid="github-source-control-trigger"]'))`);
    if (foundLcBtn) break;
    await new Promise((r) => setTimeout(r, 150));
  }
  if (!foundLcBtn) {
    throw new Error("Low-Code GitHub trigger not found");
  }
  await new Promise((r) => setTimeout(r, 250));
  assertNoForbiddenRequests("lc_studio_initial", ["/mcp-token", "/migrations", "/dependencies"]);
  currentPhase = "lc_studio_after_sc";
  await evalJS(`document.querySelector('[data-testid="github-source-control-trigger"]').click()`);
  await waitForText("GitHub Source Control");

  if (consoleErrors.length > 0) {
    throw new Error("Console/runtime errors detected: " + consoleErrors.join("; "));
  }
  console.log("NETWORK_METRICS=" + JSON.stringify({
    projects_initial: summarizePhase("projects_initial"),
    hc_ide_initial: summarizePhase("hc_ide_initial"),
    lc_studio_initial: summarizePhase("lc_studio_initial"),
  }));
  console.log("GITHUB_BROWSER_VERIFY_OK");
} finally {
  ws.close();
  chrome.kill("SIGKILL");
  fs.rmSync(userDataDir, { recursive: true, force: true });
}
