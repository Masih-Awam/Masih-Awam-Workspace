import { useEffect, useMemo, useState } from "react";
import { ChevronLeft, ChevronRight, CircleAlert, Database, Loader2, Plus, RefreshCw, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ConnectorPanel } from "@/features/projects/ConnectorPanel";
import { columnDrift, PAGE_SIZE, pageRange } from "@/domain/data";
import { engineOf, entitySchema, type DbEngineId } from "@/domain/database";
import { buildApplyTables } from "@/domain/database-apply";
import type { EntityElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useConnectorsStore } from "@/store/connectors-store";
import { useDataStore } from "@/store/data-store";
import { CreateTablesPanel } from "./CreateTablesPanel";
import { DataRowsTable } from "./DataRowsTable";

function Notice({ children, role = "status" }: { children: React.ReactNode; role?: "status" | "alert" }) {
  return (
    <div role={role} className="flex items-start gap-2 border-b bg-muted/30 px-4 py-2 text-xs text-muted-foreground">
      <CircleAlert className="mt-0.5 size-3.5 shrink-0" />
      <span>{children}</span>
    </div>
  );
}

/** A problem that stops the rows from showing, with what to do about it. */
function Problem({ message, installable, engine, onRetry }: { message: string | null; installable: boolean; engine: string; onRetry: () => void }) {
  const connectors = useConnectorsStore((state) => state.items);
  const load = useConnectorsStore((state) => state.load);
  useEffect(() => {
    if (installable) void load();
  }, [installable, load]);
  const label = engine ? engineOf(engine as DbEngineId).label : "database";
  return (
    <div className="mx-auto flex max-w-md flex-col items-stretch gap-3 px-6 py-12 text-center">
      <div className="mx-auto flex size-10 items-center justify-center rounded-lg border bg-muted/40 text-muted-foreground">
        <Database className="size-5" />
      </div>
      <p className="text-sm text-muted-foreground">{message}</p>
      {installable && engine && <ConnectorPanel engine={engine} label={label} connector={connectors.find((item) => item.engine === engine)} />}
      <div>
        <Button variant="outline" size="sm" onClick={onRetry}>
          <RefreshCw className="size-4" /> Try again
        </Button>
      </div>
    </div>
  );
}

