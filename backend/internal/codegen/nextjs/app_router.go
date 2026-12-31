package nextjs

import (
	"fmt"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/nodejs"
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

import { MODEL } from "@/model";
import { SCREENS } from "@/screens";
import { ModelApp } from "@/shared/runtime/app";

export function WorkspaceApp({ slug }: { slug: string[] }) {
  const route = slug.map(encodeURIComponent).join("/");
  return <ModelApp model={MODEL} pages={SCREENS} initialPath={route ? "/" + route : ""} />;
}
`
	files = append(files, toolchain.File{Path: "src/components/WorkspaceApp.tsx", Content: workspaceClient})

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
			guard := ""
			if !op.AllowAnonymous {
				requiredRoles := nodejs.AuthRequiredRoles(proj, svc)
				if role := strings.TrimSpace(op.AuthRole); role != "" {
					requiredRoles = append(requiredRoles, role)
				}
				guard = nextRouteAuthGuard(proj, svc, requiredRoles)
			}
			files = append(files, toolchain.File{
				Path:    routeFile,
				Content: emitRouteHandlerTS(svc.Name, op.Name, method, guard),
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
		fmt.Fprintf(&b, "export async function %s(input: Record<string, unknown> = {}): Promise<{ ok: boolean; action: string; input: Record<string, unknown> }> {\n", fnName)
		b.WriteString("  revalidatePath(\"/\");\n")
		fmt.Fprintf(&b, "  return { ok: true, action: %q, input };\n", act.Name)
		b.WriteString("}\n\n")
	}
	return b.String()
}

func nextRouteAuthGuard(proj ir.IRProject, svc ir.IRHandler, requiredRoles []string) string {
	config := nodejs.AuthJWTConfigExpr(proj, svc)
	quoted := make([]string, 0, len(requiredRoles))
	for _, role := range requiredRoles {
		quoted = append(quoted, fmt.Sprintf("%q", role))
	}
	return fmt.Sprintf(`  let roles: readonly string[];
  try {
    const auth = await verifyBearerToken(request.headers.get("authorization"), %s);
    roles = auth.roles;
  } catch {
    return problemResponse(401, "Unauthorized", "Authentication is required.");
  }
  const requiredRoles = [%s];
  if (!requiredRoles.every((role) => roles.includes(role))) {
    return problemResponse(403, "Forbidden", "You do not have permission to perform this action.");
  }
`, config, strings.Join(quoted, ", "))
}

func emitRouteHandlerTS(serviceName, opName, method, guard string) string {
	imports := `import { type NextRequest, NextResponse } from "next/server";
`
	if guard != "" {
		imports += `import { verifyBearerToken } from "@/infra/index.js";

function problemResponse(status: number, title: string, detail: string) {
  return NextResponse.json(
    { type: "about:blank", title, status, detail },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}
`
	}
	switch method {
	case "POST", "PUT", "PATCH":
		return imports + fmt.Sprintf(`
export async function %s(request: NextRequest) {
%s  const payload = await request.json().catch(() => ({}));
  return NextResponse.json({
    ok: true,
    service: %q,
    operation: %q,
    data: payload,
  });
}
`, method, guard, serviceName, opName)
	case "DELETE":
		return imports + fmt.Sprintf(`
export async function DELETE(request: NextRequest) {
%s  return NextResponse.json({
    ok: true,
    service: %q,
    operation: %q,
  });
}
`, guard, serviceName, opName)
	default:
		return imports + fmt.Sprintf(`
export async function GET(request: NextRequest) {
%s  return NextResponse.json({
    ok: true,
    service: %q,
    operation: %q,
  });
}
`, guard, serviceName, opName)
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

func escapeJSString(s string) string {
	return strings.ReplaceAll(s, `"`, `\"`)
}
