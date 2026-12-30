import { useState } from "react";
import { ArrowRight, ChevronDown, GripVertical, Info, Link2, Lock, Minus, Plus, ShieldCheck, Table2, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { cn } from "@/lib/utils";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { Checkbox } from "@/components/ui/checkbox";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  DELETE_RULES,
  addAttribute,
  addRecord,
  addReference,
  moveAttribute,
  referencePatch,
  incomingReferences,
  patchAttribute,
  removeAttribute,
  type AttributePatch,
} from "@/domain/attributes";
import {
  ELEMENT_LABELS,
  entitiesOf,
  type Attribute,
  type SystemColumn,
  type DeleteRule,
  type EntityElement,
} from "@/domain/model";
import type { Project } from "@/domain/project";
import { entitiesFor, entityChoices } from "@/domain/sharing";
import { useProjectsStore } from "@/shared/state/projects-store";
import { dataTypeLabel } from "@/domain/data-types";
import { defaultKind } from "@/domain/default-value";
import { DataTypeSelect } from "./DataTypeSelect";
import { DefaultValueInput } from "./DefaultValueInput";
import { EditableTitle } from "./EditableTitle";
import { RecordsEditor } from "./RecordsEditor";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { useRowReorder } from "./use-row-reorder";

type Props = { project: Project; element: EntityElement };

const SYSTEM_REASON: Record<SystemColumn, string> = {
  softDelete: "Managed by soft delete",
  staticStandard: "Standard column of a static table",
  audit: "Filled in automatically",
};

function InfoTip({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          aria-label={label}
          className="rounded-full text-muted-foreground hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
        >
          <Info className="size-3.5" />
        </button>
      </TooltipTrigger>
      <TooltipContent className="max-w-[16rem] text-left">{children}</TooltipContent>
    </Tooltip>
  );
}

/** What happens to a row when the row it refers to is deleted. */
function OnDeleteSelect({
  name,
  value,
  onChange,
}: {
  name: string;
  value: DeleteRule;
  onChange: (rule: DeleteRule) => void;
}) {
  return (
    <Select value={value} onValueChange={(rule) => onChange(rule as DeleteRule)}>
        <SelectTrigger size="sm" className="w-24" aria-label={`${name} on delete`}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {DELETE_RULES.map((rule) => (
            <SelectItem key={rule.id} value={rule.id}>
              {rule.label}
            </SelectItem>
          ))}
        </SelectContent>
    </Select>
  );
}

interface ColumnRowsProps {
  /** Props that let this row be dragged to a new position. */
  reorder: { row: Record<string, unknown>; handle: Record<string, unknown> };
  tableId: string;
  tableName: string;
  attribute: Attribute;
  entities: readonly { id: string; name: string }[];
  open: boolean;
  onToggle: () => void;
  onPatch: (patch: AttributePatch) => void;
  onRemove: () => void;
}

