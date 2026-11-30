import { create } from "zustand";
import { fetchConnectors, installConnector, skipConnector, type ConnectorResult } from "@/adapters/connectors-api";
import type { Connector } from "@/domain/connectors";

interface ConnectorsState {
  items: Connector[];
  /** unknown until the first answer; unavailable when the sandbox did not answer. */
  status: "unknown" | "ready" | "unavailable";
  /** Why the sandbox is unavailable, or why the last install or skip failed. */
  message: string | null;
  /** Engines with an install or skip in flight. */
  busy: readonly string[];
  load: () => Promise<void>;
  install: (engine: string) => Promise<void>;
  skip: (engine: string) => Promise<void>;
}

// One request for the list at a time, however many forms ask for it.
let loading: Promise<void> | null = null;

// Nothing is persisted: the sandbox is the only place that knows what is installed.
export const useConnectorsStore = create<ConnectorsState>()((set, get) => {
  const replace = (item: Connector) =>
    set({ items: [...get().items.filter((entry) => entry.engine !== item.engine), item], message: null });

  const act = async (engine: string, run: (engine: string) => Promise<ConnectorResult>) => {
    if (get().busy.includes(engine)) return;
    set({ busy: [...get().busy, engine], message: null });
    const result = await run(engine);
    set({ busy: get().busy.filter((name) => name !== engine) });
    if (result.ok) replace(result.item);
    else set({ message: result.message });
  };

  return {
    items: [],
    status: "unknown",
    message: null,
    busy: [],
    load: () => {
      loading ??= fetchConnectors()
        .then((result) =>
          set(result.ok ? { items: result.items, status: "ready", message: null } : { status: "unavailable", message: result.message }),
        )
        .finally(() => {
          loading = null;
        });
      return loading;
    },
    install: (engine) => act(engine, installConnector),
    skip: (engine) => act(engine, skipConnector),
  };
});
