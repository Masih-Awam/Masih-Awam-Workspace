import { uploadProjectAsset } from "@/adapters/assets-api";
import type { ModelSpec } from "@/domain/frontend-model-types";
import { createId, uniqueName } from "@/domain/ids";
import type { AssetElement } from "@/domain/model";

const DATA_IMAGE_URI_RE = /data:image\/([a-z0-9.+-]+);base64,([A-Za-z0-9+/=]+)/gi;
const PURE_DATA_IMAGE_RE = /^data:image\/[a-z0-9.+-]+;base64,[A-Za-z0-9+/=]+$/i;

export type AssetRegistrar = (input: { src: string; alt?: string }) => string | null;

export interface PendingAssetCollector {
  registerAsset: AssetRegistrar;
  pendingAssets: Map<string, { asset: AssetElement; rawSrc: string }>;
}

export function createPendingAssetCollector(existingAssets: readonly AssetElement[]): PendingAssetCollector {
  const assetNames = existingAssets.map((a) => a.name);
  const pendingAssets = new Map<string, { asset: AssetElement; rawSrc: string }>();

  const registerAsset: AssetRegistrar = ({ src, alt }) => {
    const trimmed = src.trim();
    if (!trimmed || trimmed.startsWith("data:image/svg+xml;utf8,")) return null;
    const isData = /^data:image\/[a-z0-9.+-]+;base64,/i.test(trimmed);
    const isHttp = /^https?:\/\//i.test(trimmed);
    if (!isData && !isHttp) return null;

    const existing = existingAssets.find((a) => (isHttp ? a.url === trimmed : a.dataUrl === trimmed));
    if (existing) return existing.id;

    const queued = pendingAssets.get(trimmed);
    if (queued) return queued.asset.id;

    const baseName = (alt ?? "").replace(/[^A-Za-z0-9_]+/g, "") || "Image";
    const safeBase = /^[A-Za-z]/.test(baseName) ? baseName : `Img${baseName}`;
    const name = uniqueName(safeBase, assetNames);
    assetNames.push(name);

    const id = createId();
    const mimeExtMatch = /^data:image\/([a-z0-9.+-]+);base64,/i.exec(trimmed);
    const subtype = (mimeExtMatch?.[1] ?? "").toLowerCase();
    const ext =
      subtype === "jpeg"
        ? "jpg"
        : subtype === "svg+xml"
          ? "svg"
          : ["png", "webp", "gif", "avif"].includes(subtype)
            ? subtype
            : "png";

    const asset: AssetElement = {
      id,
      name,
      kind: "asset",
      assetKind: "image",
      mimeType: mimeExtMatch ? `image/${subtype}` : "",
      fileName: `${name.toLowerCase()}.${ext}`,
      ...(isHttp ? { url: trimmed } : { dataUrl: trimmed }),
    };
    pendingAssets.set(trimmed, { asset, rawSrc: trimmed });
    return id;
  };

  return { registerAsset, pendingAssets };
}

