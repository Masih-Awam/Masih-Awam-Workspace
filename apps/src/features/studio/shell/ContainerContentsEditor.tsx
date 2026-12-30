import { Copy, Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { quoteLiteral, unquoteLiteral } from "@/domain/expression";
import type { UiElement, Widget } from "@/domain/model";
import { duplicateWidget, patchWidget, removeWidget } from "@/domain/widgets";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { LogoCloudContentsEditor } from "./LogoCloudContentsEditor";

interface EditableLeaf {
  widget: Widget;
  propKey: "text" | "label" | "placeholder";
  defaultLabel: string;
}

const STAT_LEAF_LABELS = ["Label", "Value", "Delta"] as const;

function readEditableText(raw: string | undefined): { display: string; isExpr: boolean } {
  const source = raw ?? "";
  if (!source.trim()) return { display: "", isExpr: false };
  const unquoted = unquoteLiteral(source);
  if (unquoted !== null) return { display: unquoted, isExpr: false };
  if (/[.(]/.test(source) && !/^https?:\/\//i.test(source)) {
    return { display: source, isExpr: true };
  }
  return { display: source, isExpr: false };
}

function writeEditableText(prevRaw: string | undefined, nextPlain: string): string {
  const prev = prevRaw ?? "";
  if (unquoteLiteral(prev) !== null) {
    return quoteLiteral(nextPlain);
  }
  return nextPlain;
}

function syncGridColumns(classes: string, count: number): string | undefined {
  if (!/\bmd:grid-cols-\d+\b/.test(classes)) return undefined;
  const cols = count <= 1 ? 1 : count <= 5 ? count : 3;
  return classes.replace(/\bmd:grid-cols-\d+\b/g, `md:grid-cols-${cols}`);
}

function leafPropFor(w: Widget): EditableLeaf | null {
  if (w.type === "text") return { widget: w, propKey: "text", defaultLabel: w.name || "Text" };
  if (w.type === "button" || w.type === "link") return { widget: w, propKey: "label", defaultLabel: w.name || "Label" };
  if (w.type === "input") return { widget: w, propKey: "placeholder", defaultLabel: w.name || "Placeholder" };
  return null;
}

function collectEditableLeaves(node: Widget, depth = 0): EditableLeaf[] {
  if (depth > 2) return [];
  const out: EditableLeaf[] = [];
  for (const child of node.children) {
    const direct = leafPropFor(child);
    if (direct) {
      out.push(direct);
    } else if (child.type === "container" && child.children.length > 0) {
      out.push(...collectEditableLeaves(child, depth + 1));
    }
  }
  return out;
}

/**
 * Universal inline sidebar editor for container child items (KPI stat cards, hero copy/actions, cards, and generic containers).
 * Allows editing child text/labels directly and adding/duplicating/removing repeated cards with grid column sync.
 */
export function ContainerContentsEditor({
  projectId,
  ownerId,
  widget,
  classes,
}: {
  projectId: string;
  ownerId: string;
  widget: Widget;
  classes: string;
}) {
  const updateElement = useProjectsStore((state) => state.updateElement);

  if (widget.props?.patternId === "logo-cloud" || widget.props?.shellRole === "logo-cloud") {
    return <LogoCloudContentsEditor projectId={projectId} ownerId={ownerId} widget={widget} />;
  }

  const isStatCards = widget.props?.shellRole === "stat-cards" || widget.props?.patternId === "stat-cards";
  const isRepeatableCards = isStatCards || (widget.children.length > 0 && widget.children.every((c) => c.type === "container"));

  const updateLeafProp = (leaf: EditableLeaf, nextVal: string) => {
    const nextProp = writeEditableText(leaf.widget.props[leaf.propKey], nextVal);
    updateElement<UiElement>(projectId, ownerId, (current) =>
      patchWidget(current, leaf.widget.id, { props: { [leaf.propKey]: nextProp } }),
    );
  };

  const handleDuplicateChild = (childId: string) => {
    updateElement<UiElement>(projectId, ownerId, (current) => {
      const next = duplicateWidget(current, childId).owner;
      const nextClasses = syncGridColumns(classes, widget.children.length + 1);
      return nextClasses ? patchWidget(next, widget.id, { classes: nextClasses }) : next;
    });
  };

  const handleRemoveChild = (childId: string) => {
    if (widget.children.length <= 1) return;
    updateElement<UiElement>(projectId, ownerId, (current) => {
      const next = removeWidget(current, childId);
      const nextClasses = syncGridColumns(classes, widget.children.length - 1);
      return nextClasses ? patchWidget(next, widget.id, { classes: nextClasses }) : next;
    });
  };

  const directLeaves = widget.children.map((child) => ({ child, leaf: leafPropFor(child) }));
  const hasEditableContent = directLeaves.some(({ child, leaf }) => leaf !== null || collectEditableLeaves(child).length > 0);
  if (!hasEditableContent && !isRepeatableCards) return null;

  return (
    <div className="grid gap-2.5 border-b border-border/70 px-4 py-3">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-semibold text-foreground">
          {isStatCards ? "KPI Cards" : "Contents"}{" "}
          <span className="font-normal text-muted-foreground">({widget.children.length})</span>
        </span>
        {isRepeatableCards && widget.children.length > 0 && (
          <Button
            type="button"
            variant="outline"
            size="xs"
            onClick={() => handleDuplicateChild(widget.children[widget.children.length - 1].id)}
          >
            <Plus className="size-3" /> {isStatCards ? "Add card" : "Add item"}
          </Button>
        )}
      </div>

      <div className="grid gap-2">
        {directLeaves.map(({ child, leaf }, childIdx) => {
          if (leaf) {
            const { display, isExpr } = readEditableText(leaf.widget.props[leaf.propKey]);
            return (
              <div key={child.id} className="grid gap-1">
                <div className="flex items-center justify-between gap-1">
                  <span className="text-[11px] font-medium text-muted-foreground">{leaf.defaultLabel}</span>
                  {widget.children.length > 1 && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-xs"
                      aria-label={`Remove ${leaf.defaultLabel}`}
                      onClick={() => handleRemoveChild(child.id)}
                    >
                      <Trash2 className="size-3" />
                    </Button>
                  )}
                </div>
                <Input
                  aria-label={leaf.defaultLabel}
                  className={cn("h-7 text-xs", isExpr && "font-mono")}
                  value={display}
                  onChange={(e) => updateLeafProp(leaf, e.target.value)}
                />
              </div>
            );
          }

          const nestedLeaves = collectEditableLeaves(child);
          if (nestedLeaves.length === 0 && !isRepeatableCards) return null;

          return (
            <div key={child.id} className="grid gap-2 rounded-lg border border-border/70 bg-muted/20 p-2.5">
              <div className="flex items-center justify-between gap-1">
                <span className="truncate text-[11px] font-semibold text-foreground">
                  {isStatCards ? `Card ${childIdx + 1}` : child.name || `Item ${childIdx + 1}`}
                </span>
                <div className="flex items-center gap-0.5">
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-xs"
                    aria-label={`Duplicate ${child.name || `Card ${childIdx + 1}`}`}
                    onClick={() => handleDuplicateChild(child.id)}
                  >
                    <Copy className="size-3" />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-xs"
                    disabled={widget.children.length <= 1}
                    aria-label={`Remove ${child.name || `Card ${childIdx + 1}`}`}
                    onClick={() => handleRemoveChild(child.id)}
                  >
                    <Trash2 className="size-3" />
                  </Button>
                </div>
              </div>
              {nestedLeaves.map((nested, leafIdx) => {
                const { display, isExpr } = readEditableText(nested.widget.props[nested.propKey]);
                const fieldLabel = isStatCards ? (STAT_LEAF_LABELS[leafIdx] ?? nested.defaultLabel) : nested.defaultLabel;
                return (
                  <div key={nested.widget.id} className="grid gap-1">
                    <span className="text-[11px] font-medium text-muted-foreground">{fieldLabel}</span>
                    <Input
                      aria-label={`${isStatCards ? `Card ${childIdx + 1}` : child.name} ${fieldLabel}`}
                      className={cn("h-7 text-xs", isExpr && "font-mono")}
                      value={display}
                      onChange={(e) => updateLeafProp(nested, e.target.value)}
                    />
                  </div>
                );
              })}
            </div>
          );
        })}
      </div>
    </div>
  );
}
