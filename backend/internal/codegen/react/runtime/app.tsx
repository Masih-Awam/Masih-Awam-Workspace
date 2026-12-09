import { ScrollArea } from "radix-ui";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { ComponentType } from "react";
import { type Runtime, RuntimeProvider, ScreenView } from "./render";
import { Globals } from "./store";
import type { Model } from "./types";

interface Notice {
  kind: string;
  text: string;
}

function routeOf(model: Model): string {
  const path = typeof window === "undefined" ? "/" : window.location.hash.replace(/^#/, "") || "/";
  return model.screens.some((screen) => screen.route === path) ? path : (model.screens[0]?.route ?? "/");
}

/** The app: the screen of the current address, its notice, and the client variables kept in the browser. */
export interface Page {
  id: string;
  component: ComponentType<{ inputs?: Record<string, unknown> }>;
}

export function ModelApp({ model, pages }: { model: Model; pages?: Page[] }) {
  const globals = useMemo(() => new Globals(model, typeof window === "undefined" ? null : window.localStorage), [model]);
  const [route, setRoute] = useState(() => routeOf(model));
  const [inputs, setInputs] = useState<Record<string, unknown>>({});
  const [notice, setNotice] = useState<Notice | null>(null);

  useEffect(() => {
    const onHash = () => setRoute(routeOf(model));
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, [model]);

  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(null), 3500);
    return () => window.clearTimeout(timer);
  }, [notice]);

  const navigate = useCallback(
    (screenId: string, given: Record<string, unknown>) => {
      const screen = model.screens.find((entry) => entry.id === screenId);
      if (!screen) return;
      setInputs(given);
      window.location.hash = screen.route;
      setRoute(screen.route);
    },
    [model],
  );
  const feedback = useCallback((kind: string, text: string) => setNotice({ kind, text }), []);
  const runtime = useMemo<Runtime>(() => ({ model, globals, navigate, feedback }), [model, globals, navigate, feedback]);
  const screen = model.screens.find((entry) => entry.route === route) ?? model.screens[0];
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
    };
    if (win.gsap && win.ScrollTrigger && typeof win.gsap.registerPlugin === "function") {
      win.gsap.registerPlugin(win.ScrollTrigger);
    }
    const scroller = root.querySelector('[data-slot="scroll-area-viewport"]') ?? undefined;
    if (scroller && typeof win.ScrollTrigger?.defaults === "function") {
      win.ScrollTrigger.defaults({ scroller });
    }
    let cleanup: unknown;
    let ctx: { revert: () => void } | undefined;
    let rafId = 0;
    try {
      const run = new Function("root", "libs", script) as (
        root: HTMLElement,
        libs: { THREE: unknown; gsap: unknown; ScrollTrigger: unknown; scroller?: Element },
      ) => unknown;
      const exec = () => {
        cleanup = run(root, { THREE: win.THREE, gsap: win.gsap, ScrollTrigger: win.ScrollTrigger, scroller });
      };
      if (win.gsap && typeof win.gsap.context === "function") {
        ctx = win.gsap.context(exec, root);
      } else {
        exec();
      }
      win.ScrollTrigger?.refresh?.();
      rafId = window.requestAnimationFrame(() => win.ScrollTrigger?.refresh?.());
    } catch (err) {
      console.error("[MotionScript]", err);
    }
    return () => {
      if (rafId) window.cancelAnimationFrame(rafId);
      try {
        if (typeof cleanup === "function") (cleanup as () => void)();
      } catch {
        // Ignore cleanup errors on route change.
      }
      ctx?.revert();
    };
  }, [model.motionScript, route, screen?.id]);

  return (
    <RuntimeProvider value={runtime}>
      <ScrollArea.Root ref={rootRef} data-slot="scroll-area" className="relative h-screen w-full overflow-hidden">
        <ScrollArea.Viewport data-slot="scroll-area-viewport" className="size-full rounded-[inherit] [&>div]:!block">
          {screen ? (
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
            notice.kind === "error" ? "bg-red-600 text-white" : notice.kind === "warning" ? "bg-amber-500 text-black" : "bg-zinc-900 text-white"
          }`}
        >
          {notice.text}
        </output>
      ) : null}
    </RuntimeProvider>
  );
}
