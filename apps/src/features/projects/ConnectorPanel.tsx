import { Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { connectorState, type Connector } from "@/domain/connectors";
import { useConnectorsStore } from "@/store/connectors-store";

interface Props {
  engine: string;
  label: string;
  connector: Connector | undefined;
}

/** Install, update or skip for the chosen engine's connector. It shows nothing when the connector is installed and current. */
export function ConnectorPanel({ engine, label, connector }: Props) {
  const status = useConnectorsStore((state) => state.status);
  const message = useConnectorsStore((state) => state.message);
  const busy = useConnectorsStore((state) => state.busy.includes(engine));
  const load = useConnectorsStore((state) => state.load);
  const install = useConnectorsStore((state) => state.install);
  const skip = useConnectorsStore((state) => state.skip);

  if (status === "unknown") {
    return <p className="text-sm text-muted-foreground">Checking the {label} connector...</p>;
  }
  if (status === "unavailable") {
    return (
      <div role="alert" className="flex items-center justify-between gap-3 rounded-md border border-destructive/50 p-3 text-sm">
        <span>{message}</span>
        <Button type="button" variant="outline" size="sm" onClick={() => void load()}>
          Retry
        </Button>
      </div>
    );
  }

  const state = connectorState(connector);
  if (state === "ready") return null;

  const failure = message && (
    <p role="alert" className="text-xs text-destructive">
      {message}
    </p>
  );

  if (state === "missing") {
    return (
      <div className="grid gap-3 rounded-md border p-4">
        <div>
          <p className="text-sm font-medium">The {label} connector is not installed.</p>
          <p className="text-xs text-muted-foreground">It is installed once, in the sandbox, and can be updated later.</p>
        </div>
        {failure}
        <div>
          <Button type="button" onClick={() => void install(engine)} disabled={busy}>
            {busy && <Loader2 className="size-4 animate-spin" />} Install {label}
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="grid gap-2 rounded-md border p-3">
      <p className="text-sm">
        {label} connector update: {connector?.driver} <span className="font-medium">{connector?.bundled}</span> is available
        (installed {connector?.installed}).
      </p>
      {failure}
      <div className="flex gap-2">
        <Button type="button" size="sm" onClick={() => void install(engine)} disabled={busy}>
          {busy && <Loader2 className="size-4 animate-spin" />} Update
        </Button>
        <Button type="button" size="sm" variant="outline" onClick={() => void skip(engine)} disabled={busy}>
          Skip
        </Button>
      </div>
    </div>
  );
}
