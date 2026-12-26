import type { GitHubRemoteCommitSummary } from "@/domain/github";

export const GRAPH_LANE_COLORS = [
  "#3b82f6", // blue (primary lane)
  "#10b981", // emerald
  "#a855f7", // purple
  "#f97316", // orange
  "#ec4899", // pink
  "#06b6d4", // cyan
] as const;

export const PENDING_NODE_COLOR = "#f59e0b";

export interface GraphEdge {
  fromSha: string;
  toSha: string;
  fromRow: number;
  toRow: number;
  fromLane: number;
  toLane: number;
  color: string;
  kind: "primary" | "merge" | "fork" | "truncated";
}

export interface GraphRowLayout {
  sha: string;
  row: number;
  lane: number;
  color: string;
  pending: boolean;
  /** Lane index -> SHA passing vertically from above this row into this row. */
  incomingLanes: (string | null)[];
}

export interface GraphLayout {
  rows: GraphRowLayout[];
  edges: GraphEdge[];
  laneCount: number;
}

function findOrAllocateLane(active: (string | null)[], targetSha: string): number {
  const existing = active.indexOf(targetSha);
  if (existing >= 0) return existing;
  const free = active.indexOf(null);
  if (free >= 0) {
    active[free] = targetSha;
    return free;
  }
  active.push(targetSha);
  return active.length - 1;
}

/**
 * Computes deterministic VS Code-style DAG lane assignments and connected parent edges
 * from real commit SHAs and parent IDs across the loaded commit window.
 */
export function computeGitGraphLayout(commits: GitHubRemoteCommitSummary[]): GraphLayout {
  if (commits.length === 0) {
    return { rows: [], edges: [], laneCount: 1 };
  }

  const rowBySha = new Map<string, number>();
  commits.forEach((c, idx) => rowBySha.set(c.sha, idx));

  const activeLanes: (string | null)[] = [];
  const rows: GraphRowLayout[] = [];
  let maxLane = 0;

  for (let row = 0; row < commits.length; row++) {
    const commit = commits[row];
    const incomingLanes = [...activeLanes];

    let lane = activeLanes.indexOf(commit.sha);
    if (lane < 0) {
      lane = findOrAllocateLane(activeLanes, commit.sha);
    }
    if (lane > maxLane) maxLane = lane;

    // Clear any duplicate reservations pointing to this commit (converging branches).
    for (let i = 0; i < activeLanes.length; i++) {
      if (i !== lane && activeLanes[i] === commit.sha) {
        activeLanes[i] = null;
      }
    }

    const parents = commit.parents ?? [];
    if (parents.length === 0) {
      activeLanes[lane] = null;
    } else {
      // First parent continues down the same lane.
      activeLanes[lane] = parents[0];
      for (let pIdx = 1; pIdx < parents.length; pIdx++) {
        const pSha = parents[pIdx];
        const pLane = findOrAllocateLane(activeLanes, pSha);
        if (pLane > maxLane) maxLane = pLane;
      }
    }

    // Trim trailing nulls to keep lane count compact.
    while (activeLanes.length > 1 && activeLanes[activeLanes.length - 1] === null) {
      activeLanes.pop();
    }

    rows.push({
      sha: commit.sha,
      row,
      lane,
      color: commit.pending ? PENDING_NODE_COLOR : GRAPH_LANE_COLORS[lane % GRAPH_LANE_COLORS.length],
      pending: Boolean(commit.pending),
      incomingLanes,
    });
  }

  const laneByRow = new Map<number, number>();
  rows.forEach((r) => laneByRow.set(r.row, r.lane));

  const edges: GraphEdge[] = [];
  for (let row = 0; row < commits.length; row++) {
    const commit = commits[row];
    const fromLane = rows[row].lane;
    const parents = commit.parents ?? [];
    parents.forEach((parentSha, pIdx) => {
      const targetRow = rowBySha.get(parentSha);
      if (targetRow !== undefined) {
        const toLane = laneByRow.get(targetRow) ?? fromLane;
        const colorLane = pIdx === 0 ? fromLane : toLane;
        edges.push({
          fromSha: commit.sha,
          toSha: parentSha,
          fromRow: row,
          toRow: targetRow,
          fromLane,
          toLane,
          color: commit.pending
            ? PENDING_NODE_COLOR
            : GRAPH_LANE_COLORS[colorLane % GRAPH_LANE_COLORS.length],
          kind: pIdx > 0 ? "merge" : fromLane !== toLane ? "fork" : "primary",
        });
      } else {
        // Parent is outside loaded window (truncated ancestry).
        edges.push({
          fromSha: commit.sha,
          toSha: parentSha,
          fromRow: row,
          toRow: commits.length - 1,
          fromLane,
          toLane: fromLane,
          color: commit.pending
            ? PENDING_NODE_COLOR
            : GRAPH_LANE_COLORS[fromLane % GRAPH_LANE_COLORS.length],
          kind: "truncated",
        });
      }
    });
  }

  return {
    rows,
    edges,
    laneCount: Math.max(1, maxLane + 1),
  };
}
