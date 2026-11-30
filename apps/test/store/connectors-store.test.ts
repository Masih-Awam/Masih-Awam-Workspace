import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ConnectorResult, ConnectorsResult } from "../../src/adapters/connectors-api";
import type { Connector } from "../../src/domain/connectors";

const fetchConnectors = vi.fn<() => Promise<ConnectorsResult>>();
const installConnector = vi.fn<(engine: string) => Promise<ConnectorResult>>();
const skipConnector = vi.fn<(engine: string) => Promise<ConnectorResult>>();
vi.mock("@/adapters/connectors-api", () => ({
  fetchConnectors: () => fetchConnectors(),
  installConnector: (engine: string) => installConnector(engine),
  skipConnector: (engine: string) => skipConnector(engine),
}));

// Nothing about connectors may be written to web storage: the sandbox is the only place that knows.
const setItem = vi.fn();
vi.stubGlobal("localStorage", { setItem, getItem: () => null, removeItem: vi.fn() });
vi.stubGlobal("sessionStorage", { setItem, getItem: () => null, removeItem: vi.fn() });

const { useConnectorsStore } = await import("../../src/store/connectors-store");

const missing: Connector = { engine: "postgres", name: "PostgreSQL", driver: "pgx", bundled: "5.13.0", update: false, skipped: false };
const installed: Connector = { ...missing, installed: "5.13.0" };

beforeEach(() => {
  vi.clearAllMocks();
  useConnectorsStore.setState({ items: [], status: "unknown", message: null, busy: [] });
});

describe("connectors store", () => {
  it("loads the list", async () => {
    fetchConnectors.mockResolvedValue({ ok: true, items: [missing] });
    await useConnectorsStore.getState().load();
    expect(useConnectorsStore.getState()).toMatchObject({ status: "ready", items: [missing], message: null });
  });

  it("shares one request between forms that ask at the same time", async () => {
    fetchConnectors.mockResolvedValue({ ok: true, items: [] });
    await Promise.all([useConnectorsStore.getState().load(), useConnectorsStore.getState().load()]);
    expect(fetchConnectors).toHaveBeenCalledTimes(1);
  });

  it("says when the sandbox is not there, and recovers on retry", async () => {
    fetchConnectors.mockResolvedValueOnce({ ok: false, message: "The sandbox is not running." });
    await useConnectorsStore.getState().load();
    expect(useConnectorsStore.getState()).toMatchObject({ status: "unavailable", message: "The sandbox is not running." });
    fetchConnectors.mockResolvedValueOnce({ ok: true, items: [missing] });
    await useConnectorsStore.getState().load();
    expect(useConnectorsStore.getState()).toMatchObject({ status: "ready", message: null });
  });

  it("installs a connector and replaces its entry", async () => {
    useConnectorsStore.setState({ items: [missing], status: "ready" });
    installConnector.mockResolvedValue({ ok: true, item: installed });
    await useConnectorsStore.getState().install("postgres");
    expect(useConnectorsStore.getState().items).toEqual([installed]);
    expect(useConnectorsStore.getState().busy).toEqual([]);
  });

  it("keeps the old state and shows why when an install fails", async () => {
    useConnectorsStore.setState({ items: [missing], status: "ready" });
    installConnector.mockResolvedValue({ ok: false, message: "The sandbox is not running." });
    await useConnectorsStore.getState().install("postgres");
    expect(useConnectorsStore.getState()).toMatchObject({ items: [missing], message: "The sandbox is not running.", busy: [] });
  });

  it("does not start a second install for the same engine while one is running", async () => {
    useConnectorsStore.setState({ items: [missing], status: "ready" });
    let finish: (result: ConnectorResult) => void = () => {};
    installConnector.mockReturnValue(new Promise((resolve) => (finish = resolve)));
    const first = useConnectorsStore.getState().install("postgres");
    expect(useConnectorsStore.getState().busy).toEqual(["postgres"]);
    await useConnectorsStore.getState().install("postgres");
    expect(installConnector).toHaveBeenCalledTimes(1);
    finish({ ok: true, item: installed });
    await first;
    expect(useConnectorsStore.getState().busy).toEqual([]);
  });

  it("skips an update", async () => {
    const waiting = { ...installed, bundled: "5.14.0", update: true };
    useConnectorsStore.setState({ items: [waiting], status: "ready" });
    skipConnector.mockResolvedValue({ ok: true, item: { ...waiting, skipped: true } });
    await useConnectorsStore.getState().skip("postgres");
    expect(useConnectorsStore.getState().items[0].skipped).toBe(true);
  });

  it("never writes anything to web storage", async () => {
    fetchConnectors.mockResolvedValue({ ok: true, items: [missing] });
    installConnector.mockResolvedValue({ ok: true, item: installed });
    await useConnectorsStore.getState().load();
    await useConnectorsStore.getState().install("postgres");
    expect(setItem).not.toHaveBeenCalled();
  });
});
