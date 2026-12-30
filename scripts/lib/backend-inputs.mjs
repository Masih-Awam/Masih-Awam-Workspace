/**
 * Accurate non-Go build inputs for the backend development watcher and affected
 * build plan. These mirror every production `go:embed` directive except the
 * generated webui production SPA/skills copies (skills are synced from canonical
 * `skills/` by the dedicated skills watcher/sync path).
 */
export const BACKEND_EMBEDDED_INPUT_PREFIXES = [
  "internal/skills/agent_installer.mjs",
  "internal/codegen/react/runtime/",
  "internal/codegen/react/runtime_tests/",
  "internal/sandboxd/manifests/",
  "internal/http/templates/",
  "internal/toolchain/lockfiles/",
];

const IGNORED_PREFIXES = [
  "cmd/mawam-desktop/",
  "internal/webui/dist/",
  "internal/webui/skills/",
  ".git/",
  "node_modules/",
];

function normalizeBackendPath(value) {
  return String(value || "")
    .replaceAll("\\", "/")
    .replace(/^\.\//, "")
    .replace(/^\/+/, "");
}

export function isIgnoredBackendPath(value) {
  const rel = normalizeBackendPath(value);
  if (!rel) return true;
  if (IGNORED_PREFIXES.some((prefix) => rel === prefix.slice(0, -1) || rel.startsWith(prefix))) return true;
  if (rel.startsWith("testdata/") || rel.includes("/testdata/")) return true;
  if (rel.includes("/node_modules/") || rel.startsWith("node_modules/")) return true;
  if (rel.includes("/.git/") || rel.startsWith(".git/")) return true;
  return false;
}

export function isEmbeddedBackendInput(value) {
  const rel = normalizeBackendPath(value);
  if (!rel) return false;
  return BACKEND_EMBEDDED_INPUT_PREFIXES.some((prefix) =>
    prefix.endsWith("/") ? rel.startsWith(prefix) : rel === prefix,
  );
}

/** True for Go module inputs and embedded non-Go production inputs. Test files/data are excluded. */
export function isBackendDevInput(value) {
  const rel = normalizeBackendPath(value);
  if (!rel || isIgnoredBackendPath(rel)) return false;
  if (rel === "go.mod" || rel === "go.sum" || rel === "go.work") return true;
  if (rel.endsWith(".go")) return !rel.endsWith("_test.go");
  return isEmbeddedBackendInput(rel);
}

/** Build-plan classification for repository-relative paths beginning with backend/. */
export function isBackendTestOnlyInput(repoRel) {
  const rel = normalizeBackendPath(repoRel).replace(/^backend\//, "");
  if (rel.endsWith("_test.go")) return true;
  if (rel === "test" || rel.startsWith("test/")) return true;
  if (rel.startsWith("testdata/") || rel.includes("/testdata/")) return true;
  return false;
}

export function isBackendProductionInput(repoRel) {
  const rel = normalizeBackendPath(repoRel).replace(/^backend\//, "");
  if (rel.startsWith("internal/webui/dist/") || rel.startsWith("internal/webui/skills/")) return true;
  return isBackendDevInput(rel);
}
