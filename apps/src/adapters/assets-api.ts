import type { AssetElement } from "@/domain/model";

export interface UploadedAssetMeta {
  storageKey: string;
  fileName: string;
  mimeType: string;
  size: number;
  url: string;
}

export type UploadAssetResult = { ok: true; asset: UploadedAssetMeta } | { ok: false; message: string };

export async function uploadProjectAsset(
  projectId: string,
  file: Blob,
  fileName?: string,
): Promise<UploadAssetResult> {
  try {
    const form = new FormData();
    form.append("file", file, fileName ?? (file instanceof File ? file.name : "asset"));
    const response = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/assets`, {
      method: "POST",
      body: form,
    });
    if (!response.ok) {
      if (response.status === 413) return { ok: false, message: "Asset file exceeds the 15 MiB upload limit." };
      if (response.status === 415) return { ok: false, message: "Unsupported asset file type." };
      if (response.status === 401) return { ok: false, message: "Your session has expired. Sign in again and retry." };
      return { ok: false, message: `Upload failed (${response.status}).` };
    }
    const asset = (await response.json()) as UploadedAssetMeta;
    return { ok: true, asset };
  } catch {
    return { ok: false, message: "Cannot reach the backend to upload the asset." };
  }
}

export async function deleteProjectAsset(projectId: string, storageKey: string): Promise<void> {
  if (!storageKey) return;
  try {
    await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/assets/${encodeURIComponent(storageKey)}`, {
      method: "DELETE",
    });
  } catch {
    // Best-effort cleanup of orphaned asset files.
  }
}

export function assetPreviewUrl(
  projectId: string,
  asset: Pick<AssetElement, "storageKey" | "dataUrl" | "url"> | undefined,
): string {
  if (!asset) return "";
  if (asset.storageKey) return `/api/v1/projects/${encodeURIComponent(projectId)}/assets/${encodeURIComponent(asset.storageKey)}`;
  if (asset.dataUrl) return asset.dataUrl;
  return asset.url ?? "";
}
