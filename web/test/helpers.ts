import { vi } from "vitest";
import { GITHUB_URL } from "@/data/site";

export const V010_ASSETS = [
  "mawam-cli-windows-amd64.exe",
  "mawam-cli-linux-amd64",
  "mawam-cli-macos-amd64",
  "checksums.txt",
] as const;

export const ALL_RELEASE_ASSETS = [
  "mawam-cli-windows-amd64.exe",
  "mawam-cli-linux-amd64",
  "mawam-cli-macos-amd64",
  "mawam-desktop-windows-amd64-setup.exe",
  "mawam-desktop-linux-amd64.AppImage",
  "mawam-desktop-macos-amd64.dmg",
  "checksums.txt",
] as const;

export function canonicalRelease(
  assets: readonly string[],
  tag = "v0.1.0",
): Record<string, unknown> {
  return {
    tag_name: tag,
    draft: false,
    prerelease: false,
    html_url: `${GITHUB_URL}/releases/tag/${tag}`,
    assets: assets.map((name) => ({
      name,
      browser_download_url: `${GITHUB_URL}/releases/download/${tag}/${name}`,
    })),
  };
}

export function mockFetchJson(payload: unknown): ReturnType<typeof vi.fn> {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(JSON.stringify(payload), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    }),
  );
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

export function installMatchMedia(reduced = false): void {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: reduced && query.includes("prefers-reduced-motion: reduce"),
    media: query,
    onchange: null,
    addListener: vi.fn(),
    removeListener: vi.fn(),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    dispatchEvent: vi.fn(),
  })) as unknown as typeof window.matchMedia;
}

export class AutoIntersectionObserver implements IntersectionObserver {
  readonly root = null;
  readonly rootMargin = "";
  readonly thresholds: ReadonlyArray<number> = [0];
  private readonly callback: IntersectionObserverCallback;

  constructor(callback: IntersectionObserverCallback) {
    this.callback = callback;
  }

  observe(target: Element): void {
    this.callback(
      [{ isIntersecting: true, target } as IntersectionObserverEntry],
      this,
    );
  }

  unobserve(): void {}
  disconnect(): void {}
  takeRecords(): IntersectionObserverEntry[] {
    return [];
  }
}

export class ManualIntersectionObserver implements IntersectionObserver {
  readonly root = null;
  readonly rootMargin = "";
  readonly thresholds: ReadonlyArray<number> = [0];
  static instances: ManualIntersectionObserver[] = [];
  readonly observed: Element[] = [];
  private readonly callback: IntersectionObserverCallback;

  constructor(callback: IntersectionObserverCallback) {
    this.callback = callback;
    ManualIntersectionObserver.instances.push(this);
  }

  observe(target: Element): void {
    this.observed.push(target);
  }

  unobserve(target: Element): void {
    const index = this.observed.indexOf(target);
    if (index !== -1) this.observed.splice(index, 1);
  }

  disconnect(): void {
    this.observed.length = 0;
  }

  takeRecords(): IntersectionObserverEntry[] {
    return [];
  }

  trigger(isIntersecting: boolean): void {
    for (const target of [...this.observed]) {
      this.callback(
        [{ isIntersecting, target } as IntersectionObserverEntry],
        this,
      );
    }
  }

  static reset(): void {
    ManualIntersectionObserver.instances = [];
  }

  static triggerAll(isIntersecting = true): void {
    for (const instance of [...ManualIntersectionObserver.instances]) {
      instance.trigger(isIntersecting);
    }
  }
}
