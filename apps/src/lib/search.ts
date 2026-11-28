export interface SearchOption {
  value: string;
  label: string;
  /** A heading the option sits under, such as "Structures". */
  group?: string;
  /** Shown but cannot be picked. `note` says why, on hover. */
  disabled?: boolean;
  note?: string;
}

/**
 * The options that match what was typed, ignoring case and extra spaces. Every word typed must appear in the
 * label or the group name, so "inv ident" finds "Invoice Identifier". An empty query keeps everything.
 */
export function filterOptions<T extends SearchOption>(options: readonly T[], query: string): T[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (words.length === 0) return [...options];
  return options.filter((option) => {
    const haystack = `${option.label} ${option.group ?? ""}`.toLowerCase();
    return words.every((word) => haystack.includes(word));
  });
}
