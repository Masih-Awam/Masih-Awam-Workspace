import { useCallback, useEffect, useMemo, useState } from "react";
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

  return (
    <RuntimeProvider value={runtime}>
      {screen ? (
        (() => {
          const Page = pages?.find((entry) => entry.id === screen.id)?.component;
          return Page ? <Page key={`${screen.id}:${route}`} inputs={inputs} /> : <ScreenView key={`${screen.id}:${route}`} screen={screen} inputs={inputs} />;
        })()
      ) : (
        <p>No screens configured.</p>
      )}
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
