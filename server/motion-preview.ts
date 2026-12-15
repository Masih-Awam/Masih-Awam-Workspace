export const motionPreviewHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Motion preview</title>
<style>html,body{margin:0;min-height:100%}#status{position:fixed;inset:auto 8px 8px auto;font:12px system-ui,sans-serif;color:#52525b;background:#fffffff0;border:1px solid #e4e4e7;border-radius:6px;padding:4px 8px;z-index:2147483647}#status:empty{display:none}</style>
</head>
<body>
<div id="root"></div>
<div id="status" role="status"></div>
<script>
(() => {
  const THREE_BASE = "https://cdn.jsdelivr.net/npm/three@0.149.0";
  const GSAP = "https://cdn.jsdelivr.net/npm/gsap@3.12.7/dist/";
  const status = document.getElementById("status");
  const root = document.getElementById("root");
  let ready;
  let cleanup;
  let ctx;
  let blobs = [];

  const say = (text) => { status.textContent = text; };
  const load = (src) => new Promise((resolve, reject) => {
    const el = document.createElement("script");
    el.src = src;
    el.onload = resolve;
    el.onerror = () => reject(new Error("could not load " + src));
    document.head.appendChild(el);
  });
  const libs = () => (ready ??= (async () => {
    await load(GSAP + "gsap.min.js");
    await load(GSAP + "ScrollTrigger.min.js");
    try {
      const [THREE, loader, controls] = await Promise.all([
        import(THREE_BASE + "/+esm"),
        import(THREE_BASE + "/examples/jsm/loaders/GLTFLoader.js/+esm"),
        import(THREE_BASE + "/examples/jsm/controls/OrbitControls.js/+esm"),
      ]);
      return { THREE, GLTFLoader: loader.GLTFLoader, OrbitControls: controls.OrbitControls };
    } catch (err) {
      console.error("[MotionLibs]", err);
      return {};
    }
  })());

  function stop() {
    try { if (typeof cleanup === "function") cleanup(); } catch (_) {}
    cleanup = undefined;
    ctx?.revert();
    ctx = undefined;
    for (const url of blobs) URL.revokeObjectURL(url);
    blobs = [];
  }

  function withAssets(text, map) {
    let out = text;
    for (const [from, to] of map) out = out.split(from).join(to);
    return out;
  }

  async function show(msg) {
    stop();
    const map = [];
    for (const asset of msg.assets || []) {
      const url = URL.createObjectURL(new Blob([asset.data], { type: asset.type || "application/octet-stream" }));
      blobs.push(url);
      map.push([asset.url, url]);
    }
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

    const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (!msg.script || !msg.script.trim()) { say("This project has no page script."); return; }
    if (reduced) { say("Reduced motion is on: the page script does not run, as in the published app."); return; }
    say("Loading Three.js and GSAP...");
    const extra = await libs();
    say("");
    const gsap = window.gsap;
    const ScrollTrigger = window.ScrollTrigger;
    if (gsap && ScrollTrigger) gsap.registerPlugin(ScrollTrigger);
    const script = withAssets(msg.script, map);
    try {
      const run = new Function("root", "libs", script);
      const exec = () => {
        cleanup = run(root, { THREE: extra.THREE, gsap, ScrollTrigger, GLTFLoader: extra.GLTFLoader, OrbitControls: extra.OrbitControls, scroller: undefined });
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

  addEventListener("message", (event) => {
    if (event.source !== parent) return;
    const msg = event.data;
    if (!msg || msg.type !== "ma-motion") return;
    void show(msg);
  });
  parent.postMessage({ type: "ma-motion-ready" }, "*");
})();
</script>
</body>
</html>`;
