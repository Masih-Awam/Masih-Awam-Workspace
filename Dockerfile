# syntax=docker/dockerfile:1.7

# 1. The React app, built to static files.
FROM node:22-alpine AS web
WORKDIR /src/apps
COPY apps/package.json apps/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY apps/ ./
RUN npm run build

# 2. The Go server: one static binary (no cgo, so it runs on a base image with nothing else in it).
FROM golang:1.26-alpine AS server
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY backend/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-s -w" -o /out/server ./cmd/server
# Empty folders that the unprivileged user owns, so a volume mounted on them starts out writable.
RUN mkdir -p /out/data/projects /out/data/workspace-projects

# 3. Runtime: distroless static has no shell, no package manager and a built-in non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=server /out/server /server
COPY --from=web /src/apps/dist /app/web
COPY --from=server --chown=65532:65532 /out/data /data
ENV PORT=8787 \
    WEB_DIR=/app/web \
    DB_DRIVER=sqlite \
    DB_DSN=/data/masihawam.db \
    PROJECTS_DIR=/data/workspace-projects \
    PROJECT_DB_DIR=/data/projects \
    # Password hashing briefly needs 64 MiB; this soft limit makes Go hand that memory back afterwards.
    GOMEMLIMIT=96MiB
EXPOSE 8787
USER 65532:65532
HEALTHCHECK --interval=30s --timeout=4s --start-period=10s --retries=3 CMD ["/server", "-healthcheck"]
ENTRYPOINT ["/server"]
