import { Fragment, type ReactNode } from "react";
import { cn } from "@/lib/utils";

/** Only allows http(s) links; anything else stays plain text. */
function safeHref(raw: string): string | null {
  try {
    const parsed = new URL(raw.trim());
    return parsed.protocol === "http:" || parsed.protocol === "https:" ? parsed.toString() : null;
  } catch {
    return null;
  }
}

const INLINE_TOKEN = /(\[[^\]]+\]\([^)]+\)|\*\*[^*]+\*\*|~~[^~]+~~|`[^`]+`|\*[^*\n]+\*|#(?:[0-9a-fA-F]{6}|[0-9a-fA-F]{3})\b)/g;

function renderHexSwatch(hex: string) {
  return (
    <span
      aria-hidden="true"
      className="mr-1 inline-block size-2.5 shrink-0 rounded-[2px] border border-black/20 align-middle"
      style={{ backgroundColor: hex }}
    />
  );
}

function renderInline(text: string): ReactNode[] {
  const parts = text.split(INLINE_TOKEN);
  return parts.map((part, idx) => {
    if (!part) return null;
    if (/^#(?:[0-9a-fA-F]{6}|[0-9a-fA-F]{3})$/.test(part)) {
      return (
        <span key={idx} className="inline-flex items-center font-mono text-[0.88em]">
          {renderHexSwatch(part)}
          {part}
        </span>
      );
    }
    if (part.startsWith("**") && part.endsWith("**") && part.length > 4) {
      return <strong key={idx}>{part.slice(2, -2)}</strong>;
    }
    if (part.startsWith("~~") && part.endsWith("~~") && part.length > 4) {
      return (
        <del key={idx} className="text-muted-foreground line-through">
          {part.slice(2, -2)}
        </del>
      );
    }
    if (part.startsWith("`") && part.endsWith("`") && part.length > 2) {
      const inner = part.slice(1, -1);
      const isHex = /^#(?:[0-9a-fA-F]{6}|[0-9a-fA-F]{3})$/.test(inner.trim());
      return (
        <code key={idx} className="inline rounded bg-muted px-1 py-0.5 font-mono text-[0.85em] break-words [overflow-wrap:anywhere]">
          {isHex && renderHexSwatch(inner.trim())}
          {inner}
        </code>
      );
    }
    if (part.startsWith("*") && part.endsWith("*") && part.length > 2) {
      return <em key={idx}>{part.slice(1, -1)}</em>;
    }
    if (part.startsWith("[")) {
      const m = part.match(/^\[([^\]]+)\]\(([^)]+)\)$/);
      if (m) {
        const href = safeHref(m[2]!);
        if (href) {
          return (
            <a
              key={idx}
              href={href}
              target="_blank"
              rel="noopener noreferrer"
              className="underline underline-offset-2 hover:opacity-80"
            >
              {m[1]}
            </a>
          );
        }
        return <Fragment key={idx}>{m[1]}</Fragment>;
      }
    }
    return <Fragment key={idx}>{part}</Fragment>;
  });
}

type CellAlign = "left" | "center" | "right";

function splitTableRow(line: string): string[] {
  const trimmed = line.trim().replace(/^\|/, "").replace(/\|$/, "");
  const cells: string[] = [];
  let current = "";
  for (let i = 0; i < trimmed.length; i += 1) {
    const ch = trimmed[i]!;
    if (ch === "\\" && trimmed[i + 1] === "|") {
      current += "|";
      i += 1;
      continue;
    }
    if (ch === "|") {
      cells.push(current.trim());
      current = "";
      continue;
    }
    current += ch;
  }
  cells.push(current.trim());
  return cells;
}

function parseTableSeparator(line: string): CellAlign[] | null {
  if (!line.includes("|") && !line.trim().startsWith("-")) return null;
  const cells = splitTableRow(line);
  if (cells.length === 0) return null;
  const aligns: CellAlign[] = [];
  for (const cell of cells) {
    if (!/^:?-{2,}:?$/.test(cell)) return null;
    if (cell.startsWith(":") && cell.endsWith(":")) aligns.push("center");
    else if (cell.endsWith(":")) aligns.push("right");
    else aligns.push("left");
  }
  return aligns;
}

function alignClass(align: CellAlign | undefined): string {
  if (align === "center") return "text-center";
  if (align === "right") return "text-right tabular-nums";
  return "text-left";
}

function renderLines(block: string, baseKey: number): ReactNode {
  const lines = block.split("\n");
  const nodes: ReactNode[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i]!;
    const trimmed = line.trim();

    if (!trimmed) {
      i += 1;
      continue;
    }

    if (/^---+$/.test(trimmed)) {
      nodes.push(<hr key={`${baseKey}-${i}`} className="my-2 border-border" />);
      i += 1;
      continue;
    }

    const heading = trimmed.match(/^(#{1,6})\s+(.+)$/);
    if (heading) {
      const level = heading[1]!.length;
      const cls =
        level === 1
          ? "mt-2.5 mb-1 text-base font-semibold"
          : level === 2
            ? "mt-2 mb-1 text-sm font-semibold"
            : level === 3
              ? "mt-1.5 mb-0.5 text-sm font-medium"
              : "mt-1.5 mb-0.5 text-xs font-semibold uppercase tracking-wide text-muted-foreground";
      nodes.push(
        <p key={`${baseKey}-${i}`} className={cls}>
          {renderInline(heading[2]!)}
        </p>,
      );
      i += 1;
      continue;
    }

    // GFM Table: header row + separator row + 0..N body rows
    if (trimmed.includes("|") && i + 1 < lines.length) {
      const aligns = parseTableSeparator(lines[i + 1]!);
      if (aligns) {
        const headers = splitTableRow(trimmed);
        const rows: string[][] = [];
        i += 2;
        while (i < lines.length && lines[i]!.trim().includes("|") && lines[i]!.trim() !== "") {
          rows.push(splitTableRow(lines[i]!));
          i += 1;
        }
        nodes.push(
          <div key={`${baseKey}-${i}-tbl`} className="my-2.5 w-full max-w-full overflow-x-auto rounded-lg border border-border/80 bg-background shadow-2xs">
            <table className="w-full border-collapse text-xs leading-relaxed">
              <thead>
                <tr className="border-b border-border bg-muted/70 text-[11px] font-semibold tracking-wide text-muted-foreground">
                  {headers.map((h, hIdx) => (
                    <th
                      key={hIdx}
                      className={cn("px-3 py-2 font-semibold whitespace-nowrap text-foreground/90", alignClass(aligns[hIdx]))}
                    >
                      {renderInline(h)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-border/60">
                {rows.map((row, rIdx) => (
                  <tr key={rIdx} className="transition-colors even:bg-muted/25 hover:bg-muted/45">
                    {headers.map((_, cIdx) => (
                      <td key={cIdx} className={cn("px-3 py-2 align-top text-foreground/90 [overflow-wrap:anywhere]", alignClass(aligns[cIdx]))}>
                        {renderInline(row[cIdx] ?? "")}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>,
        );
        continue;
      }
    }

    if (trimmed.startsWith("> ")) {
      const quotes: string[] = [];
      while (i < lines.length && lines[i]!.trim().startsWith("> ")) {
        quotes.push(lines[i]!.trim().slice(2));
        i += 1;
      }
      nodes.push(
        <blockquote key={`${baseKey}-${i}`} className="my-1.5 border-l-2 border-border pl-2.5 text-muted-foreground">
          {renderInline(quotes.join("\n"))}
        </blockquote>,
      );
      continue;
    }

    if (/^[-*]\s+\[( |x|X)\]\s+/.test(trimmed)) {
      const tasks: { checked: boolean; text: string }[] = [];
      while (i < lines.length && /^[-*]\s+\[( |x|X)\]\s+/.test(lines[i]!.trim())) {
        const m = lines[i]!.trim().match(/^[-*]\s+\[( |x|X)\]\s+(.*)$/);
        if (m) {
          tasks.push({ checked: m[1]!.toLowerCase() === "x", text: m[2]! });
        }
        i += 1;
      }
      nodes.push(
        <ul key={`${baseKey}-${i}`} className="my-1 space-y-1 pl-1">
          {tasks.map((task, idx) => (
            <li key={idx} className="flex items-start gap-2">
              <span
                aria-hidden="true"
                className={cn(
                  "mt-0.5 inline-flex size-3.5 shrink-0 items-center justify-center rounded border text-[10px]",
                  task.checked
                    ? "border-primary bg-primary text-primary-foreground"
                    : "border-muted-foreground/50 bg-background",
                )}
              >
                {task.checked ? "✓" : ""}
              </span>
              <span className={task.checked ? "text-muted-foreground line-through" : undefined}>
                {renderInline(task.text)}
              </span>
            </li>
          ))}
        </ul>,
      );
      continue;
    }

    if (/^[-*]\s+/.test(trimmed)) {
      const items: string[] = [];
      while (i < lines.length && /^[-*]\s+/.test(lines[i]!.trim())) {
        items.push(lines[i]!.trim().replace(/^[-*]\s+/, ""));
        i += 1;
      }
      nodes.push(
        <ul key={`${baseKey}-${i}`} className="my-1 list-disc space-y-0.5 pl-4">
          {items.map((item, idx) => (
            <li key={idx}>{renderInline(item)}</li>
          ))}
        </ul>,
      );
      continue;
    }

    if (/^\d+\.\s+/.test(trimmed)) {
      const items: string[] = [];
      while (i < lines.length && /^\d+\.\s+/.test(lines[i]!.trim())) {
        items.push(lines[i]!.trim().replace(/^\d+\.\s+/, ""));
        i += 1;
      }
      nodes.push(
        <ol key={`${baseKey}-${i}`} className="my-1 list-decimal space-y-0.5 pl-4">
          {items.map((item, idx) => (
            <li key={idx}>{renderInline(item)}</li>
          ))}
        </ol>,
      );
      continue;
    }

    const para: string[] = [];
    while (
      i < lines.length &&
      lines[i]!.trim() !== "" &&
      !/^(#{1,6}\s+|>\s|[-*]\s+|\d+\.\s+|---+$)/.test(lines[i]!.trim()) &&
      !(lines[i]!.trim().includes("|") && i + 1 < lines.length && parseTableSeparator(lines[i + 1]!) !== null)
    ) {
      para.push(lines[i]!);
      i += 1;
    }
    nodes.push(
      <p key={`${baseKey}-${i}`} className="my-1 whitespace-pre-wrap">
        {renderInline(para.join("\n"))}
      </p>,
    );
  }

  return nodes;
}

/** XSS-safe pure React Markdown renderer (no dangerouslySetInnerHTML). */
export function MarkdownText({ text, className }: { text: string; className?: string }) {
  const segments = text.split(/(```[\s\S]*?```)/g);
  return (
    <div className={cn("min-w-0 max-w-full text-sm leading-relaxed break-words [overflow-wrap:anywhere] [&>*:first-child]:mt-0 [&>*:last-child]:mb-0", className)}>
      {segments.map((seg, idx) => {
        if (!seg) return null;
        if (seg.startsWith("```") && seg.endsWith("```") && seg.length >= 6) {
          const langMatch = seg.slice(3, -3).match(/^([a-z0-9_-]+)\n([\s\S]*)$/i);
          const lang = langMatch?.[1]?.trim();
          const inner = langMatch ? langMatch[2]! : seg.slice(3, -3).replace(/^\n/, "");
          return (
            <div key={idx} className="my-2 max-w-full overflow-hidden rounded-lg border border-border bg-muted/60">
              {lang && (
                <div className="border-b border-border bg-muted px-2.5 py-1 font-mono text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
                  {lang}
                </div>
              )}
              <pre className="overflow-x-auto p-2.5 font-mono text-xs leading-normal">
                <code>{inner}</code>
              </pre>
            </div>
          );
        }
        return <Fragment key={idx}>{renderLines(seg, idx)}</Fragment>;
      })}
    </div>
  );
}
