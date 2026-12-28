import { useEffect, useSyncExternalStore } from "react";
import {
  ALL_KNOWN_ASSETS,
  GITHUB_LATEST_RELEASE_API,
  GITHUB_URL,
} from "@/data/site";

const RELEASE_TIMEOUT_MS = 4500;
const KNOWN_ASSETS = new Set(ALL_KNOWN_ASSETS);
const STABLE_TAG_PATTERN = /^v\d+\.\d+\.\d+$/;

export interface ReleaseInfo {
  tag: string;
  assets: ReadonlySet<string>;
}

export type ReleaseState =
  | { status: "loading"; release: null; error: null }
  | { status: "ready"; release: ReleaseInfo; error: null }
  | { status: "error"; release: null; error: string };

export function isStableTag(value: unknown): value is string {
  return typeof value === "string" && STABLE_TAG_PATTERN.test(value);
}

export function releaseNotesUrl(tag: string): string {
  return `${GITHUB_URL}/releases/tag/${encodeURIComponent(tag)}`;
}

export function pinnedAssetUrl(tag: string, asset: string): string {
  return `${GITHUB_URL}/releases/download/${encodeURIComponent(tag)}/${encodeURIComponent(asset)}`;
}

export function parseLatestRelease(payload: unknown): ReleaseInfo {
  if (!payload || typeof payload !== "object") {
    throw new Error("GitHub release metadata is malformed");
  }
  const data = payload as Record<string, unknown>;
  if (!isStableTag(data.tag_name)) {
    throw new Error("GitHub release is not a stable version");
  }
  if (data.draft !== false || data.prerelease !== false) {
    throw new Error("GitHub release is not a published stable release");
  }
  if (!Array.isArray(data.assets) || data.assets.length === 0) {
    throw new Error("GitHub release has no assets");
  }

  const tag = data.tag_name;
  const assets = new Set<string>();
  for (const entry of data.assets) {
    if (!entry || typeof entry !== "object") continue;
    const asset = entry as Record<string, unknown>;
    if (typeof asset.name !== "string" || !KNOWN_ASSETS.has(asset.name)) continue;
    if (typeof asset.browser_download_url !== "string") continue;
    const expectedUrl = pinnedAssetUrl(tag, asset.name);
    if (asset.browser_download_url !== expectedUrl) continue;
    assets.add(asset.name);
  }

  if (assets.size === 0) {
    throw new Error("GitHub release has no verified Workspace assets");
  }
  return { tag, assets };
}

type Listener = () => void;

let currentState: ReleaseState = { status: "loading", release: null, error: null };
let attempted = false;
let inflight: Promise<void> | null = null;
let activeController: AbortController | null = null;
let requestGeneration = 0;
const listeners = new Set<Listener>();

function emit(): void {
  for (const listener of listeners) listener();
}

function updateState(next: ReleaseState): void {
  currentState = next;
  emit();
}

function subscribe(listener: Listener): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

function getSnapshot(): ReleaseState {
  return currentState;
}

function loadLatestRelease(force: boolean): Promise<void> {
  if (!force && (attempted || inflight)) {
    return inflight ?? Promise.resolve();
  }
  if (inflight) {
    activeController?.abort();
  }
  attempted = true;
  const controller = new AbortController();
  activeController = controller;
  const generation = ++requestGeneration;
  updateState({ status: "loading", release: null, error: null });

  const timer = window.setTimeout(() => controller.abort(), RELEASE_TIMEOUT_MS);
  const request = (async () => {
    try {
      const response = await fetch(GITHUB_LATEST_RELEASE_API, {
        headers: { Accept: "application/vnd.github+json" },
        signal: controller.signal,
        cache: "no-store",
        credentials: "omit",
      });
      if (!response.ok) {
        throw new Error(`GitHub release lookup failed (${response.status})`);
      }
      const release = parseLatestRelease(await response.json());
      if (generation !== requestGeneration) return;
      updateState({ status: "ready", release, error: null });
    } catch (error) {
      if (generation !== requestGeneration) return;
      const message = controller.signal.aborted
        ? "GitHub release lookup timed out."
        : error instanceof Error
          ? error.message
          : "Unable to check the latest release.";
      updateState({ status: "error", release: null, error: message });
    } finally {
      window.clearTimeout(timer);
      if (generation === requestGeneration) inflight = null;
    }
  })();

  inflight = request;
  return request;
}

export function useLatestRelease(): ReleaseState & { retry: () => void } {
  const state = useSyncExternalStore(subscribe, getSnapshot, getSnapshot);

  useEffect(() => {
    void loadLatestRelease(false);
  }, []);

  return {
    ...state,
    retry: () => {
      void loadLatestRelease(true);
    },
  };
}

export function resetReleaseStore(): void {
  requestGeneration += 1;
  activeController?.abort();
  activeController = null;
  inflight = null;
  attempted = false;
  currentState = { status: "loading", release: null, error: null };
  emit();
}
