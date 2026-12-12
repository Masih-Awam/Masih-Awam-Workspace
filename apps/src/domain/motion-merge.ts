/**
 * A project has one motion script and one stylesheet for the whole app. A screen built after another brings its own, and
 * the later one must not wipe the earlier: the motion of a built screen stays. Each script is kept as a part of its own, so
 * its names and its early `return` guards do not meet another part's, and a part that is already there is not added twice.
 */
const PART_START = "/*mawam:part*/(() => {\n";
const PART_END = "\n})();/*mawam:end*/";
const PART = /\/\*mawam:part\*\/\(\(\) => \{\n([\s\S]*?)\n\}\)\(\);\/\*mawam:end\*\//g;

/** The parts a script is made of: the parts of an earlier merge, or the whole text as one part. */
export function scriptParts(script: string | undefined): string[] {
  const text = (script ?? "").trim();
  if (!text) return [];
  const parts = [...text.matchAll(PART)].map((m) => m[1]!.trim());
  return parts.length > 0 ? parts : [text];
}

/** The script of the project after a model's `script` is added to what the project has. */
export function mergeMotionScript(existing: string | undefined, next: string | undefined): string | undefined {
  const added = (next ?? "").trim();
  if (!added) return existing?.trim() || undefined;
  const parts = scriptParts(existing);
  if (parts.length === 0) return added;
  // The model wrote the whole thing again (the old script inside the new): the new one stands.
  if (parts.every((p) => added.includes(p))) return added;
  // Nothing new: the model's script is one of the parts, or all of it.
  if (parts.some((p) => p === added) || scriptParts(added).every((p) => parts.includes(p))) return existing?.trim();
  return [...parts, added].map((p) => `${PART_START}${p}${PART_END}`).join("\n");
}

/** The stylesheet after a model's `css` is added to what the project has. */
export function mergeCss(existing: string | undefined, next: string | undefined): string | undefined {
  const added = (next ?? "").trim();
  const had = (existing ?? "").trim();
  if (!added) return had || undefined;
  if (!had || added.includes(had)) return added;
  if (had.includes(added)) return had;
  return `${had}\n${added}`;
}
