package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/uiux"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func extractBackendEnv(raw string) map[string]string {
	env := make(map[string]string)
	var doc struct {
		Elements []struct {
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return env
	}
	for _, el := range doc.Elements {
		if el.Kind == "siteProperty" && strings.TrimSpace(el.Name) != "" {
			env[strings.TrimSpace(el.Name)] = el.Value
		}
	}
	return env
}

func (s *server) withProxyURL(st toolchain.RuntimeStatus) toolchain.RuntimeStatus {
	st.ProxyURL = "/api/runtime/" + st.ProjectID
	return st
}

func (s *server) startRuntime(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_project"})
	}
	if s.opt.Projects == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "projects_not_configured"})
	}
	proj, err := s.opt.Projects.ProjectByID(c.UserContext(), projectID)
	if errors.Is(err, domain.ErrNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "not_found"})
	}
	if err != nil {
		return err
	}

	_, metaPath, _ := s.artifactPaths(projectID)
	if metaPath == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "no_published_artifact", "message": "Publish the backend first with 1-Click Publish."})
	}
	rawMeta, err := os.ReadFile(metaPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "no_published_artifact", "message": "Publish the backend first with 1-Click Publish."})
		}
		return err
	}
	var art codegenArtifact
	if err := json.Unmarshal(rawMeta, &art); err != nil || len(art.Files) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "no_published_artifact", "message": "Published artifact has no files."})
	}

	st, err := s.opt.Sandbox.StartRuntime(c.UserContext(), projectID, toolchain.RuntimeStartRequest{
		Stack: proj.StackID,
		Files: art.Files,
		Env:   extractBackendEnv(proj.Data),
	})
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(s.withProxyURL(st))
}

func (s *server) stopRuntime(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_project"})
	}
	st, err := s.opt.Sandbox.StopRuntime(c.UserContext(), projectID)
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(s.withProxyURL(st))
}

func (s *server) getRuntimeStatus(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_project"})
	}
	st, err := s.opt.Sandbox.RuntimeStatus(c.UserContext(), projectID)
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(s.withProxyURL(st))
}

func (s *server) listRuntimeStatuses(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	items, err := s.opt.Sandbox.ListRuntimeStatuses(c.UserContext())
	if err != nil {
		return sandboxProblem(c, err)
	}
	for i := range items {
		items[i] = s.withProxyURL(items[i])
	}
	return c.JSON(items)
}

func (s *server) proxyRuntime(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_project"})
	}
	tail := "/" + strings.TrimPrefix(c.Params("*"), "/")
	hdrs := make(http.Header)
	c.Request().Header.VisitAll(func(k, v []byte) {
		hdrs.Add(string(k), string(v))
	})
	resp, err := s.opt.Sandbox.ProxyRuntime(
		c.UserContext(),
		projectID,
		c.Method(),
		tail,
		string(c.Request().URI().QueryString()),
		hdrs,
		c.Body(),
	)
	if err != nil {
		return sandboxProblem(c, err)
	}
	defer resp.Body.Close()

	for k, vals := range resp.Header {
		if strings.EqualFold(k, "Content-Length") || strings.EqualFold(k, "Transfer-Encoding") {
			continue
		}
		for _, v := range vals {
			c.Response().Header.Add(k, v)
		}
	}
	c.Status(resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	return c.Send(body)
}

