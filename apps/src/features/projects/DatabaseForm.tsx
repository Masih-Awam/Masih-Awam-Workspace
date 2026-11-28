import { useState } from "react";
import { CertInput } from "./CertInput";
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
  type DbEngineId,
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
}

export function DatabaseForm({ value, password, onChange, onPasswordChange }: Props) {
  const [touched, setTouched] = useState<ReadonlySet<ConnectionField>>(new Set());
  const [testing, setTesting] = useState(false);
  const [result, setResult] = useState<ConnectionResult | null>(null);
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
    setResult(await testConnection(value, password));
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
        <Label>Database engine</Label>
        <Select
          value={value.engine}
          onValueChange={(engine) => edit(changeEngine(value, engine as DbEngineId))}
        >
          <SelectTrigger className="w-full" aria-label="Database engine">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {DB_ENGINES.map((engine) => (
              <SelectItem key={engine.id} value={engine.id}>
                {engine.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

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
          SQLite keeps everything in one file. It is created when the project first runs.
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
                    className="font-mono text-xs"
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

      <div className="flex items-start gap-3">
        <Button type="button" variant="outline" onClick={runTest} disabled={testing}>
          {testing && <Loader2 className="size-4 animate-spin" />} Test connection
        </Button>
        <div role="status" aria-live="polite" className="min-h-9 flex-1 text-sm">
          {result && (
            <p className="flex items-start gap-2">
              {result.ok ? (
                <CircleCheck className="mt-0.5 size-4 shrink-0 text-success" />
              ) : (
                <CircleAlert className="mt-0.5 size-4 shrink-0 text-destructive" />
              )}
              <span>
                {result.message}
                {result.simulated && (
                  <span className="ml-2 rounded border px-1 text-[10px] uppercase text-muted-foreground">
                    Simulated
                  </span>
                )}
              </span>
            </p>
          )}
        </div>
      </div>
    </div>
  );
}
