package nextjs

import (
	"fmt"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitNextConfig(proj ir.IRProject) []toolchain.File {
	pkgName := ir.ToKebab(proj.Name)
	if pkgName == "" {
		pkgName = "workspace-fullstack"
	}

	dbDeps := []string{}
	switch strings.ToLower(proj.DatabaseEngine) {
	case "mysql", "mariadb":
		dbDeps = append(dbDeps, "mysql2")
	default:
		dbDeps = append(dbDeps, "pg")
	}
	redisDeps := []string{}
	if proj.RedisEnabled {
		redisDeps = []string{"bullmq", "ioredis"}
	}
	prodDeps := []string{
		"next", "react", "react-dom", "lucide-react", "@iconify/react", "radix-ui",
		"class-variance-authority", "clsx", "tailwind-merge", "jose", "zod",
	}
	prodDeps = append(prodDeps, dbDeps...)
	prodDeps = append(prodDeps, redisDeps...)
	devDeps := []string{
		"@biomejs/biome", "@vitejs/plugin-react", "@tailwindcss/postcss", "@types/pg",
		"@types/react", "@types/react-dom", "postcss", "tailwindcss", "typescript", "vitest",
	}
	prodDepsJSON := toolchain.PackageJSONDeps(false, prodDeps)
	devDepsJSON := toolchain.PackageJSONDeps(true, devDeps)

	pkgJSON := fmt.Sprintf(`{
  "name": %q,
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "next dev",
    "build": "next build",
    "start": "next start",
    "typecheck": "tsc --noEmit",
    "lint": "biome check .",
    "test": "vitest run"
  },
  "dependencies": {
%s
  },
  "devDependencies": {
%s
  }
}
`, pkgName, prodDepsJSON, devDepsJSON)

	nextConfig := `import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  reactStrictMode: true,
  webpack(config) {
    config.resolve.extensionAlias = { ...config.resolve.extensionAlias, ".js": [".js", ".ts", ".tsx"] };
    return config;
  },
  images: {
    unoptimized: true,
  },
};

export default nextConfig;
`

	postcssConfig := `const config = {
  plugins: {
    "@tailwindcss/postcss": {},
  },
};

export default config;
`

	tsconfig := `{
  "compilerOptions": {
    "target": "ES2022",
    "lib": ["dom", "dom.iterable", "esnext"],
    "allowJs": false,
    "skipLibCheck": true,
    "strict": true,
    "noEmit": true,
    "esModuleInterop": true,
    "module": "esnext",
    "moduleResolution": "bundler",
    "resolveJsonModule": true,
    "isolatedModules": true,
    "jsx": "preserve",
    "incremental": true,
    "plugins": [{ "name": "next" }],
    "paths": {
      "@/*": ["./src/*"]
    }
  },
  "include": ["next-env.d.ts", "src/**/*.ts", "src/**/*.tsx", "tests/**/*.ts", ".next/types/**/*.ts"],
  "exclude": ["node_modules", ".next"]
}
`

	biomeJSON := ir.EmitBiomeConfig()

	vitestConfig := `import path from "node:path";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  test: {
    environment: "node",
    include: ["tests/**/*.test.{ts,tsx}"],
    exclude: ["tests/**/*.e2e.spec.{ts,tsx}"],
  },
});
`

	envExample := `# Native SQL database connection (fill in real local credentials; never commit secrets)
DATABASE_URL=postgres://postgres:<password>@127.0.0.1:5432/app
# Server-side secrets (required; never leave a default value or expose to browser)
JWT_SECRET=
# Public variables prefixed with NEXT_PUBLIC_
NEXT_PUBLIC_APP_NAME=` + proj.Name + "\n"

	if proj.RedisEnabled {
		envExample += "REDIS_URL=redis://127.0.0.1:6379\n"
	}

	return []toolchain.File{
		{Path: "package.json", Content: pkgJSON},
		{Path: "next.config.ts", Content: nextConfig},
		{Path: "postcss.config.mjs", Content: postcssConfig},
		{Path: "tsconfig.json", Content: tsconfig},
		{Path: "biome.json", Content: biomeJSON},
		{Path: "vitest.config.ts", Content: vitestConfig},
		{Path: ".env.example", Content: envExample},
	}
}