const previewShellHTML = `<!doctype html>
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
        var annotateEnabled = false;
        var tlRaf = 0;
        var tlLastPost = 0;
        var tlDetectTimers = [];
        var tlAnnounced = false;
        function stopTimelineLoop() {
          if (tlRaf) { cancelAnimationFrame(tlRaf); tlRaf = 0; }
          while (tlDetectTimers.length) { clearTimeout(tlDetectTimers.pop()); }
        }
        function getTimeline() {
          try {
            var w = frame.contentWindow;
            var tl = w && w.__mawamTimeline;
            return tl && typeof tl.seek === "function" ? tl : null;
          } catch (_) { return null; }
        }
        function readTimelineTime(tl) {
          try { return typeof tl.getTime === "function" ? (Number(tl.getTime()) || 0) : 0; } catch (_) { return 0; }
        }
        function readTimelinePaused(tl) {
          try { return typeof tl.isPaused === "function" ? Boolean(tl.isPaused()) : false; } catch (_) { return false; }
        }
        function postToParent(msg) {
          if (window.parent && window.parent !== window) {
            window.parent.postMessage(msg, window.location.origin);
          }
        }
        function startTickLoop() {
          if (tlRaf) cancelAnimationFrame(tlRaf);
          function tick(now) {
            var tl = getTimeline();
            if (!tl || readTimelinePaused(tl)) { tlRaf = 0; return; }
            if (now - tlLastPost >= 50) {
              tlLastPost = now;
              postToParent({ type: "preview-timeline-tick", time: readTimelineTime(tl), paused: false });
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
          postToParent({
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
        window.__mawamProtoState = window.__mawamProtoState || {};
        var navHelper =
          "<script>(function(){window.__previewNav=function(h){var s=String(h==null?'':h);if(!s||s.charAt(0)==='#'||/^(https?:|mailto:|tel:|javascript:)/i.test(s)){if(s){location.assign(s);}return;}if(window.parent&&window.parent!==window){try{window.parent.postMessage({type:'preview-navigate',href:s},'*');}catch(_){}}};var localMem=Object.create(null);function parentMem(){try{return window.parent&&window.parent.__mawamProtoState?window.parent.__mawamProtoState:null;}catch(_){return null;}}window.__mawamStore={get:function(k,fb){var mem=parentMem();if(mem&&Object.prototype.hasOwnProperty.call(mem,k))return JSON.parse(JSON.stringify(mem[k]));if(Object.prototype.hasOwnProperty.call(localMem,k))return JSON.parse(JSON.stringify(localMem[k]));try{var raw=localStorage.getItem('mawam_proto_'+k);if(raw!=null){var parsed=JSON.parse(raw);localMem[k]=parsed;if(mem)mem[k]=parsed;return parsed;}}catch(_){}return fb;},set:function(k,v){var copy=JSON.parse(JSON.stringify(v));localMem[k]=copy;var mem=parentMem();if(mem)mem[k]=JSON.parse(JSON.stringify(copy));try{localStorage.setItem('mawam_proto_'+k,JSON.stringify(copy));}catch(_){}return copy;},update:function(k,fb,fn){var next=fn(this.get(k,fb));return this.set(k,next);},reset:function(k){delete localMem[k];var mem=parentMem();if(mem)delete mem[k];try{localStorage.removeItem('mawam_proto_'+k);}catch(_){}}};})();<\/script>";
        function isRelative(href) {
          return href && !href.startsWith("#") && !/^(https?:|mailto:|tel:|javascript:)/i.test(href);
        }
        function forwardNav(href) {
          if (window.parent && window.parent !== window) {
            window.parent.postMessage({ type: "preview-navigate", href: href }, window.location.origin);
          }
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
        function extractComputedStyles(el, win) {
          if (!win || !win.getComputedStyle) return {};
          var cs = win.getComputedStyle(el);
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
        function buildTargetPayload(el, clientX, clientY, doc) {
          var win = doc.defaultView || window;
          var r = el.getBoundingClientRect();
          var vw = win.innerWidth || 1;
          var vh = win.innerHeight || 1;
          var rawText = el.getAttribute("aria-label") || el.getAttribute("placeholder") || el.textContent || "";
          var classes = [];
          if (el.classList) {
            for (var i = 0; i < el.classList.length && classes.length < 12; i++) {
              var c = el.classList[i];
              if (c && c.indexOf("__mawam") !== 0) classes.push(c);
            }
          }
          var styles = extractComputedStyles(el, win);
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
            computedStyles: styles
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
        function syncAnnotate(doc) {
          if (!doc || !doc.documentElement) return;
          var styleId = "__mawam-annotate-style";
          var hoverId = "__mawam-annotate-hover";
          var styleEl = doc.getElementById(styleId);
          var hoverEl = doc.getElementById(hoverId);
          if (annotateEnabled) {
            if (!styleEl && doc.head) {
              styleEl = doc.createElement("style");
              styleEl.id = styleId;
              styleEl.textContent = "* { cursor: crosshair !important; }";
              doc.head.appendChild(styleEl);
            }
            if (!hoverEl && doc.body) {
              hoverEl = doc.createElement("div");
              hoverEl.id = hoverId;
              hoverEl.style.cssText = "position:fixed;pointer-events:none;z-index:2147483646;border:2px solid #2563eb;background:rgba(37,99,235,0.10);border-radius:4px;display:none;transition:all 50ms ease-out;";
              doc.body.appendChild(hoverEl);
            }
          } else {
            if (styleEl && styleEl.parentNode) styleEl.parentNode.removeChild(styleEl);
            if (hoverEl) hoverEl.style.display = "none";
          }
          if (doc.__mawamAnnotateBound) return;
          doc.__mawamAnnotateBound = true;
          doc.addEventListener("mousemove", function (event) {
            var box = doc.getElementById(hoverId);
            if (!annotateEnabled || !box) return;
            var t = event.target;
            if (!t || t.nodeType !== 1 || t.id === hoverId || t === doc.documentElement || t === doc.body) {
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
          doc.addEventListener("mouseleave", function () {
            var box = doc.getElementById(hoverId);
            if (box) box.style.display = "none";
          }, true);
          doc.addEventListener("mousedown", function (event) {
            if (!annotateEnabled) return;
            event.preventDefault();
            event.stopPropagation();
          }, true);
          doc.addEventListener("click", function (event) {
            if (!annotateEnabled) return;
            event.preventDefault();
            event.stopPropagation();
            if (event.stopImmediatePropagation) event.stopImmediatePropagation();
            var t = event.target;
            if (!t || t.nodeType !== 1) return;
            if (window.parent && window.parent !== window) {
              window.parent.postMessage({
                type: "preview-annotate-pick",
                target: buildTargetPayload(t, event.clientX, event.clientY, doc)
              }, window.location.origin);
            }
          }, true);
          doc.addEventListener("submit", function (event) {
            if (!annotateEnabled) return;
            event.preventDefault();
            event.stopPropagation();
          }, true);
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
            return rewritten.replace(/<head\b[^>]*>/i, function (m) { return m + navHelper; });
          }
          return navHelper + rewritten;
        }
        frame.addEventListener("load", function () {
          try {
            var doc = frame.contentDocument;
            if (!doc) return;
            syncAnnotate(doc);
            tlAnnounced = false;
            announceTimeline();
            tlDetectTimers.push(setTimeout(announceTimeline, 150));
            tlDetectTimers.push(setTimeout(announceTimeline, 600));
            doc.addEventListener("click", function (event) {
              if (annotateEnabled) return;
              var link = event.target && event.target.closest ? event.target.closest("a[href]") : null;
              if (!link) return;
              var href = link.getAttribute("href") || "";
              if (!isRelative(href)) return;
              event.preventDefault();
              forwardNav(href);
            });
            doc.addEventListener("submit", function (event) {
              if (annotateEnabled || event.defaultPrevented) return;
              var form = event.target && event.target.closest ? event.target.closest("form") : null;
              if (!form) return;
              var action = form.getAttribute("action") || "";
              if (!isRelative(action)) return;
              event.preventDefault();
              forwardNav(action);
            });
          } catch (_) {}
        });
        window.addEventListener("message", function (event) {
          if (event.source === frame.contentWindow && event.data && event.data.type === "preview-navigate" && typeof event.data.href === "string") {
            forwardNav(event.data.href);
            return;
          }
          if (event.origin !== window.location.origin) return;
          var data = event.data;
          if (!data) return;
          if (data.type === "preview-ping") {
            if (window.parent && window.parent !== window) {
              window.parent.postMessage({ type: "preview-shell-ready" }, window.location.origin);
            }
            return;
          }
          if (data.type === "annotate-mode") {
            annotateEnabled = Boolean(data.enabled);
            try { syncAnnotate(frame.contentDocument); } catch (_) {}
            return;
          }
          if (data.type === "preview-record-canvas") {
            (async function () {
              try {
                var doc = frame.contentDocument;
                var canvas = doc ? doc.querySelector("canvas") : null;
                if (!canvas || typeof canvas.captureStream !== "function" || typeof MediaRecorder === "undefined") {
                  window.parent.postMessage({ type: "preview-record-error", error: "no_canvas_or_mediarecorder" }, window.location.origin);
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
                  window.parent.postMessage({ type: "preview-record-complete", mimeType: mimeType, buffer: buf }, window.location.origin, [buf]);
                };
                recorder.start(100);
                setTimeout(function () { try { recorder.stop(); } catch (_) {} }, durationMs);
              } catch (err) {
                window.parent.postMessage({ type: "preview-record-error", error: String(err && err.message || err) }, window.location.origin);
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
              postToParent({ type: "preview-timeline-tick", time: tTarget, paused: true });
            }
            return;
          }
          if (data.type === "preview-timeline-play") {
            var tlPlay = getTimeline();
            if (tlPlay) {
              try { if (typeof tlPlay.play === "function") tlPlay.play(); } catch (_) {}
              postToParent({ type: "preview-timeline-tick", time: readTimelineTime(tlPlay), paused: false });
              startTickLoop();
            }
            return;
          }
          if (data.type === "preview-timeline-pause") {
            if (tlRaf) { cancelAnimationFrame(tlRaf); tlRaf = 0; }
            var tlPause = getTimeline();
            if (tlPause) {
              try { if (typeof tlPause.pause === "function") tlPause.pause(); } catch (_) {}
              postToParent({ type: "preview-timeline-tick", time: readTimelineTime(tlPause), paused: true });
            }
            return;
          }
          if (data.type === "preview-timeline-aspect") {
            var tlAspect = getTimeline();
            if (tlAspect && typeof tlAspect.setAspect === "function" && typeof data.aspect === "string") {
              try { tlAspect.setAspect(data.aspect); } catch (_) {}
            }
            return;
          }
          if (data.type !== "render" || typeof data.html !== "string") return;
          stopTimelineLoop();
          tlAnnounced = false;
          frame.srcdoc = rewritePreviewNav(data.html);
        });
        if (window.parent && window.parent !== window) {
          window.parent.postMessage({ type: "preview-shell-ready" }, window.location.origin);
        }
      })();
    </script>
  </body>
</html>
`

