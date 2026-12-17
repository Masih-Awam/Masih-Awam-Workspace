import { useMemo, useState } from "react";
import { Check, Copy, Lock, PanelRightClose, Plus, ShieldCheck } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ScrollArea } from "@/components/ui/scroll-area";
import { resolveEnvVisibility } from "@/domain/env-visibility";
import { VARIABLE_TITLES, type VariableElement, type VariableKind } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useStudioStore } from "@/store/studio-store";

const EXPR_PREFIX: Record<VariableKind, string> = {
  siteProperty: "Env",
  serverVariable: "Server",
  clientVariable: "Client",
  sessionVariable: "Session",
};

const PERSISTENCE_LABEL: Record<VariableKind, string> = {
  siteProperty: "Runtime Environment",
  serverVariable: "Server Memory",
  clientVariable: "localStorage (Persistent)",
  sessionVariable: "sessionStorage (Tab Session)",
};

/**
 * Right-hand inspector for Frontend → Data showing Emerald Selector Pill, copyable
 * expression reference (`Env.<name>`, `Client.<name>`, `Session.<name>`), visibility/security
 * notes, and a live "Where Used" cross-reference list.
 */
export function DataInspector({
  project,
  activeKind,
  selectedVariable,
  onAddVariable,
  onCollapse,
}: {
  project: Project;
  activeKind: VariableKind;
  selectedVariable: VariableElement | null;
  onAddVariable: (kind: VariableKind) => void;
  onCollapse?: () => void;
}) {
  const [copied, setCopied] = useState(false);
  const openElement = useStudioStore((s) => s.openElement);
  const setTab = useStudioStore((s) => s.setTab);

  const exprRef = selectedVariable ? `${EXPR_PREFIX[selectedVariable.kind]}.${selectedVariable.name}` : "";
  const visibility =
    selectedVariable && selectedVariable.kind === "siteProperty"
      ? resolveEnvVisibility(selectedVariable.visibility, selectedVariable.name, project.kind)
      : null;

  const usages = useMemo(() => {
    if (!selectedVariable) return [];
    const needle = selectedVariable.name;
    if (!needle) return [];
    return project.elements.filter((el) => {
      if (el.id === selectedVariable.id) return false;
      try {
        return JSON.stringify(el).includes(needle);
      } catch {
        return false;
      }
    });
  }, [project.elements, selectedVariable]);

  const handleCopy = () => {
    if (!exprRef) return;
    void navigator.clipboard?.writeText(exprRef);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  return (
    <aside aria-label="Data Inspector" className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card">
      <div className="flex h-11 shrink-0 items-center justify-between border-b border-border px-4">
        <span className="text-xs font-semibold text-foreground">Inspector</span>
        {onCollapse && (
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            aria-label="Hide Data Inspector"
            onClick={onCollapse}
            className="text-muted-foreground hover:text-foreground"
          >
            <PanelRightClose className="size-3.5" />
          </Button>
        )}
      </div>

      {/* Emerald Selector Pill Header */}
      <div className="grid gap-2 border-b border-border px-4 py-3">
        <div className="flex items-center justify-between rounded-md border border-input bg-secondary/60 px-2.5 py-1.5">
          <span className="inline-flex max-w-[calc(100%-24px)] items-center truncate rounded bg-ring px-2 py-0.5 text-xs font-semibold text-white dark:text-[#020202]">
            {selectedVariable ? selectedVariable.name : VARIABLE_TITLES[activeKind]}
          </span>
        </div>
        <p className="text-[11px] text-muted-foreground">
          {selectedVariable ? PERSISTENCE_LABEL[selectedVariable.kind] : PERSISTENCE_LABEL[activeKind]}
        </p>
      </div>

      <ScrollArea className="min-h-0 flex-1">
        {selectedVariable ? (
          <div className="divide-y divide-border">
            {/* Expression Reference */}
            <div className="grid gap-2 px-3 py-3">
              <span className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">Expression Reference</span>
              <div className="flex items-center gap-1.5 rounded-md border border-border bg-secondary/55 px-2 py-1.5">
                <code className="min-w-0 flex-1 truncate font-mono text-xs text-foreground">{exprRef}</code>
                <button
                  type="button"
                  aria-label="Copy expression reference"
                  onClick={handleCopy}
                  className="grid size-6 shrink-0 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
                >
                  {copied ? <Check className="size-3.5 text-ring" /> : <Copy className="size-3.5" />}
                </button>
              </div>
            </div>

            {/* Security / Storage Note */}
            {visibility && (
              <div className="grid gap-1.5 px-3 py-3">
                <div className="flex items-center justify-between">
                  <span className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">Visibility</span>
                  <Badge variant="outline" className="gap-1 text-[10px]">
                    {visibility === "secret" ? <Lock className="size-2.5 text-amber-500" /> : <ShieldCheck className="size-2.5 text-ring" />}
                    {visibility === "secret" ? "Secret" : "Public"}
                  </Badge>
                </div>
                <p className="text-[11px] leading-relaxed text-muted-foreground">
                  {visibility === "secret"
                    ? "Secret variables stay server-side in generated .env and are omitted from browser bundles."
                    : "Public variables are safe for client-side configuration and VITE_ exports."}
                </p>
              </div>
            )}

            {/* Where Used */}
            <div className="grid gap-2 px-3 py-3">
              <span className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
                Where Used ({usages.length})
              </span>
              {usages.length === 0 ? (
                <p className="text-[11px] text-muted-foreground">No screens or actions reference this variable yet.</p>
              ) : (
                <ul className="grid gap-1">
                  {usages.map((el) => (
                    <li key={el.id}>
                      <button
                        type="button"
                        onClick={() => {
                          if (el.kind === "screen" || el.kind === "block") setTab("interface");
                          else if (el.kind === "clientAction" || el.kind === "structure") setTab("logic");
                          openElement(el.id);
                        }}
                        className="flex w-full items-center justify-between rounded-md border border-border bg-secondary/45 px-2 py-1.5 text-left text-xs hover:border-ring/50 hover:bg-accent"
                      >
                        <span className="truncate font-medium text-foreground">{el.name}</span>
                        <span className="text-[10px] text-muted-foreground">{el.kind}</span>
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </div>
        ) : (
          <div className="grid gap-3 px-3 py-3">
            <p className="text-xs text-muted-foreground">
              Click any variable card to inspect its expression binding, persistence, and usage across screens and actions.
            </p>
            <Button
              type="button"
              size="sm"
              onClick={() => onAddVariable(activeKind)}
              className="w-full bg-ring text-white hover:bg-ring/90 dark:text-[#020202]"
            >
              <Plus className="size-3.5" /> Add {VARIABLE_TITLES[activeKind].replace(/s$/, "")}
            </Button>
          </div>
        )}
      </ScrollArea>
    </aside>
  );
}
