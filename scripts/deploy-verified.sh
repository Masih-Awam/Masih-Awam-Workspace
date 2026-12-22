#!/usr/bin/env bash
# Builds Workspace from a clean, committed source tree, restarts the native Go daemon, and proves the running revision.
#
#   scripts/deploy-verified.sh
#
# Refuses to run with uncommitted changes, builds the embedded SPA + mawam binary with linker-injected
# buildinfo.Revision, restarts via `mawam restart`, and fails unless /healthz reports that exact SHA.
set -euo pipefail

cd "$(dirname "$0")/.."

if [ -n "$(git status --porcelain)" ]; then
  echo "refusing to deploy: working tree has uncommitted changes" >&2
  git status --short >&2
  exit 1
fi

SOURCE_REVISION="$(git rev-parse HEAD)"
echo "deploying revision ${SOURCE_REVISION}"

npm run build --workspace=masih-awam-workspace-app
node scripts/sync-webui.mjs
mkdir -p bin
go -C backend build -ldflags "-X github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo.Revision=${SOURCE_REVISION}" -o ../bin/mawam ./cmd/mawam

./bin/mawam restart

HOST="${BIND_HOST:-127.0.0.1}"
PORT="${PORT:-8787}"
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
