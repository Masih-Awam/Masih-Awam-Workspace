import type { FlowElement, FlowNode } from "./model";

type FlowEdge = FlowElement["edges"][number];

/**
 * Longest-path topological layers of a flow's forward edges (back-edges already removed).
 *
 * A loop's "done" path continues below the whole loop body, so the two never share a row and their lines never cross.
 * That only adds ordering constraints between layers: the flow's own edges are untouched. A flow those constraints cannot
 * satisfy keeps the plain layering rather than losing nodes.
 */
export interface FlowLayering {
  layer: Map<string, number>;
  topoOrder: string[];
  /** For the first node after a loop: the nodes of that loop's body, which the way out has to clear sideways. */
  loopBodies: Map<string, Set<string>>;
}

export function layerFlowNodes(
  mainIds: ReadonlySet<string>,
  nodeById: ReadonlyMap<string, FlowNode>,
  forwardOut: ReadonlyMap<string, readonly FlowEdge[]>,
): FlowLayering {
  const plain = new Map<string, string[]>();
  for (const id of mainIds) plain.set(id, (forwardOut.get(id) ?? []).map((e) => e.to));

  const reachableForward = (from: string): Set<string> => {
    const seen = new Set<string>();
    const pending = [from];
    while (pending.length > 0) {
      const id = pending.pop()!;
      if (seen.has(id)) continue;
      seen.add(id);
      for (const e of forwardOut.get(id) ?? []) pending.push(e.to);
    }
    return seen;
  };

  const withLoopExits = new Map<string, string[]>([...plain].map(([id, to]) => [id, [...to]]));
  const loopBodies = new Map<string, Set<string>>();
  for (const id of mainIds) {
    if (nodeById.get(id)?.type !== "forEach") continue;
    const outs = forwardOut.get(id) ?? [];
    const each = outs.find((e) => e.port === "each");
    const done = outs.find((e) => e.port === "done");
    if (!each || !done) continue;
    const afterLoop = reachableForward(done.to);
    const body = new Set<string>();
    const pending = [each.to];
    while (pending.length > 0) {
      const b = pending.pop()!;
      if (b === id || body.has(b) || afterLoop.has(b)) continue;
      body.add(b);
      for (const e of forwardOut.get(b) ?? []) pending.push(e.to);
    }
    for (const b of body) {
      const list = withLoopExits.get(b)!;
      if (!list.includes(done.to)) list.push(done.to);
    }
    loopBodies.set(done.to, new Set([...(loopBodies.get(done.to) ?? []), ...body]));
  }

  const layerWith = (succ: ReadonlyMap<string, readonly string[]>, bodies: Map<string, Set<string>>): FlowLayering => {
    const layer = new Map<string, number>();
    const inDeg = new Map<string, number>();
    for (const id of mainIds) {
      layer.set(id, 0);
      inDeg.set(id, 0);
    }
    for (const targets of succ.values()) for (const to of targets) inDeg.set(to, (inDeg.get(to) ?? 0) + 1);
    const queue = [...mainIds].filter((id) => inDeg.get(id) === 0);
    const topoOrder: string[] = [];
    while (queue.length > 0) {
      const u = queue.shift()!;
      topoOrder.push(u);
      const lu = layer.get(u)!;
      for (const to of succ.get(u) ?? []) {
        layer.set(to, Math.max(layer.get(to)!, lu + 1));
        const remaining = inDeg.get(to)! - 1;
        inDeg.set(to, remaining);
        if (remaining === 0) queue.push(to);
      }
    }
    return { layer, topoOrder, loopBodies: bodies };
  };

  const layered = layerWith(withLoopExits, loopBodies);
  return layered.topoOrder.length < mainIds.size ? layerWith(plain, new Map()) : layered;
}
