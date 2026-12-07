import { SearchableSelect } from "@/components/searchable-select";

export function PickOne({
  label,
  value,
  options,
  placeholder,
  onChange,
}: {
  label: string;
  value: string;
  options: readonly { id: string; name: string }[];
  placeholder: string;
  onChange: (id: string) => void;
}) {
  return (
    <SearchableSelect
      label={label}
      value={value || undefined}
      placeholder={placeholder}
      options={options.map((option) => ({ value: option.id, label: option.name }))}
      onChange={onChange}
    />
  );
}
