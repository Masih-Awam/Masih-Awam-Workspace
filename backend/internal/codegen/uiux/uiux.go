package uiux

import (
	"encoding/json"
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"html"
	"path"
	"regexp"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

var (
	shellSlotRe  = regexp.MustCompile(`(?i)<!--\s*@slot:content\s*-->|\{\{\s*content\s*\}\}`)
	shellTitleRe = regexp.MustCompile(`(?is)<title\b[^>]*>[\s\S]*?</title>`)
	shellHeadRe  = regexp.MustCompile(`(?i)<head\b[^>]*>`)
	shellBodyEnd = regexp.MustCompile(`(?i)</body>`)
)

const activeNavScript = `<script data-mawam-nav-active>(function(){function norm(p){var s=String(p||'/').trim().toLowerCase();if(!s.startsWith('/'))s='/'+s;return s.length>1?s.replace(/\/+$/,''):s;}function sync(){var cur=norm(window.__MAWAM_ROUTE__||'/');document.querySelectorAll('a[href]').forEach(function(a){var href=a.getAttribute('href')||'';if(!href.startsWith('/'))return;var match=norm(href)===cur;if(match){a.setAttribute('aria-current','page');a.classList.add('is-active');}else{a.removeAttribute('aria-current');a.classList.remove('is-active');}});}if(document.readyState==='loading'){document.addEventListener('DOMContentLoaded',sync);}else{sync();}})();</script>`

// ComposeHTML injects a shell="app" screen fragment into projectShell at <!-- @slot:content -->,
// sets window.__MAWAM_ROUTE__, updates <title>, and activates matching nav links.
func ComposeHTML(screenName, screenRoute, screenHTML, screenShell, projectShell string) string {
	if screenShell != "app" {
		return screenHTML
	}
	shell := strings.TrimSpace(projectShell)
	if shell == "" || !shellSlotRe.MatchString(shell) {
		return screenHTML
	}
	route := strings.TrimSpace(screenRoute)
	if route == "" {
		route = "/"
	} else if !strings.HasPrefix(route, "/") {
		route = "/" + route
	}
	if len(route) > 1 {
		route = strings.TrimRight(route, "/")
	}
	routeJSON, _ := json.Marshal(route)
	routeScript := `<script>window.__MAWAM_ROUTE__=` + string(routeJSON) + `;</script>`
	out := shellTitleRe.ReplaceAllStringFunc(shell, func(string) string {
		return "<title>" + html.EscapeString(screenName) + "</title>"
	})
	if shellHeadRe.MatchString(out) {
		loc := shellHeadRe.FindStringIndex(out)
		out = out[:loc[1]] + routeScript + out[loc[1]:]
	} else {
		out = routeScript + out
	}
	slotLoc := shellSlotRe.FindStringIndex(out)
	out = out[:slotLoc[0]] + screenHTML + out[slotLoc[1]:]
	if !strings.Contains(out, "data-mawam-nav-active") {
		if bodyLoc := shellBodyEnd.FindStringIndex(out); bodyLoc != nil {
			out = out[:bodyLoc[0]] + activeNavScript + out[bodyLoc[0]:]
		} else {
			out += activeNavScript
		}
	}
	return out
}

type uiuxScreenEntry struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Route  string `json:"route"`
	Folder string `json:"folder"`
	File   string `json:"file"`
}

type uiuxManifest struct {
	ProjectID string            `json:"projectId"`
	Name      string            `json:"name"`
	Screens   []uiuxScreenEntry `json:"screens"`
}

