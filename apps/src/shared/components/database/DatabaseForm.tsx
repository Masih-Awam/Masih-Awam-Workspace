import { useEffect, useState } from "react";
import { cn } from "@/lib/utils";
import { BrandLogo } from "./BrandLogo";
import { ConnectorPanel } from "./ConnectorPanel";
import { CertInput } from "./CertInput";
import { OptionCard } from "./OptionCard";
import { connectorLabel, connectorState } from "@/domain/connectors";
import { useConnectorsStore } from "@/store/connectors-store";
import { CircleAlert, CircleCheck, Loader2 } from "lucide-react";
import { testConnection } from "@/adapters/connection-tester";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  EXTRA_LABELS,
  sslModeDef,
  sslModesFor,
  type CertFile,
  type SslSlot,
} from "@/domain/database-ssl";
import {
  DB_ENGINES,
  changeEngine,
  engineOf,
  validateConnection,
  type ConnectionField,
  type ConnectionResult,
  type DbConnection,
} from "@/domain/database";

const SLOT_FIELDS: Record<SslSlot, ConnectionField> = {
  ca: "sslCa",
  cert: "sslCert",
  key: "sslKey",
  wallet: "sslWallet",
};

interface Props {
  value: DbConnection;
  password: string;
  onChange: (value: DbConnection) => void;
  onPasswordChange: (password: string) => void;
  projectId?: string;
}