/** One column: the essentials on the main row, the rest in a panel that opens below it. */
function ColumnRows({ reorder, tableId, tableName, attribute, entities, open, onToggle, onPatch, onRemove }: ColumnRowsProps) {
  const isInteger = attribute.dataType === "integer" || attribute.dataType === "longInteger";
  const target = entities.find((entity) => entity.id === attribute.refEntityId);
  // Picking a table for a column that still has its default name names it after the table, like CustomerId.
  const changeType = (value: { dataType?: Attribute["dataType"]; refEntityId?: string }) => {
    const chosen = entities.find((entity) => entity.id === value.refEntityId);
    onPatch(
      value.dataType === "identifier" ? { ...value, ...referencePatch(attribute, chosen, tableId) } : value,
    );
  };
  return (
    <>
      <TableRow data-state={open ? "selected" : undefined} {...reorder.row}>
        <TableCell data-label="Name">
          <Input
            aria-label="Column name"
            className="h-8 w-full"
            value={attribute.name}
            onChange={(e) => onPatch({ name: e.target.value })}
          />
        </TableCell>
        <TableCell data-label="Data Type">
          <DataTypeSelect
            label={attribute.name}
            dataType={attribute.dataType}
            refEntityId={attribute.refEntityId}
            entities={entities}
            onChange={changeType}
          />
        </TableCell>
        <TableCell data-label="Mandatory" className="text-center">
          <Checkbox
            aria-label={`${attribute.name} is mandatory`}
            checked={attribute.mandatory}
            onCheckedChange={(checked) => onPatch({ mandatory: checked === true })}
          />
        </TableCell>
        <TableCell>
          <div className="flex items-center justify-end gap-1">
            <button {...reorder.handle}><GripVertical className="size-4" /></button>
            <Button variant="ghost" size="icon-sm" aria-label={`Delete ${attribute.name}`} onClick={onRemove}>
              <Trash2 className="size-4" />
            </Button>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={`Settings for ${attribute.name}`}
              aria-expanded={open}
              onClick={onToggle}
            >
              <ChevronDown className={cn("size-4 transition-transform", open && "rotate-180")} />
            </Button>
          </div>
        </TableCell>
      </TableRow>

      {open && (
        <TableRow className="bg-muted/30 hover:bg-muted/30">
          <TableCell colSpan={4} className="@container whitespace-normal">
            <div className={cn(
              "gap-3 py-1",
              attribute.dataType === "identifier"
                ? "flex flex-wrap items-start gap-x-10"
                : "grid @xl:grid-cols-[minmax(0,1.1fr)_minmax(0,1.2fr)_auto_minmax(0,1fr)] @xl:gap-2",
            )}>
              {defaultKind(attribute.dataType) !== "none" && (
                <div className="grid min-w-0 gap-1.5">
                  <Label className="text-xs">Default value</Label>
                  <DefaultValueInput
                    dataType={attribute.dataType}
                    value={attribute.defaultValue}
                    length={attribute.length}
                    disabled={attribute.autoNumber}
                    label={`${attribute.name} default value`}
                    onChange={(value) => onPatch({ defaultValue: value })}
                  />
                </div>
              )}
              {attribute.dataType === "text" && (
                <div className="grid gap-1.5">
                  <Label htmlFor={`length-${attribute.id}`} className="text-xs">
                    Length
                  </Label>
                  <Input
                    id={`length-${attribute.id}`}
                    type="number"
                    min={1}
                    aria-label={`${attribute.name} length`}
                    className="h-8 w-full"
                    value={attribute.length}
                    onChange={(e) => onPatch({ length: Math.max(1, Number(e.target.value) || 1) })}
                  />
                </div>
              )}
              {isInteger && (
                <label className="col-start-3 flex items-center gap-2 self-end text-sm">
                  <Checkbox
                    aria-label={`${attribute.name} is auto number`}
                    checked={attribute.autoNumber}
                    onCheckedChange={(checked) => onPatch({ autoNumber: checked === true })}
                  />
                  Auto number
                </label>
              )}
              {attribute.dataType === "identifier" && (
                <>
                  <div className="grid min-w-0 max-w-full gap-1.5">
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                      <Label className="text-xs">Relationship</Label>
                      <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                        <label className="flex cursor-pointer items-center gap-1.5">
                          <Checkbox
                            aria-label={`${attribute.name} is a unique reference`}
                            checked={attribute.unique === true}
                            onCheckedChange={(checked) => onPatch({ unique: checked === true })}
                          />
                          Unique
                        </label>
                        <InfoTip label={`About unique values for ${attribute.name}`}>
                          Each referenced row can be used by at most one row in this table. The diagram updates the relationship automatically.
                        </InfoTip>
                      </div>
                    </div>
                    <p className="flex min-w-0 flex-wrap items-center gap-1.5 text-sm">
                      <span className="min-w-0 break-all font-medium">{tableName}.{attribute.name}</span>
                      <ArrowRight className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
                      <span className={cn("min-w-0 break-all font-medium", !target && "text-destructive")}>
                        {target ? `${target.name}.Id` : "No table selected"}
                      </span>
                    </p>
                  </div>
                  <div className="grid min-w-0 gap-1.5">
                    <div className="flex items-center gap-1.5">
                      <Label className="text-xs">On delete</Label>
                      <InfoTip label={`About on delete for ${attribute.name}`}>
                        <p className="mb-1">When the referenced row is deleted:</p>
                        <ul className="grid gap-1">
                          {DELETE_RULES.map((rule) => (
                            <li key={rule.id}><span className="font-medium">{rule.label}:</span> {rule.hint}</li>
                          ))}
                        </ul>
                      </InfoTip>
                    </div>
                    <OnDeleteSelect
                      name={attribute.name}
                      value={attribute.deleteRule}
                      onChange={(rule) => onPatch({ deleteRule: rule })}
                    />
                  </div>
                </>
              )}
            </div>
          </TableCell>
        </TableRow>
      )}
    </>
  );
}