func (s *server) servePreviewShell(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/html; charset=utf-8")
	return c.SendString(previewShellHTML)
}

func (s *server) renderScreenVideo(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	screenID := strings.TrimSpace(c.Params("screenId"))
	if !domain.ValidProjectID(projectID) || screenID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_request"})
	}
	if s.opt.Projects == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "projects_not_configured"})
	}
	if s.opt.Sandbox == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "sandbox_not_configured"})
	}
	proj, err := s.opt.Projects.ProjectByID(c.UserContext(), projectID)
	if errors.Is(err, domain.ErrNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "not_found"})
	}
	if err != nil {
		return err
	}

	var doc struct {
		UIUXShell string `json:"uiuxShell"`
		Elements  []struct {
			ID    string `json:"id"`
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Route string `json:"route"`
			HTML  string `json:"html"`
			Shell string `json:"shell"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(proj.Data), &doc); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_project_design"})
	}

	var screenHTML, screenName string
	for _, el := range doc.Elements {
		if el.ID == screenID {
			screenHTML = uiux.ComposeHTML(el.Name, el.Route, el.HTML, el.Shell, doc.UIUXShell)
			screenName = el.Name
			break
		}
	}
	if strings.TrimSpace(screenHTML) == "" {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "screen_not_found"})
	}

	var body struct {
		Width       int     `json:"width"`
		Height      int     `json:"height"`
		FPS         int     `json:"fps"`
		DurationS   float64 `json:"durationS"`
		Format      string  `json:"format"`
		AllScenes   bool    `json:"allScenes"`
		AudioBase64 string  `json:"audioBase64"`
		AudioExt    string  `json:"audioExt"`
	}
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_body"})
		}
	}

	req := sandbox.VideoRenderRequest{
		HTML:        screenHTML,
		Width:       body.Width,
		Height:      body.Height,
		FPS:         body.FPS,
		DurationS:   body.DurationS,
		Format:      body.Format,
		AudioBase64: body.AudioBase64,
		AudioExt:    body.AudioExt,
	}
	if body.AllScenes {
		var scenes []sandbox.VideoSceneInput
		for _, el := range doc.Elements {
			if el.Kind != "screen" || strings.TrimSpace(el.HTML) == "" {
				continue
			}
			composed := uiux.ComposeHTML(el.Name, el.Route, el.HTML, el.Shell, doc.UIUXShell)
			scenes = append(scenes, sandbox.VideoSceneInput{
				HTML:      composed,
				DurationS: 0, // Let each scene read its own window.__mawamTimeline.duration
			})
		}
		if len(scenes) > 0 {
			req.Scenes = scenes
		}
	}

	resp, err := s.opt.Sandbox.RenderVideo(c.UserContext(), req)
	if errors.Is(err, sandbox.ErrToolchainNotInstalled) {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error": "toolchain_not_installed",
			"stack": "video",
		})
	}
	if errors.Is(err, sandbox.ErrNotConfigured) || errors.Is(err, sandbox.ErrUnavailable) {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": err.Error()})
	}
	if err != nil {
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"error": err.Error()})
	}
	defer resp.Body.Close()

	filename := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, strings.TrimSpace(screenName))
	filename = strings.Trim(filename, "-")
	if filename == "" {
		filename = "screen"
	}
	if body.AllScenes {
		filename += "-full"
	}

	contentType := "video/mp4"
	ext := ".mp4"
	if strings.TrimSpace(body.Format) == "webm-alpha" {
		contentType = "video/webm"
		ext = ".webm"
	}

	c.Set("Content-Type", contentType)
	c.Set("Content-Disposition", `attachment; filename="`+filename+ext+`"`)
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		c.Set("Content-Length", cl)
	}
	_, copyErr := io.Copy(c.Response().BodyWriter(), resp.Body)
	return copyErr
}
