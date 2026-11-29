import { useRef, useState } from "react";
import { CircleAlert, CircleCheck, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { BUILT_IN_FUNCTIONS, OPERATORS, insertAtCursor, type CatalogItem, type ScopeGroup } from "@/domain/expression-catalog";
import { expressionProblem } from "@/domain/expression";
import { filterOptions } from "@/lib/search";

interface Props {
  label: string;
  value: string;
  scope: ScopeGroup[];
  onApply: (value: string) => void;
  onClose: () => void;
}

interface Section {
  title: string;
  items: CatalogItem[];
}

/** The sections of one tab, narrowed to what matches the search. */
function matching(sections: readonly Section[], query: string): Section[] {
  return sections
    .map((section) => ({
      title: section.title,
      items: filterOptions(section.items.map((item) => ({ ...item, value: item.insert, group: section.title })), query),
    }))
    .filter((section) => section.items.length > 0);
}

/** What can go into the expression, as chips to click. */
function Chips({ sections, empty, onInsert }: { sections: Section[]; empty: string; onInsert: (text: string) => void }) {
  if (sections.length === 0) return <p className="py-6 text-center text-sm text-muted-foreground">{empty}</p>;
  return (
    <div className="grid gap-3">
      {sections.map((section) => (
        <section key={section.title} aria-label={section.title}>
          <h4 className="pb-1.5 text-xs font-medium text-muted-foreground">{section.title}</h4>
          <div className="flex flex-wrap gap-1.5">
            {section.items.map((item) => (
              <button
                key={item.label}
                type="button"
                // Keeps the cursor in the text, so the click puts the choice in where it was.
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => onInsert(item.insert)}
                className="rounded-md border bg-muted/40 px-2 py-1 font-mono text-xs transition-colors hover:bg-accent hover:text-accent-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
              >
                {item.label}
              </button>
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}

/**
 * Writes an expression in a larger space than a property row has. What can go in it is kept beside the text, as
 * chips to click: the data there is at this point of the flow, the built-in functions, and the operators. The text
 * is only handed back with Apply, so closing it leaves the expression as it was.
 */
export function ExpressionEditorDialog({ label, value, scope, onApply, onClose }: Props) {
  const [draft, setDraft] = useState(value);
  const [query, setQuery] = useState("");
  const [tab, setTab] = useState("data");
  const area = useRef<HTMLTextAreaElement>(null);
  const problem = expressionProblem(draft);

  const insert = (text: string) => {
    const field = area.current;
    const result = insertAtCursor(draft, field?.selectionStart ?? draft.length, field?.selectionEnd ?? draft.length, text);
    setDraft(result.text);
    requestAnimationFrame(() => {
      field?.focus();
      field?.setSelectionRange(result.cursor, result.cursor);
    });
  };
  const apply = () => {
    onApply(draft);
    onClose();
  };

  const data = matching(scope, query);
  const functions = matching(BUILT_IN_FUNCTIONS, query);

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <ScrollableDialogContent className="sm:max-w-3xl">
        <DialogHeader className="px-6 pt-6">
          <DialogTitle>Expression Editor</DialogTitle>
          <DialogDescription>{label}</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <div className="grid gap-2">
            <Textarea
              ref={area}
              autoFocus
              aria-label={label}
              aria-invalid={problem !== null}
              spellCheck={false}
              placeholder="Type an expression, or click what to use below"
              className="min-h-28 font-mono text-sm"
              value={draft}
              onChange={(event) => setDraft(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter" && (event.ctrlKey || event.metaKey) && problem === null) {
                  event.preventDefault();
                  apply();
                }
              }}
            />
            <p role="status" className={`flex items-center gap-1.5 text-xs ${problem ? "text-destructive" : "text-muted-foreground"}`}>
              {problem ? <CircleAlert className="size-3.5" aria-hidden="true" /> : <CircleCheck className="size-3.5" aria-hidden="true" />}
              {problem ?? "No problems found"}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label="Operators">
            {OPERATORS.map((operator) => (
              <button
                key={operator.label}
                type="button"
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => insert(operator.insert)}
                className="min-w-8 rounded-md border px-2 py-1 text-center font-mono text-xs transition-colors hover:bg-accent hover:text-accent-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
              >
                {operator.label}
              </button>
            ))}
          </div>
          <Tabs value={tab} onValueChange={setTab} className="min-h-0">
            <div className="flex items-center justify-between gap-3">
              <TabsList>
                <TabsTrigger value="data">Data</TabsTrigger>
                <TabsTrigger value="functions">Functions</TabsTrigger>
              </TabsList>
              <div className="relative w-56">
                <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
                <Input aria-label="Search what to insert" placeholder="Search" className="h-8 pl-8" value={query} onChange={(event) => setQuery(event.target.value)} />
              </div>
            </div>
            <div className="h-64 overflow-y-auto rounded-md border p-3">
              {tab === "data" ? (
                <Chips sections={data} empty={query ? "Nothing here matches." : "There is no data to use at this point of the flow."} onInsert={insert} />
              ) : (
                <Chips sections={functions} empty="No function matches." onInsert={insert} />
              )}
            </div>
          </Tabs>
        </DialogBody>
        <DialogFooter className="border-t px-6 py-4">
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={apply} disabled={problem !== null}>
            Apply
          </Button>
        </DialogFooter>
      </ScrollableDialogContent>
    </Dialog>
  );
}