export function AttributesEditor({ project, element }: Props) {
  const openData = useStudioStore((state) => state.openData);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const update = (change: (e: typeof element) => typeof element) =>
    updateElement<typeof element>(project.id, element.id, change);
  const projects = useProjectsStore((state) => state.projects);
  const ownEntities = entitiesOf(project.elements);
  const targets = entitiesFor(project, projects);
  const choices = entityChoices(project, projects);
  const isStatic = element.kind === "entity" && element.isStatic;
  const incoming = element.kind === "entity" ? incomingReferences(ownEntities, element) : [];
  const movable = element.attributes.filter((attribute) => !attribute.system);
  const reorder = useRowReorder((id, to) => update((current) => moveAttribute(current, id, to)));
  const reorderFor = (attribute: Attribute) => {
    const index = movable.findIndex((column) => column.id === attribute.id);
    return {
      row: reorder.rowProps(attribute.id, index),
      handle: reorder.handleProps(attribute.id, index, attribute.name),
    };
  };
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set());
  const toggle = (id: string) =>
    setExpanded((current) => {
      const next = new Set(current);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  const patch = (attributeId: string, value: AttributePatch) =>
    update((current) => patchAttribute(current, attributeId, value));

  return (
    <div className="h-full overflow-y-auto p-4">
      <div className="mb-3 flex flex-wrap items-center gap-2">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-base" />
        <span className="text-xs text-muted-foreground">
          {element.kind === "entity" && element.isStatic
            ? "Static Table"
            : ELEMENT_LABELS[element.kind]}
        </span>
        {element.kind === "entity" && (
          <Button variant="outline" size="sm" onClick={() => openData(element.id)}>
            <Table2 className="size-4" /> View data
          </Button>
        )}
        {element.kind === "entity" && element.isStatic && (
          <Button variant="outline" size="sm" className="ml-auto" onClick={() => updateElement<EntityElement>(project.id, element.id, addRecord)}>
            <Plus className="size-4" /> Add record
          </Button>
        )}
        {!isStatic && (
          <div className="ml-auto flex gap-2">
            {element.kind === "entity" && targets.length > 0 && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant="outline" size="sm">
                    <Link2 className="size-4" /> Add reference
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {targets.map((table) => (
                    <DropdownMenuItem
                      key={table.id}
                      onSelect={() => update((current) => addReference(current as EntityElement, table))}
                    >
                      {table.id === element.id ? `${table.name} (itself)` : (choices.find((choice) => choice.id === table.id)?.name ?? table.name)}
                    </DropdownMenuItem>
                  ))}
                </DropdownMenuContent>
              </DropdownMenu>
            )}
            <Button variant="outline" size="sm" onClick={() => update(addAttribute)}>
              <Plus className="size-4" /> Add column
            </Button>
          </div>
        )}
      </div>

      {!isStatic && (
      <Table data-stack>
        <TableHeader>
          <TableRow>
            <TableHead className="w-[28%] min-w-32">Name</TableHead>
            <TableHead className="w-[32%] min-w-[17rem]">Data Type</TableHead>
            <TableHead className="w-[15%] text-center">Mandatory</TableHead>
            <TableHead className="w-[25%]" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {element.kind === "entity" && (
            <TableRow className="text-muted-foreground">
              <TableCell data-label="Name">Id</TableCell>
              <TableCell data-label="Data Type">
                {element.name} Identifier <span className="text-xs">(auto number)</span>
              </TableCell>
              <TableCell data-label="Mandatory" className="text-center">
                <Checkbox checked disabled aria-label="Id is mandatory" />
              </TableCell>
              <TableCell />
            </TableRow>
          )}
          {element.attributes.map((attribute) =>
            attribute.system ? (
              <TableRow key={attribute.id} className="text-muted-foreground">
                <TableCell data-label="Name">
                  <span className="flex items-center gap-1.5">
                    <Lock className="size-3.5 shrink-0" aria-hidden="true" />
                    {attribute.name}
                  </span>
                </TableCell>
                <TableCell data-label="Data Type">{dataTypeLabel(attribute.dataType, undefined, [])}</TableCell>
                <TableCell data-label="Mandatory" className="text-center">
                  <Checkbox disabled checked={attribute.mandatory} aria-label={`${attribute.name} is mandatory`} />
                </TableCell>
                <TableCell>
                  <div className="flex justify-end">
                    <span
                      title={SYSTEM_REASON[attribute.system]}
                      className="flex size-7 items-center justify-center"
                    >
                      <Lock className="size-4" aria-label={SYSTEM_REASON[attribute.system]} />
                    </span>
                  </div>
                </TableCell>
              </TableRow>
            ) : (
              <ColumnRows
                key={attribute.id}
                reorder={reorderFor(attribute)}
                tableId={element.id}
                tableName={element.name}
                attribute={attribute}
                entities={choices}
                open={expanded.has(attribute.id)}
                onToggle={() => toggle(attribute.id)}
                onPatch={(value) => patch(attribute.id, value)}
                onRemove={() => update((current) => removeAttribute(current, attribute.id))}
              />
            ),
          )}
        </TableBody>
      </Table>
      )}

      {element.kind === "entity" && element.isStatic && (
        <RecordsEditor projectId={project.id} entity={element} />
      )}

      {element.kind === "entity" && incoming.length > 0 && (
        <section className="mt-6" aria-label="Where this table is used">
          <h3 className="mb-2 text-sm font-semibold">Where this table is used</h3>
          <ul className="flex flex-wrap items-start gap-2 text-sm">
            {incoming.map(({ table, column }) => {
              const behavior = column.deleteRule === "protect"
                ? "Block deletion if linked"
                : column.deleteRule === "delete"
                  ? `Delete linked ${table.name} rows`
                  : `Keep linked ${table.name} rows`;
              const BehaviorIcon = column.deleteRule === "protect" ? ShieldCheck : column.deleteRule === "delete" ? Trash2 : Minus;
              return (
                <li key={column.id} className="w-full max-w-full rounded-md border bg-card lg:w-fit">
                  <div className="flex flex-wrap items-center gap-2 px-3 py-2.5">
                    <div className="min-w-0 rounded border bg-muted/40 px-2.5 py-1.5">
                      <div className="flex items-center gap-1.5 font-medium"><Table2 className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />{table.name}</div>
                      <div className="mt-0.5 text-xs text-muted-foreground">{column.name}</div>
                    </div>
                    <ArrowRight className="size-4 shrink-0 text-muted-foreground" aria-label="links to" />
                    <div className="min-w-0 rounded border bg-muted/40 px-2.5 py-1.5">
                      <div className="flex items-center gap-1.5 font-medium"><Table2 className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />{element.name}</div>
                      <div className="mt-0.5 text-xs text-muted-foreground">Id</div>
                    </div>
                    {!column.mandatory && <span className="text-xs text-muted-foreground">Optional</span>}
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5 border-t px-3 py-2 text-xs text-muted-foreground">
                    <span>Deleting a {element.name} row</span>
                    <ArrowRight className="size-3.5 shrink-0" aria-hidden="true" />
                    <BehaviorIcon className="size-3.5 shrink-0" aria-hidden="true" />
                    <span className="font-medium text-foreground">{behavior}</span>
                  </div>
                </li>
              );
            })}
          </ul>
        </section>
      )}
    </div>
  );
}
