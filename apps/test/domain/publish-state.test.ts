import { describe, expect, it } from "vitest";
import { defaultConnection } from "../../src/domain/database";
import { buildElement } from "../../src/domain/factories";
import type { DiagramElement, EntityElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import {
  databaseConnectionKey,
  databaseSchemaSignature,
  projectPublishSignature,
  resolvePublishButtonState,
} from "../../src/domain/publish-state";

function makeDbProject(overrides: Partial<Project> = {}): Project {
  const entity = { ...(buildElement("entity", "Company") as EntityElement), schema: "master" };
  const diagram = buildElement("entityDiagram", "MainDiagram") as DiagramElement;
  return {
    id: "db-1",
    name: "ERP Core",
    description: "",
    kind: "database",
    stackId: "postgres",
    colorId: "green",
    database: { ...defaultConnection("postgres"), host: "shared-postgres", database: "shared", username: "postgres" },
    schemas: ["public", "master"],
    elements: [entity, diagram],
    updatedAt: 1000,
    ...overrides,
  };
}

function makeAppProject(overrides: Partial<Project> = {}): Project {
  return {
    id: "app-1",
    name: "Web Portal",
    description: "",
    kind: "frontend",
    stackId: "react-ts",
    colorId: "blue",
    elements: [],
    updatedAt: 1000,
    ...overrides,
  };
}

describe("publish-state", () => {
  it("ignores purely visual diagram edits in databaseSchemaSignature", () => {
    const base = makeDbProject();
    const movedDiagram: Project = {
      ...base,
      description: "Updated description",
      elements: base.elements.map((el) =>
        el.kind === "entityDiagram"
          ? { ...el, positions: { n1: { x: 240, y: 120 } } }
          : el,
      ),
    };
    expect(databaseSchemaSignature(movedDiagram)).toBe(databaseSchemaSignature(base));

    const addedColumn: Project = {
      ...base,
      elements: base.elements.map((el) =>
        el.kind === "entity"
          ? {
              ...el,
              attributes: [
                ...el.attributes,
                {
                  id: "col-note",
                  name: "TempNote",
                  dataType: "text",
                  length: 50,
                  mandatory: false,
                  defaultValue: "",
                  autoNumber: false,
                  deleteRule: "protect",
                },
              ],
            }
          : el,
      ),
    };
    expect(databaseSchemaSignature(addedColumn)).not.toBe(databaseSchemaSignature(base));
  });

  it("changes databaseConnectionKey when database target changes", () => {
    const base = makeDbProject();
    const otherDb = makeDbProject({
      database: { ...defaultConnection("postgres"), host: "other-host", database: "shared", username: "postgres" },
    });
    expect(databaseConnectionKey(otherDb)).not.toBe(databaseConnectionKey(base));
    expect(databaseConnectionKey(makeAppProject())).toBe("");
  });

  it("resolves all PublishButtonState variants for database projects", () => {
    const project = makeDbProject();
    const sig = databaseSchemaSignature(project);

    expect(
      resolvePublishButtonState({ project, errorCount: 2, dbSync: null, lastSimulatedSignature: null }),
    ).toEqual({ status: "errors", errorCount: 2 });

    expect(
      resolvePublishButtonState({
        project,
        errorCount: 0,
        dbSync: { status: "checking", serverHasChanges: false, serverChangeCount: 0, checkedSignature: null },
        lastSimulatedSignature: null,
      }),
    ).toEqual({ status: "checking" });

    expect(
      resolvePublishButtonState({
        project,
        errorCount: 0,
        dbSync: { status: "error", serverHasChanges: true, serverChangeCount: 0, checkedSignature: sig },
        lastSimulatedSignature: null,
      }),
    ).toEqual({ status: "changes" });

    expect(
      resolvePublishButtonState({
        project,
        errorCount: 0,
        dbSync: { status: "ready", serverHasChanges: false, serverChangeCount: 0, checkedSignature: sig },
        lastSimulatedSignature: null,
      }),
    ).toEqual({ status: "up_to_date" });

    expect(
      resolvePublishButtonState({
        project,
        errorCount: 0,
        dbSync: { status: "ready", serverHasChanges: true, serverChangeCount: 4, checkedSignature: sig },
        lastSimulatedSignature: null,
      }),
    ).toEqual({ status: "changes", changeCount: 4 });

    expect(
      resolvePublishButtonState({
        project,
        errorCount: 0,
        dbSync: { status: "ready", serverHasChanges: false, serverChangeCount: 0, checkedSignature: "stale-sig" },
        lastSimulatedSignature: null,
      }),
    ).toEqual({ status: "changes" });
  });

  it("resolves simulated publish state for non-database projects", () => {
    const app = makeAppProject();
    const sig = projectPublishSignature(app);

    expect(
      resolvePublishButtonState({ project: app, errorCount: 0, dbSync: null, lastSimulatedSignature: null }),
    ).toEqual({ status: "changes" });

    expect(
      resolvePublishButtonState({ project: app, errorCount: 0, dbSync: null, lastSimulatedSignature: sig }),
    ).toEqual({ status: "up_to_date" });

    const renamed = { ...app, name: "Web Portal v2" };
    expect(
      resolvePublishButtonState({ project: renamed, errorCount: 0, dbSync: null, lastSimulatedSignature: sig }),
    ).toEqual({ status: "changes" });
  });
});

import { stableStringify } from "@/domain/publish-state";
describe("stableStringify", () => {
  it("reads the same whatever order the keys were written in", () => {
    expect(stableStringify({ b: 1, a: { d: [{ y: 1, x: 2 }], c: 3 } })).toBe(stableStringify({ a: { c: 3, d: [{ x: 2, y: 1 }] }, b: 1 }));
  });
});
