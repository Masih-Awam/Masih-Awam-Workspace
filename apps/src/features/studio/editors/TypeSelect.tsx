import { SearchableSelect } from "@/components/searchable-select";
import { DATA_TYPES } from "@/domain/data-types";
import type { StructureLayer, TypeRef } from "@/domain/model";
import { typeLabel } from "@/domain/types";
import { cn } from "@/lib/utils";

type Named = { id: string; name: string };
type AnyType = TypeRef & { item?: TypeRef };
type Kind = TypeRef["dataType"];

const BASIC = DATA_TYPES.filter((type) => type.id !== "identifier");

/** What a kind that points at something needs next: the table, or the structure. */
const TARGET: Partial<Record<Kind, { prompt: string; use: "entities" | "structures" | "environments" }>> = {
  identifier: { prompt: "Pick a table", use: "entities" },
  record: { prompt: "Pick a table", use: "entities" },
  structure: { prompt: "Pick a structure", use: "structures" },
  environment: { prompt: "Pick an environment variable", use: "environments" },
};

/** Which types a place accepts. "structured" is for inputs, outputs and variables: structures only, so every shape is defined once. */
export type TypeMode = "basic" | "structured" | "field";

/** The first choice is the kind of type. The ones that need more (a table, a structure, the items of a list) ask for it next. */
function kindOptions(mode: TypeMode, records: boolean, isItem: boolean, environments: boolean) {
  if (mode === "structured") {
    return [{ value: "structure" as Kind, label: "Structure" }, ...(isItem ? [] : [{ value: "list" as Kind, label: "List" }])];
  }
  const base = [...BASIC.map((type) => ({ value: type.id as Kind, label: type.label })), { value: "identifier" as Kind, label: "Identifier" }];
  if (mode === "basic") return base;
  return [
    ...base,
    { value: "structure" as Kind, label: "Structure" },
    // Table rows come in only through a structure field, never through a parameter or a local variable.
    ...(mode === "field" && records ? [{ value: "record" as Kind, label: "Record" }] : []),
    // A field can also take its value from the Environment tab, where the project keeps its settings.
    ...(mode === "field" && environments && !isItem ? [{ value: "environment" as Kind, label: "Environment" }] : []),
    ...(isItem ? [] : [{ value: "list" as Kind, label: "List" }]),
  ];
}

/**
 * One data type picked in steps, like OutSystems: first the kind (Text, Identifier, Structure, Record, List),
 * then what it points at, so there is no long list mixing every table and structure. A List then asks for the
 * type of its items, and that asks for its own table or structure.
 */
export function TypeSelect({
  label,
  value,
  layer,
  mode = "field",
  structures,
  entities,
  environments,
  blocked,
  blockedStructures,
  className,
  onChange,
}: {
  label: string;
  value: AnyType;
  layer: StructureLayer;
  mode?: TypeMode;
  structures: readonly Named[];
  entities: readonly Named[];
  /** The project's Environment variables. Left out where there are none, such as a frontend project. */
  environments?: readonly Named[];
  /** Kinds that cannot be picked here, each with the reason, shown on hover. */
  blocked?: Partial<Record<Kind, string>>;
  /** Structures that cannot be picked, by id, each with the reason. */
  blockedStructures?: Record<string, string>;
  className?: string;
  onChange: (type: AnyType) => void;
}) {
  const records = layer === "repository";
  // A type saved from before a rule existed still shows its kind, so the problem is visible instead of blank.
  const withCurrent = (options: { value: Kind; label: string }[], kind: Kind) =>
    options.some((option) => option.value === kind) ? options : [...options, { value: kind, label: typeLabel({ dataType: kind }, [], []) }];

  const level = (type: TypeRef, withList: boolean, set: (next: TypeRef) => void, name: string) => {
    const target = TARGET[type.dataType];
    const targets = target ? (target.use === "entities" ? entities : target.use === "structures" ? structures : (environments ?? [])) : [];
    const current = target?.use === "structures" ? type.refStructureId : target?.use === "environments" ? type.refEnvironmentId : type.refEntityId;
    return (
      <>
        <SearchableSelect
          label={`${name} data type`}
          value={type.dataType}
          options={withCurrent(kindOptions(mode, records, !withList, environments !== undefined), type.dataType).map((option) => ({ ...option, ...(blocked?.[option.value] ? { disabled: true, note: blocked[option.value] } : {}) }))}
          className="min-w-0 flex-1 basis-36"
          onChange={(kind) => {
            const next = kind as Kind;
            const keepsTable = (next === "identifier" || next === "record") && (type.dataType === "identifier" || type.dataType === "record");
            set({ dataType: next, ...(keepsTable ? { refEntityId: type.refEntityId } : {}) });
          }}
        />
        {target && (
          <SearchableSelect
            label={`${name} ${target.use === "entities" ? "table" : target.use === "structures" ? "structure" : "environment"}`}
            value={current}
            placeholder={target.prompt}
            options={targets.map((entry) => ({
              value: entry.id,
              label: entry.name,
              ...(target.use === "structures" && blockedStructures?.[entry.id] ? { disabled: true, note: blockedStructures[entry.id] } : {}),
            }))}
            className="min-w-0 flex-1 basis-36"
            onChange={(id) =>
              set(
                target.use === "entities"
                  ? { dataType: type.dataType, refEntityId: id }
                  : target.use === "structures"
                    ? { dataType: type.dataType, refStructureId: id }
                    : { dataType: type.dataType, refEnvironmentId: id },
              )
            }
          />
        )}
      </>
    );
  };

  return (
    <div className={cn("flex min-w-0 flex-wrap items-center gap-1.5", className)}>
      {level(
        value,
        true,
        (next) => onChange(next.dataType === "list" ? { dataType: "list", item: { dataType: "text" } } : next),
        label,
      )}
      {value.dataType === "list" && level(value.item ?? { dataType: "text" }, false, (next) => onChange({ dataType: "list", item: next }), `${label} item`)}
    </div>
  );
}
