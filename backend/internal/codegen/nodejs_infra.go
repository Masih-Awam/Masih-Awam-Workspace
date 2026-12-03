package codegen

import (
	"fmt"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitNodeInfra(ir IRProject) []toolchain.File {
	files := []toolchain.File{
		{Path: "package.json", Content: emitPackageJSON(ir)},
		{Path: "tsconfig.json", Content: emitTSConfig()},
		{Path: "tsconfig.build.json", Content: emitTSBuildConfig()},
		{Path: "biome.json", Content: emitBiomeConfig()},
		{Path: "vitest.config.ts", Content: emitVitestConfig()},
		{Path: "Dockerfile", Content: emitAppDockerfile()},
		{Path: "docker-compose.yml", Content: emitDockerCompose(ir)},
		{Path: ".env", Content: emitEnvFile(ir, true)},
		{Path: ".env.example", Content: emitEnvFile(ir, false)},
		{Path: "README.md", Content: emitReadme(ir)},
	}
	files = append(files, emitVitestTests(ir)...)
	return files
}

func emitPackageJSON(ir IRProject) string {
	deps := []string{}
	switch ir.FrameworkID {
	case "fastify":
		deps = append(deps, `    "fastify": "^5.2.1"`)
	case "nestjs":
		deps = append(deps, `    "@nestjs/common": "^11.0.11"`, `    "@nestjs/core": "^11.0.11"`, `    "reflect-metadata": "^0.2.2"`)
	case "hapi":
		deps = append(deps, `    "@hapi/hapi": "^21.3.12"`)
	default:
		deps = append(deps, `    "express": "^4.21.2"`)
	}
	if ir.DatabaseEngine == "mysql" || ir.DatabaseEngine == "mariadb" {
		deps = append(deps, `    "mysql2": "^3.13.0"`)
	} else {
		deps = append(deps, `    "pg": "^8.14.1"`)
	}
	if ir.RedisEnabled || len(ir.Workflows) > 0 {
		deps = append(deps, `    "bullmq": "^5.45.1"`, `    "ioredis": "^5.5.0"`)
	}
	devDeps := []string{
		`    "@biomejs/biome": "^1.9.4"`,
		`    "@types/node": "^26.6.11"`,
	}
	if ir.FrameworkID == "" || ir.FrameworkID == "express" {
		devDeps = append(devDeps, `    "@types/express": "^5.0.0"`)
	}
	if ir.DatabaseEngine != "mysql" && ir.DatabaseEngine != "mariadb" {
		devDeps = append(devDeps, `    "@types/pg": "^8.11.11"`)
	}
	devDeps = append(devDeps,
		`    "typescript": "^5.8.2"`,
		`    "vitest": "^3.1.1"`,
	)
	return fmt.Sprintf(`{
  "name": %q,
  "version": "0.1.0",
  "private": true,
  "type": "module",
  "scripts": {
    "build": "tsc -p tsconfig.build.json",
    "start": "node --env-file-if-exists=.env dist/server.js",
    "lint": "biome check .",
    "test": "vitest run",
    "migrate:up": "node -e \"import('./dist/data/migrations/migrator.js').then(async m => { const { createDatabasePool } = await import('./dist/repository/db.js'); const db = await createDatabasePool(); console.log(await new m.MigrationRunner(db).migrateUp()); await db.close(); })\"",
    "migrate:down": "node -e \"import('./dist/data/migrations/migrator.js').then(async m => { const { createDatabasePool } = await import('./dist/repository/db.js'); const db = await createDatabasePool(); console.log(await new m.MigrationRunner(db).migrateDown(1)); await db.close(); })\""
  },
  "dependencies": {
%s
  },
  "devDependencies": {
%s
  }
}
`, ir.Slug, strings.Join(deps, ",\n"), strings.Join(devDeps, ",\n"))
}

func emitTSBuildConfig() string {
	return `{
  "extends": "./tsconfig.json",
  "compilerOptions": {
    "rootDir": "src",
    "outDir": "dist"
  },
  "include": ["src/**/*.ts"]
}
`
}

func emitTSConfig() string {
	return `{
  "compilerOptions": {
    "target": "ES2022",
    "module": "ESNext",
    "moduleResolution": "Bundler",
    "outDir": "dist",
    "rootDir": ".",
    "strict": true,
    "skipLibCheck": true,
    "esModuleInterop": true,
    "experimentalDecorators": true,
    "emitDecoratorMetadata": true
  },
  "include": ["src/**/*.ts", "tests/**/*.ts"]
}
`
}

func emitBiomeConfig() string {
	return `{
  "$schema": "https://biomejs.dev/schemas/1.9.4/schema.json",
  "linter": {
    "enabled": true,
    "rules": {
      "recommended": true,
      "style": {
        "useImportType": "off"
      }
    }
  },
  "formatter": {
    "enabled": true,
    "indentStyle": "space",
    "indentWidth": 2
  }
}
`
}

func emitVitestConfig() string {
	return generatedHeader + `import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    environment: "node",
    pool: "threads",
    isolate: false,
    include: ["tests/**/*.test.ts"],
  },
});
`
}

func emitAppDockerfile() string {
	return `FROM node:26-alpine AS build
WORKDIR /app
COPY package.json ./
RUN npm install
COPY . .
RUN npm run build

FROM node:26-alpine
WORKDIR /app
ENV NODE_ENV=production
COPY --from=build /app/package.json ./
COPY --from=build /app/node_modules ./node_modules
COPY --from=build /app/dist ./dist
COPY --from=build /app/migrations ./migrations
EXPOSE 3000
CMD ["node", "dist/server.js"]
`
}

func emitDockerCompose(ir IRProject) string {
	var b strings.Builder
	b.WriteString(`services:
  app:
    build: .
    ports:
      - "3000:3000"
    environment:
      PORT: 3000
`)
	if ir.RedisEnabled || len(ir.Workflows) > 0 {
		b.WriteString(fmt.Sprintf("      REDIS_URL: redis://%s:%d\n    depends_on:\n      - redis\n\n  redis:\n    image: redis:7-alpine\n    ports:\n      - \"6379:6379\"\n", ir.RedisHost, ir.RedisPort))
	}
	return b.String()
}

func isSecretEnvName(name string) bool {
	upper := strings.ToUpper(name)
	for _, kw := range []string{"SECRET", "PASSWORD", "TOKEN", "KEY", "PASS"} {
		if strings.Contains(upper, kw) {
			return true
		}
	}
	return false
}

func formatDatabaseURL(ir IRProject, includeCredentials bool) string {
	engine := strings.ToLower(strings.TrimSpace(ir.DatabaseEngine))
	if engine == "sqlite" {
		dbFile := ir.DatabaseName
		if dbFile == "" {
			dbFile = "data/app.db"
		}
		return dbFile
	}
	host := ir.DatabaseHost
	if host == "" {
		host = "localhost"
	}
	port := ir.DatabasePort
	if port == 0 {
		if engine == "mysql" || engine == "mariadb" {
			port = 3306
		} else {
			port = 5432
		}
	}
	user := ir.DatabaseUser
	if user == "" {
		user = "postgres"
		if engine == "mysql" || engine == "mariadb" {
			user = "root"
		}
	}
	dbName := ir.DatabaseName
	if dbName == "" {
		dbName = ir.Slug
	}
	scheme := "postgresql"
	if engine == "mysql" || engine == "mariadb" {
		scheme = "mysql"
	}
	if !includeCredentials {
		return fmt.Sprintf("%s://%s:<password>@%s:%d/%s", scheme, user, host, port, dbName)
	}
	return fmt.Sprintf("%s://%s@%s:%d/%s", scheme, user, host, port, dbName)
}

type infraEnvEntry struct {
	key      string
	value    string
	isSecret bool
}

type infraEnvGroup struct {
	header  string
	entries []infraEnvEntry
}

func externalDBEnvPrefix(ext IRExternalDatabase, counts map[string]int) string {
	raw := ext.ID
	if raw == "" {
		raw = ext.Name
	}
	base := "DB_" + strings.ToUpper(ToSnake(raw))
	if base == "DB_" {
		base = "DB_EXTERNAL"
	}
	counts[base]++
	if counts[base] > 1 {
		return fmt.Sprintf("%s_%d", base, counts[base])
	}
	return base
}

func formatExternalDatabaseURL(ext IRExternalDatabase, includeCredentials bool) string {
	engine := strings.ToLower(strings.TrimSpace(ext.Engine))
	if engine == "sqlite" {
		dbFile := strings.TrimSpace(ext.Database)
		if dbFile == "" {
			dbFile = "data/" + ext.ID + ".db"
		}
		return "file:" + dbFile
	}
	host := strings.TrimSpace(ext.Host)
	if host == "" {
		host = "localhost"
	}
	port := ext.Port
	if port <= 0 {
		if engine == "mysql" || engine == "mariadb" {
			port = 3306
		} else {
			port = 5432
		}
	}
	dbName := strings.TrimSpace(ext.Database)
	if dbName == "" {
		dbName = ext.ID
	}
	user := strings.TrimSpace(ext.Username)
	if user == "" {
		user = "postgres"
	}
	scheme := "postgresql"
	if engine == "mysql" || engine == "mariadb" {
		scheme = "mysql"
	}
	if !includeCredentials {
		return fmt.Sprintf("%s://%s:<password>@%s:%d/%s", scheme, user, host, port, dbName)
	}
	return fmt.Sprintf("%s://%s@%s:%d/%s", scheme, user, host, port, dbName)
}

func collectInfraEnvGroups(ir IRProject, includeValues bool) []infraEnvGroup {
	groups := []infraEnvGroup{
		{
			header: "Server",
			entries: []infraEnvEntry{
				{key: "PORT", value: "3000"},
			},
		},
	}

	// Internal Database
	intEngine := strings.ToLower(strings.TrimSpace(ir.InternalDatabaseEngine))
	if intEngine == "sqlite" || (!ir.HasExplicitDatabase && len(ir.ExternalDatabases) > 0) {
		dbFile := strings.TrimSpace(ir.InternalDatabaseName)
		if dbFile == "" {
			dbFile = "data/app.db"
		}
		groups = append(groups, infraEnvGroup{
			header: "Internal Database (SQLite)",
			entries: []infraEnvEntry{
				{key: "DB_ENGINE", value: "sqlite"},
				{key: "DB_FILE", value: dbFile},
				{key: "DATABASE_URL", value: "file:" + dbFile},
			},
		})
	} else if ir.HasExplicitDatabase || ir.DatabaseSourceID != "" || len(ir.Entities) > 0 {
		engine := ir.InternalDatabaseEngine
		if engine == "" {
			engine = ir.DatabaseEngine
		}
		host := ir.InternalDatabaseHost
		if host == "" {
			host = ir.DatabaseHost
		}
		port := ir.InternalDatabasePort
		if port == 0 {
			port = ir.DatabasePort
		}
		dbName := ir.InternalDatabaseName
		if dbName == "" {
			dbName = ir.DatabaseName
		}
		user := ir.InternalDatabaseUser
		if user == "" {
			user = ir.DatabaseUser
		}
		schema := ir.InternalDatabaseSchema
		if schema == "" {
			schema = ir.DatabaseSchema
		}
		var dbEntries []infraEnvEntry
		dbEntries = append(dbEntries, infraEnvEntry{key: "DB_ENGINE", value: engine})
		if host != "" {
			dbEntries = append(dbEntries, infraEnvEntry{key: "DB_HOST", value: host})
		}
		if port > 0 {
			dbEntries = append(dbEntries, infraEnvEntry{key: "DB_PORT", value: fmt.Sprintf("%d", port)})
		}
		if dbName != "" {
			dbEntries = append(dbEntries, infraEnvEntry{key: "DB_NAME", value: dbName})
		}
		if user != "" {
			dbEntries = append(dbEntries, infraEnvEntry{key: "DB_USER", value: user})
		}
		if schema != "" {
			dbEntries = append(dbEntries, infraEnvEntry{key: "DB_SCHEMA", value: schema})
		}
		dbEntries = append(dbEntries, infraEnvEntry{key: "DATABASE_URL", value: formatDatabaseURL(ir, includeValues)})
		groups = append(groups, infraEnvGroup{
			header:  "Internal Database",
			entries: dbEntries,
		})
	}

	// External / Imported Databases (1..N)
	prefixCounts := map[string]int{}
	for _, ext := range ir.ExternalDatabases {
		prefix := externalDBEnvPrefix(ext, prefixCounts)
		label := ext.Name
		if label == "" {
			label = ext.ID
		}
		extEngine := strings.ToLower(strings.TrimSpace(ext.Engine))
		if extEngine == "sqlite" {
			dbFile := strings.TrimSpace(ext.Database)
			if dbFile == "" {
				dbFile = "data/" + ext.ID + ".db"
			}
			groups = append(groups, infraEnvGroup{
				header: fmt.Sprintf("External Database: %s (%s)", label, ext.ID),
				entries: []infraEnvEntry{
					{key: prefix + "_ENGINE", value: "sqlite"},
					{key: prefix + "_FILE", value: dbFile},
					{key: prefix + "_URL", value: "file:" + dbFile},
				},
			})
			continue
		}
		if extEngine == "" {
			extEngine = "postgres"
		}
		var extEntries []infraEnvEntry
		extEntries = append(extEntries, infraEnvEntry{key: prefix + "_ENGINE", value: extEngine})
		if ext.Host != "" {
			extEntries = append(extEntries, infraEnvEntry{key: prefix + "_HOST", value: ext.Host})
		}
		if ext.Port > 0 {
			extEntries = append(extEntries, infraEnvEntry{key: prefix + "_PORT", value: fmt.Sprintf("%d", ext.Port)})
		}
		if ext.Database != "" {
			extEntries = append(extEntries, infraEnvEntry{key: prefix + "_NAME", value: ext.Database})
		}
		if ext.Username != "" {
			extEntries = append(extEntries, infraEnvEntry{key: prefix + "_USER", value: ext.Username})
		}
		if ext.Schema != "" {
			extEntries = append(extEntries, infraEnvEntry{key: prefix + "_SCHEMA", value: ext.Schema})
		}
		extEntries = append(extEntries, infraEnvEntry{key: prefix + "_URL", value: formatExternalDatabaseURL(ext, includeValues)})
		groups = append(groups, infraEnvGroup{
			header:  fmt.Sprintf("External Database: %s (%s)", label, ext.ID),
			entries: extEntries,
		})
	}

	// External Redis
	if ir.RedisEnabled || len(ir.Workflows) > 0 {
		groups = append(groups, infraEnvGroup{
			header: "External Cache: Redis",
			entries: []infraEnvEntry{
				{key: "REDIS_HOST", value: ir.RedisHost},
				{key: "REDIS_PORT", value: fmt.Sprintf("%d", ir.RedisPort)},
				{key: "REDIS_URL", value: fmt.Sprintf("redis://%s:%d", ir.RedisHost, ir.RedisPort)},
			},
		})
	}

	return groups
}

func emitEnvFile(ir IRProject, includeValues bool) string {
	var b strings.Builder
	groups := collectInfraEnvGroups(ir, includeValues)
	for i, g := range groups {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(fmt.Sprintf("# %s\n", g.header))
		for _, e := range g.entries {
			b.WriteString(fmt.Sprintf("%s=%s\n", e.key, e.value))
		}
	}

	if len(ir.Environments) > 0 {
		b.WriteString("\n# Studio Environments\n")
		for _, ev := range ir.Environments {
			key := strings.ToUpper(ToSnake(ev.Name))
			if key == "" {
				continue
			}
			val := ""
			if includeValues || !isSecretEnvName(key) {
				val = ev.Value
			}
			b.WriteString(fmt.Sprintf("%s=%s\n", key, val))
		}
	}
	return b.String()
}

func emitReadme(ir IRProject) string {
	return fmt.Sprintf(`# %s

Generated by **Masih Awam Studio** (`+"`nodejs / %s`"+`).

## Folder Structure (1:1 with Studio Tabs & Barrel Pattern)

- `+"`src/data/`"+` — **Data** tab: `+"`entities/`"+`, `+"`queries/`"+`, `+"`variables/`"+`, and `+"`migrations/`"+` (each with `+"`index.ts`"+` barrel)
- `+"`src/repository/`"+` — **Repository** tab: `+"`db.ts`"+`, `+"`errors.ts`"+`, `+"`structures/`"+`, `+"`services/`"+`, and `+"`actions/`"+` (each with `+"`index.ts`"+` barrel)
- `+"`src/logic/`"+` — **Logic** tab: `+"`structures/`"+`, `+"`actions/`"+`, `+"`workflows/`"+` (BullMQ + DB State Machine), `+"`roles.ts`"+`, `+"`errors.ts`"+` (each with `+"`index.ts`"+` barrel)
- `+"`src/handlers/`"+` — **Handlers** tab: %s HTTP routes and `+"`timers/`"+` (`+"`index.ts`"+` barrel)
- `+"`src/infra/`"+` — Cross-cutting standards: W3C `+"`traceparent`"+` + `+"`X-Request-Id`"+` (`+"`context.ts`"+`), ISO 8601 structured `+"`logger.ts`"+`, OWASP `+"`security.ts`"+`, RFC 9457 `+"`problem.ts`"+`, and OpenAPI 3.1.0 (`+"`openapi.ts`"+`, served at `+"`GET /openapi.json`"+` & `+"`GET /docs`"+`) (`+"`index.ts`"+` barrel)
- `+"`openapi.json`"+` — OpenAPI 3.1.0 machine-readable API contract (with RFC 9457 `+"`ProblemDetails`"+` & `+"`bearerAuth`"+`)
- `+"`migrations/`"+` — Versioned `+"`*.up.sql`"+`, `+"`*.down.sql`"+` rollback scripts, and `+"`journal.json`"+`
- `+"`tests/`"+` — Vitest unit tests split 1:1 (`+"`tests/infra/`"+`, `+"`tests/data/`"+`, `+"`tests/repository/`"+`, `+"`tests/logic/`"+`, `+"`tests/handlers/`"+`)

## Run Locally

`+"```bash\nnpm install\nnpm run lint\nnpm test\ndocker compose up --build\n```"+`
`, ir.Name, ir.FrameworkID, strings.ToUpper(ir.FrameworkID[:1])+ir.FrameworkID[1:])
}
