package httpapi

import (
	"encoding/json"
	"strings"
)

var previewShellHTML string

func init() {
	safeHelper := "<script>" + strings.ReplaceAll(previewFrameHelperJS, "</script>", `<\/script>`) + "</script>"
	encodedHelper, _ := json.Marshal(safeHelper)
	previewShellHTML = strings.Replace(previewShellTemplate, "__FRAME_HELPER_JSON__", string(encodedHelper), 1)
}

const previewShellTemplate = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>UI/UX Live Preview</title>
    <style>
      html, body { margin: 0; padding: 0; width: 100%; height: 100%; overflow: hidden; background: #ffffff; }
      #frame { width: 100%; height: 100%; border: 0; display: block; }
    </style>
  </head>
  <body>
    <iframe id="frame" title="UI/UX Live Preview"></iframe>
    <script>
      (function () {
        var frame = document.getElementById("frame");
        var frameHelper = __FRAME_HELPER_JSON__;
        var annotateEnabled = false;
        var parentOrigin = null;
        var outboundTypes = {
          "preview-navigate": 1,
          "preview-annotate-pick": 1,
          "preview-timeline-ready": 1,
          "preview-timeline-tick": 1,
          "preview-record-complete": 1,
          "preview-record-error": 1,
          "preview-snapshot-body-result": 1
        };
        var forwardToFrameTypes = {
          "preview-timeline-seek": 1,
          "preview-timeline-play": 1,
          "preview-timeline-pause": 1,
          "preview-timeline-aspect": 1,
          "preview-record-canvas": 1,
          "preview-snapshot-body": 1
        };
        function postToParent(msg, transfer) {
          if (window.parent && window.parent !== window) {
            var target = parentOrigin || "*";
            if (transfer) {
              window.parent.postMessage(msg, target, transfer);
            } else {
              window.parent.postMessage(msg, target);
            }
          }
        }
        function postToFrame(msg) {
          if (frame && frame.contentWindow) {
            frame.contentWindow.postMessage(msg, "*");
          }
        }
        function rewritePreviewNav(html) {
          var rewritten = html.replace(/<script\b([^>]*)>([\s\S]*?)<\/script>/gi, function (full, attrs, code) {
            if (/\bsrc\s*=/i.test(attrs)) return full;
            var next = code
              .replace(/(?:window\.)?location\.href\s*=\s*([^;\r\n}]+)/g, "window.__previewNav($1)")
              .replace(/(?:window\.)?location\.(?:assign|replace)\s*\(/g, "window.__previewNav(");
            return "<script" + attrs + ">" + next + "<\/script>";
          });
          if (/<head\b[^>]*>/i.test(rewritten)) {
            return rewritten.replace(/<head\b[^>]*>/i, function (m) { return m + frameHelper; });
          }
          return frameHelper + rewritten;
        }
        window.addEventListener("message", function (event) {
          var data = event.data;
          if (!data || typeof data.type !== "string") return;
          if (event.source === frame.contentWindow) {
            if (data.type === "preview-frame-ready") {
              if (annotateEnabled) postToFrame({ type: "annotate-mode", enabled: true });
              return;
            }
            if (!outboundTypes[data.type]) return;
            if (data.type === "preview-record-complete" && data.buffer instanceof ArrayBuffer) {
              postToParent(data, [data.buffer]);
            } else {
              postToParent(data);
            }
            return;
          }
          if (event.source !== window.parent) return;
          if (!parentOrigin && typeof event.origin === "string" && /^https?:\/\//i.test(event.origin)) {
            parentOrigin = event.origin;
          }
          if (data.type === "preview-ping") {
            postToParent({ type: "preview-shell-ready" });
            return;
          }
          if (data.type === "annotate-mode") {
            annotateEnabled = Boolean(data.enabled);
            postToFrame({ type: "annotate-mode", enabled: annotateEnabled });
            return;
          }
          if (forwardToFrameTypes[data.type]) {
            postToFrame(data);
            return;
          }
          if (data.type === "render" && typeof data.html === "string") {
            frame.srcdoc = rewritePreviewNav(data.html);
          }
        });
        postToParent({ type: "preview-shell-ready" });
      })();
    </script>
  </body>
</html>
`

const previewFrameHelperJS = `(function () {
  var annotateEnabled = false;
  var tlRaf = 0;
  var tlLastPost = 0;
  var tlAnnounced = false;
  var localMem = Object.create(null);

  function postToShell(msg, transfer) {
    if (window.parent && window.parent !== window) {
      if (transfer) {
        window.parent.postMessage(msg, "*", transfer);
      } else {
        window.parent.postMessage(msg, "*");
      }
    }
  }

  window.__previewNav = function (h) {
    var s = String(h == null ? "" : h);
    if (/^javascript:/i.test(s)) return;
    if (!s || s.charAt(0) === "#" || /^(https?:|mailto:|tel:)/i.test(s)) {
      if (s) location.assign(s);
      return;
    }
    postToShell({ type: "preview-navigate", href: s });
  };

  window.__mawamStore = {
    get: function (k, fb) {
      if (Object.prototype.hasOwnProperty.call(localMem, k)) return JSON.parse(JSON.stringify(localMem[k]));
      try {
        var raw = localStorage.getItem("mawam_proto_" + k);
        if (raw != null) {
          var parsed = JSON.parse(raw);
          localMem[k] = parsed;
          return parsed;
        }
      } catch (_) {}
      return fb;
    },
    set: function (k, v) {
      var copy = JSON.parse(JSON.stringify(v));
      localMem[k] = copy;
      try { localStorage.setItem("mawam_proto_" + k, JSON.stringify(copy)); } catch (_) {}
      return copy;
    },
    update: function (k, fb, fn) {
      return this.set(k, fn(this.get(k, fb)));
    },
    reset: function (k) {
      delete localMem[k];
      try { localStorage.removeItem("mawam_proto_" + k); } catch (_) {}
    }
  };

  function isRelative(href) {
    return href && !href.startsWith("#") && !/^(https?:|mailto:|tel:|javascript:)/i.test(href);
  }

  function getTimeline() {
    try {
      var tl = window.__mawamTimeline;
      return tl && typeof tl.seek === "function" ? tl : null;
    } catch (_) { return null; }
  }
  function readTimelineTime(tl) {
    try { return typeof tl.getTime === "function" ? (Number(tl.getTime()) || 0) : 0; } catch (_) { return 0; }
  }
  function readTimelinePaused(tl) {
    try { return typeof tl.isPaused === "function" ? Boolean(tl.isPaused()) : false; } catch (_) { return false; }
  }
  function startTickLoop() {
    if (tlRaf) cancelAnimationFrame(tlRaf);
    function tick(now) {
      var tl = getTimeline();
      if (!tl || readTimelinePaused(tl)) { tlRaf = 0; return; }
      if (now - tlLastPost >= 50) {
        tlLastPost = now;
        postToShell({ type: "preview-timeline-tick", time: readTimelineTime(tl), paused: false });
      }
      tlRaf = requestAnimationFrame(tick);
    }
    tlRaf = requestAnimationFrame(tick);
  }
  function announceTimeline() {
    if (tlAnnounced) return;
    var tl = getTimeline();
    if (!tl) return;
    tlAnnounced = true;
    var duration = Math.max(0.5, Number(tl.duration) || 5);
    var fps = Math.max(1, Number(tl.fps) || 30);
    var aspect = typeof tl.aspect === "string" ? tl.aspect : null;
    var paused = readTimelinePaused(tl);
    postToShell({
      type: "preview-timeline-ready",
      duration: duration,
      fps: fps,
      aspect: aspect,
      supportsMultiAspect: typeof tl.setAspect === "function",
      time: readTimelineTime(tl),
      paused: paused
    });
    if (!paused) startTickLoop();
  }

  function escapeIdent(v) {
    return String(v).replace(/[^a-zA-Z0-9_-]/g, function (c) { return "\\" + c; });
  }
  function buildSelector(el) {
    var id = el.getAttribute && el.getAttribute("id");
    if (id && id.trim()) return "#" + escapeIdent(id.trim());
    var tid = el.getAttribute && el.getAttribute("data-testid");
    if (tid && tid.trim()) return '[data-testid="' + tid.trim().replace(/"/g, '\\"') + '"]';
    var parts = [];
    var cur = el;
    while (cur && cur.nodeType === 1 && parts.length < 4) {
      var tag = cur.tagName.toLowerCase();
      if (tag === "html" || tag === "body") break;
      var cid = cur.getAttribute("id");
      if (cid && cid.trim()) { parts.unshift("#" + escapeIdent(cid.trim())); break; }
      var ctid = cur.getAttribute("data-testid");
      if (ctid && ctid.trim()) { parts.unshift('[data-testid="' + ctid.trim().replace(/"/g, '\\"') + '"]'); break; }
      var cls = [];
      if (cur.classList) {
        for (var i = 0; i < cur.classList.length && cls.length < 2; i++) {
          var c = cur.classList[i];
          if (c && c.indexOf("__mawam") !== 0) cls.push(escapeIdent(c));
        }
      }
      parts.unshift(cls.length ? tag + "." + cls.join(".") : tag);
      cur = cur.parentElement;
    }
    return parts.join(" > ") || el.tagName.toLowerCase();
  }
  function clampPct(v) {
    if (!isFinite(v)) return 0;
    return Math.max(0, Math.min(100, Math.round(v * 100) / 100));
  }
  function buildFullDomPath(el) {
    var parts = [];
    var cur = el;
    while (cur && cur.nodeType === 1) {
      var tag = cur.tagName.toLowerCase();
      if (tag === "html") break;
      if (tag === "body") { parts.unshift("body"); break; }
      var id = cur.getAttribute("id");
      var seg = tag;
      if (id && id.trim()) {
        seg += "#" + escapeIdent(id.trim());
      } else {
        var cls = [];
        if (cur.classList) {
          for (var i = 0; i < cur.classList.length && cls.length < 2; i++) {
            var c = cur.classList[i];
            if (c && c.indexOf("__mawam") !== 0) cls.push(escapeIdent(c));
          }
        }
        if (cls.length) seg += "." + cls.join(".");
        var parent = cur.parentElement;
        if (parent && parent.children) {
          var same = 0, idx = 0;
          for (var j = 0; j < parent.children.length; j++) {
            if (parent.children[j].tagName === cur.tagName) {
              same++;
              if (parent.children[j] === cur) idx = same;
            }
          }
          if (same > 1 && idx > 0) seg += ":nth-of-type(" + idx + ")";
        }
      }
      parts.unshift(seg);
      cur = cur.parentElement;
    }
    return parts.join(" > ") || el.tagName.toLowerCase();
  }
  function buildSnippet(el) {
    var tag = el.tagName.toLowerCase();
    var names = ["id", "type", "name", "href", "role", "data-testid", "data-widget-id", "class"];
    var attrs = [];
    for (var i = 0; i < names.length; i++) {
      var v = el.getAttribute(names[i]);
      if (v && v.trim()) {
        var trimmed = v.trim();
        if (trimmed.length > 80) trimmed = trimmed.slice(0, 77) + "...";
        attrs.push(names[i] + '="' + trimmed.replace(/"/g, "'") + '"');
      }
    }
    var open = attrs.length ? "<" + tag + " " + attrs.join(" ") + ">" : "<" + tag + ">";
    var txt = (el.textContent || "").replace(/\s+/g, " ").trim();
    if (txt.length > 70) txt = txt.slice(0, 67) + "...";
    var full = txt ? open + txt + "</" + tag + ">" : open;
    return full.length > 240 ? full.slice(0, 237) + "..." : full;
  }
  function extractComputedStyles(el) {
    if (!window.getComputedStyle) return {};
    var cs = window.getComputedStyle(el);
    var props = [
      "display", "position", "flex-direction", "justify-content", "align-items", "gap",
      "width", "height", "padding", "margin", "border-radius", "overflow", "z-index",
      "font-family", "font-size", "font-weight", "line-height", "color", "background-color", "opacity"
    ];
    var keep = { display: 1, position: 1, width: 1, height: 1, "font-family": 1, "font-size": 1, color: 1, "background-color": 1 };
    var out = {};
    for (var i = 0; i < props.length; i++) {
      var p = props[i];
      var v = (cs.getPropertyValue(p) || "").trim();
      if (!v) continue;
      if (!keep[p] && (v === "none" || v === "normal" || v === "auto" || v === "0px" || v === "1")) continue;
      out[p] = v;
    }
    return out;
  }
  function extractA11y(el) {
    var role = (el.getAttribute("role") || "").trim();
    var name = (el.getAttribute("aria-label") || el.getAttribute("alt") || el.getAttribute("title") || "").trim();
    var ariaAttrs = {};
    var ariaCount = 0;
    if (el.attributes) {
      for (var i = 0; i < el.attributes.length; i++) {
        var a = el.attributes[i];
        if (a.name.indexOf("aria-") === 0 && a.name !== "aria-label" && a.value.trim()) {
          ariaAttrs[a.name] = a.value.trim();
          ariaCount++;
        }
      }
    }
    var tag = el.tagName.toLowerCase();
    var tabIdx = el.getAttribute("tabindex");
    var focusable = tag === "a" || tag === "button" || tag === "input" || tag === "select" || tag === "textarea" || (tabIdx !== null && tabIdx !== "-1");
    var disabled = el.hasAttribute("disabled") || el.getAttribute("aria-disabled") === "true";
    if (!role && !name && !ariaCount && !focusable && !disabled) return null;
    var res = { focusable: focusable };
    if (role) res.role = role;
    if (name) res.accessibleName = name;
    if (ariaCount) res.ariaAttributes = ariaAttrs;
    if (disabled) res.disabled = true;
    return res;
  }
  function conciseLabel(el) {
    if (!el) return "";
    var tag = el.tagName.toLowerCase();
    var id = (el.getAttribute("id") || "").trim();
    if (id) return tag + "#" + id;
    var cls = [];
    if (el.classList) {
      for (var i = 0; i < el.classList.length && cls.length < 2; i++) {
        var c = el.classList[i];
        if (c && c.indexOf("__mawam") !== 0) cls.push(c);
      }
    }
    return cls.length ? tag + "." + cls.join(".") : tag;
  }
  function buildTargetPayload(el, clientX, clientY) {
    var r = el.getBoundingClientRect();
    var vw = window.innerWidth || 1;
    var vh = window.innerHeight || 1;
    var rawText = el.getAttribute("aria-label") || el.getAttribute("placeholder") || el.textContent || "";
    var classes = [];
    if (el.classList) {
      for (var i = 0; i < el.classList.length && classes.length < 12; i++) {
        var c = el.classList[i];
        if (c && c.indexOf("__mawam") !== 0) classes.push(c);
      }
    }
    var a11y = extractA11y(el);
    var parentL = conciseLabel(el.parentElement);
    var prevL = conciseLabel(el.previousElementSibling);
    var nextL = conciseLabel(el.nextElementSibling);
    var overflowing = r.right > vw + 1 || r.left < -1 || el.scrollWidth > el.clientWidth + 1;
    var out = {
      tag: el.tagName.toLowerCase(),
      classes: classes,
      selector: buildSelector(el),
      fullDomPath: buildFullDomPath(el),
      outerHtmlSnippet: buildSnippet(el),
      text: rawText.replace(/\s+/g, " ").trim().slice(0, 120),
      rect: { x: Math.round(r.left), y: Math.round(r.top), width: Math.round(r.width), height: Math.round(r.height) },
      point: { xPct: clampPct((clientX / vw) * 100), yPct: clampPct((clientY / vh) * 100) },
      computedStyles: extractComputedStyles(el)
    };
    if (a11y) out.a11y = a11y;
    if (parentL || prevL || nextL) {
      out.nearby = {};
      if (parentL) out.nearby.parent = parentL;
      if (prevL) out.nearby.prevSibling = prevL;
      if (nextL) out.nearby.nextSibling = nextL;
    }
    if (overflowing) out.overflowing = true;
    var id = el.getAttribute("id");
    if (id && id.trim()) out.id = id.trim();
    var tid = el.getAttribute("data-testid");
    if (tid && tid.trim()) out.testId = tid.trim();
    var wid = el.getAttribute("data-widget-id");
    if (wid && wid.trim()) out.widgetId = wid.trim();
    return out;
  }

  var styleId = "__mawam-annotate-style";
  var hoverId = "__mawam-annotate-hover";
  function syncAnnotate() {
    if (!document.documentElement) return;
    var styleEl = document.getElementById(styleId);
    var hoverEl = document.getElementById(hoverId);
    if (annotateEnabled) {
      if (!styleEl && document.head) {
        styleEl = document.createElement("style");
        styleEl.id = styleId;
        styleEl.textContent = "* { cursor: crosshair !important; }";
        document.head.appendChild(styleEl);
      }
      if (!hoverEl && document.body) {
        hoverEl = document.createElement("div");
        hoverEl.id = hoverId;
        hoverEl.style.cssText = "position:fixed;pointer-events:none;z-index:2147483646;border:2px solid #2563eb;background:rgba(37,99,235,0.10);border-radius:4px;display:none;transition:all 50ms ease-out;";
        document.body.appendChild(hoverEl);
      }
    } else {
      if (styleEl && styleEl.parentNode) styleEl.parentNode.removeChild(styleEl);
      if (hoverEl) hoverEl.style.display = "none";
    }
  }

  function snapshotPrototypeBody() {
    try {
      var body = document.body;
      if (!body) return null;
      var nodes = body.querySelectorAll("*");
      for (var i = 0; i < nodes.length; i++) {
        var node = nodes[i];
        if (node.closest && node.closest("svg")) continue;
        var written = node.getAttribute("class") || "";
        if (/(^|\s)(?:[\w[\]-]+:)*hidden(\s|$)/.test(written)) continue;
        if (window.getComputedStyle(node).display === "none" && ["SCRIPT", "STYLE", "TEMPLATE", "HEAD"].indexOf(node.tagName) === -1) {
          node.setAttribute("hidden", "");
        }
      }
      var svgs = body.querySelectorAll("svg");
      for (var s = 0; s < svgs.length; s++) {
        var svg = svgs[s];
        svg.setAttribute("data-color", window.getComputedStyle(svg).color);
        var box = svg.getBoundingClientRect();
        if (box.width && !svg.getAttribute("width")) svg.setAttribute("width", String(Math.round(box.width)));
        if (box.height && !svg.getAttribute("height")) svg.setAttribute("height", String(Math.round(box.height)));
        var children = svg.querySelectorAll("*");
        for (var c = 0; c < children.length; c++) {
          var child = children[c];
          var computed = window.getComputedStyle(child);
          var attrs = ["fill", "stroke", "stop-color"];
          for (var a = 0; a < attrs.length; a++) {
            var attr = attrs[a];
            var w = child.getAttribute(attr);
            if (w && (w.indexOf("var(") !== -1 || w.toLowerCase() === "currentcolor")) {
              child.setAttribute(attr, computed.getPropertyValue(attr) || "none");
            }
          }
          var style = child.getAttribute("style");
          if (style && style.indexOf("var(") !== -1) {
            child.removeAttribute("style");
            var props = ["fill", "stroke", "stroke-width", "opacity"];
            for (var p = 0; p < props.length; p++) {
              var prop = props[p];
              if (new RegExp(prop + "\\s*:").test(style)) {
                child.setAttribute(prop, computed.getPropertyValue(prop));
              }
            }
          }
        }
      }
      return body.innerHTML;
    } catch (_) {
      return null;
    }
  }

  document.addEventListener("mousemove", function (event) {
    var box = document.getElementById(hoverId);
    if (!annotateEnabled || !box) return;
    var t = event.target;
    if (!t || t.nodeType !== 1 || t.id === hoverId || t === document.documentElement || t === document.body) {
      box.style.display = "none";
      return;
    }
    var r = t.getBoundingClientRect();
    box.style.display = "block";
    box.style.left = r.left + "px";
    box.style.top = r.top + "px";
    box.style.width = r.width + "px";
    box.style.height = r.height + "px";
  }, true);
  document.addEventListener("mouseleave", function () {
    var box = document.getElementById(hoverId);
    if (box) box.style.display = "none";
  }, true);
  document.addEventListener("mousedown", function (event) {
    if (!annotateEnabled) return;
    event.preventDefault();
    event.stopPropagation();
  }, true);
  document.addEventListener("click", function (event) {
    if (annotateEnabled) {
      event.preventDefault();
      event.stopPropagation();
      if (event.stopImmediatePropagation) event.stopImmediatePropagation();
      var t = event.target;
      if (!t || t.nodeType !== 1) return;
      postToShell({ type: "preview-annotate-pick", target: buildTargetPayload(t, event.clientX, event.clientY) });
      return;
    }
    var link = event.target && event.target.closest ? event.target.closest("a[href]") : null;
    if (!link) return;
    var href = link.getAttribute("href") || "";
    if (!isRelative(href)) return;
    event.preventDefault();
    postToShell({ type: "preview-navigate", href: href });
  }, true);
  document.addEventListener("submit", function (event) {
    if (annotateEnabled) {
      event.preventDefault();
      event.stopPropagation();
      return;
    }
    if (event.defaultPrevented) return;
    var form = event.target && event.target.closest ? event.target.closest("form") : null;
    if (!form) return;
    var action = form.getAttribute("action") || "";
    if (!isRelative(action)) return;
    event.preventDefault();
    postToShell({ type: "preview-navigate", href: action });
  }, true);

  window.addEventListener("DOMContentLoaded", function () {
    syncAnnotate();
    announceTimeline();
    setTimeout(announceTimeline, 150);
    setTimeout(announceTimeline, 600);
  });
  window.addEventListener("load", function () {
    syncAnnotate();
    announceTimeline();
  });

  window.addEventListener("message", function (event) {
    if (event.source !== window.parent) return;
    var data = event.data;
    if (!data || typeof data.type !== "string") return;
    if (data.type === "annotate-mode") {
      annotateEnabled = Boolean(data.enabled);
      syncAnnotate();
      return;
    }
    if (data.type === "preview-snapshot-body") {
      postToShell({ type: "preview-snapshot-body-result", html: snapshotPrototypeBody() });
      return;
    }
    if (data.type === "preview-record-canvas") {
      (async function () {
        try {
          var canvas = document.querySelector("canvas");
          if (!canvas || typeof canvas.captureStream !== "function" || typeof MediaRecorder === "undefined") {
            postToShell({ type: "preview-record-error", error: "no_canvas_or_mediarecorder" });
            return;
          }
          var fps = Number(data.fps) || 30;
          var durationMs = Math.min(30000, Math.max(1000, (Number(data.durationS) || 5) * 1000));
          var stream = canvas.captureStream(fps);
          var mimeType = MediaRecorder.isTypeSupported("video/webm;codecs=vp9") ? "video/webm;codecs=vp9" : "video/webm";
          var recorder = new MediaRecorder(stream, { mimeType: mimeType, videoBitsPerSecond: 6000000 });
          var chunks = [];
          recorder.ondataavailable = function (ev) { if (ev.data && ev.data.size > 0) chunks.push(ev.data); };
          recorder.onstop = async function () {
            var blob = new Blob(chunks, { type: mimeType });
            var buf = await blob.arrayBuffer();
            postToShell({ type: "preview-record-complete", mimeType: mimeType, buffer: buf }, [buf]);
          };
          recorder.start(100);
          setTimeout(function () { try { recorder.stop(); } catch (_) {} }, durationMs);
        } catch (err) {
          postToShell({ type: "preview-record-error", error: String(err && err.message || err) });
        }
      })();
      return;
    }
    if (data.type === "preview-timeline-seek") {
      if (tlRaf) { cancelAnimationFrame(tlRaf); tlRaf = 0; }
      var tlSeek = getTimeline();
      var tTarget = Math.max(0, Number(data.time) || 0);
      if (tlSeek) {
        try {
          if (typeof tlSeek.pause === "function") tlSeek.pause();
          tlSeek.seek(tTarget);
        } catch (_) {}
        postToShell({ type: "preview-timeline-tick", time: tTarget, paused: true });
      }
      return;
    }
    if (data.type === "preview-timeline-play") {
      var tlPlay = getTimeline();
      if (tlPlay) {
        try { if (typeof tlPlay.play === "function") tlPlay.play(); } catch (_) {}
        postToShell({ type: "preview-timeline-tick", time: readTimelineTime(tlPlay), paused: false });
        startTickLoop();
      }
      return;
    }
    if (data.type === "preview-timeline-pause") {
      if (tlRaf) { cancelAnimationFrame(tlRaf); tlRaf = 0; }
      var tlPause = getTimeline();
      if (tlPause) {
        try { if (typeof tlPause.pause === "function") tlPause.pause(); } catch (_) {}
        postToShell({ type: "preview-timeline-tick", time: readTimelineTime(tlPause), paused: true });
      }
      return;
    }
    if (data.type === "preview-timeline-aspect") {
      var tlAspect = getTimeline();
      if (tlAspect && typeof tlAspect.setAspect === "function" && typeof data.aspect === "string") {
        try { tlAspect.setAspect(data.aspect); } catch (_) {}
      }
    }
  });

  postToShell({ type: "preview-frame-ready" });
})();`
