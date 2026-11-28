export function createId(): string {
  return crypto.randomUUID();
}

export function uniqueName(base: string, existing: readonly string[]): string {
  const taken = new Set(existing.map((name) => name.toLowerCase()));
  let index = 1;
  while (taken.has(`${base}${index}`.toLowerCase())) index += 1;
  return `${base}${index}`;
}