export function DatabaseForm({ value, password, onChange, onPasswordChange, projectId }: Props) {
  const [touched, setTouched] = useState<ReadonlySet<ConnectionField>>(new Set());
  const [testing, setTesting] = useState(false);
  const [result, setResult] = useState<ConnectionResult | null>(null);
  const connectors = useConnectorsStore((state) => state.items);
  const connectorsStatus = useConnectorsStore((state) => state.status);
  const loadConnectors = useConnectorsStore((state) => state.load);
  useEffect(() => {
    if (connectorsStatus === "unknown") {
      void loadConnectors();
    }
  }, [connectorsStatus, loadConnectors]);
  const connector = connectors.find((entry) => entry.engine === value.engine);
  // The form waits for the connector: install it first. If the sandbox cannot be reached the form stays usable.
  const showFields =
    connectorsStatus === "unavailable" || (connectorsStatus === "ready" && connectorState(connector) !== "missing");
  const errors = validateConnection(value);
  const engine = engineOf(value.engine);
  const modes = sslModesFor(value.engine);
  const mode = sslModeDef(value.engine, value.ssl.mode);
  const setSsl = (patch: Partial<DbConnection["ssl"]>) => edit({ ...value, ssl: { ...value.ssl, ...patch } });
  const setFile = (slot: SslSlot, file: CertFile | undefined) => {
    const files = { ...value.ssl.files };
    if (file) files[slot] = file;
    else delete files[slot];
    setSsl({ files });
  };

  const edit = (next: DbConnection) => {
    setResult(null);
    onChange(next);
  };
  const touch = (field: ConnectionField) => setTouched(new Set(touched).add(field));
  const errorOf = (field: ConnectionField) => (touched.has(field) ? errors[field] : undefined);
  // Encryption errors are shown right away: the user has just chosen a mode or a file.
  const shownError = (field: ConnectionField) => errors[field];

  const runTest = async () => {
    setTouched(new Set<ConnectionField>(["host", "port", "database", "username"]));
    setTesting(true);
    setResult(null);
    const outcome = await testConnection(value, password, projectId);
    setResult(outcome);
    setTesting(false);
  };

  const field = (
    id: ConnectionField,
    label: string,
    input: React.ReactNode,
  ) => (
    <div className="grid gap-1.5">
      <Label htmlFor={`db-${id}`}>{label}</Label>
      {input}
      {errorOf(id) && (
        <p role="alert" className="text-xs text-destructive">
          {errorOf(id)}
        </p>
      )}
    </div>
  );

  return (
    <div className="grid gap-4">
      <div className="grid gap-1.5">
        <Label id="db-engine-label">Database engine</Label>
        <div
          role="radiogroup"
          aria-labelledby="db-engine-label"
          className="grid grid-cols-2 gap-3 sm:grid-cols-3"
        >
          {DB_ENGINES.map((entry) => (
            <OptionCard
              key={entry.id}
              selected={value.engine === entry.id}
              disabled={!entry.available}
              onClick={() => edit(changeEngine(value, entry.id))}
              className="flex h-24 flex-col items-center justify-center gap-2 p-3"
            >
              <BrandLogo logoId={entry.id} label={entry.label} className="size-8" />
              <span className="text-sm font-medium">{entry.label}</span>
              {!entry.available ? (
                <span className="rounded border px-1 text-[10px] uppercase text-muted-foreground">Coming soon</span>
              ) : (
                connectorsStatus === "ready" && (
                  <span className="text-[10px] text-muted-foreground">
                    {connectorLabel(connectors.find((item) => item.engine === entry.id))}
                  </span>
                )
              )}
            </OptionCard>
          ))}
        </div>
      </div>

      <ConnectorPanel engine={value.engine} label={engine.label} connector={connector} />

      {showFields && (
        <>
  
        {engine.server && (
          <div className="grid grid-cols-[1fr_7rem] gap-3">
            {field(
              "host",
              "Host",
              <Input
                id="db-host"
                value={value.host}
                onChange={(e) => edit({ ...value, host: e.target.value })}
                onBlur={() => touch("host")}
              />,
            )}
            {field(
              "port",
              "Port",
              <Input
                id="db-port"
                type="number"
                value={Number.isNaN(value.port) ? "" : value.port}
                onChange={(e) => edit({ ...value, port: e.target.valueAsNumber })}
                onBlur={() => touch("port")}
              />,
            )}
          </div>
        )}
  
        {field(
          "database",
          engine.databaseLabel,
          <Input
            id="db-database"
            value={value.database}
            placeholder={engine.server ? undefined : "data/app.db"}
            onChange={(e) => edit({ ...value, database: e.target.value })}
            onBlur={() => touch("database")}
          />,
        )}
        {!engine.server && (
          <p className="-mt-2 text-xs text-muted-foreground">
            SQLite keeps everything in one file, in the projects folder on the server. It is created when the project first runs.
          </p>
        )}
  
        {engine.server && (
          <>
            <div className="grid grid-cols-2 items-start gap-3">
              {field(
                "username",
                "User name",
                <Input
                  id="db-username"
                  autoComplete="off"
                  value={value.username}
                  onChange={(e) => edit({ ...value, username: e.target.value })}
                  onBlur={() => touch("username")}
                />,
              )}
              <div className="grid gap-1.5">
                <Label htmlFor="db-password">Password</Label>
                <Input
                  id="db-password"
                  type="password"
                  autoComplete="new-password"
                  value={password}
                  onChange={(e) => {
                    setResult(null);
                    onPasswordChange(e.target.value);
                  }}
                />
              </div>
            </div>
            <p className="-mt-2 text-xs text-muted-foreground">
              The password is only used for testing and is not saved with the project.
            </p>
  
            {modes.length > 1 && (
              <fieldset className="grid gap-3 rounded-md border p-3">
                <legend className="px-1 text-sm font-medium">Encryption</legend>
                <div className="grid gap-1.5">
                  <Select value={mode.id} onValueChange={(id) => setSsl({ mode: id })}>
                    <SelectTrigger className="w-full" aria-label="Encryption mode">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {modes.map((entry) => (
                        <SelectItem key={entry.id} value={entry.id}>
                          {entry.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  <p className="text-xs text-muted-foreground">{mode.hint}</p>
                </div>
  
                {mode.slots.map(({ slot, required }) => (
                  <CertInput
                    key={slot}
                    slot={slot}
                    required={required}
                    file={value.ssl.files[slot]}
                    error={shownError(SLOT_FIELDS[slot])}
                    onChange={(file) => setFile(slot, file)}
                  />
                ))}
  
                {mode.extras.includes("trustServerCertificate") && (
                  <div className="flex items-center gap-2">
                    <Checkbox
                      id="db-trust"
                      checked={value.ssl.trustServerCertificate}
                      onCheckedChange={(checked) => setSsl({ trustServerCertificate: checked === true })}
                    />
                    <Label htmlFor="db-trust">{EXTRA_LABELS.trustServerCertificate}</Label>
                  </div>
                )}
                {mode.extras.includes("hostNameInCertificate") && (
                  <div className="grid gap-1.5">
                    <Label htmlFor="db-cert-host">{EXTRA_LABELS.hostNameInCertificate} (optional)</Label>
                    <Input
                      id="db-cert-host"
                      placeholder="Only if the certificate name differs from the host"
                      value={value.ssl.hostNameInCertificate}
                      onChange={(e) => setSsl({ hostNameInCertificate: e.target.value })}
                    />
                  </div>
                )}
                {mode.extras.includes("serverDn") && (
                  <div className="grid gap-1.5">
                    <Label htmlFor="db-server-dn">{EXTRA_LABELS.serverDn} (optional)</Label>
                    <Input
                      id="db-server-dn"
                      className="text-xs"
                      placeholder="CN=db.example.com,O=Example"
                      value={value.ssl.serverDn}
                      onChange={(e) => setSsl({ serverDn: e.target.value })}
                    />
                  </div>
                )}
              </fieldset>
            )}
          </>
        )}
  
        <div className="flex flex-wrap items-center gap-3">
          <Button type="button" variant="outline" onClick={runTest} disabled={testing} className="shrink-0">
            {testing && <Loader2 className="size-4 animate-spin" />} Test connection
          </Button>
          <div role="status" aria-live="polite" className="flex min-h-9 min-w-0 flex-1 items-center">
            {result && (
              <p
                className={cn(
                  "flex min-h-9 w-full items-center gap-2 rounded-md border px-3 py-1.5 text-xs font-medium",
                  result.ok
                    ? "border-success/30 bg-success/10 text-foreground"
                    : "border-destructive/35 bg-destructive/10 text-destructive",
                )}
              >
                {result.ok ? (
                  <CircleCheck className="size-3.5 shrink-0 text-success" aria-hidden="true" />
                ) : (
                  <CircleAlert className="size-3.5 shrink-0 text-destructive" aria-hidden="true" />
                )}
                <span className="min-w-0 break-words">{result.message}</span>
              </p>
            )}
          </div>
        </div>
        </>
      )}
    </div>
  );
}
