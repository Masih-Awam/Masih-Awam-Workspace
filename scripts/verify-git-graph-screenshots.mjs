import http from "node:http";
import fs from "node:fs";
import path from "node:path";
import { spawn } from "node:child_process";

const args = process.argv.slice(2);
const outIdx = args.indexOf("--out-dir");
const outDir = outIdx >= 0 && args[outIdx + 1] ? path.resolve(args[outIdx + 1]) : path.resolve("tmp/git-graph-screenshots");
fs.mkdirSync(outDir, { recursive: true });

const distDir = path.resolve("apps/dist");
const chromeCandidates = [
  "/usr/sbin/google-chrome-stable",
  "/usr/bin/google-chrome",
  "/home/farismnrr/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome",
];
const chromeBin = chromeCandidates.find((p) => fs.existsSync(p));
if (!chromeBin || !fs.existsSync(path.join(distDir, "index.html"))) {
  console.error("Missing Chrome binary or apps/dist/index.html. Run npm --prefix apps run build first.");
  process.exit(1);
}

const mimeTypes = {
  ".html": "text/html; charset=utf-8",
  ".js": "application/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".json": "application/json; charset=utf-8",
  ".woff2": "font/woff2",
};

let fixtureMode = "linear";

const linearCommits = [
  {
    sha: "c300000000000000000000000000000000000003",
    shortSha: "c300000",
    message: "feat(auth): enforce pinned branch verification",
    authorName: "QA Author",
    authorLogin: "qa-author",
    timestamp: "2026-12-26T10:15:00Z",
    parents: ["c200000000000000000000000000000000000002"],
    refs: ["HEAD", "origin/main", "synced"],
  },
  {
    sha: "c200000000000000000000000000000000000002",
    shortSha: "c200000",
    message: "fix(store): atomic staging ledger transaction",
    authorName: "QA Author",
    authorLogin: "qa-author",
    timestamp: "2026-12-26T09:30:00Z",
    parents: ["c100000000000000000000000000000000000001"],
    refs: [],
  },
  {
    sha: "c100000000000000000000000000000000000001",
    shortSha: "c100000",
    message: "chore: initial workspace repository baseline",
    authorName: "QA Author",
    authorLogin: "qa-author",
    timestamp: "2026-12-26T08:00:00Z",
    parents: [],
    refs: [],
  },
];

const forkMergeCommits = [
  {
    sha: "local_pending_1",
    shortSha: "local_pe",
    message: "wip(local): stage and commit offline graph legend",
    authorName: "Local Workspace",
    timestamp: "2026-12-26T12:10:00Z",
    parents: ["m100000000000000000000000000000000000001"],
    pending: true,
    localId: "local_pending_1",
    refs: ["local/pending"],
  },
  {
    sha: "m100000000000000000000000000000000000001",
    shortSha: "m100000",
    message: "Merge branch 'feat/sc-graph' into main",
    authorName: "QA Author",
    authorLogin: "qa-author",
    timestamp: "2026-12-26T11:45:00Z",
    parents: ["c200000000000000000000000000000000000002", "f200000000000000000000000000000000000002"],
    refs: ["HEAD", "origin/main", "synced"],
  },
  {
    sha: "f200000000000000000000000000000000000002",
    shortSha: "f200000",
    message: "feat(graph): add continuous SVG lane routing",
    authorName: "Feature Dev",
    authorLogin: "feature-dev",
    timestamp: "2026-12-26T11:20:00Z",
    parents: ["f100000000000000000000000000000000000001"],
    refs: ["origin/feat/sc-graph"],
  },
  {
    sha: "c200000000000000000000000000000000000002",
    shortSha: "c200000",
    message: "fix(policy): block secret payloads on push",
    authorName: "QA Author",
    authorLogin: "qa-author",
    timestamp: "2026-12-26T11:05:00Z",
    parents: ["c100000000000000000000000000000000000001"],
    refs: [],
  },
  {
    sha: "f100000000000000000000000000000000000001",
    shortSha: "f100000",
    message: "test(graph): add DAG topology layout assertions",
    authorName: "Feature Dev",
    authorLogin: "feature-dev",
    timestamp: "2026-12-26T10:40:00Z",
    parents: ["c100000000000000000000000000000000000001"],
    refs: [],
  },
  {
    sha: "c100000000000000000000000000000000000001",
    shortSha: "c100000",
    message: "chore: initial workspace repository baseline",
    authorName: "QA Author",
    authorLogin: "qa-author",
    timestamp: "2026-12-26T08:00:00Z",
    parents: ["c000000000000000000000000000000000000000"],
    refs: [],
  },
  {
    sha: "c000000000000000000000000000000000000000",
    shortSha: "c000000",
    message: "init: bootstrap repository structure",
    authorName: "QA Author",
    authorLogin: "qa-author",
    timestamp: "2026-12-25T18:00:00Z",
    parents: ["outside000000000000000000000000000000000"],
    refs: [],
  },
];

