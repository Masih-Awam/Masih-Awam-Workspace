#!/usr/bin/env bash
# Deploys Workspace only from a clean, committed source tree and proves the running revision.
#
#   scripts/deploy-verified.sh            # build app, start, verify
#
# Refuses to run with uncommitted changes, builds the app image with the exact HEAD SHA (OCI revision
# label + linker-injected buildinfo.Revision), and fails unless /healthz reports that same SHA.
set -euo pipefail

cd "$(dirname "$0")/.."

if [ -n "$(git status --porcelain)" ]; then
  echo "refusing to deploy: working tree has uncommitted changes" >&2
  git status --short >&2
  exit 1
fi

SOURCE_REVISION="$(git rev-parse HEAD)"
export SOURCE_REVISION
echo "deploying revision ${SOURCE_REVISION}"

COMPOSE=(docker compose -f compose.yaml -f compose.nexus.yaml)
"${COMPOSE[@]}" build app
"${COMPOSE[@]}" up -d --no-build

HOST="${APP_BIND_HOST:-127.0.0.1}"
PORT="${APP_PORT:-8787}"
for _ in $(seq 1 30); do
  reported="$(curl -fsS -D - -o /dev/null "http://${HOST}:${PORT}/healthz" 2>/dev/null | tr -d '\r' | awk -F': ' 'tolower($1)=="x-source-revision"{print $2}')" || true
  if [ "${reported:-}" = "${SOURCE_REVISION}" ]; then
    echo "verified: running revision ${reported}"
    exit 0
  fi
  sleep 2
done
echo "deployed revision mismatch: expected ${SOURCE_REVISION}, service reported '${reported:-<none>}'" >&2
exit 1