// GenerateUIUX emits standalone Figma-like HTML files (1 screen = 1 HTML) plus index.html gallery,
// manifest.json AI reference, server.mjs preview server, and README.md.
func Generate(proj ir.IRProject) ([]toolchain.File, error) {
	files := make([]toolchain.File, 0, len(proj.Screens)+4)
	usedFiles := map[string]bool{}
	entries := make([]uiuxScreenEntry, 0, len(proj.Screens))
	routeToFile := map[string]string{}
	idToFile := map[string]string{}

	for i, sc := range proj.Screens {
		folder := proj.FolderPath(sc.FolderID)
		slug := ir.ToKebab(sc.Name)
		if slug == "" {
			slug = fmt.Sprintf("screen-%d", i+1)
		}
		filePath := ir.JoinFilePath("screens", folder, slug+".html")
		if usedFiles[filePath] {
			filePath = ir.JoinFilePath("screens", folder, fmt.Sprintf("%s-%d.html", slug, i+1))
		}
		usedFiles[filePath] = true
		route := sc.Route
		if strings.TrimSpace(route) == "" {
			route = "/" + slug
		}
		routeToFile[route] = filePath
		idToFile[sc.ID] = filePath
		entries = append(entries, uiuxScreenEntry{
			ID:     sc.ID,
			Name:   sc.Name,
			Route:  route,
			Folder: folder,
			File:   filePath,
		})
	}

	for i, sc := range proj.Screens {
		entry := entries[i]
		files = append(files, toolchain.File{
			Path:    entry.File,
			Content: emitUIUXScreenHTML(proj, sc, entry, routeToFile, idToFile),
		})
	}

	manifest := uiuxManifest{
		ProjectID: proj.ID,
		Name:      proj.Name,
		Screens:   entries,
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}

	files = append(files,
		toolchain.File{Path: "index.html", Content: emitUIUXGalleryHTML(proj, entries)},
		toolchain.File{Path: "manifest.json", Content: string(manifestBytes) + "\n"},
		toolchain.File{Path: "server.mjs", Content: emitUIUXServerMJS()},
		toolchain.File{Path: "README.md", Content: emitUIUXReadme(proj, entries)},
	)
	return files, nil
}

func emitUIUXScreenHTML(proj ir.IRProject, sc ir.IRScreen, entry uiuxScreenEntry, routeToFile, idToFile map[string]string) string {
	if strings.TrimSpace(sc.HTML) != "" {
		composed := ComposeHTML(sc.Name, sc.Route, sc.HTML, sc.Shell, proj.UIUXShell)
		if strings.HasSuffix(composed, "\n") {
			return composed
		}
		return composed + "\n"
	}
	title := sc.Name
	if strings.TrimSpace(title) == "" {
		title = "Screen"
	}
	projectTitle := proj.Name
	if strings.TrimSpace(projectTitle) == "" {
		projectTitle = "UI/UX Prototype"
	}
	var body strings.Builder
	if len(sc.Widgets) == 0 {
		body.WriteString(fmt.Sprintf("      <div class=\"m-8 rounded-xl border border-dashed border-[#E0E2E0] bg-white p-8 text-center text-sm text-[#444746]\">%s — empty canvas</div>\n",
			ir.HTMLEscapeText(title)))
	} else {
		for _, w := range sc.Widgets {
			emitWidgetHTML(&body, w, entry.File, routeToFile, idToFile, "    ")
		}
	}

	return fmt.Sprintf(`<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>%s · %s</title>
    <link rel="preconnect" href="https://fonts.googleapis.com" />
    <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin />
    <link href="https://fonts.googleapis.com/css2?family=JetBrains+Mono:wght@400;500;600&family=Plus+Jakarta+Sans:wght@400;500;600;700&display=swap" rel="stylesheet" />
    <script src="https://cdn.tailwindcss.com"></script>
    <script>
      tailwind.config = {
        theme: {
          extend: {
            fontFamily: {
              sans: ['"Plus Jakarta Sans"', 'ui-sans-serif', 'system-ui', 'sans-serif'],
              mono: ['"JetBrains Mono"', 'ui-monospace', 'SFMono-Regular', 'monospace'],
            },
          },
        },
      };
    </script>
  </head>
  <body class="min-h-screen w-full bg-[#F8F9FA] font-sans text-[#1F1F1F] antialiased">
%s  </body>
</html>
`, ir.HTMLEscapeText(title), ir.HTMLEscapeText(projectTitle), body.String())
}

