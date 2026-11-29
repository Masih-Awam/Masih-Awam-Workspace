import { describe, expect, it } from "vitest";
import { buildElement } from "../../src/domain/factories";
import { addNode, canFlip, connect, edgeBends, flipNode, moveNode, nodeHeight, patchNode, portsOf } from "../../src/domain/flow";
import type { FlowNode, ServerActionElement } from "../../src/domain/model";

/** A Server Action with the nodes at the places given: [type, x, y], after Start and End. */
function laidOut(places: [type: FlowNode["type"], x: number, y: number][]) {
  let action = buildElement("serverAction", "Act") as ServerActionElement;
  action = { ...action, edges: [] };
  const ids = places.map(([type, x, y]) => {
    action = addNode(action, type, x, y);
    return action.nodes[action.nodes.length - 1].id;
  });
  return { action, ids };
}

describe("flipping a node", () => {
  it("swaps the sides of the exits of a node that has more than one, and nothing else", () => {
    const { action, ids } = laidOut([["if", 200, 100], ["assign", 200, 300]]);
    const [decision, plain] = ids.map((id) => action.nodes.find((node) => node.id === id)!);
    expect(canFlip(decision)).toBe(true);
    expect(canFlip(plain)).toBe(false);
    expect(portsOf(decision)).toEqual(["true", "false"]);
    const flipped = flipNode(action, decision.id);
    expect(portsOf(flipped.nodes.find((node) => node.id === decision.id)!)).toEqual(["false", "true"]);
    expect(flipNode(flipped, decision.id).nodes.find((node) => node.id === decision.id)?.flipped).toBe(false);
    // A node with one exit has nothing to swap, and the lines keep what they lead to.
    expect(flipNode(action, plain.id)).toEqual(action);
    const wired = connect(connect(action, decision.id, "true", plain.id), decision.id, "false", action.nodes[1].id);
    expect(flipNode(wired, decision.id).edges).toEqual(wired.edges);
    expect(patchNode(flipped, decision.id, { name: "Renamed" }).nodes.find((node) => node.id === decision.id)?.flipped).toBe(true);
  });
});

describe("the bend of a line", () => {
  it("gives lines that would lie on top of each other heights of their own", () => {
    // Two lines leave the same row for the same row, and cross the same stretch.
    const { action, ids } = laidOut([["assign", 0, 100], ["assign", 100, 100], ["assign", 300, 400], ["assign", 400, 400]]);
    let wired = connect(action, ids[0], "out", ids[3]);
    wired = connect(wired, ids[1], "out", ids[2]);
    const bends = edgeBends(wired);
    expect(bends.size).toBe(1);
    const [first, second] = wired.edges;
    const start = 100 + nodeHeight("assign");
    const height = (id: string) => start + (bends.get(id) ?? 0.5) * (400 - start);
    expect(Math.abs(height(first.id) - height(second.id))).toBeGreaterThanOrEqual(14);
    expect(height(first.id)).toBeGreaterThan(start);
    expect(height(second.id)).toBeLessThan(400);
  });
  it("leaves lines that do not share a stretch, straight lines, and lines going back up as they are", () => {
    const { action, ids } = laidOut([["assign", 0, 100], ["assign", 600, 100], ["assign", 100, 400], ["assign", 700, 400], ["assign", 0, 600], ["assign", 0, 0]]);
    let wired = connect(action, ids[0], "out", ids[2]);
    wired = connect(wired, ids[1], "out", ids[3]);
    wired = connect(wired, ids[2], "out", ids[4]);
    wired = connect(wired, ids[4], "out", ids[5]);
    expect(wired.edges).toHaveLength(4);
    expect(edgeBends(wired).size).toBe(0);
  });
  it("keeps every bend clear of the nodes at either end, and moves with them", () => {
    const { action, ids } = laidOut([["assign", 0, 100], ["assign", 100, 100], ["assign", 300, 260], ["assign", 400, 260]]);
    let wired = connect(action, ids[0], "out", ids[3]);
    wired = connect(wired, ids[1], "out", ids[2]);
    const tight = edgeBends(wired);
    for (const [id, place] of tight) {
      const edge = wired.edges.find((entry) => entry.id === id)!;
      const from = wired.nodes.find((node) => node.id === edge.from)!;
      const y = from.y + nodeHeight(from.type) + place * (260 - from.y - nodeHeight(from.type));
      expect(y).toBeGreaterThanOrEqual(from.y + nodeHeight(from.type) + 18);
      expect(y).toBeLessThanOrEqual(260 - 18);
    }
    // Move the target down: there is more room, so the bends are worked out again for the new places.
    const moved = moveNode(moveNode(wired, ids[2], 300, 600), ids[3], 400, 600);
    expect(edgeBends(moved).size).toBe(1);
  });
});
