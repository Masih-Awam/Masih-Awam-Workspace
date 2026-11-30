import { useState } from "react";
import { ArrowDown, ArrowUp, Check, Pencil, Trash2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { writableValues, type DataColumn, type DataQuery, type DataRow } from "@/domain/data";

function isBoolean(column: DataColumn): boolean {
  return column.type === "boolean";
}

function CellInput({ column, value, label, onChange }: { column: DataColumn; value: string; label: string; onChange: (value: string) => void }) {
  if (isBoolean(column)) {
    return (
      <Select value={value || "unset"} onValueChange={(next) => onChange(next === "unset" ? "" : next)}>
        <SelectTrigger aria-label={label} size="sm" className="w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="unset">Not set</SelectItem>
          <SelectItem value="True">True</SelectItem>
          <SelectItem value="False">False</SelectItem>
        </SelectContent>
      </Select>
    );
  }
  return <Input aria-label={label} className="h-8 w-full" value={value} onChange={(event) => onChange(event.target.value)} placeholder={column.nullable ? "Empty is NULL" : "Enter value"} />;
}

interface Props {
  columns: DataColumn[];
  rows: DataRow[];
  query: DataQuery;
  canWrite: boolean;
  busy: boolean;
  adding: boolean;
  onStopAdding: () => void;
  onSort: (column: string) => void;
  onInsert: (values: Record<string, string>) => Promise<boolean>;
  onUpdate: (id: string, values: Record<string, string>) => Promise<boolean>;
  onDelete: (id: string) => Promise<boolean>;
}

/** The rows of the real table, with sorting by heading and, when the table can be written, add, edit and delete. */
export function DataRowsTable({ columns, rows, query, canWrite, busy, adding, onStopAdding, onSort, onInsert, onUpdate, onDelete }: Props) {
  const idIndex = columns.findIndex((column) => column.name === "Id");
  const [editing, setEditing] = useState<string | null>(null);
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [created, setCreated] = useState<Record<string, string>>({});
  const [deleting, setDeleting] = useState<string | null>(null);

  const startEdit = (row: DataRow) => {
    setDeleting(null);
    setEditing(row[idIndex]);
    setDraft(writableValues(columns, row));
  };
  const saveEdit = async (id: string) => {
    if (await onUpdate(id, draft)) setEditing(null);
  };
  const saveNew = async () => {
    if (await onInsert(created)) {
      setCreated({});
      onStopAdding();
    }
  };
  const cancelNew = () => {
    setCreated({});
    onStopAdding();
  };

  const icon = (name: string) => (query.sort === name ? query.desc ? <ArrowDown className="size-3.5" /> : <ArrowUp className="size-3.5" /> : null);
  const sortState = (name: string) => (query.sort === name ? (query.desc ? "descending" : "ascending") : "none");

  return (
    <Table data-stack>
      <TableHeader>
        <TableRow>
          {columns.map((column) => (
            <TableHead key={column.name} className="min-w-40 whitespace-nowrap" aria-sort={sortState(column.name)}>
              <button type="button" className="inline-flex items-center gap-1 hover:text-foreground" onClick={() => onSort(column.name)}>
                {column.name}
                {icon(column.name)}
              </button>
            </TableHead>
          ))}
          {canWrite && <TableHead className="w-28" />}
        </TableRow>
      </TableHeader>
      <TableBody>
        {adding && (
          <TableRow>
            {columns.map((column) => (
              <TableCell key={column.name} data-label={column.name}>
                {column.readOnly ? (
                  <span className="text-xs text-muted-foreground">Automatic</span>
                ) : (
                  <CellInput column={column} label={`${column.name} in the new row`} value={created[column.name] ?? ""} onChange={(value) => setCreated({ ...created, [column.name]: value })} />
                )}
              </TableCell>
            ))}
            <TableCell>
              <div className="flex gap-1">
                <Button variant="ghost" size="icon-sm" disabled={busy} aria-label="Save the new row" onClick={() => void saveNew()}>
                  <Check className="size-4" />
                </Button>
                <Button variant="ghost" size="icon-sm" aria-label="Cancel the new row" onClick={cancelNew}>
                  <X className="size-4" />
                </Button>
              </div>
            </TableCell>
          </TableRow>
        )}
        {rows.map((row) => {
          const id = idIndex >= 0 ? row[idIndex] ?? "" : "";
          const isEditing = editing !== null && editing === id;
          return (
            <TableRow key={id || row.join("|")}>
              {columns.map((column, index) => (
                <TableCell key={column.name} data-label={column.name}>
                  {isEditing && !column.readOnly ? (
                    <CellInput column={column} label={`${column.name} of row ${id}`} value={draft[column.name] ?? ""} onChange={(value) => setDraft({ ...draft, [column.name]: value })} />
                  ) : row[index] === null ? (
                    <span className="text-xs text-muted-foreground">NULL</span>
                  ) : (
                    <span className={column.readOnly ? "text-xs text-muted-foreground" : undefined}>{row[index]}</span>
                  )}
                </TableCell>
              ))}
              {canWrite && (
                <TableCell>
                  {isEditing ? (
                    <div className="flex gap-1">
                      <Button variant="ghost" size="icon-sm" disabled={busy} aria-label={`Save row ${id}`} onClick={() => void saveEdit(id)}>
                        <Check className="size-4" />
                      </Button>
                      <Button variant="ghost" size="icon-sm" aria-label={`Cancel editing row ${id}`} onClick={() => setEditing(null)}>
                        <X className="size-4" />
                      </Button>
                    </div>
                  ) : deleting === id ? (
                    <div className="flex items-center gap-1 text-xs">
                      <Button variant="destructive" size="xs" disabled={busy} onClick={() => void onDelete(id).then(() => setDeleting(null))}>
                        Delete
                      </Button>
                      <Button variant="ghost" size="xs" onClick={() => setDeleting(null)}>
                        Keep
                      </Button>
                    </div>
                  ) : (
                    <div className="flex gap-1">
                      <Button variant="ghost" size="icon-sm" aria-label={`Edit row ${id}`} onClick={() => startEdit(row)}>
                        <Pencil className="size-4" />
                      </Button>
                      <Button variant="ghost" size="icon-sm" aria-label={`Delete row ${id}`} onClick={() => setDeleting(id)}>
                        <Trash2 className="size-4" />
                      </Button>
                    </div>
                  )}
                </TableCell>
              )}
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}