const projObj = {
  id: "hc-synth-1",
  name: "Synth Graph Demo",
  description: "Synthetic Git Graph demo",
  kind: "frontend",
  stackId: "react-vite",
  authoringMode: "highcode",
  colorId: "blue",
  folders: [],
  elements: [],
  createdAt: "2026-12-26T00:00:00Z",
  updatedAt: "2026-12-26T00:00:00Z",
  rev: 1,
};

const server = http.createServer((req, res) => {
  const url = new URL(req.url || "/", "http://127.0.0.1");
  const p = url.pathname;
  if (p.startsWith("/api/v1/")) {
    res.setHeader("content-type", "application/json; charset=utf-8");
    if (p === "/api/v1/me" || p === "/api/v1/auth/me") {
      res.end(JSON.stringify({ sub: "u1", email: "qa@example.com", name: "QA User", emailVerified: true }));
      return;
    }
    if (p === "/api/v1/projects") {
      res.end(JSON.stringify([projObj]));
      return;
    }
    if (p === "/api/v1/projects/hc-synth-1") {
      res.end(JSON.stringify(projObj));
      return;
    }
    if (p === "/api/v1/projects/hc-synth-1/github") {
      const isFork = fixtureMode === "fork_merge";
      const headSha = isFork ? "m100000000000000000000000000000000000001" : "c300000000000000000000000000000000000003";
      res.end(JSON.stringify({
        projectId: "hc-synth-1",
        authoringMode: "highcode",
        connection: { configured: true, connected: true, status: "connected", authMode: "device", user: { id: 1, login: "qa-user", name: "QA User" } },
        linked: true,
        binding: {
          projectId: "hc-synth-1", installationId: 1, repoId: 101, owner: "example-org",
          repoName: "synth-graph-demo", fullName: "example-org/synth-graph-demo",
          private: false, defaultBranch: "main", branch: "main",
          lastSyncedCommitSha: headSha, lastSyncedLocalRev: 1, status: "linked",
        },
        syncState: isFork ? "outgoing" : "in_sync",
        localRevision: isFork ? 3 : 1,
        localDigest: "sha256:synth",
        remoteHeadSha: headSha,
        hasLocalChanges: isFork,
        hasRemoteChanges: false,
        stagedDiffs: [],
        unstagedDiffs: [],
        pendingCommits: isFork ? [{
          id: "local_pending_1", seq: 1, message: "wip(local): stage and commit offline graph legend",
          authorName: "Local Workspace", authorLogin: "qa-user", fileCount: 1,
          contentDigest: "d1", status: "pending", createdAt: "2026-12-26T12:10:00Z",
        }] : [],
        outgoingWarnings: [],
        unchangedWarnings: [],
        warnings: [],
        publishPolicyNote: "",
      }));
      return;
    }
    if (p === "/api/v1/projects/hc-synth-1/github/history") {
      const isFork = fixtureMode === "fork_merge";
      res.end(JSON.stringify({
        branch: "main",
        scope: isFork ? "all" : "branch",
        commits: isFork ? forkMergeCommits : linearCommits,
        page: 1,
        perPage: 20,
        hasMore: isFork,
        ancestryTruncated: isFork,
        totalBranches: isFork ? 2 : 1,
        includedBranches: isFork ? ["main", "feat/sc-graph"] : ["main"],
        pinnedRefs: isFork ? { main: "m100000000000000000000000000000000000001", "feat/sc-graph": "f200000000000000000000000000000000000002" } : { main: "c300000000000000000000000000000000000003" },
        remoteStatus: "ok",
      }));
      return;
    }
    res.end(JSON.stringify({}));
    return;
  }
  let filePath = path.join(distDir, p === "/" ? "index.html" : p);
  if (!fs.existsSync(filePath) || fs.statSync(filePath).isDirectory()) filePath = path.join(distDir, "index.html");
  res.setHeader("content-type", mimeTypes[path.extname(filePath)] || "application/octet-stream");
  fs.createReadStream(filePath).pipe(res);
});