func emitWidgetHTML(b *strings.Builder, w ir.IRWidget, fromFile string, routeToFile, idToFile map[string]string, indent string) {
	cls := strings.TrimSpace(w.Classes)
	classAttr := ""
	if cls != "" {
		classAttr = fmt.Sprintf(` class="%s"`, ir.HTMLEscapeText(cls))
	}

	switch w.Type {
	case "text":
		content := w.Props["text"]
		if content == "" {
			content = w.Name
		}
		b.WriteString(fmt.Sprintf("%s<p%s>%s</p>\n", indent, classAttr, ir.HTMLEscapeText(content)))
	case "expression":
		expr := w.Props["value"]
		if expr == "" {
			expr = w.Name
		}
		b.WriteString(fmt.Sprintf("%s<span%s>%s</span>\n", indent, classAttr, ir.HTMLEscapeText(expr)))
	case "button":
		label := w.Props["label"]
		if label == "" {
			label = w.Name
		}
		btnCls := cls
		if btnCls == "" {
			btnCls = "inline-flex items-center rounded-md border border-zinc-300 bg-white px-3 py-1.5 text-sm font-medium text-zinc-900 hover:bg-zinc-50"
		}
		b.WriteString(fmt.Sprintf("%s<button type=\"button\" class=\"%s\">%s</button>\n",
			indent, ir.HTMLEscapeText(btnCls), ir.HTMLEscapeText(label)))
	case "link":
		label := w.Props["label"]
		if label == "" {
			label = w.Name
		}
		to := w.Props["to"]
		href := "#"
		if targetFile, ok := idToFile[w.Props["screenId"]]; ok {
			href = ir.RelativeImport(fromFile, targetFile)
		} else if targetFile, ok := routeToFile[to]; ok {
			href = ir.RelativeImport(fromFile, targetFile)
		} else if strings.HasPrefix(to, "http://") || strings.HasPrefix(to, "https://") {
			href = to
		}
		linkCls := cls
		if linkCls == "" {
			linkCls = "text-sm font-medium text-blue-600 hover:underline"
		}
		b.WriteString(fmt.Sprintf("%s<a href=\"%s\" class=\"%s\">%s</a>\n",
			indent, ir.HTMLEscapeText(href), ir.HTMLEscapeText(linkCls), ir.HTMLEscapeText(label)))
	case "input":
		placeholder := w.Props["placeholder"]
		if placeholder == "" {
			placeholder = w.Name
		}
		inputCls := cls
		if inputCls == "" {
			inputCls = "w-full rounded-md border border-zinc-300 px-3 py-1.5 text-sm"
		}
		b.WriteString(fmt.Sprintf("%s<input type=\"text\" placeholder=\"%s\" class=\"%s\" />\n",
			indent, ir.HTMLEscapeText(placeholder), ir.HTMLEscapeText(inputCls)))
	case "image":
		src := w.Props["src"]
		alt := w.Props["alt"]
		if alt == "" {
			alt = w.Name
		}
		b.WriteString(fmt.Sprintf("%s<img src=\"%s\" alt=\"%s\"%s />\n",
			indent, ir.HTMLEscapeText(src), ir.HTMLEscapeText(alt), classAttr))
	default:
		tag := "div"
		if w.Type == "form" {
			tag = "form"
		}
		if len(w.Children) == 0 {
			b.WriteString(fmt.Sprintf("%s<%s%s></%s>\n", indent, tag, classAttr, tag))
			return
		}
		b.WriteString(fmt.Sprintf("%s<%s%s>\n", indent, tag, classAttr))
		for _, child := range w.Children {
			emitWidgetHTML(b, child, fromFile, routeToFile, idToFile, indent+"  ")
		}
		b.WriteString(fmt.Sprintf("%s</%s>\n", indent, tag))
	}
}

