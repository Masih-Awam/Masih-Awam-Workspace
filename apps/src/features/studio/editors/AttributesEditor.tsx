import { useState } from "react";
import { ArrowRight, ChevronDown, GripVertical, Info, Link2, Lock, Plus, Trash2 } from "lucide-react";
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
  type StructureElement,
} from "@/domain/model";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/store/projects-store";
import { setTrackTimes } from "@/domain/audit";
import { DELETE_MODES, setDeleteMode } from "@/domain/delete-mode";
import { dataTypeLabel } from "@/domain/data-types";
import { defaultKind } from "@/domain/default-value";
import { DataTypeSelect } from "./DataTypeSelect";
import { DefaultValueInput } from "./DefaultValueInput";
import { EditableTitle } from "./EditableTitle";
import { RecordsEditor } from "./RecordsEditor";
import { useRowReorder } from "./use-row-reorder";

type Props = { project: Project; element: EntityElement | StructureElement };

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
    <div className="flex items-center gap-1">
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
      <InfoTip label={`About on delete for ${name}`}>
        <ul className="grid gap-1">
          {DELETE_RULES.map((rule) => (
            <li key={rule.id}>
              <span className="font-medium">{rule.label}:</span> {rule.hint}
            </li>
          ))}
        </ul>
      </InfoTip>
    </div>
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
        <TableCell className="pr-0">
          <button {...reorder.handle}>
            <GripVertical className="size-4" />
          </button>
        </TableCell>
        <TableCell>
          <Input
            aria-label="Column name"
            className="h-7"
            value={attribute.name}
            onChange={(e) => onPatch({ name: e.target.value })}
          />
        </TableCell>
        <TableCell>
          <DataTypeSelect
            label={attribute.name}
            dataType={attribute.dataType}
            refEntityId={attribute.refEntityId}
            entities={entities}
            onChange={changeType}
          />
        </TableCell>
        <TableCell>
          <Checkbox
            aria-label={`${attribute.name} is mandatory`}
            checked={attribute.mandatory}
            onCheckedChange={(checked) => onPatch({ mandatory: checked === true })}
          />
        </TableCell>
        <TableCell>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`Settings for ${attribute.name}`}
            aria-expanded={open}
            onClick={onToggle}
          >
            <ChevronDown className={cn("size-4 transition-transform", open && "rotate-180")} />
          </Button>
        </TableCell>
        <TableCell>
          <Button variant="ghost" size="icon-sm" aria-label={`Delete ${attribute.name}`} onClick={onRemove}>
            <Trash2 className="size-4" />
          </Button>
        </TableCell>
      </TableRow>

      {open && (
        <TableRow className="bg-muted/30 hover:bg-muted/30">
          <TableCell colSpan={6}>
            <div className="grid gap-3 py-1 sm:grid-cols-2">
              {defaultKind(attribute.dataType) !== "none" && (
                <div className="grid gap-1.5">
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
                    className="h-7 w-28"
                    value={attribute.length}
                    onChange={(e) => onPatch({ length: Math.max(1, Number(e.target.value) || 1) })}
                  />
                </div>
              )}
              {isInteger && (
                <label className="flex items-center gap-2 self-end text-sm">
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
                  <div className="grid gap-1.5">
                    <Label className="text-xs">Relationship</Label>
                    <p className="flex items-center gap-1.5 text-sm">
                      <span className="font-medium">{tableName}</span>
                      <ArrowRight className="size-3.5 text-muted-foreground" aria-hidden="true" />
                      <span className={cn("font-medium", !target && "text-destructive")}>
                        {target ? target.name : "No table selected"}
                      </span>
                    </p>
                  </div>
                  <div className="grid gap-1.5">
                    <Label className="text-xs">When the row it points to is deleted</Label>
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
  const updateElement = useProjectsStore((state) => state.updateElement);
  const update = (change: (e: typeof element) => typeof element) =>
    updateElement<typeof element>(project.id, element.id, change);
  const entities = entitiesOf(project.elements);
  const isStatic = element.kind === "entity" && element.isStatic;
  const incoming = element.kind === "entity" ? incomingReferences(entities, element) : [];
  const movable = element.attributes.filter((attribute) => !attribute.system);
  const reorder = useRowReorder((id, to) => update((current) => moveAttribute(current, id, to)));
  const reorderFor = (attribute: Attribute) => {
    const index = movable.findIndex((column) => column.id === attribute.id);
    return {
      row: reorder.rowProps(attribute.id, index),
      handle: reorder.handleProps(attribute.id, index, attribute.name),
    };
  };
  const [modeError, setModeError] = useState<string | null>(null);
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
      <div className="mb-3 flex items-center gap-2">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-base" />
        <span className="text-xs text-muted-foreground">
          {element.kind === "entity" && element.isStatic
            ? "Static Table"
            : ELEMENT_LABELS[element.kind]}
        </span>
        {!isStatic && (
          <div className="ml-auto flex gap-2">
            {element.kind === "entity" && entities.length > 0 && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant="outline" size="sm">
                    <Link2 className="size-4" /> Add reference
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {entities.map((table) => (
                    <DropdownMenuItem
                      key={table.id}
                      onSelect={() => update((current) => addReference(current as EntityElement, table))}
                    >
                      {table.id === element.id ? `${table.name} (itself)` : table.name}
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

      {element.kind === "entity" && !element.isStatic && (
        <section className="mb-4 grid gap-2" aria-label="Table behavior">
          <div className="flex items-center gap-2">
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                aria-label="Soft delete"
                checked={element.deleteMode === "soft"}
                onCheckedChange={(checked) => {
                  const result = setDeleteMode(element, checked === true ? "soft" : "hard");
                  setModeError(result.error);
                  if (!result.error) update(() => result.entity);
                }}
              />
              Soft delete
            </label>
            <InfoTip label="About soft delete">
              <ul className="grid gap-1">
                {DELETE_MODES.map((mode) => (
                  <li key={mode.id}>
                    <span className="font-medium">{mode.id === "soft" ? "On" : "Off"}:</span> {mode.hint}
                  </li>
                ))}
              </ul>
            </InfoTip>
          </div>

          <div className="flex items-center gap-2">
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                aria-label="Record created and updated times"
                checked={element.trackTimes}
                onCheckedChange={(checked) => {
                  const result = setTrackTimes(element, checked === true);
                  setModeError(result.error);
                  if (!result.error) update(() => result.entity);
                }}
              />
              Record created and updated times
            </label>
            <InfoTip label="About timestamps">
              Adds CreatedAt (set when the row is created) and UpdatedAt (set every time it changes). Both are
              filled in automatically and cannot be edited.
            </InfoTip>
          </div>

          {modeError && (
            <p role="alert" className="text-xs text-destructive">
              {modeError}
            </p>
          )}
        </section>
      )}

      {!isStatic && (
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead className="w-8" />
            <TableHead className="min-w-32">Name</TableHead>
            <TableHead className="min-w-[17rem]">Data Type</TableHead>
            <TableHead className="w-24">Mandatory</TableHead>
            <TableHead className="w-10" />
            <TableHead className="w-10" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {element.kind === "entity" && (
            <TableRow className="text-muted-foreground">
              <TableCell />
              <TableCell>Id</TableCell>
              <TableCell>
                {element.name} Identifier <span className="text-xs">(auto number)</span>
              </TableCell>
              <TableCell>
                <Checkbox checked disabled aria-label="Id is mandatory" />
              </TableCell>
              <TableCell />
              <TableCell />
            </TableRow>
          )}
          {element.attributes.map((attribute) =>
            attribute.system ? (
              <TableRow key={attribute.id} className="text-muted-foreground">
                <TableCell />
                <TableCell>
                  <span className="flex items-center gap-1.5">
                    <Lock className="size-3.5 shrink-0" aria-hidden="true" />
                    {attribute.name}
                  </span>
                </TableCell>
                <TableCell>{dataTypeLabel(attribute.dataType, undefined, [])}</TableCell>
                <TableCell>
                  <Checkbox disabled checked={attribute.mandatory} aria-label={`${attribute.name} is mandatory`} />
                </TableCell>
                <TableCell />
                <TableCell>
                  <span title={SYSTEM_REASON[attribute.system]} className="flex justify-center">
                    <Lock className="size-4" aria-label={SYSTEM_REASON[attribute.system]} />
                  </span>
                </TableCell>
              </TableRow>
            ) : (
              <ColumnRows
                key={attribute.id}
                reorder={reorderFor(attribute)}
                tableId={element.id}
                tableName={element.name}
                attribute={attribute}
                entities={entities}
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
        <section className="mt-6" aria-label="Referenced by">
          <h3 className="mb-2 text-sm font-semibold">Referenced by</h3>
          <ul className="grid gap-1 text-sm">
            {incoming.map(({ table, column }) => (
              <li key={column.id} className="flex items-center gap-2">
                <span className="font-medium">
                  {table.name}.{column.name}
                </span>
                <span className="text-xs text-muted-foreground">
                  {DELETE_RULES.find((rule) => rule.id === column.deleteRule)?.label} on delete
                  {column.mandatory ? "" : ", optional"}
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