await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
const { port } = server.address();
const baseUrl = `http://127.0.0.1:${port}`;
const userDataDir = fs.mkdtempSync("/tmp/mawam-graph-shot-");
const chrome = spawn(chromeBin, ["--headless=new", "--no-sandbox", "--disable-gpu", "--remote-debugging-port=0", `--user-data-dir=${userDataDir}`, "--window-size=1280,820", "about:blank"], { stdio: ["ignore", "pipe", "pipe"] });

let wsUrl = "";
await new Promise((resolve, reject) => {
  const timer = setTimeout(() => reject(new Error("Timed out waiting for Chrome DevTools WS")), 10000);
  const onData = (chunk) => {
    const match = /DevTools listening on (ws:\/\/[^\s]+)/.exec(chunk.toString());
    if (match) { wsUrl = match[1]; clearTimeout(timer); resolve(); }
  };
  chrome.stderr.on("data", onData);
  chrome.stdout.on("data", onData);
});

const targets = await (await fetch(wsUrl.replace("ws://", "http://").replace(/\/devtools\/browser\/.*/, "/json/list"))).json();
const ws = new WebSocket((targets.find((t) => t.type === "page") || targets[0]).webSocketDebuggerUrl);
await new Promise((resolve, reject) => { ws.addEventListener("open", resolve, { once: true }); ws.addEventListener("error", reject, { once: true }); });

let nextId = 1;
const pending = new Map();
ws.addEventListener("message", (ev) => {
  const msg = JSON.parse(String(ev.data));
  if (msg.id && pending.has(msg.id)) {
    const { resolve, reject } = pending.get(msg.id);
    pending.delete(msg.id);
    if (msg.error) reject(new Error(msg.error.message)); else resolve(msg.result);
  }
});
const cdp = (method, params = {}) => new Promise((resolve, reject) => { const id = nextId++; pending.set(id, { resolve, reject }); ws.send(JSON.stringify({ id, method, params })); });
const evalJs = async (expression) => {
  const res = await cdp("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
  if (res.exceptionDetails) throw new Error(`JS error: ${JSON.stringify(res.exceptionDetails)}`);
  return res.result?.value;
};
const waitFor = async (fnExpr, timeoutMs = 10000) => {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    const val = await evalJs(fnExpr);
    if (val) return val;
    await new Promise((r) => setTimeout(r, 150));
  }
  throw new Error(`Timed out waiting for ${fnExpr}`);
};