func emitUIUXGalleryHTML(proj ir.IRProject, entries []uiuxScreenEntry) string {
	title := proj.Name
	if strings.TrimSpace(title) == "" {
		title = "UI/UX Prototype"
	}
	firstFile := ""
	if len(entries) > 0 {
		firstFile = entries[0].File
	}

	var nav strings.Builder
	for _, e := range entries {
		folderBadge := ""
		if e.Folder != "" {
			folderBadge = fmt.Sprintf(`<span class="text-[10px] text-zinc-400 font-mono">%s</span>`, ir.HTMLEscapeText(e.Folder))
		}
		nav.WriteString(fmt.Sprintf(`        <button type="button" data-screen=%q class="screen-btn flex w-full items-center justify-between gap-2 rounded-md px-2.5 py-1.5 text-left text-xs text-zinc-700 hover:bg-zinc-100">
          <span class="truncate font-medium">%s</span>
          %s
        </button>
`, e.File, ir.HTMLEscapeText(e.Name), folderBadge))
	}

	return fmt.Sprintf(`<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>%s · UI/UX Prototype</title>
    <script src="https://cdn.tailwindcss.com"></script>
  </head>
  <body class="flex h-screen bg-zinc-100 text-zinc-900 antialiased">
    <aside class="flex w-64 shrink-0 flex-col border-r border-zinc-200 bg-white">
      <div class="border-b border-zinc-200 px-3 py-2.5">
        <div class="text-xs font-semibold text-zinc-900">%s</div>
        <div class="text-[11px] text-zinc-500">%d HTML screens · UI/UX Reference</div>
      </div>
      <nav class="flex-1 space-y-0.5 overflow-y-auto p-2">
%s      </nav>
      <div class="border-t border-zinc-200 p-2">
        <a id="open-raw" href=%q target="_blank" rel="noopener noreferrer" class="block rounded-md border border-zinc-200 px-2.5 py-1.5 text-center text-xs font-medium text-zinc-700 hover:bg-zinc-50">Open Screen HTML</a>
      </div>
    </aside>
    <main class="flex-1 bg-zinc-100 p-3">
      <iframe id="preview" src=%q class="h-full w-full rounded-lg border border-zinc-200 bg-white"></iframe>
    </main>
    <script>
      const frame = document.getElementById("preview");
      const openRaw = document.getElementById("open-raw");
      const buttons = document.querySelectorAll(".screen-btn");
      buttons.forEach((btn) => {
        btn.addEventListener("click", () => {
          const target = btn.getAttribute("data-screen");
          if (!target) return;
          frame.setAttribute("src", target);
          openRaw.setAttribute("href", target);
          buttons.forEach((b) => b.classList.remove("bg-zinc-900", "text-white"));
          btn.classList.add("bg-zinc-900", "text-white");
        });
      });
      if (buttons[0]) buttons[0].classList.add("bg-zinc-900", "text-white");
    </script>
  </body>
</html>
`, ir.HTMLEscapeText(title), ir.HTMLEscapeText(title), len(entries), nav.String(), firstFile, firstFile)
}

func emitUIUXServerMJS() string {
	return ir.GeneratedHeader + `import { existsSync, readFileSync, statSync } from "node:fs";
import { createServer } from "node:http";
import { extname, join, normalize, resolve } from "node:path";

const rootDir = resolve(".");
const host = process.env.HOST || "127.0.0.1";
const port = Number(process.env.PORT || 3000);
const basePath = (process.env.BASE_PATH || "").replace(/\/+$/, "");

const MIME_TYPES = {
  ".html": "text/html; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".js": "application/javascript; charset=utf-8",
  ".mjs": "application/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".jpg": "image/jpeg",
};

function stripBase(urlPath) {
  if (basePath && urlPath.startsWith(basePath)) {
    const rest = urlPath.slice(basePath.length);
    return rest || "/";
  }
  return urlPath || "/";
}

const server = createServer((req, res) => {
  const pathname = (req.url || "/").split("?")[0] || "/";
  const relPath = stripBase(pathname);

  if (relPath === "/healthz") {
    res.writeHead(200, { "Content-Type": "application/json" });
    res.end(JSON.stringify({ ok: true }));
    return;
  }

  const candidatePath = relPath === "/" ? "index.html" : relPath.replace(/^\/+/, "");
  const safePath = normalize(candidatePath).replace(/^(\.\.[/\\])+/, "");
  const fullPath = resolve(rootDir, safePath);

  let target = fullPath;
  if (!fullPath.startsWith(rootDir) || !existsSync(fullPath) || statSync(fullPath).isDirectory()) {
    target = join(rootDir, "index.html");
  }

  try {
    const body = readFileSync(target);
    const mime = MIME_TYPES[extname(target)] || "application/octet-stream";
    res.writeHead(200, { "Content-Type": mime });
    res.end(body);
  } catch {
    res.writeHead(404, { "Content-Type": "text/plain" });
    res.end("Not found");
  }
});

server.listen(port, host, () => {
  console.log("UI/UX prototype server listening on http://" + host + ":" + port);
});
`
}

func emitUIUXReadme(proj ir.IRProject, entries []uiuxScreenEntry) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# %s (UI/UX Prototype)\n\n", proj.Name))
	b.WriteString("Standalone HTML prototype (`1 screen = 1 HTML`) generated for visual review and AI implementation reference.\n\n")
	b.WriteString("## Screens\n\n")
	for _, e := range entries {
		b.WriteString(fmt.Sprintf("- **%s** (`%s`) → `%s`\n", e.Name, e.Route, path.Clean(e.File)))
	}
	b.WriteString("\n## Run Locally\n\n```bash\nnode server.mjs\n```\n")
	return b.String()
}
