import { useState } from "react";
import { CircleAlert, CircleCheck, Database, Loader2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { tablesToCreate, type ApplyOutcome, type ApplyStatement, type ApplyTable } from "@/domain/database-apply";
import { useDataStore } from "@/store/data-store";

const ACTION_LABELS: Partial<Record<ApplyStatement["action"], string>> = { "create table": "Create", "add foreign key": "Link", skip: "Skip" };

/**
 * Shown where a table is missing from the database. It previews the SQL the backend would run, and creates the
 * project's missing tables only after a confirmation. Tables that exist are skipped; nothing is altered or dropped.
 */
export function CreateTablesPanel({ tableName, tables }: { tableName: string; tables: readonly ApplyTable[] }) {
  const busy = useDataStore((state) => state.busy);
  const createTables = useDataStore((state) => state.createTables);
  const [plan, setPlan] = useState<ApplyOutcome | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [confirmed, setConfirmed] = useState(false);

  const preview = async () => {
    setFailure(null);
    setConfirmed(false);
    setPlan(await createTables(tables, true));
  };
  const create = async () => {
    const outcome = await createTables(tables, false);
    // On success the store reloads the table and this panel goes away; on failure say why and keep the plan.
    if (!outcome.applied) setFailure(outcome.message);
  };
  const count = plan ? tablesToCreate(plan.statements) : 0;

  return (
    <div className="mx-auto flex max-w-xl flex-col gap-4 px-6 py-12">
      <div className="text-center">
        <div className="mx-auto mb-3 flex size-10 items-center justify-center rounded-lg border bg-muted/40 text-muted-foreground">
          <Database className="size-5" />
        </div>
        <p className="text-sm font-medium">{tableName} is not in the database yet</p>
        <p className="mt-1 text-sm text-muted-foreground">Create the project&apos;s tables to see and edit their rows.</p>
      </div>
      <div className="text-center">
        <Button variant="outline" onClick={() => void preview()} disabled={busy}>
          {busy && !plan && <Loader2 className="size-4 animate-spin" />} Preview SQL
        </Button>
      </div>
      {plan && (
        <div className="grid gap-3" role="status" aria-live="polite">
          <p className="flex items-start gap-2 text-sm">
            {plan.ok ? <CircleCheck className="mt-0.5 size-4 shrink-0 text-success" /> : <CircleAlert className="mt-0.5 size-4 shrink-0 text-destructive" />}
            <span>{plan.message}</span>
          </p>
          <ul className="grid gap-2">
            {plan.statements.map((statement, index) => (
              <li key={`${statement.action}-${statement.table}-${index}`} className="grid gap-1 text-sm">
                <span className="flex items-center gap-2">
                  <Badge variant={statement.action === "skip" ? "outline" : "secondary"}>{ACTION_LABELS[statement.action] ?? statement.action}</Badge>
                  <span className="font-medium">{statement.table}</span>
                  {statement.reason && <span className="text-xs text-muted-foreground">{statement.reason}</span>}
                </span>
                {statement.sql && (
                  <details>
                    <summary className="cursor-pointer text-xs text-muted-foreground">Show SQL</summary>
                    <pre className="mt-1 max-h-48 overflow-auto rounded bg-muted p-2 text-xs whitespace-pre-wrap">{statement.sql}</pre>
                  </details>
                )}
              </li>
            ))}
          </ul>
          {plan.ok && count > 0 && (
            <div className="grid gap-2">
              <div className="flex items-center gap-2">
                <Checkbox id="create-confirm" checked={confirmed} onCheckedChange={(checked) => setConfirmed(checked === true)} />
                <Label htmlFor="create-confirm">I understand this changes the database.</Label>
              </div>
              <div>
                <Button onClick={() => void create()} disabled={!confirmed || busy}>
                  {busy && <Loader2 className="size-4 animate-spin" />} Create {count} table{count === 1 ? "" : "s"}
                </Button>
              </div>
            </div>
          )}
        </div>
      )}
      {failure && (
        <p role="alert" className="flex items-start gap-2 text-sm text-destructive">
          <CircleAlert className="mt-0.5 size-4 shrink-0" /> {failure}
        </p>
      )}
    </div>
  );
}
