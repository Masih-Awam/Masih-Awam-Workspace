import { Settings2 } from "lucide-react";
import { InlineStatusSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import { connectorState, type Connector } from "@/domain/connectors";
import { useConnectorsStore } from "@/store/connectors-store";
import { openWorkspaceSettings } from "@/store/settings-store";

interface Props {
  engine: string;
  label: string;
  connector: Connector | undefined;
}

/** Contextual connector status with a redirect into the single Workspace Settings installer. */
export function ConnectorPanel({ engine, label, connector }: Props) {
  const status = useConnectorsStore((state) => state.status);
  const message = useConnectorsStore((state) => state.message);
  const load = useConnectorsStore((state) => state.load);

  if (status === "unknown") {
    return <InlineStatusSkeleton label={`Checking the ${label} connector...`} />;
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

  return (
    <div className="grid gap-2 rounded-md border p-3 text-xs">
      <p className="text-sm font-medium">
        {state === "missing" ? `${label} connector is not ready` : `${label} connector update available`}
      </p>
      <p className="text-muted-foreground">
        {connector?.blockedReason
          ? connector.blockedReason
          : state === "missing"
            ? "Install or repair this connector from Workspace Settings. Database connection fields and project drafts stay intact."
            : `Reviewed bundle ${connector?.bundled} is available${connector?.installed ? ` (current ${connector.installed})` : ""}. Update it from Workspace Settings.`}
      </p>
      <div>
        <Button
          type="button"
          size="sm"
          variant="outline"
          onClick={() => openWorkspaceSettings({ tab: "databases", itemId: `connector:${engine}` })}
        >
          <Settings2 className="size-3.5" /> Open Workspace Settings
        </Button>
      </div>
    </div>
  );
}
