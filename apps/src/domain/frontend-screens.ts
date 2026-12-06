/** The Google Fonts stylesheets a prototype loads, so the classes that name its fonts draw the same way in a project built from it. */
export function fontStylesheetsOf(html: string): string[] {
  const found = new Set<string>();
  for (const m of html.matchAll(/<link\b[^>]*?href\s*=\s*["'](https:\/\/fonts\.googleapis\.com\/css2?\?[^"']+)["']/gi)) found.add(m[1]!.replace(/&amp;/g, "&"));
  return [...found].slice(0, 4);
}

/** Extracts, deduplicates, and joins `<style>...</style>` CSS blocks from a UI/UX prototype HTML document. */
export function prototypeStylesOf(html: string): string {
  const seen = new Set<string>();
  const blocks: string[] = [];
  for (const m of html.matchAll(/<style\b[^>]*>([\s\S]*?)<\/style>/gi)) {
    const cleaned = (m[1] ?? "").replace(/@import\b[^;]+;?/gi, "").trim();
    if (!cleaned || seen.has(cleaned)) continue;
    seen.add(cleaned);
    blocks.push(cleaned);
  }
  return blocks.join("\n");
}
