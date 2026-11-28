import type { DataTypeId } from "@/domain/data-types";
import { TypeSelect } from "./TypeSelect";

interface Props {
  label: string;
  dataType: DataTypeId;
  refEntityId?: string;
  entities: readonly { id: string; name: string }[];
  onChange: (patch: { dataType?: DataTypeId; refEntityId?: string }) => void;
}

/** The basic types plus Identifier, for a variable or a table column. Identifier then asks which table. */
export function DataTypeSelect({ label, dataType, refEntityId, entities, onChange }: Props) {
  return (
    <TypeSelect
      label={label}
      value={{ dataType, refEntityId }}
      layer="logic"
      mode="basic"
      structures={[]}
      entities={entities}
      className="w-full sm:w-72"
      onChange={(type) => onChange({ dataType: type.dataType, refEntityId: type.refEntityId })}
    />
  );
}
