import { Link2 } from "lucide-react";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { DATA_TYPES, type DataTypeId } from "@/domain/data-types";

interface Props {
  label: string;
  dataType: DataTypeId;
  refEntityId?: string;
  entities: readonly { id: string; name: string }[];
  onChange: (patch: { dataType?: DataTypeId; refEntityId?: string }) => void;
}

const REFERENCE = "ref:";

/** Basic types and references to tables in one list, so a relation is a single choice. */
export function DataTypeSelect({ label, dataType, refEntityId, entities, onChange }: Props) {
  const value = dataType === "identifier" ? `${REFERENCE}${refEntityId ?? ""}` : dataType;
  const missing = dataType === "identifier" && !!refEntityId && !entities.some((e) => e.id === refEntityId);

  return (
    <Select
      value={value}
      onValueChange={(next) =>
        next.startsWith(REFERENCE)
          ? onChange({ dataType: "identifier", refEntityId: next.slice(REFERENCE.length) })
          : onChange({ dataType: next as DataTypeId })
      }
    >
      <SelectTrigger size="sm" className="w-56" aria-label={`${label} data type`}>
        <SelectValue placeholder="Pick a type" />
      </SelectTrigger>
      <SelectContent>
        <SelectGroup>
          <SelectLabel>Types</SelectLabel>
          {DATA_TYPES.filter((type) => type.id !== "identifier").map((type) => (
            <SelectItem key={type.id} value={type.id}>
              {type.label}
            </SelectItem>
          ))}
        </SelectGroup>
        {(entities.length > 0 || missing) && (
          <>
            <SelectSeparator />
            <SelectGroup>
              <SelectLabel>References</SelectLabel>
              {entities.map((entity) => (
                <SelectItem key={entity.id} value={`${REFERENCE}${entity.id}`}>
                  <span className="flex items-center gap-1.5">
                    <Link2 className="size-3.5 text-muted-foreground" aria-hidden="true" />
                    {entity.name || "(unnamed)"}
                  </span>
                </SelectItem>
              ))}
              {missing && (
                <SelectItem value={value} disabled>
                  Missing table
                </SelectItem>
              )}
            </SelectGroup>
          </>
        )}
      </SelectContent>
    </Select>
  );
}
