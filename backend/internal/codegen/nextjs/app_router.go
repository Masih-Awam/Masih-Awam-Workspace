package nextjs

import (
	"fmt"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitNextAppRouter(proj ir.IRProject, reactCSS string) []toolchain.File {
	var files []toolchain.File

	globalsCSS := reactCSS
	if strings.TrimSpace(globalsCSS) == "" {
		globalsCSS = "@import \"tailwindcss\";\n"
	}
	files = append(files, toolchain.File{Path: "src/app/globals.css", Content: globalsCSS})

	appTitle := proj.Name
	if appTitle == "" {
		appTitle = "Workspace App"
	}
	appDesc := fmt.Sprintf("Full-stack Next.js application generated for %s.", appTitle)

	layout := fmt.Sprintf(`import type { Metadata } from "next";
import type { ReactNode } from "react";
import "./globals.css";

export const metadata: Metadata = {
  title: %q,
  description: %q,
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body className="min-h-screen bg-background font-sans text-foreground antialiased">
        {children}
      </body>
    </html>
  );
}
`, appTitle, appDesc)
	files = append(files, toolchain.File{Path: "src/app/layout.tsx", Content: layout})

	workspaceClient := `"use client";

import { useEffect, useState } from "react";

export function WorkspaceApp({ slug }: { slug: string[] }) {
  const [route, setRoute] = useState(() => (slug.length > 0 ? ` + "`/${slug.join(\"/\")}`" + ` : "/"));

  useEffect(() => {
    setRoute(slug.length > 0 ? ` + "`/${slug.join(\"/\")}`" + ` : "/");
  }, [slug]);

  return (
    <main className="min-h-screen bg-background text-foreground" data-next-route={route}>
      <div className="mx-auto flex max-w-5xl flex-col gap-6 px-6 py-12">
        <div className="rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm">
          <h1 className="text-2xl font-bold tracking-tight">%s</h1>
          <p className="mt-2 text-sm text-muted-foreground">
            Next.js App Router full-stack workspace active on route{" "}
            <code className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs">{route}</code>.
          </p>
        </div>
      </div>
    </main>
  );
}
`
	files = append(files, toolchain.File{
		Path:    "src/components/WorkspaceApp.tsx",
		Content: fmt.Sprintf(workspaceClient, escapeJSXText(appTitle)),
	})

	catchAllPage := `import { WorkspaceApp } from "@/components/WorkspaceApp";

export default async function CatchAllPage({
  params,
}: {
  params: Promise<{ slug?: string[] }>;
}) {
  const resolved = await params;
  return <WorkspaceApp slug={resolved.slug ?? []} />;
}
`
	files = append(files, toolchain.File{Path: "src/app/[[...slug]]/page.tsx", Content: catchAllPage})

	// Hybrid Pattern 1: Server Actions ("use server") for internal Server Actions.
	files = append(files, toolchain.File{Path: "src/lib/server-actions.ts", Content: emitServerActionsTS(proj)})

	// Hybrid Pattern 2: Route Handlers (app/api/**/route.ts) for health + Exposed Services.
	healthRoute := `import { NextResponse } from "next/server";

export async function GET() {
  return NextResponse.json({
    status: "ok",
    runtime: "nextjs-app-router",
    timestamp: new Date().toISOString(),
  });
}
`
	files = append(files, toolchain.File{Path: "src/app/api/health/route.ts", Content: healthRoute})

	for _, svc := range proj.Handlers {
		svcSeg := ir.ToKebab(svc.Name)
		if svcSeg == "" {
			svcSeg = "service"
		}
		for _, op := range svc.Ops {
			method := strings.ToUpper(strings.TrimSpace(op.Method))
			if method == "" {
				method = "GET"
			}
			opSeg := sanitizeRoutePath(op.Path)
			routeFile := fmt.Sprintf("src/app/api/%s/%s/route.ts", svcSeg, opSeg)
			routeFile = strings.ReplaceAll(routeFile, "//", "/")
			files = append(files, toolchain.File{
				Path:    routeFile,
				Content: emitRouteHandlerTS(svc.Name, op.Name, method),
			})
		}
	}

	// Smoke test suite for Vitest verification.
	testContent := fmt.Sprintf(`import { describe, expect, it } from "vitest";
import { GET as healthGet } from "@/app/api/health/route";

describe("Next.js Full-Stack App (%s)", () => {
  it("responds ok on /api/health", async () => {
    const res = await healthGet();
    expect(res.status).toBe(200);
    const body = (await res.json()) as { status: string; runtime: string };
    expect(body.status).toBe("ok");
    expect(body.runtime).toBe("nextjs-app-router");
  });
});
`, escapeJSString(appTitle))
	files = append(files, toolchain.File{Path: "tests/fullstack.test.ts", Content: testContent})

	return files
}

func emitServerActionsTS(proj ir.IRProject) string {
	var b strings.Builder
	b.WriteString("\"use server\";\n\n")
	b.WriteString("import { revalidatePath } from \"next/cache\";\n\n")
	if len(proj.ServerActions) == 0 {
		b.WriteString("export async function pingWorkspace(): Promise<{ ok: boolean }> {\n")
		b.WriteString("  return { ok: true };\n")
		b.WriteString("}\n")
		return b.String()
	}
	for _, act := range proj.ServerActions {
		fnName := ir.ToCamel(act.Name)
		if fnName == "" {
			continue
		}
		b.WriteString(fmt.Sprintf("export async function %s(input: Record<string, unknown> = {}): Promise<{ ok: boolean; action: string; input: Record<string, unknown> }> {\n", fnName))
		b.WriteString("  revalidatePath(\"/\");\n")
		b.WriteString(fmt.Sprintf("  return { ok: true, action: %q, input };\n", act.Name))
		b.WriteString("}\n\n")
	}
	return b.String()
}

func emitRouteHandlerTS(serviceName, opName, method string) string {
	switch method {
	case "POST", "PUT", "PATCH":
		return fmt.Sprintf(`import { type NextRequest, NextResponse } from "next/server";

export async function %s(request: NextRequest) {
  const payload = await request.json().catch(() => ({}));
  return NextResponse.json({
    ok: true,
    service: %q,
    operation: %q,
    data: payload,
  });
}
`, method, serviceName, opName)
	case "DELETE":
		return fmt.Sprintf(`import { NextResponse } from "next/server";

export async function DELETE() {
  return NextResponse.json({
    ok: true,
    service: %q,
    operation: %q,
  });
}
`, serviceName, opName)
	default:
		return fmt.Sprintf(`import { NextResponse } from "next/server";

export async function GET() {
  return NextResponse.json({
    ok: true,
    service: %q,
    operation: %q,
  });
}
`, serviceName, opName)
	}
}

func sanitizeRoutePath(raw string) string {
	trimmed := strings.Trim(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "index"
	}
	parts := strings.Split(trimmed, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, ":") {
			out = append(out, "["+strings.TrimPrefix(p, ":")+"]")
		} else {
			out = append(out, ir.ToKebab(p))
		}
	}
	if len(out) == 0 {
		return "index"
	}
	return strings.Join(out, "/")
}

func escapeJSXText(s string) string {
	return strings.NewReplacer("{", "", "}", "", "<", "", ">", "").Replace(s)
}

func escapeJSString(s string) string {
	return strings.ReplaceAll(s, `"`, `\"`)
}
