import { ScrollArea } from "radix-ui";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { ComponentType } from "react";
import { type Runtime, RuntimeProvider, ScreenView } from "./render";
import { Globals } from "./store";
import { locate } from "./locate";
import { buildPath } from "./route";
import type { Model } from "./types";

interface Notice {
  kind: string;
  text: string;
}

function pathOf(): string {
  return typeof window === "undefined" ? "" : window.location.hash.replace(/^#/, "");
}

/** The app: the screen of the current address, its notice, and the client variables kept in the browser. */
export interface Page {
  id: string;
  component: ComponentType<{ inputs?: Record<string, unknown> }>;
}

export function ModelApp({ model, pages, initialPath }: { model: Model; pages?: Page[]; initialPath?: string }) {
  const globals = useMemo(() => new Globals(model, typeof window === "undefined" ? null : window.localStorage), [model]);
  const [path, setPath] = useState(() => initialPath ?? pathOf());
  const [nav, setNav] = useState<{ path: string; inputs: Record<string, unknown> }>({ path: "", inputs: {} });
  const [notice, setNotice] = useState<Notice | null>(null);

  useEffect(() => {
    const onHash = () => setPath(pathOf() || initialPath || "");
    onHash();
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, [initialPath, model]);

  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(null), 3500);
    return () => window.clearTimeout(timer);
  }, [notice]);

  const feedback = useCallback((kind: string, text: string) => setNotice({ kind, text }), []);
  const navigate = useCallback(
    (screenId: string, given: Record<string, unknown>) => {
      const screen = model.screens.find((entry) => entry.id === screenId);
      if (!screen) return;
      let next: string;
      try {
        next = buildPath(screen.route, given);
      } catch (error) {
        feedback("error", error instanceof Error ? error.message : String(error));
        return;
      }
      setNav({ path: next, inputs: given });
      window.location.hash = next;
      setPath(next);
    },
    [model, feedback],
  );
  const runtime = useMemo<Runtime>(() => ({ model, globals, navigate, feedback }), [model, globals, navigate, feedback]);
  const located = useMemo(() => locate(model, path), [model, path]);
  const screen = located.screen;
  const route = path;
  const inputs = useMemo(() => ({ ...(nav.path === path ? nav.inputs : {}), ...located.params }), [nav, path, located]);
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const script = model.motionScript?.trim();
    const root = rootRef.current;
    if (!script || !root) return;
    if (typeof window !== "undefined" && window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) {
      return;
    }
    const win = window as unknown as {
      THREE?: unknown;
      gsap?: { registerPlugin?: (...plugins: unknown[]) => void; context?: (fn: () => void, scope?: Element) => { revert: () => void } };
      ScrollTrigger?: { defaults?: (vars: Record<string, unknown>) => void; refresh?: () => void };
      Flip?: unknown;
      SplitText?: unknown;
      /** Three.js and its add-ons, loaded as modules by `motion-libs.js`; empty when they could not be loaded. */
      __motionLibs?: Promise<{ THREE?: unknown; GLTFLoader?: unknown; DRACOLoader?: unknown; OrbitControls?: unknown; RoomEnvironment?: unknown; RoundedBoxGeometry?: unknown }>;
    };
    let cancelled = false;
    let cleanup: unknown;
    let ctx: { revert: () => void } | undefined;
    let rafId = 0;
    void (async () => {
      const three = (await win.__motionLibs) ?? {};
      if (cancelled) return;
      if (win.gsap && typeof win.gsap.registerPlugin === "function") {
        const plugins = [win.ScrollTrigger, win.Flip, win.SplitText].filter(Boolean);
        if (plugins.length > 0) win.gsap.registerPlugin(...plugins);
      }
      const scroller = root.querySelector('[data-slot="scroll-area-viewport"]') ?? undefined;
      if (scroller && typeof win.ScrollTrigger?.defaults === "function") {
        win.ScrollTrigger.defaults({ scroller });
      }
      try {
        const run = new Function("root", "libs", script) as (
          root: HTMLElement,
          libs: {
            THREE: unknown;
            gsap: unknown;
            ScrollTrigger: unknown;
            Flip: unknown;
            SplitText: unknown;
            GLTFLoader: unknown;
            DRACOLoader: unknown;
            OrbitControls: unknown;
            RoomEnvironment: unknown;
            RoundedBoxGeometry: unknown;
            reducedMotion?: boolean;
            loadAsset?: (nameOrUrl: string) => string;
            scroller?: Element;
          },
        ) => unknown;
        const reducedMotion = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;
        const loadAsset = (nameOrUrl: string): string => {
          const key = String(nameOrUrl || "").trim();
          if (!key) return "";
          const found = (model.assets ?? []).find(
            (a) =>
              a.id === key ||
              a.name === key ||
              a.url === key ||
              a.url.endsWith(`/${key}`) ||
              key.includes(`/${a.id}.`),
          );
          if (found?.url) return found.url;
          return key;
        };
        const exec = () => {
          cleanup = run(root, {
            THREE: three.THREE ?? win.THREE,
            gsap: win.gsap,
            ScrollTrigger: win.ScrollTrigger,
            Flip: win.Flip,
            SplitText: win.SplitText,
            GLTFLoader: three.GLTFLoader,
            DRACOLoader: three.DRACOLoader,
            OrbitControls: three.OrbitControls,
            RoomEnvironment: three.RoomEnvironment,
            RoundedBoxGeometry: three.RoundedBoxGeometry,
            reducedMotion,
            loadAsset,
            scroller,
          });
        };
        if (win.gsap && typeof win.gsap.context === "function") {
          ctx = win.gsap.context(exec, root);
        } else {
          exec();
        }
        win.ScrollTrigger?.refresh?.();
        rafId = window.requestAnimationFrame(() => win.ScrollTrigger?.refresh?.());
      } catch (err) {
        // A library that could not load (no network, as in a build check) is not a fault of the script.
        const libsMissing = !win.gsap || !win.ScrollTrigger || !three.THREE;
        (libsMissing ? console.warn : console.error)("[MotionScript]", err);
      }
    })();
    return () => {
      cancelled = true;
      if (rafId) window.cancelAnimationFrame(rafId);
      try {
        if (typeof cleanup === "function") (cleanup as () => void)();
      } catch {
        // Ignore cleanup errors on route change.
      }
      ctx?.revert();
    };
  }, [model.motionScript, route, screen?.id]);

  useEffect(() => {
    const root = rootRef.current;
    if (!root) return;
    const nodes = Array.from(root.querySelectorAll<HTMLElement>("[data-motion]"));
    if (nodes.length === 0) return;
    const reduced = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;
    if (reduced || typeof IntersectionObserver !== "function") {
      for (const el of nodes) el.dataset.motionState = "visible";
      return;
    }
    const vh = window.innerHeight || 900;
    const pending: HTMLElement[] = [];
    for (const el of nodes) {
      if (el.getBoundingClientRect().top < vh * 1.05) {
        el.dataset.motionState = "visible";
      } else {
        el.dataset.motionState = "pending";
        pending.push(el);
      }
    }
    if (pending.length === 0) return;
    const scroller = root.querySelector<HTMLElement>("[data-slot=\"scroll-area-viewport\"]");
    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            (entry.target as HTMLElement).dataset.motionState = "visible";
            observer.unobserve(entry.target);
          }
        }
      },
      { root: scroller ?? null, threshold: 0.08, rootMargin: "0px 0px -40px 0px" },
    );
    for (const el of pending) observer.observe(el);
    return () => observer.disconnect();
  }, [route, screen?.id]);

  return (
    <RuntimeProvider value={runtime}>
      <ScrollArea.Root ref={rootRef} data-slot="scroll-area" className="relative h-screen w-full overflow-hidden">
        <ScrollArea.Viewport data-slot="scroll-area-viewport" className="size-full rounded-[inherit] [&>div]:!block">
          {located.problem ? (
            <p role="alert" data-route-problem>
              {located.problem}
            </p>
          ) : screen ? (
            (() => {
              const Page = pages?.find((entry) => entry.id === screen.id)?.component;
              return Page ? <Page key={`${screen.id}:${route}`} inputs={inputs} /> : <ScreenView key={`${screen.id}:${route}`} screen={screen} inputs={inputs} />;
            })()
          ) : (
            <p>No screens configured.</p>
          )}
        </ScrollArea.Viewport>
        <ScrollArea.Scrollbar
          data-slot="scroll-area-scrollbar"
          orientation="vertical"
          className="flex h-full w-2.5 touch-none border-l border-l-transparent p-px transition-colors select-none"
        >
          <ScrollArea.Thumb data-slot="scroll-area-thumb" className="relative flex-1 rounded-full bg-border transition-colors hover:bg-muted-foreground/50" />
        </ScrollArea.Scrollbar>
        <ScrollArea.Scrollbar
          data-slot="scroll-area-scrollbar"
          orientation="horizontal"
          className="flex h-2.5 touch-none flex-col border-t border-t-transparent p-px transition-colors select-none"
        >
          <ScrollArea.Thumb data-slot="scroll-area-thumb" className="relative flex-1 rounded-full bg-border transition-colors hover:bg-muted-foreground/50" />
        </ScrollArea.Scrollbar>
        <ScrollArea.Corner />
      </ScrollArea.Root>
      {notice ? (
        <output
          className={`fixed bottom-4 right-4 z-50 max-w-sm rounded-lg px-4 py-3 text-sm shadow-lg ${
            notice.kind === "error" ? "bg-destructive text-destructive-foreground" : notice.kind === "warning" ? "bg-warning text-foreground" : "bg-foreground text-background"
          }`}
        >
          {notice.text}
        </output>
      ) : null}
    </RuntimeProvider>
  );
}
