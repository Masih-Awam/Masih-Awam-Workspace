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

	dbDep := ""
	switch strings.ToLower(proj.DatabaseEngine) {
	case "mysql", "mariadb":
		dbDep = `    "mysql2": "latest",` + "\n"
	default:
		dbDep = `    "pg": "latest",` + "\n"
	}
	redisDeps := ""
	if proj.RedisEnabled {
		redisDeps = `    "bullmq": "latest",` + "\n" + `    "ioredis": "latest",` + "\n"
	}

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
    "next": "latest",
    "react": "latest",
    "react-dom": "latest",
    "lucide-react": "latest",
    "@iconify/react": "latest",
    "radix-ui": "latest",
    "class-variance-authority": "latest",
    "clsx": "latest",
    "tailwind-merge": "latest",
    "jose": "latest",
%s%s    "zod": "latest"
  },
  "devDependencies": {
    "@biomejs/biome": "latest",
    "@vitejs/plugin-react": "latest",
    "@tailwindcss/postcss": "latest",
    "@types/node": "%s",
    "@types/pg": "latest",
    "@types/react": "latest",
    "@types/react-dom": "latest",
    "postcss": "latest",
    "tailwindcss": "latest",
    "typescript": "latest",
    "vitest": "latest"
  }
}
`, pkgName, dbDep, redisDeps, toolchain.NodeTypesVersion())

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

	envExample := `# Native SQL database connection
DATABASE_URL=postgres://postgres:postgres@127.0.0.1:5432/app
# Server-side secrets (never exposed to browser)
JWT_SECRET=change-me-in-production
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
