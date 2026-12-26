import { describe, expect, it } from "vitest";
import { computeGitGraphLayout, PENDING_NODE_COLOR } from "@/components/git-graph-layout";
import type { GitHubRemoteCommitSummary } from "@/domain/github";

describe("computeGitGraphLayout", () => {
  it("keeps a genuinely linear branch on a single continuous lane 0", () => {
    const commits: GitHubRemoteCommitSummary[] = [
      { sha: "c3", shortSha: "c3", message: "three", authorName: "A", timestamp: "", parents: ["c2"] },
      { sha: "c2", shortSha: "c2", message: "two", authorName: "A", timestamp: "", parents: ["c1"] },
      { sha: "c1", shortSha: "c1", message: "one", authorName: "A", timestamp: "", parents: [] },
    ];
    const layout = computeGitGraphLayout(commits);
    expect(layout.laneCount).toBe(1);
    expect(layout.rows.map((r) => r.lane)).toEqual([0, 0, 0]);
    expect(layout.edges).toEqual([
      expect.objectContaining({ fromSha: "c3", toSha: "c2", fromLane: 0, toLane: 0, kind: "primary" }),
      expect.objectContaining({ fromSha: "c2", toSha: "c1", fromLane: 0, toLane: 0, kind: "primary" }),
    ]);
  });

  it("allocates secondary colored lanes for fork + merge commits and marks truncated parents", () => {
    const commits: GitHubRemoteCommitSummary[] = [
      { sha: "local_1", shortSha: "local_1", message: "pending", authorName: "A", timestamp: "", parents: ["m1"], pending: true },
      { sha: "m1", shortSha: "m1", message: "merge feat", authorName: "A", timestamp: "", parents: ["c2", "f1"] },
      { sha: "f1", shortSha: "f1", message: "feat", authorName: "A", timestamp: "", parents: ["c1"] },
      { sha: "c2", shortSha: "c2", message: "main 2", authorName: "A", timestamp: "", parents: ["c1"] },
      { sha: "c1", shortSha: "c1", message: "base", authorName: "A", timestamp: "", parents: ["older_outside"] },
    ];
    const layout = computeGitGraphLayout(commits);
    expect(layout.laneCount).toBe(2);
    expect(layout.rows[0].color).toBe(PENDING_NODE_COLOR);
    expect(layout.edges.some((e) => e.fromSha === "m1" && e.toSha === "f1" && e.kind === "merge" && e.fromLane !== e.toLane)).toBe(true);
    expect(layout.edges.some((e) => e.fromSha === "f1" && e.toSha === "c1" && e.kind === "fork")).toBe(true);
    expect(layout.edges.some((e) => e.fromSha === "c1" && e.toSha === "older_outside" && e.kind === "truncated")).toBe(true);
  });
});
