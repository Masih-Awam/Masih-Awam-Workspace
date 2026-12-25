import type { ReactNode } from "react";
import { AlertCircle, AlertTriangle, Code2, Columns2, Eye, Flame, Info, Lightbulb } from "lucide-react";
import { Button } from "@/components/ui/button";
import { IdeMermaidView } from "./IdeMermaidView";
import { isMermaidDocPath } from "@/domain/ide";

export type DocViewMode = "code" | "split" | "preview";

export function IdeDocViewToggle({ value, onChange }: { value: DocViewMode; onChange: (next: DocViewMode) => void }) {
  return (
    <div className="mr-1 flex items-center rounded border border-border p-0.5">
      <Button type="button" size="xs" variant={value === "code" ? "secondary" : "ghost"} onClick={() => onChange("code")}>
        <Code2 className="size-3" /> Code
      </Button>
      <Button type="button" size="xs" variant={value === "split" ? "secondary" : "ghost"} onClick={() => onChange("split")}>
        <Columns2 className="size-3" /> Split
      </Button>
      <Button type="button" size="xs" variant={value === "preview" ? "secondary" : "ghost"} onClick={() => onChange("preview")}>
        <Eye className="size-3" /> Pretty
      </Button>
    </div>
  );
}

function safeHref(raw: string): string | null {
  const t = raw.trim();
  if (t.startsWith("#")) return t;
  try {
    const u = new URL(t, "https://example.invalid");
    if (u.protocol === "http:" || u.protocol === "https:" || u.protocol === "mailto:") {
      return t;
    }
  } catch {
    return null;
  }
  return null;
}

