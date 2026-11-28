import { ChevronDown, ChevronLeft, ChevronRight, Database, Filter, Plus, RefreshCw, Search, Trash2 } from "lucide-react";
import { Popover } from "radix-ui";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { EntityElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useStudioStore } from "@/store/studio-store";

const NO_DRAFTS: readonly never[] = [];

function ReferencePicker({ label, targetName, disabled, value, onClear }: {
  label: string;
  targetName?: string;
  disabled: boolean;
  value: string;
  onClear: () => void;
}) {
  return (
    <Popover.Root>
      <Popover.Trigger asChild>
        <Button variant="outline" size="sm" disabled={disabled} aria-label={label} className="w-full justify-between font-normal">
          <span className="truncate">{value ? "Unverified value" : targetName ? `Select ${targetName}` : "Select reference"}</span>
          <ChevronDown className="size-4 text-muted-foreground" />
        </Button>
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content align="start" sideOffset={4} className="z-50 w-64 max-w-[min(16rem,var(--radix-popover-content-available-width))] rounded-md border bg-popover p-2 text-popover-foreground shadow-md">
          <div className="relative">
            <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input aria-label={`Search ${targetName ?? "reference"} records`} placeholder="Search records" className="h-8 pl-8" />
          </div>
          <p className="px-2 py-4 text-center text-xs text-muted-foreground">{targetName ? `Connect data to search ${targetName} records.` : "Referenced table is unavailable."}</p>
          {value && <Button variant="ghost" size="sm" className="w-full" onClick={onClear}>Clear unverified value</Button>}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}

/** Data access is not connected yet; column headings are the local table definition. */
export function TableDataEditor({ entity, project }: { entity: EntityElement; project: Project }) {
  const rows = useStudioStore((state) => state.dataDrafts[entity.id] ?? NO_DRAFTS);
  const addDraft = useStudioStore((state) => state.addDataDraft);
  const updateDraft = useStudioStore((state) => state.updateDataDraft);
  const removeDraft = useStudioStore((state) => state.removeDataDraft);
  const canWrite = (entity.access ?? (entity.isStatic ? "read-only" : "read-write")) === "read-write";
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b px-4 py-3">
        <div className="min-w-0">
          <h1 className="text-base font-semibold break-words">{entity.name} <span className="font-normal text-muted-foreground">/ Data</span></h1>
          <p className="mt-0.5 text-xs text-muted-foreground">Browse rows in this table</p>
        </div>
        <div className="flex items-center gap-2">
          <span className="rounded-md border bg-muted/40 px-2 py-1 text-xs text-muted-foreground">{canWrite ? "Read and write" : "Read-only"}</span>
          <span className="rounded-md border bg-muted/40 px-2 py-1 text-xs text-muted-foreground">Not connected</span>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-2 border-b px-4 py-2.5" aria-label="Data controls">
        <div className="relative w-56 max-w-full">
          <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input aria-label="Search data" placeholder="Search rows" disabled className="h-8 pl-9" />
        </div>
        <Button variant="outline" size="sm" disabled><Filter className="size-4" /> Filter</Button>
        <Button variant="outline" size="sm" disabled>Sort</Button>
        <Button variant="ghost" size="icon-sm" disabled aria-label="Refresh data"><RefreshCw className="size-4" /></Button>
        <Button variant="outline" size="sm" className="ml-auto" disabled={!canWrite} onClick={() => addDraft(entity.id)}><Plus className="size-4" /> Add row</Button>
      </div>
      {rows.length > 0 && <div role="status" className="border-b bg-muted/30 px-4 py-2 text-xs text-muted-foreground">Draft rows are kept in this session only. Save keeps them for now; Database is not connected, so they are not stored.</div>}
      <div className="min-h-0 flex-1 overflow-auto">
        <Table data-stack>
          <TableHeader>
            <TableRow>
              {["Id", ...entity.attributes.map((attribute) => attribute.name || "(unnamed)")].map((name, index) => (
                <TableHead key={`${index}-${name}`} className="min-w-40 whitespace-nowrap">{name}</TableHead>
              ))}
              {rows.length > 0 && <TableHead className="min-w-20">Draft</TableHead>}
            </TableRow>
          </TableHeader>
          {rows.length > 0 && <TableBody>{rows.map((row, index) => (
            <TableRow key={row.id}>
              <TableCell data-label="Id" className="text-xs text-muted-foreground">Auto-generated</TableCell>
              {entity.attributes.map((attribute) => {
                const locked = !canWrite || attribute.autoNumber || (attribute.system !== undefined && attribute.system !== "staticStandard");
                const label = `${attribute.name} in draft row ${index + 1}`;
                return <TableCell key={attribute.id} data-label={attribute.name || "(unnamed)"}>
                  {attribute.dataType === "identifier" ? (
                    <ReferencePicker
                      label={label}
                      targetName={project.elements.find((element) => element.kind === "entity" && element.id === attribute.refEntityId)?.name}
                      disabled={locked}
                      value={row.values[attribute.id] ?? ""}
                      onClear={() => updateDraft(entity.id, row.id, attribute.id, "")}
                    />
                  ) : attribute.dataType === "boolean" ? (
                    <Select disabled={locked} value={row.values[attribute.id] || "unset"} onValueChange={(value) => updateDraft(entity.id, row.id, attribute.id, value === "unset" ? "" : value)}>
                      <SelectTrigger aria-label={label} size="sm" className="w-full"><SelectValue /></SelectTrigger>
                      <SelectContent><SelectItem value="unset">Not set</SelectItem><SelectItem value="True">True</SelectItem><SelectItem value="False">False</SelectItem></SelectContent>
                    </Select>
                  ) : (
                    <Input aria-label={label} className="h-8 w-full" disabled={locked} placeholder={locked && canWrite ? "Automatic" : "Enter value"} value={row.values[attribute.id] ?? ""} onChange={(event) => updateDraft(entity.id, row.id, attribute.id, event.target.value)} />
                  )}
                </TableCell>;
              })}
              <TableCell><Button variant="ghost" size="icon-sm" disabled={!canWrite} aria-label={`Remove draft row ${index + 1}`} onClick={() => removeDraft(entity.id, row.id)}><Trash2 className="size-4" /></Button></TableCell>
            </TableRow>
          ))}</TableBody>}
        </Table>
        {rows.length === 0 && <div className="flex min-h-64 items-center justify-center px-6 py-12 text-center">
          <div className="max-w-sm">
            <div className="mx-auto mb-3 flex size-10 items-center justify-center rounded-lg border bg-muted/40 text-muted-foreground"><Database className="size-5" /></div>
            <p className="text-sm font-medium">Data is not connected</p>
            <p className="mt-1 text-sm text-muted-foreground">{canWrite ? "Connect table data to view saved rows. You can add draft rows for this session." : "Rows will appear here when table data is connected."}</p>
          </div>
        </div>}
      </div>
      <div className="flex items-center justify-between gap-3 border-t px-4 py-2 text-xs text-muted-foreground">
        <span>Rows per page: 50</span>
        <div className="flex items-center gap-1">
          <span className="mr-2">{rows.length ? `${rows.length} draft ${rows.length === 1 ? "row" : "rows"}` : "No data loaded"}</span>
          <Button variant="ghost" size="icon-xs" disabled aria-label="Previous page"><ChevronLeft className="size-4" /></Button>
          <Button variant="ghost" size="icon-xs" disabled aria-label="Next page"><ChevronRight className="size-4" /></Button>
        </div>
      </div>
    </div>
  );
}
