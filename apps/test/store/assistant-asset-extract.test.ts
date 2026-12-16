import { describe, expect, it, vi } from "vitest";
import type { ModelSpec } from "@/domain/frontend-model-types";
import { createPendingAssetCollector, extractAndUploadModelAssets } from "@/store/assistant-asset-extract";

describe("extractAndUploadModelAssets", () => {
  it("extracts base64 images from variables and widgets, uploads them as Studio assets, and rewrites references", async () => {
    const pngBase64 = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUg==";
    const jpgBase64 = "data:image/jpeg;base64,/9j/4AAQSkZJRg==";

    const model: ModelSpec = {
      variables: [
        {
          name: "projects",
          type: "text",
          value: [
            { title: "Of The Oak", image: pngBase64 },
            { title: "Everswap", image: jpgBase64 },
          ],
        },
      ],
      screens: [
        {
          name: "Home",
          route: "/",
          widgets: [
            {
              type: "image",
              name: "HeroStill",
              props: { src: `"${pngBase64}"`, alt: "Hero" },
            },
            {
              type: "container",
              pattern: "feature-card",
              name: "Card",
              props: { src: jpgBase64 },
            },
          ],
        },
      ],
    };

    const uploader = vi.fn(async (_projectId: string, blob: Blob, fileName?: string) => ({
      ok: true as const,
      asset: {
        storageKey: `uuid-${fileName ?? "asset"}`,
        fileName: fileName ?? "asset.png",
        mimeType: blob.type || "image/png",
        size: blob.size,
        url: `/api/v1/projects/p1/assets/uuid-${fileName ?? "asset"}`,
      },
    }));

    const collector = createPendingAssetCollector([]);
    const assets = await extractAndUploadModelAssets("p1", model, collector, uploader);

    expect(uploader).toHaveBeenCalledTimes(2);
    expect(assets).toHaveLength(2);
    expect(assets.every((a) => Boolean(a.storageKey) && a.dataUrl === undefined)).toBe(true);

    const vars = model.variables?.[0]?.value as { title: string; image: string }[];
    expect(vars[0]!.image).toMatch(/^\/api\/v1\/projects\/p1\/assets\/uuid-/);
    expect(vars[1]!.image).toMatch(/^\/api\/v1\/projects\/p1\/assets\/uuid-/);
    expect(JSON.stringify(model)).not.toContain("data:image/");

    const heroWidget = model.screens?.[0]?.widgets?.[0];
    expect(heroWidget?.props?.asset).toBe(assets[0]?.id);
    expect(heroWidget?.props?.src).toBeUndefined();

    const patternWidget = model.screens?.[0]?.widgets?.[1];
    expect(patternWidget?.props?.src).toMatch(/^\/api\/v1\/projects\/p1\/assets\/uuid-/);
  });

  it("extracts base64 images from screen/block patches (props.src and replaceWith)", async () => {
    const webpBase64 = "data:image/webp;base64,UklGRh4AAABXRUJQVlA4";
    const model: ModelSpec = {
      screens: [
        {
          name: "About",
          route: "/about",
          patches: [
            { widgetId: "w-photo", props: { src: `"${webpBase64}"`, alt: "TeamPhoto" } },
            { widgetId: "w-slot", replaceWith: { type: "image", name: "LabsImg", props: { src: `"${webpBase64}"`, alt: "Labs" } } },
          ],
        },
      ],
    };
    const uploader = vi.fn(async (_projectId: string, blob: Blob, fileName?: string) => ({
      ok: true as const,
      asset: {
        storageKey: `k-${fileName ?? "img"}`,
        fileName: fileName ?? "img.webp",
        mimeType: blob.type || "image/webp",
        size: blob.size,
        url: `/api/v1/projects/p1/assets/k-${fileName ?? "img"}`,
      },
    }));

    const collector = createPendingAssetCollector([]);
    const assets = await extractAndUploadModelAssets("p1", model, collector, uploader);
    expect(uploader).toHaveBeenCalledTimes(1);
    expect(assets).toHaveLength(1);
    expect(model.screens?.[0]?.patches?.[0]?.props?.asset).toBe(assets[0]?.id);
    expect(model.screens?.[0]?.patches?.[0]?.props?.src).toBeUndefined();
    expect(model.screens?.[0]?.patches?.[1]?.replaceWith?.props?.asset).toBe(assets[0]?.id);
  });
});