try {
  await cdp("Page.enable");
  await cdp("Runtime.enable");
  await cdp("Page.navigate", { url: `${baseUrl}/projects/hc-synth-1` });
  await waitFor(`(() => { const b = document.querySelector('button[aria-label*="Source Control"], button[title*="Source Control"]'); if (!b) return false; b.click(); return true; })()`);
  await waitFor(`(() => { const b = Array.from(document.querySelectorAll('button')).find(x => x.textContent?.includes('Source Control Graph')); if (!b) return false; b.click(); return true; })()`);

  const linearStats = await waitFor(`(() => {
    const sc = document.querySelector('[data-testid="git-graph-scroll"]');
    if (!sc) return false;
    const paths = Array.from(sc.querySelectorAll('svg path[data-from-sha][data-to-sha]'));
    const nodes = Array.from(sc.querySelectorAll('g[data-node-sha]'));
    const rows = Array.from(sc.querySelectorAll('[data-commit-sha]'));
    if (paths.length < 2 || nodes.length < 3) return false;
    const maxDelta = Math.max(...nodes.map(n => { const r = rows.find(x => x.getAttribute('data-commit-sha') === n.getAttribute('data-node-sha')); return r ? Math.abs((n.getBoundingClientRect().top + n.getBoundingClientRect().height / 2) - (r.getBoundingClientRect().top + r.getBoundingClientRect().height / 2)) : 999; }));
    return { paths: paths.length, nodes: nodes.length, maxDelta };
  })()`);
  if (linearStats.maxDelta > 4) throw new Error(`Linear misalignment: ${linearStats.maxDelta}`);
  fs.writeFileSync(path.join(outDir, "graph_linear.png"), Buffer.from((await cdp("Page.captureScreenshot", { format: "png" })).data, "base64"));

  fixtureMode = "fork_merge";
  await evalJs(`document.querySelector('button[title*="Refresh graph"]')?.click()`);
  const forkStats = await waitFor(`(() => {
    const sc = document.querySelector('[data-testid="git-graph-scroll"]');
    if (!sc || !document.body.innerText.includes('local/pending') || !document.body.innerText.includes('origin/feat/sc-graph')) return false;
    const paths = Array.from(sc.querySelectorAll('svg path[data-from-sha][data-to-sha]'));
    const nodes = Array.from(sc.querySelectorAll('g[data-node-sha]'));
    const rows = Array.from(sc.querySelectorAll('[data-commit-sha]'));
    if (nodes.length < 7) return false;
    const maxDelta = Math.max(...nodes.map(n => { const r = rows.find(x => x.getAttribute('data-commit-sha') === n.getAttribute('data-node-sha')); return r ? Math.abs((n.getBoundingClientRect().top + n.getBoundingClientRect().height / 2) - (r.getBoundingClientRect().top + r.getBoundingClientRect().height / 2)) : 999; }));
    return { paths: paths.length, nodes: nodes.length, strokeColors: new Set(paths.map(p => p.getAttribute('stroke'))).size, maxDelta };
  })()`);
  if (forkStats.strokeColors < 2 || forkStats.maxDelta > 4) throw new Error(`Fork+merge check failed: ${JSON.stringify(forkStats)}`);
  fs.writeFileSync(path.join(outDir, "graph_fork_merge_pending.png"), Buffer.from((await cdp("Page.captureScreenshot", { format: "png" })).data, "base64"));

  await cdp("Emulation.setDeviceMetricsOverride", { width: 1120, height: 460, deviceScaleFactor: 1, mobile: false });
  await new Promise((r) => setTimeout(r, 300));
  const scrollStats = await evalJs(`(() => {
    const sc = document.querySelector('[data-testid="git-graph-scroll"]');
    if (!sc) return null;
    sc.scrollTop = sc.scrollHeight;
    const nodes = Array.from(sc.querySelectorAll('g[data-node-sha]'));
    const rows = Array.from(sc.querySelectorAll('[data-commit-sha]'));
    const maxDelta = Math.max(...nodes.map(n => { const r = rows.find(x => x.getAttribute('data-commit-sha') === n.getAttribute('data-node-sha')); return r ? Math.abs((n.getBoundingClientRect().top + n.getBoundingClientRect().height / 2) - (r.getBoundingClientRect().top + r.getBoundingClientRect().height / 2)) : 999; }));
    return { scrollTop: sc.scrollTop, scrollHeight: sc.scrollHeight, clientHeight: sc.clientHeight, maxDelta };
  })()`);
  if (!scrollStats || scrollStats.maxDelta > 4) throw new Error(`Scroll misalignment: ${JSON.stringify(scrollStats)}`);
  fs.writeFileSync(path.join(outDir, "graph_narrow_scrolled.png"), Buffer.from((await cdp("Page.captureScreenshot", { format: "png" })).data, "base64"));
  console.log(JSON.stringify({ linearStats, forkStats, scrollStats, status: "SCREENSHOTS_CAPTURED_OK" }));
} finally {
  ws.close();
  chrome.kill();
  server.close();
  try { fs.rmSync(userDataDir, { recursive: true, force: true }); } catch {}
}
