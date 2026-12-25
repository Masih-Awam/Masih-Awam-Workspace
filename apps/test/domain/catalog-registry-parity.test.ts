import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { NODE_DEFS } from "../../src/domain/flow-nodes";
import { PROTOCOLS } from "../../src/domain/services";
import { SHADCN_UI_COMPONENTS } from "../../src/domain/shadcn-catalog";
import { WIDGET_DEFS } from "../../src/domain/widgets";

type FlowNodeManifestEntry = {
  id: string;
  category: string;
  layers: string[];
  hasInput: boolean;
  ports: string[];
  inPalette: boolean;
  blockOnly: boolean;
  needsServerLogic: boolean;
  protocol: string;
};

type CatalogManifest = {
  widgetPrimitives: string[];
  componentAliases: string[];
  flowNodes: FlowNodeManifestEntry[];
};

const manifestPath = fileURLToPath(new URL("../../../backend/test/testdata/catalog-registry-parity.json", import.meta.url));
const manifest = JSON.parse(readFileSync(manifestPath, "utf8")) as CatalogManifest;

describe("Studio catalog registry parity", () => {
  it("keeps Go widget primitives and curated aliases aligned with TypeScript registries", () => {
    expect(Object.keys(WIDGET_DEFS).sort()).toEqual(manifest.widgetPrimitives);

    const shadcnIDs = new Set(SHADCN_UI_COMPONENTS.map((component) => component.slug));
    for (const id of manifest.componentAliases) {
      expect(shadcnIDs.has(id), `Go alias ${id} must exist in SHADCN_UI_COMPONENTS`).toBe(true);
    }
  });

  it("keeps flow node IDs, allowed layers, ports, and protocol metadata aligned", () => {
    const nodes = Object.values(NODE_DEFS)
      .map((node): FlowNodeManifestEntry => ({
        id: node.type,
        category: node.group,
        layers: [...node.layers],
        hasInput: node.hasInput,
        ports: [...node.ports],
        inPalette: node.inPalette,
        blockOnly: node.blockOnly ?? false,
        needsServerLogic: node.needsServerLogic ?? false,
        protocol: node.protocol ?? "",
      }))
      .sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));

    expect(nodes).toEqual(manifest.flowNodes);
    expect(PROTOCOLS.map((protocol) => `${protocol.id}Service`).sort()).toEqual(
      manifest.flowNodes.filter((node) => node.protocol !== "").map((node) => node.id).sort(),
    );
  });
});
