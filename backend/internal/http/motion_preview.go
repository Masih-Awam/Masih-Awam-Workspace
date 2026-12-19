package httpapi

import "github.com/gofiber/fiber/v2"

// motionPreviewCSP is the policy of the motion preview frame. A page script is code a person (or an assistant) wrote, so it
// must never run with the Studio's own privileges: the frame is sandboxed into an opaque origin (no cookies, no storage, no
// reach into the Studio), may run script and evaluate the page script, and may load only Three.js and GSAP from the pinned
// CDN. It can fetch nothing: assets arrive from the Studio as bytes and are shown from blob: URLs.
const motionPreviewCSP = "sandbox allow-scripts; default-src 'none'; " +
	"script-src 'unsafe-inline' 'unsafe-eval' 'wasm-unsafe-eval' https://cdn.jsdelivr.net; " +
	"style-src 'unsafe-inline' https://fonts.googleapis.com; " +
	"font-src data: blob: https://fonts.gstatic.com; " +
	"img-src data: blob: https:; media-src data: blob: https:; " +
	"connect-src blob: data: https://cdn.jsdelivr.net; worker-src blob:; " +
	"frame-ancestors 'self'; base-uri 'none'; form-action 'none'; object-src 'none'"

// motionPreviewHTML runs the page script of a project the way the published app does: the same `root` and `libs`
// contract (THREE, gsap, ScrollTrigger, GLTFLoader, OrbitControls), inside gsap.context, nothing when the visitor prefers
// reduced motion. The Studio sends the screen it drew (markup, styles) and the script by postMessage.
const motionPreviewHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Motion preview</title>
<style>html,body{margin:0;min-height:100%;scroll-behavior:smooth}#status{position:fixed;inset:auto 12px 12px auto;font:12px system-ui,sans-serif;color:var(--foreground,#fafafa);background:var(--card,#18181b);border:1px solid var(--border,#27272a);border-radius:8px;padding:8px 12px;box-shadow:0 8px 24px rgba(0,0,0,.35);z-index:2147483647}#status:empty{display:none}</style>
</head>
<body>
<div id="root"></div>
<div id="status" role="status"></div>
<script>
(() => {
  const THREE_BASE = "https://cdn.jsdelivr.net/npm/three@0.187.0";
  const GSAP = "https://cdn.jsdelivr.net/npm/gsap@3.15.1/dist/";
  const status = document.getElementById("status");
  const root = document.getElementById("root");
  let ready;
  let cleanup;
  let ctx;
  let blobs = [];
  let activeMap = [];

  let sayTimer;
  const say = (text, ms) => {
    status.textContent = text;
    if (sayTimer) clearTimeout(sayTimer);
    if (ms) sayTimer = setTimeout(() => { status.textContent = ""; }, ms);
  };
  root.addEventListener("click", (ev) => {
    const el = ev.target && ev.target.closest ? ev.target.closest("button, a, [role='button']") : null;
    if (!el) return;
    const actionId = el.getAttribute("data-ma-action");
    if (actionId) {
      parent.postMessage({ type: "ma-action", actionId }, "*");
    }
    const href = (el.getAttribute("data-href") || el.getAttribute("href") || "").trim();
    if (href.startsWith("#")) {
      const id = href.slice(1);
      const target = id ? document.getElementById(id) : null;
      if (target) {
        ev.preventDefault();
        target.scrollIntoView({ behavior: "smooth" });
      } else {
        say('"' + ((el.textContent || "Link").trim()) + '" works — placeholder link (' + href + '), no target screen yet.', 2800);
      }
      return;
    }
    if (!el.id && !actionId && !el.closest("form") && !el.getAttribute("data-nav-item") && !el.getAttribute("data-slot")?.includes("switch")) {
      say('"' + ((el.textContent || "Button").trim()) + '" works — no action or screen linked yet.', 2800);
    }
  });
  const load = (src) => new Promise((resolve, reject) => {
    const el = document.createElement("script");
    el.src = src;
    el.onload = resolve;
    el.onerror = () => reject(new Error("could not load " + src));
    document.head.appendChild(el);
  });
  const libs = () => (ready ??= (async () => {
    await load(GSAP + "gsap.min.js");
    await Promise.all([
      load(GSAP + "ScrollTrigger.min.js"),
      load(GSAP + "Flip.min.js"),
      load(GSAP + "SplitText.min.js"),
    ]);
    try {
      const [THREE, loader, draco, controls] = await Promise.all([
        import(THREE_BASE + "/+esm"),
        import(THREE_BASE + "/examples/jsm/loaders/GLTFLoader.js/+esm"),
        import(THREE_BASE + "/examples/jsm/loaders/DRACOLoader.js/+esm"),
        import(THREE_BASE + "/examples/jsm/controls/OrbitControls.js/+esm"),
      ]);
      const [envRes, roundedRes] = await Promise.allSettled([
        import(THREE_BASE + "/examples/jsm/environments/RoomEnvironment.js/+esm"),
        import(THREE_BASE + "/examples/jsm/geometries/RoundedBoxGeometry.js/+esm"),
      ]);
      return {
        THREE,
        GLTFLoader: loader.GLTFLoader,
        DRACOLoader: draco.DRACOLoader,
        OrbitControls: controls.OrbitControls,
        RoomEnvironment: envRes.status === "fulfilled" ? envRes.value.RoomEnvironment : undefined,
        RoundedBoxGeometry: roundedRes.status === "fulfilled" ? roundedRes.value.RoundedBoxGeometry : undefined,
      };
    } catch (err) {
      console.error("[MotionLibs]", err);
      return {};
    }
  })());

  function stop() {
    try { if (typeof cleanup === "function") cleanup(); } catch (_) { /* ignore cleanup errors */ }
    cleanup = undefined;
    ctx?.revert();
    ctx = undefined;
    for (const url of blobs) URL.revokeObjectURL(url);
    blobs = [];
  }

  // The Studio sends asset bytes; each becomes a blob: URL here, and the asset's address in the markup, styles and script is replaced.
  function withAssets(text, map) {
    let out = text;
    for (const [from, to] of map) out = out.split(from).join(to);
    return out;
  }

  async function show(msg) {
    stop();
    const map = [];
    const entries = [];
    for (const asset of msg.assets || []) {
      const url = URL.createObjectURL(new Blob([asset.data], { type: asset.type || "application/octet-stream" }));
      blobs.push(url);
      map.push([asset.url, url]);
      entries.push({ url: asset.url, blobUrl: url, name: asset.name || "", fileName: asset.fileName || "" });
    }
    activeMap = map;
    for (const attr of Object.keys(msg.htmlAttributes || {})) document.documentElement.setAttribute(attr, msg.htmlAttributes[attr]);
    for (const old of document.head.querySelectorAll("[data-ma-copied]")) old.remove();
    const holder = document.createElement("div");
    holder.innerHTML = withAssets(msg.head || "", map);
    for (const node of [...holder.children]) {
      node.setAttribute("data-ma-copied", "1");
      document.head.appendChild(node);
    }
    document.body.className = msg.bodyClass || "";
    root.innerHTML = withAssets(msg.body || "", map);
    root.querySelectorAll("img").forEach((img) => {
      const reveal = () => {
        img.classList.remove("opacity-0");
        img.classList.add("opacity-100");
        const sk = img.parentElement && img.parentElement.querySelector('[data-slot="image-skeleton"]');
        if (sk) sk.remove();
      };
      if (img.complete && img.naturalWidth > 0) reveal();
      else {
        img.addEventListener("load", reveal, { once: true });
        img.addEventListener("error", reveal, { once: true });
      }
    });

    const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (!msg.script || !msg.script.trim()) { say("This project has no page script."); return; }
    say("Loading Three.js and GSAP...");
    const extra = await libs();
    say("");
    const gsap = window.gsap;
    const ScrollTrigger = window.ScrollTrigger;
    const Flip = window.Flip;
    const SplitText = window.SplitText;
    if (gsap) {
      const plugins = [ScrollTrigger, Flip, SplitText].filter(Boolean);
      if (plugins.length > 0) gsap.registerPlugin(...plugins);
    }
    const loadAsset = (nameOrUrl) => {
      const key = String(nameOrUrl || "").trim();
      if (!key) return "";
      for (const entry of entries) {
        if (
          entry.url === key ||
          entry.blobUrl === key ||
          (entry.fileName && entry.fileName === key) ||
          (entry.name && entry.name === key) ||
          entry.url.endsWith("/" + key)
        ) {
          return entry.blobUrl;
        }
      }
      if (/^(?:blob:|data:|https?:\/\/|\/)/i.test(key)) return key;
      return "";
    };
    const script = withAssets(msg.script, map);
    try {
      const run = new Function("root", "libs", script);
      const exec = () => {
        cleanup = run(root, {
          THREE: extra.THREE,
          gsap,
          ScrollTrigger,
          Flip,
          SplitText,
          GLTFLoader: extra.GLTFLoader,
          DRACOLoader: extra.DRACOLoader,
          OrbitControls: extra.OrbitControls,
          RoomEnvironment: extra.RoomEnvironment,
          RoundedBoxGeometry: extra.RoundedBoxGeometry,
          reducedMotion: reduced,
          loadAsset,
          scroller: undefined,
        });
      };
      if (gsap && typeof gsap.context === "function") ctx = gsap.context(exec, root);
      else exec();
      ScrollTrigger?.refresh?.();
      requestAnimationFrame(() => ScrollTrigger?.refresh?.());
    } catch (err) {
      console.error("[MotionScript]", err);
      say("The page script failed: " + (err && err.message ? err.message : String(err)));
    }
  }

  function syncDom(bodyHtml) {
    if (!bodyHtml) return;
    const tpl = document.createElement("template");
    tpl.innerHTML = withAssets(bodyHtml, activeMap);
    const nextMap = new Map();
    tpl.content.querySelectorAll("[data-ma-wid]").forEach((el) => {
      const id = el.getAttribute("data-ma-wid");
      if (id) nextMap.set(id, el);
    });
    root.querySelectorAll("[data-ma-wid]").forEach((cur) => {
      if (cur.querySelector("canvas") || cur.closest("canvas")) return;
      const wid = cur.getAttribute("data-ma-wid");
      const nxt = wid ? nextMap.get(wid) : null;
      if (!nxt) return;
      if (cur.className !== nxt.className) cur.className = nxt.className;
      for (const attr of ["aria-pressed", "data-variant", "disabled"]) {
        const val = nxt.getAttribute(attr);
        if (val === null) cur.removeAttribute(attr);
        else cur.setAttribute(attr, val);
      }
      if (cur.children.length === 0 && nxt.children.length === 0 && cur.textContent !== nxt.textContent) {
        cur.textContent = nxt.textContent;
      }
    });
  }

  addEventListener("message", (event) => {
    if (event.source !== parent) return;
    const msg = event.data;
    if (!msg) return;
    if (msg.type === "ma-motion") void show(msg);
    else if (msg.type === "ma-dom-sync") syncDom(msg.body);
  });
  parent.postMessage({ type: "ma-motion-ready" }, "*");
})();
</script>
</body>
</html>
`

// motionPreview serves the sandboxed frame the Studio draws a screen's motion in. It holds no project data and no secret.
func (s *server) motionPreview(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/html; charset=utf-8")
	c.Set("Content-Security-Policy", motionPreviewCSP)
	c.Set("X-Frame-Options", "SAMEORIGIN")
	c.Set("Cache-Control", "no-store")
	return c.SendString(motionPreviewHTML)
}