function renderInline(text: string, keyPrefix: string): ReactNode[] {
  const tokens = text.split(/(`[^`]+`|\[[^\]]+\]\([^)]+\)|\*\*[^*]+\*\*|~~[^~]+~~|\*[^*]+\*)/g);
  return tokens.map((tok, i) => {
    const k = `${keyPrefix}-${i}`;
    if (tok.startsWith("`") && tok.endsWith("`") && tok.length >= 2) {
      return (
        <code key={k} className="rounded bg-muted px-1.5 py-0.5 font-mono text-[0.85em] text-foreground">
          {tok.slice(1, -1)}
        </code>
      );
    }
    if (tok.startsWith("**") && tok.endsWith("**") && tok.length >= 4) {
      return <strong key={k} className="font-semibold text-foreground">{tok.slice(2, -2)}</strong>;
    }
    if (tok.startsWith("~~") && tok.endsWith("~~") && tok.length >= 4) {
      return <del key={k} className="text-muted-foreground">{tok.slice(2, -2)}</del>;
    }
    if (tok.startsWith("*") && tok.endsWith("*") && tok.length >= 2) {
      return <em key={k}>{tok.slice(1, -1)}</em>;
    }
    const linkMatch = tok.match(/^\[([^\]]+)\]\(([^)]+)\)$/);
    if (linkMatch) {
      const href = safeHref(linkMatch[2]);
      if (!href) return <span key={k}>{linkMatch[1]}</span>;
      return (
        <a key={k} href={href} target="_blank" rel="noopener noreferrer" className="text-primary underline underline-offset-2 hover:opacity-80">
          {linkMatch[1]}
        </a>
      );
    }
    return <span key={k}>{tok}</span>;
  });
}

const ALERT_STYLES = {
  NOTE: { icon: Info, border: "border-blue-500/40 bg-blue-500/10 text-blue-600 dark:text-blue-400", label: "Note" },
  TIP: { icon: Lightbulb, border: "border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400", label: "Tip" },
  IMPORTANT: { icon: AlertCircle, border: "border-purple-500/40 bg-purple-500/10 text-purple-600 dark:text-purple-400", label: "Important" },
  WARNING: { icon: AlertTriangle, border: "border-amber-500/40 bg-amber-500/10 text-amber-600 dark:text-amber-400", label: "Warning" },
  CAUTION: { icon: Flame, border: "border-destructive/40 bg-destructive/10 text-destructive", label: "Caution" },
} as const;

export function IdeMarkdownPreview({ path, content }: { path: string; content: string }) {
  if (isMermaidDocPath(path)) {
    return (
      <div className="h-full overflow-y-auto bg-background p-6">
        <div className="mx-auto max-w-4xl">
          <IdeMermaidView code={content} />
        </div>
      </div>
    );
  }

  const lines = content.replace(/\r\n/g, "\n").split("\n");
  const blocks: ReactNode[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];
    const trimmed = line.trim();

    if (trimmed === "") {
      i++;
      continue;
    }

    // Fenced code block (``` or ~~~)
    const fenceMatch = trimmed.match(/^(```+|~~~+)\s*([A-Za-z0-9_-]*)/);
    if (fenceMatch) {
      const fence = fenceMatch[1];
      const lang = fenceMatch[2].toLowerCase();
      const codeLines: string[] = [];
      i++;
      while (i < lines.length && !lines[i].trim().startsWith(fence)) {
        codeLines.push(lines[i]);
        i++;
      }
      i++;
      const code = codeLines.join("\n");
      if (lang === "mermaid") {
        blocks.push(<IdeMermaidView key={`b-${i}`} code={code} />);
      } else {
        blocks.push(
          <div key={`b-${i}`} className="my-3 overflow-hidden rounded-lg border border-border bg-muted/40">
            {lang && <div className="border-b border-border px-3 py-1 font-mono text-[11px] text-muted-foreground">{lang}</div>}
            <pre className="overflow-x-auto p-3 font-mono text-xs leading-relaxed text-foreground">{code}</pre>
          </div>,
        );
      }
      continue;
    }

    // Heading (# .. ######)
    const hMatch = line.match(/^(#{1,6})\s+(.*)$/);
    if (hMatch) {
      const level = hMatch[1].length;
      const text = hMatch[2].replace(/\s+#+\s*$/, "");
      const cls =
        level === 1
          ? "mt-6 mb-3 border-b border-border pb-2 text-2xl font-bold tracking-tight"
          : level === 2
            ? "mt-5 mb-2.5 border-b border-border pb-1.5 text-xl font-semibold tracking-tight"
            : level === 3
              ? "mt-4 mb-2 text-lg font-semibold"
              : "mt-3 mb-1.5 text-sm font-semibold";
      const Tag = `h${level}` as "h1" | "h2" | "h3" | "h4" | "h5" | "h6";
      blocks.push(<Tag key={`b-${i}`} className={cls}>{renderInline(text, `h-${i}`)}</Tag>);
      i++;
      continue;
    }

    // Horizontal rule
    if (/^(?:-{3,}|\*{3,}|_{3,})$/.test(trimmed)) {
      blocks.push(<hr key={`b-${i}`} className="my-4 border-border" />);
      i++;
      continue;
    }

    // Blockquote / GitHub Alert
    if (trimmed.startsWith(">")) {
      const qLines: string[] = [];
      while (i < lines.length && lines[i].trim().startsWith(">")) {
        qLines.push(lines[i].trim().replace(/^>\s?/, ""));
        i++;
      }
      const alertMatch = qLines[0]?.match(/^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*(.*)$/i);
      if (alertMatch) {
        const kind = alertMatch[1].toUpperCase() as keyof typeof ALERT_STYLES;
        const st = ALERT_STYLES[kind];
        const Icon = st.icon;
        const rest = [alertMatch[2], ...qLines.slice(1)].filter(Boolean);
        blocks.push(
          <div key={`b-${i}`} className={`my-3 rounded-lg border px-3.5 py-2.5 text-sm ${st.border}`}>
            <div className="mb-1 flex items-center gap-1.5 font-semibold">
              <Icon className="size-4" /> {st.label}
            </div>
            <div className="space-y-1 text-foreground">{rest.map((r, idx) => <p key={idx}>{renderInline(r, `qa-${i}-${idx}`)}</p>)}</div>
          </div>,
        );
      } else {
        blocks.push(
          <blockquote key={`b-${i}`} className="my-3 border-l-4 border-border pl-4 text-sm text-muted-foreground">
            {qLines.map((q, idx) => <p key={idx}>{renderInline(q, `q-${i}-${idx}`)}</p>)}
          </blockquote>,
        );
      }
      continue;
    }

    // GFM Table
    if (line.includes("|") && i + 1 < lines.length && /^\s*\|?[\s:-]+\|[\s|:-]*$/.test(lines[i + 1])) {
      const splitRow = (r: string) => r.trim().replace(/^\|/, "").replace(/\|$/, "").split("|").map((c) => c.trim());
      const headers = splitRow(line);
      i += 2;
      const rows: string[][] = [];
      while (i < lines.length && lines[i].includes("|") && lines[i].trim() !== "") {
        rows.push(splitRow(lines[i]));
        i++;
      }
      blocks.push(
        <div key={`b-${i}`} className="my-3 overflow-x-auto rounded-lg border border-border">
          <table className="w-full border-collapse text-left text-xs">
            <thead className="bg-muted/60">
              <tr>{headers.map((h, idx) => <th key={idx} className="border-b border-border px-3 py-2 font-semibold">{renderInline(h, `th-${i}-${idx}`)}</th>)}</tr>
            </thead>
            <tbody>
              {rows.map((row, rIdx) => (
                <tr key={rIdx} className="border-b border-border/60 last:border-0">
                  {headers.map((_, cIdx) => <td key={cIdx} className="px-3 py-2">{renderInline(row[cIdx] ?? "", `td-${i}-${rIdx}-${cIdx}`)}</td>)}
                </tr>
              ))}
            </tbody>
          </table>
        </div>,
      );
      continue;
    }

    // Unordered / Task list
    if (/^\s*[-*+]\s+/.test(line)) {
      const items: Array<{ checked: boolean | null; text: string }> = [];
      while (i < lines.length && /^\s*[-*+]\s+/.test(lines[i])) {
        const body = lines[i].replace(/^\s*[-*+]\s+/, "");
        const task = body.match(/^\[([ xX])\]\s*(.*)$/);
        items.push(task ? { checked: task[1].toLowerCase() === "x", text: task[2] } : { checked: null, text: body });
        i++;
      }
      blocks.push(
        <ul key={`b-${i}`} className="my-2.5 space-y-1 pl-5 text-sm list-disc">
          {items.map((it, idx) => (
            <li key={idx} className={it.checked !== null ? "list-none -ml-4 flex items-center gap-2" : ""}>
              {it.checked !== null && <input type="checkbox" readOnly checked={it.checked} className="size-3.5 accent-primary" />}
              <span>{renderInline(it.text, `ul-${i}-${idx}`)}</span>
            </li>
          ))}
        </ul>,
      );
      continue;
    }

    // Ordered list
    if (/^\s*\d+\.\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*\d+\.\s+/.test(lines[i])) {
        items.push(lines[i].replace(/^\s*\d+\.\s+/, ""));
        i++;
      }
      blocks.push(
        <ol key={`b-${i}`} className="my-2.5 list-decimal space-y-1 pl-5 text-sm">
          {items.map((it, idx) => <li key={idx}>{renderInline(it, `ol-${i}-${idx}`)}</li>)}
        </ol>,
      );
      continue;
    }

    // Paragraph
    const pLines: string[] = [];
    while (i < lines.length && lines[i].trim() !== "" && !/^(#{1,6}\s|```|~~~|>|\s*[-*+]\s|\s*\d+\.\s)/.test(lines[i])) {
      pLines.push(lines[i].trim());
      i++;
    }
    blocks.push(<p key={`b-${i}`} className="my-2.5 text-sm leading-relaxed text-foreground">{renderInline(pLines.join(" "), `p-${i}`)}</p>);
  }

  return (
    <article aria-label="Markdown pretty preview" className="h-full overflow-y-auto bg-background p-6">
      <div className="mx-auto max-w-3xl">{blocks}</div>
    </article>
  );
}
