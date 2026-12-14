import type { AssetElement } from "@/domain/model";

export interface UploadedAssetMeta {
  storageKey: string;
  fileName: string;
  mimeType: string;
  size: number;
  url: string;
}

export type UploadAssetResult = { ok: true; asset: UploadedAssetMeta } | { ok: false; message: string };

/** The server names the limit that applies to the file's type (15 MiB, or 64 MiB for a video or a 3D model). */
async function sizeLimitMessage(response: Response): Promise<string> {
  try {
    const body = (await response.json()) as { message?: string; detail?: string };
    const text = body.message ?? body.detail ?? "";
    const limit = /(\d+) MiB/.exec(text)?.[1];
    if (limit) return `Asset file exceeds the ${limit} MiB upload limit.`;
  } catch {
    // The body is not JSON: use the generic message.
  }
  return "Asset file exceeds the upload limit.";
}

/** At or under this size a file goes in one request; above it, in pieces (see `uploadInPieces`). */
const SINGLE_REQUEST_MAX = 2 * 1024 * 1024;
const PIECE_ATTEMPTS = 4;

type UploadOptions = {
  /** Called with a number from 0 to 1 as the file goes up. */
  onProgress?: (done: number) => void;
  /** The wait before a piece is sent again, in ms. Tests pass 0. */
  retryDelayMs?: (attempt: number) => number;
};

const defaultRetryDelay = (attempt: number) => 400 * 3 ** attempt;
const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

async function problemMessage(response: Response, fallback: string): Promise<string> {
  if (response.status === 413) return sizeLimitMessage(response);
  if (response.status === 415) return "Unsupported asset file type.";
  if (response.status === 401) return "Your session has expired. Sign in again and retry.";
  if (response.status === 429) return "Too many uploads are open. Wait a moment and try again.";
  return fallback;
}

async function uploadInOneRequest(projectId: string, file: Blob, fileName: string | undefined): Promise<UploadAssetResult> {
  const form = new FormData();
  form.append("file", file, fileName ?? (file instanceof File ? file.name : "asset"));
  const response = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/assets`, { method: "POST", body: form });
  if (!response.ok) return { ok: false, message: await problemMessage(response, `Upload failed (${response.status}).`) };
  return { ok: true, asset: (await response.json()) as UploadedAssetMeta };
}

/**
 * Sends a file in pieces the server names the size of, each its own short request, so a slow connection never runs into
 * the server's read timeout and an interrupted upload continues where it stopped instead of starting over. A piece that
 * fails is sent again (a few times, waiting longer each time); a piece the server already has, or one that skipped ahead, is
 * answered with where the server is, and the upload continues from there.
 */
async function uploadInPieces(projectId: string, file: Blob, fileName: string, options: UploadOptions): Promise<UploadAssetResult> {
  const base = `/api/v1/projects/${encodeURIComponent(projectId)}/assets/uploads`;
  const wait = options.retryDelayMs ?? defaultRetryDelay;
  const created = await fetch(base, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ fileName, mimeType: file.type, size: file.size }),
  });
  if (!created.ok) return { ok: false, message: await problemMessage(created, `Upload failed (${created.status}).`) };
  const session = (await created.json()) as { id: string; chunkSize: number };
  const url = `${base}/${session.id}`;
  const cancel = () => void fetch(url, { method: "DELETE" }).catch(() => undefined);

  let offset = 0;
  let attempt = 0;
  options.onProgress?.(0);
  while (offset < file.size) {
    const end = Math.min(offset + session.chunkSize, file.size);
    // A dropped connection is no answer at all: ask the server where it is, then go on.
    const response = await fetch(url, {
      method: "PATCH",
      headers: { "Content-Type": "application/offset+octet-stream", "Upload-Offset": String(offset) },
      body: file.slice(offset, end),
    }).catch(() => null);

    if (response && (response.status === 204 || response.status === 201)) {
      attempt = 0;
      offset = Number(response.headers.get("Upload-Offset") ?? end);
      options.onProgress?.(Math.min(offset / file.size, 1));
      if (response.status === 201) return { ok: true, asset: (await response.json()) as UploadedAssetMeta };
      continue;
    }
    if (response && response.status === 409) {
      // The server has a different amount than we thought (an answer was lost): continue from what it has.
      offset = Number(response.headers.get("Upload-Offset") ?? offset);
      options.onProgress?.(Math.min(offset / file.size, 1));
      continue;
    }
    const retryable = response === null || response.status === 408 || response.status >= 500;
    if (!retryable) {
      cancel();
      return { ok: false, message: await problemMessage(response!, `Upload failed (${response!.status}).`) };
    }
    attempt += 1;
    if (attempt >= PIECE_ATTEMPTS) {
      return { ok: false, message: `The upload was interrupted at ${Math.round((offset / file.size) * 100)}%. Check the connection and try again.` };
    }
    await sleep(wait(attempt));
    // Where did the server get to? A piece may have arrived although its answer did not.
    try {
      const head = await fetch(url, { method: "HEAD" });
      if (head.ok) offset = Number(head.headers.get("Upload-Offset") ?? offset);
    } catch {
      // Still offline: the next attempt will say so.
    }
  }
  return { ok: false, message: "The upload ended without a result. Try again." };
}

/**
 * Uploads a project asset. A small file goes in one request; a larger one (a video is up to 50 MB) goes in resumable pieces.
 */
export async function uploadProjectAsset(
  projectId: string,
  file: Blob,
  fileName?: string,
  options: UploadOptions = {},
): Promise<UploadAssetResult> {
  try {
    if (file.size <= SINGLE_REQUEST_MAX) return await uploadInOneRequest(projectId, file, fileName);
    return await uploadInPieces(projectId, file, fileName ?? (file instanceof File ? file.name : "asset"), options);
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
