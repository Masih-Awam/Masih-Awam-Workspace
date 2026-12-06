/** The Google Fonts stylesheets a prototype loads, so the classes that name its fonts draw the same way in a project built from it. */
export function fontStylesheetsOf(html: string): string[] {
  const found = new Set<string>();
  for (const m of html.matchAll(/<link\b[^>]*?href\s*=\s*["'](https:\/\/fonts\.googleapis\.com\/css2?\?[^"']+)["']/gi)) found.add(m[1]!.replace(/&amp;/g, "&"));
  return [...found].slice(0, 4);
}