function unquoteProp(raw: string): string {
  return raw.trim().replace(/^"(.*)"$/, "$1").replace(/\\"/g, '"');
}

function hintFromObject(obj: Record<string, unknown>, fallback: string): string {
  for (const key of ["title", "name", "alt", "label"]) {
    const val = obj[key];
    if (typeof val === "string" && val.trim()) return val.trim();
  }
  return fallback;
}

/**
 * Extracts all base64 `data:image/...` URIs from a Frontend `ModelSpec` (widgets, patterns, variables),
 * uploads them as Studio project assets, and rewrites the model references to `/api/v1/projects/:id/assets/:storageKey`
 * (or `props.asset = assetId` for plain image widgets).
 */
export async function extractAndUploadModelAssets(
  projectId: string,
  model: ModelSpec,
  collector: PendingAssetCollector,
  uploader: typeof uploadProjectAsset = uploadProjectAsset,
): Promise<AssetElement[]> {
  const { registerAsset, pendingAssets } = collector;
  const imagePropTargets: { props: Record<string, string>; assetId: string }[] = [];
  const stringPropTargets: { props: Record<string, string>; key: string; uriToId: Map<string, string> }[] = [];
  const variableTargets: {
    container: Record<string, unknown> | unknown[];
    key: string | number;
    uriToId: Map<string, string>;
  }[] = [];

  const registerMatchesInString = (text: string, altHint: string): Map<string, string> | null => {
    const uriToId = new Map<string, string>();
    DATA_IMAGE_URI_RE.lastIndex = 0;
    let match: RegExpExecArray | null;
    while ((match = DATA_IMAGE_URI_RE.exec(text)) !== null) {
      const uri = match[0];
      const assetId = registerAsset({ src: uri, alt: altHint });
      if (assetId) uriToId.set(uri, assetId);
    }
    return uriToId.size > 0 ? uriToId : null;
  };

  const scanWidgetProps = (props: Record<string, string>, altHint: string, isPattern = false) => {
    for (const [key, rawVal] of Object.entries(props)) {
      if (typeof rawVal !== "string") continue;
      const unquoted = unquoteProp(rawVal);
      if (key === "src" && !isPattern && PURE_DATA_IMAGE_RE.test(unquoted)) {
        const assetId = registerAsset({ src: unquoted, alt: altHint });
        if (assetId) {
          imagePropTargets.push({ props, assetId });
        }
        continue;
      }
      const uriToId = registerMatchesInString(rawVal, altHint);
      if (uriToId) {
        stringPropTargets.push({ props, key, uriToId });
      }
    }
  };

  const walkWidgets = (
    widgets: { name?: string; pattern?: string; props?: Record<string, string>; children?: unknown[] }[] | undefined,
  ) => {
    for (const w of widgets ?? []) {
      if (w.props) {
        scanWidgetProps(w.props, w.props.alt || w.name || "Image", Boolean(w.pattern));
      }
      if (Array.isArray(w.children)) walkWidgets(w.children as typeof widgets);
    }
  };

  const walkPatches = (
    patches: { widgetId?: string; props?: Record<string, string>; replaceWith?: { name?: string; pattern?: string; props?: Record<string, string>; children?: unknown[] } }[] | undefined,
  ) => {
    for (const p of patches ?? []) {
      if (p.props) {
        scanWidgetProps(p.props, p.props.alt || p.widgetId || "Image", false);
      }
      if (p.replaceWith) {
        walkWidgets([p.replaceWith]);
      }
    }
  };

  const walkValue = (
    container: Record<string, unknown> | unknown[],
    key: string | number,
    altHint: string,
  ) => {
    const val = (container as Record<string | number, unknown>)[key];
    if (typeof val === "string") {
      const uriToId = registerMatchesInString(val, altHint);
      if (uriToId) variableTargets.push({ container, key, uriToId });
      return;
    }
    if (Array.isArray(val)) {
      for (let i = 0; i < val.length; i += 1) {
        walkValue(val, i, `${altHint}_${i + 1}`);
      }
      return;
    }
    if (val && typeof val === "object") {
      const obj = val as Record<string, unknown>;
      const nestedHint = hintFromObject(obj, altHint);
      for (const childKey of Object.keys(obj)) {
        walkValue(obj, childKey, nestedHint);
      }
    }
  };

  for (const sc of model.screens ?? []) {
    walkWidgets(sc.widgets);
    walkPatches(sc.patches);
  }
  for (const blk of model.blocks ?? []) {
    walkWidgets(blk.widgets);
    walkPatches(blk.patches);
  }
  for (const v of model.variables ?? []) {
    if (v.value !== undefined) {
      walkValue(v as unknown as Record<string, unknown>, "value", v.name || "VarImage");
    }
  }

  const uploadedAssets = await Promise.all(
    [...pendingAssets.values()].map(async ({ asset, rawSrc }) => {
      const match = /^data:(image\/[a-z0-9.+-]+);base64,(.+)$/i.exec(rawSrc);
      if (!match) return asset;
      const binary = atob(match[2]!);
      const bytes = new Uint8Array(binary.length);
      for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
      const blob = new Blob([bytes], { type: match[1] });
      const uploaded = await uploader(projectId, blob, asset.fileName);
      if (!uploaded.ok) {
        throw new Error(uploaded.message || `Failed to upload prototype asset ${asset.fileName}.`);
      }
      return {
        ...asset,
        mimeType: uploaded.asset.mimeType,
        fileName: uploaded.asset.fileName,
        storageKey: uploaded.asset.storageKey,
        size: uploaded.asset.size,
        dataUrl: undefined,
      };
    }),
  );

  const byId = new Map(uploadedAssets.map((a) => [a.id, a]));
  const assetUrlOf = (assetId: string): string | null => {
    const a = byId.get(assetId);
    if (!a) return null;
    const key = a.storageKey ?? a.fileName;
    if (key) return `/api/v1/projects/${encodeURIComponent(projectId)}/assets/${encodeURIComponent(key)}`;
    return a.url ?? null;
  };

  for (const target of imagePropTargets) {
    target.props.asset = target.assetId;
    delete target.props.src;
  }

  const replaceUris = (text: string, uriToId: Map<string, string>): string => {
    let next = text;
    for (const [uri, assetId] of uriToId) {
      const url = assetUrlOf(assetId);
      if (url) next = next.split(uri).join(url);
    }
    return next;
  };

  for (const target of stringPropTargets) {
    target.props[target.key] = replaceUris(target.props[target.key] ?? "", target.uriToId);
  }

  for (const target of variableTargets) {
    const raw = (target.container as Record<string | number, unknown>)[target.key];
    if (typeof raw === "string") {
      (target.container as Record<string | number, unknown>)[target.key] = replaceUris(raw, target.uriToId);
    }
  }

  return uploadedAssets;
}
