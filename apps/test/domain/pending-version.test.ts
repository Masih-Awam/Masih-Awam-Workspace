import { describe, expect, it } from "vitest";
import { changesSince } from "../../src/domain/pending";
import type { Project } from "../../src/domain/project";
import { parseProject, projectFailureMessage } from "../../src/domain/projects-api";

const baseProject: Project = {
  id: "proj-1",
  name: "Portal",
  description: "React app",
  kind: "frontend",
  stackId: "react",
  colorId: "amber",
  version: 1,
  updatedAt: 1000,
  elements: [],
};

describe("pending version handling", () => {
  it("ignores version-only bumps in changesSince", () => {
    expect(changesSince(baseProject, { ...baseProject, version: 2 })).toEqual([]);
    expect(changesSince({ ...baseProject, version: undefined }, { ...baseProject, version: 3 })).toEqual([]);
    expect(changesSince(baseProject, { ...baseProject, version: 2, name: "Portal v2" })).toEqual(["Project settings"]);
  });

  it("preserves positive integer version in parseProject and drops invalid values", () => {
    expect(parseProject({ ...baseProject, version: 4 })?.version).toBe(4);
    expect(parseProject({ ...baseProject, version: 0 })?.version).toBeUndefined();
    expect(parseProject({ ...baseProject, version: -1 })?.version).toBeUndefined();
    expect(parseProject({ ...baseProject, version: 1.5 })?.version).toBeUndefined();
    expect(parseProject({ ...baseProject, version: "2" })?.version).toBeUndefined();
  });

  it("distinguishes 409 version_conflict from duplicate project ID 409", () => {
    expect(projectFailureMessage(409, "version_conflict")).toBe(
      "This project was updated elsewhere. Reload the latest version or overwrite to resolve the conflict.",
    );
    expect(projectFailureMessage(409, "duplicate_id")).toBe("A project with this ID already exists.");
    expect(projectFailureMessage(409)).toBe("A project with this ID already exists.");
  });
});
