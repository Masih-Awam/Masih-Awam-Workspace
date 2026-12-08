import { Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { ListEditorSchema } from "@/domain/widgets";

interface PairItem {
  label: string;
  value: string;
}

interface ContentItem {
  id: string;
  title: string;
  content: string;
}

interface ChartItem {
  label: string;
  value: number;
}

function parseJsonArray(raw: string): unknown[] {
  if (!raw.trim()) return [];
  try {
    const parsed: unknown = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

/** Visual inline editor in PropertiesPanel for JSON-backed shadcn item lists, options, tabs, and chart points. */
export function ShadcnListEditor({
  schema,
  value,
  onChange,
}: {
  schema: ListEditorSchema;
  value: string;
  onChange: (next: string) => void;
}) {
  const rawList = parseJsonArray(value);

  if (schema === "strings") {
    const items = rawList.filter((item): item is string => typeof item === "string");
    const save = (next: string[]) => onChange(JSON.stringify(next));
    return (
      <div className="grid gap-1.5">
        {items.map((item, idx) => (
          <div key={idx} className="flex items-center gap-1">
            <Input
              aria-label={`Item ${idx + 1}`}
              className="h-7 flex-1 text-xs"
              value={item}
              onChange={(e) => save(items.map((v, i) => (i === idx ? e.target.value : v)))}
            />
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label={`Remove item ${idx + 1}`}
              onClick={() => save(items.filter((_, i) => i !== idx))}
            >
              <Trash2 className="size-3" />
            </Button>
          </div>
        ))}
        <Button type="button" variant="outline" size="xs" className="w-fit" onClick={() => save([...items, `Item ${items.length + 1}`])}>
          <Plus className="size-3" /> Add item
        </Button>
      </div>
    );
  }

  if (schema === "options") {
    const items: PairItem[] = rawList.map((entry, idx) => {
      const obj = typeof entry === "object" && entry !== null ? (entry as Record<string, unknown>) : {};
      return {
        label: typeof obj.label === "string" ? obj.label : `Option ${idx + 1}`,
        value: typeof obj.value === "string" ? obj.value : `option-${idx + 1}`,
      };
    });
    const save = (next: PairItem[]) => onChange(JSON.stringify(next));
    return (
      <div className="grid gap-1.5">
        {items.map((item, idx) => (
          <div key={idx} className="grid grid-cols-[1fr_1fr_auto] items-center gap-1">
            <Input
              aria-label={`Option ${idx + 1} label`}
              placeholder="Label"
              className="h-7 text-xs"
              value={item.label}
              onChange={(e) => save(items.map((v, i) => (i === idx ? { ...v, label: e.target.value } : v)))}
            />
            <Input
              aria-label={`Option ${idx + 1} value`}
              placeholder="Value"
              className="h-7 font-mono text-xs"
              value={item.value}
              onChange={(e) => save(items.map((v, i) => (i === idx ? { ...v, value: e.target.value } : v)))}
            />
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label={`Remove option ${idx + 1}`}
              onClick={() => save(items.filter((_, i) => i !== idx))}
            >
              <Trash2 className="size-3" />
            </Button>
          </div>
        ))}
        <Button
          type="button"
          variant="outline"
          size="xs"
          className="w-fit"
          onClick={() => save([...items, { label: `Option ${items.length + 1}`, value: `option-${items.length + 1}` }])}
        >
          <Plus className="size-3" /> Add option
        </Button>
      </div>
    );
  }

  if (schema === "chart") {
    const items: ChartItem[] = rawList.map((entry, idx) => {
      const obj = typeof entry === "object" && entry !== null ? (entry as Record<string, unknown>) : {};
      return {
        label: typeof obj.label === "string" ? obj.label : `P${idx + 1}`,
        value: typeof obj.value === "number" ? obj.value : Number(obj.value) || 0,
      };
    });
    const save = (next: ChartItem[]) => onChange(JSON.stringify(next));
    return (
      <div className="grid gap-1.5">
        {items.map((item, idx) => (
          <div key={idx} className="grid grid-cols-[1fr_4.5rem_auto] items-center gap-1">
            <Input
              aria-label={`Point ${idx + 1} label`}
              className="h-7 text-xs"
              value={item.label}
              onChange={(e) => save(items.map((v, i) => (i === idx ? { ...v, label: e.target.value } : v)))}
            />
            <Input
              aria-label={`Point ${idx + 1} value`}
              type="number"
              className="h-7 text-xs"
              value={String(item.value)}
              onChange={(e) => save(items.map((v, i) => (i === idx ? { ...v, value: Number(e.target.value) || 0 } : v)))}
            />
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label={`Remove point ${idx + 1}`}
              onClick={() => save(items.filter((_, i) => i !== idx))}
            >
              <Trash2 className="size-3" />
            </Button>
          </div>
        ))}
        <Button type="button" variant="outline" size="xs" className="w-fit" onClick={() => save([...items, { label: `P${items.length + 1}`, value: 50 }])}>
          <Plus className="size-3" /> Add point
        </Button>
      </div>
    );
  }

  // "accordion" or "tabs"
  const isTabs = schema === "tabs";
  const items: ContentItem[] = rawList.map((entry, idx) => {
    const obj = typeof entry === "object" && entry !== null ? (entry as Record<string, unknown>) : {};
    const titleKey = isTabs ? "label" : "title";
    return {
      id: typeof obj.value === "string" ? obj.value : `item-${idx + 1}`,
      title: typeof obj[titleKey] === "string" ? (obj[titleKey] as string) : `${isTabs ? "Tab" : "Item"} ${idx + 1}`,
      content: typeof obj.content === "string" ? obj.content : "",
    };
  });
  const save = (next: ContentItem[]) =>
    onChange(
      JSON.stringify(
        next.map((entry) =>
          isTabs
            ? { value: entry.id, label: entry.title, content: entry.content }
            : { value: entry.id, title: entry.title, content: entry.content },
        ),
      ),
    );

  return (
    <div className="grid gap-2">
      {items.map((item, idx) => (
        <div key={idx} className="grid gap-1 rounded-md border border-border bg-muted/20 p-1.5">
          <div className="flex items-center gap-1">
            <Input
              aria-label={`${isTabs ? "Tab" : "Item"} ${idx + 1} title`}
              className="h-7 flex-1 text-xs"
              value={item.title}
              onChange={(e) => save(items.map((v, i) => (i === idx ? { ...v, title: e.target.value } : v)))}
            />
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label={`Remove ${isTabs ? "tab" : "item"} ${idx + 1}`}
              onClick={() => save(items.filter((_, i) => i !== idx))}
            >
              <Trash2 className="size-3" />
            </Button>
          </div>
          <Input
            aria-label={`${isTabs ? "Tab" : "Item"} ${idx + 1} content`}
            placeholder="Content..."
            className="h-7 text-xs"
            value={item.content}
            onChange={(e) => save(items.map((v, i) => (i === idx ? { ...v, content: e.target.value } : v)))}
          />
        </div>
      ))}
      <Button
        type="button"
        variant="outline"
        size="xs"
        className="w-fit"
        onClick={() =>
          save([
            ...items,
            {
              id: `${isTabs ? "tab" : "item"}-${items.length + 1}`,
              title: `${isTabs ? "Tab" : "Item"} ${items.length + 1}`,
              content: "Content goes here.",
            },
          ])
        }
      >
        <Plus className="size-3" /> Add {isTabs ? "tab" : "item"}
      </Button>
    </div>
  );
}
