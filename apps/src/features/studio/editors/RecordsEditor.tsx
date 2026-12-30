import { GripVertical, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { moveRecord, patchRecordName, patchRecordValue, removeRecord } from "@/domain/attributes";
import type { EntityElement } from "@/domain/model";
import { useProjectsStore } from "@/shared/state/projects-store";
import { DefaultValueInput } from "./DefaultValueInput";
import { useRowReorder } from "./use-row-reorder";

/** Everything about a static table lives here: its records, edited right in the editor. */
export function RecordsEditor({ projectId, entity }: { projectId: string; entity: EntityElement }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const change = (fn: (current: EntityElement) => EntityElement) =>
    updateElement<EntityElement>(projectId, entity.id, fn);
  const reorder = useRowReorder((id, to) => change((current) => moveRecord(current, id, to)));

  return (
    <section aria-label="Records">
      {entity.records.length === 0 ? (
        <p className="text-sm text-muted-foreground">No records yet.</p>
      ) : (
        <Table data-stack>
          <TableHeader>
            <TableRow>
              <TableHead className="min-w-32">Name</TableHead>
              {entity.attributes.map((column) => (
                <TableHead key={column.id}>{column.name}</TableHead>
              ))}
              <TableHead className="w-10" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {entity.records.map((record, index) => (
              <TableRow key={record.id} {...reorder.rowProps(record.id, index)}>
                <TableCell data-label="Name">
                  <Input
                    aria-label="Record name"
                    className="h-7"
                    value={record.name}
                    onChange={(event) => change((current) => patchRecordName(current, record.id, event.target.value))}
                  />
                </TableCell>
                {entity.attributes.map((column) => (
                  <TableCell key={column.id} data-label={column.name}>
                    <DefaultValueInput
                      dataType={column.dataType}
                      value={record.values[column.id] ?? ""}
                      length={column.length}
                      emptyLabel="Not set"
                      label={`${column.name} of ${record.name}`}
                      onChange={(value) =>
                        change((current) => patchRecordValue(current, record.id, column.id, value))
                      }
                    />
                  </TableCell>
                ))}
                <TableCell>
                  <div className="flex items-center justify-end gap-1">
                    <button {...reorder.handleProps(record.id, index, record.name)}>
                      <GripVertical className="size-4" />
                    </button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`Delete ${record.name}`}
                      onClick={() => change((current) => removeRecord(current, record.id))}
                    >
                      <Trash2 className="size-4" />
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </section>
  );
}
