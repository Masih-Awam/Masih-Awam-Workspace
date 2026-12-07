import {
  Copy,
  Plus,
  Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { createId } from "@/domain/ids";
import type {
  PlaywrightStepAction,
  TestCase,
  TestSuiteElement } from "@/domain/model";
import { PLAYWRIGHT_ACTION_LABELS } from "@/domain/playwright-codegen";



export interface TestSuiteE2EPanelsProps {
  effectiveTab: string;
  isInterfaceE2E: boolean;
  element: TestSuiteElement;
  selectedCase: TestCase;
  playwrightSpec: string;
  patchSelectedCase: (updater: (testCase: TestCase) => TestCase) => void;
}

export function TestSuiteE2EPanels({
  effectiveTab, isInterfaceE2E, element, selectedCase, playwrightSpec, patchSelectedCase,
}: TestSuiteE2EPanelsProps) {
  return (
    <>
{effectiveTab === "steps" && isInterfaceE2E && (
  <div className="grid gap-3">
    <div className="flex items-center justify-between">
      <p className="text-xs text-muted-foreground">
        Playwright browser steps executed in order (`goto`, `fill`, `click`, `expectVisible`, `expectUrl`).
      </p>
      <Button
        type="button"
        variant="outline"
        size="xs"
        onClick={() =>
          patchSelectedCase((c) => ({
            ...c,
            steps: [...(c.steps ?? []), { id: createId(), action: "click", target: "" }],
          }))
        }
      >
        <Plus className="size-3.5" /> Add Step
      </Button>
    </div>
    {(selectedCase.steps ?? []).length === 0 ? (
      <p className="rounded-md border border-dashed p-4 text-center text-xs text-muted-foreground">
        No Playwright steps yet. Click Add Step to define browser interactions.
      </p>
    ) : (
      <div className="divide-y rounded-md border">
        {(selectedCase.steps ?? []).map((step, idx) => (
          <div key={step.id} className="grid grid-cols-[1.5rem_9rem_minmax(0,1fr)_minmax(0,1fr)_2rem] items-center gap-2 px-3 py-2">
            <span className="font-mono text-[11px] text-muted-foreground">{idx + 1}.</span>
            <Select
              value={step.action}
              onValueChange={(next) =>
                patchSelectedCase((c) => ({
                  ...c,
                  steps: (c.steps ?? []).map((s) =>
                    s.id === step.id ? { ...s, action: next as PlaywrightStepAction } : s,
                  ),
                }))
              }
            >
              <SelectTrigger size="sm" className="h-7 text-xs">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {(Object.keys(PLAYWRIGHT_ACTION_LABELS) as PlaywrightStepAction[]).map((k) => (
                  <SelectItem key={k} value={k}>
                    {PLAYWRIGHT_ACTION_LABELS[k]}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Input
              aria-label="Step target"
              placeholder={step.action === "goto" || step.action === "expectUrl" ? "/route" : "Label or visible text"}
              className="h-7 text-xs"
              value={step.target}
              onChange={(e) =>
                patchSelectedCase((c) => ({
                  ...c,
                  steps: (c.steps ?? []).map((s) => (s.id === step.id ? { ...s, target: e.target.value } : s)),
                }))
              }
            />
            {step.action === "fill" || step.action === "expectText" ? (
              <Input
                aria-label="Step value"
                placeholder="Value"
                className="h-7 text-xs"
                value={step.value ?? ""}
                onChange={(e) =>
                  patchSelectedCase((c) => ({
                    ...c,
                    steps: (c.steps ?? []).map((s) => (s.id === step.id ? { ...s, value: e.target.value } : s)),
                  }))
                }
              />
            ) : (
              <span className="text-[11px] text-muted-foreground/60">—</span>
            )}
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label="Remove step"
              onClick={() =>
                patchSelectedCase((c) => ({
                  ...c,
                  steps: (c.steps ?? []).filter((s) => s.id !== step.id),
                }))
              }
            >
              <Trash2 className="size-3.5" />
            </Button>
          </div>
        ))}
      </div>
    )}
  </div>
)}

{effectiveTab === "playwrightCode" && isInterfaceE2E && (
  <div className="grid gap-2">
    <div className="flex items-center justify-between">
      <span className="font-mono text-xs text-muted-foreground">
        {element.name}.spec.ts
      </span>
      <Button
        type="button"
        variant="outline"
        size="xs"
        onClick={() => void navigator.clipboard.writeText(playwrightSpec)}
      >
        <Copy className="size-3.5" /> Copy .spec.ts
      </Button>
    </div>
    <pre className="overflow-x-auto rounded-md border bg-muted/30 p-4 font-mono text-xs leading-relaxed text-foreground">
      {playwrightSpec}
    </pre>
  </div>
)}

    </>
  );
}