/** The rows of a table, read from and written to the project's real database through the sandbox. */
export function TableDataEditor({ entity, project }: { entity: EntityElement; project: Project }) {
  const phase = useDataStore((state) => state.phase);
  const message = useDataStore((state) => state.message);
  const engine = useDataStore((state) => state.engine);
  const data = useDataStore((state) => state.data);
  const query = useDataStore((state) => state.query);
  const busy = useDataStore((state) => state.busy);
  const notice = useDataStore((state) => state.notice);
  const open = useDataStore((state) => state.open);
  const reload = useDataStore((state) => state.reload);
  const search = useDataStore((state) => state.search);
  const toggleSort = useDataStore((state) => state.toggleSort);
  const goTo = useDataStore((state) => state.goTo);
  const insert = useDataStore((state) => state.insert);
  const update = useDataStore((state) => state.update);
  const remove = useDataStore((state) => state.remove);

  const schema = entitySchema(entity, project);
  const [text, setText] = useState("");
  const [adding, setAdding] = useState(false);

  useEffect(() => {
    void open(project.id, entity.name, schema);
  }, [project.id, entity.name, schema, open]);

  // Typing searches the database, a moment after the last key.
  useEffect(() => {
    if (phase !== "ready" || text === query.search) return;
    const timer = setTimeout(() => void search(text), 300);
    return () => clearTimeout(timer);
  }, [text, phase, query.search, search]);

  const tables = useMemo(() => buildApplyTables(project.elements, schema), [project.elements, schema]);
  const drift = useMemo(() => columnDrift(entity.attributes, data.columns), [entity.attributes, data.columns]);
  const canWrite = data.writable && (entity.access ?? (entity.isStatic ? "read-only" : "read-write")) === "read-write";
  const ready = phase === "ready";
  const last = query.offset + data.rows.length >= data.total;

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b px-4 py-3">
        <div className="min-w-0">
          <h1 className="text-base font-semibold break-words">
            {schema ? `${schema}.${entity.name}` : entity.name} <span className="font-normal text-muted-foreground">/ Data</span>
          </h1>
          <p className="mt-0.5 text-xs text-muted-foreground">Rows in the database</p>
        </div>
        {ready && <span className="rounded-md border bg-muted/40 px-2 py-1 text-xs text-muted-foreground">{canWrite ? "Read and write" : "Read-only"}</span>}
      </div>
      <div className="flex flex-wrap items-center gap-2 border-b px-4 py-2.5" aria-label="Data controls">
        <div className="relative w-56 max-w-full">
          <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input aria-label="Search data" placeholder="Search rows" disabled={!ready} value={text} onChange={(event) => setText(event.target.value)} className="h-8 pl-9" />
        </div>
        <Button variant="ghost" size="icon-sm" disabled={!ready || busy} aria-label="Refresh data" onClick={() => void reload()}>
          {busy ? <Loader2 className="size-4 animate-spin" /> : <RefreshCw className="size-4" />}
        </Button>
        <Button variant="outline" size="sm" className="ml-auto" disabled={!ready || !canWrite || adding} onClick={() => setAdding(true)}>
          <Plus className="size-4" /> Add row
        </Button>
      </div>
      {ready && !data.writable && <Notice>This table has no Id column, so its rows can be read but not changed.</Notice>}
      {ready && (drift.missing.length > 0 || drift.extra.length > 0) && (
        <Notice>
          The table in the database differs from the project.
          {drift.missing.length > 0 && ` Not in the database: ${drift.missing.join(", ")}.`}
          {drift.extra.length > 0 && ` Not in the project: ${drift.extra.join(", ")}.`}
        </Notice>
      )}
      {notice && <Notice role="alert">{notice}</Notice>}

      <div className="min-h-0 flex-1 overflow-auto">
        {phase === "loading" && (
          <div className="flex min-h-64 items-center justify-center gap-2 text-sm text-muted-foreground">
            <Loader2 className="size-4 animate-spin" /> Loading rows...
          </div>
        )}
        {(phase === "no-connection" || phase === "sandbox" || phase === "session" || phase === "failed" || phase === "not-installed") && (
          <Problem message={message} installable={phase === "not-installed"} engine={engine} onRetry={() => void open(project.id, entity.name, schema)} />
        )}
        {phase === "missing-table" && <CreateTablesPanel tableName={entity.name} tables={tables} />}
        {ready && (
          <>
            <DataRowsTable
              columns={data.columns}
              rows={data.rows}
              query={query}
              canWrite={canWrite}
              busy={busy}
              adding={adding}
              onStopAdding={() => setAdding(false)}
              onSort={(column) => void toggleSort(column)}
              onInsert={insert}
              onUpdate={update}
              onDelete={remove}
            />
            {data.rows.length === 0 && !adding && (
              <p className="px-6 py-12 text-center text-sm text-muted-foreground">{query.search ? "No row matches the search." : "This table has no rows yet."}</p>
            )}
          </>
        )}
      </div>
      <div className="flex items-center justify-between gap-3 border-t px-4 py-2 text-xs text-muted-foreground">
        <span>Rows per page: {PAGE_SIZE}</span>
        <div className="flex items-center gap-1">
          <span className="mr-2">{ready ? pageRange(query, data.rows.length, data.total) : "No data loaded"}</span>
          <Button variant="ghost" size="icon-xs" disabled={!ready || busy || query.offset === 0} aria-label="Previous page" onClick={() => void goTo(query.offset - PAGE_SIZE)}>
            <ChevronLeft className="size-4" />
          </Button>
          <Button variant="ghost" size="icon-xs" disabled={!ready || busy || last} aria-label="Next page" onClick={() => void goTo(query.offset + PAGE_SIZE)}>
            <ChevronRight className="size-4" />
          </Button>
        </div>
      </div>
    </div>
  );
}
