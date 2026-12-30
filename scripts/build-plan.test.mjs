import test from "node:test";
import assert from "node:assert/strict";
import { planForChanges } from "./build-plan.mjs";

test("UI-only edit plans frontend stages and no Go build or sync", () => {
  const plan = planForChanges(["apps/src/features/ide/IdeJobsPanel.tsx"]);
  assert.equal(plan.fallback, false);
  assert.ok(plan.stages.includes("typecheck:app"));
  assert.ok(plan.stages.includes("build:web"));
  assert.ok(plan.stages.includes("test:web"));
  assert.ok(!plan.stages.includes("build:backend"));
  assert.ok(!plan.stages.includes("sync:webui"));
  assert.deepEqual(plan.frontendFeatures, ["ide", "studio"]);
});

test("Go leaf edit plans backend stages and no production web build", () => {
  const plan = planForChanges(["backend/internal/execbroker/discovery.go"]);
  assert.ok(plan.stages.includes("build:backend"));
  assert.ok(plan.stages.includes("test:backend"));
  assert.ok(!plan.stages.includes("build:web"));
  assert.ok(!plan.stages.includes("sync:webui"));
  assert.deepEqual(plan.backendPackages, ["./internal/execbroker"]);
});

test("test-only edits skip production builds", () => {
  const webTest = planForChanges(["apps/test/ide/ide-domain.test.ts"]);
  assert.ok(webTest.stages.includes("test:web"));
  assert.ok(!webTest.stages.includes("build:web"));
  assert.ok(!webTest.stages.includes("build:backend"));
  const goTest = planForChanges(["backend/internal/execbroker/grants_component_test.go"]);
  assert.ok(goTest.stages.includes("test:backend"));
  assert.ok(!goTest.stages.includes("build:backend"));
});

test("skills-only edit skips SPA build", () => {
  const plan = planForChanges(["skills/highcode-core/SKILL.md"]);
  assert.ok(plan.stages.includes("sync:skills"));
  assert.ok(plan.stages.includes("build:backend"));
  assert.ok(!plan.stages.includes("build:web"));
  assert.ok(!plan.stages.includes("sync:webui"));
});

test("global lock/config/unknown changes use conservative full fallback", () => {
  for (const path of ["package-lock.json", "apps/tsconfig.app.json", "backend/go.mod", "unexpected/new-area.bin"]) {
    const plan = planForChanges([path]);
    assert.equal(plan.fallback, true, path);
    assert.ok(plan.stages.includes("build:web"));
    assert.ok(plan.stages.includes("build:backend"));
  }
});

test("documentation-only changes require no build stages", () => {
  const plan = planForChanges(["docs/architecture.md", "AGENTS.md"]);
  assert.deepEqual(plan.stages, []);
  assert.equal(plan.fallback, false);
});
