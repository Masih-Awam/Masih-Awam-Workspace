import {
  CheckCircle2,
  Database,
  Plus,
  Trash2,
  XCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import type {
  AssertionKind,
  AssertionOperator,
  TestCase,
 } from "@/domain/model";
import { formatDurationMs } from "@/domain/profiler";
import type { Project } from "@/domain/project";
import {
  isPlainObject } from "@/domain/run-inputs";
import {
  ASSERTION_KIND_LABELS,
  ASSERTION_OPERATOR_LABELS,
  allowedAssertionKinds,
  detectedCalleesOf } from "@/domain/testing";
import { cn } from "@/lib/utils";
import { useStudioStore } from "@/features/studio/state/studio-store";

const ALL_OPERATORS: readonly AssertionOperator[] = ["eq", "neq", "contains", "gt", "gte", "lt", "lte", "exists"];


export interface TestSuiteDetailPanelsProps {
  effectiveTab: string;
  isWhitebox: boolean;
  project: Project;
  selectedCase: TestCase;
  callees: ReturnType<typeof detectedCalleesOf>;
  assertionKinds: ReturnType<typeof allowedAssertionKinds>;
  nodeNames: readonly string[];
  caseResult: NonNullable<ReturnType<typeof useStudioStore.getState>["testResults"][string]>["cases"][number] | undefined;
  setJsonError: (err: string | null) => void;
  patchSelectedCase: (updater: (testCase: TestCase) => TestCase) => void;
  handleAddStub: (calleeId: string) => void;
  handleAddAssertion: () => void;
}

export function TestSuiteDetailPanels({
  effectiveTab, isWhitebox, project, selectedCase, callees, assertionKinds, nodeNames,
  caseResult, setJsonError, patchSelectedCase, handleAddStub, handleAddAssertion,
}: TestSuiteDetailPanelsProps) {
  return (
    <>
{effectiveTab === "mocks" && isWhitebox && (
  <div className="space-y-4">
    <div className="flex flex-wrap items-center gap-2">
      <span className="text-xs text-muted-foreground">Mock called actions:</span>
      {callees.length === 0 ? (
        <span className="text-xs text-muted-foreground">No internal calls detected in this flow.</span>
      ) : (
        callees.map((callee) => {
          const alreadyMocked = (selectedCase.stubs ?? []).some((s) => s.calleeId === callee.id);
          return (
            <Button
              key={callee.id}
              variant="outline"
              size="xs"
              disabled={alreadyMocked}
              onClick={() => handleAddStub(callee.id)}
            >
              <Plus className="size-3" /> {callee.name}
            </Button>
          );
        })
      )}
    </div>

    {(selectedCase.stubs ?? []).map((stub) => {
      const callee = project.elements.find((e) => e.id === stub.calleeId);
      return (
        <div key={stub.id} className="space-y-2 rounded-md border p-3">
          <div className="flex items-center gap-2">
            <span className="font-mono text-xs font-semibold">{callee?.name ?? stub.calleeId}</span>
            <Select
              value={stub.behavior}
              onValueChange={(behavior: "return" | "throw") =>
                patchSelectedCase((c) => ({
                  ...c,
                  stubs: (c.stubs ?? []).map((s) => (s.id === stub.id ? { ...s, behavior } : s)),
                }))
              }
            >
              <SelectTrigger size="sm" className="h-7 w-28 text-xs">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="return">Return</SelectItem>
                <SelectItem value="throw">Throw error</SelectItem>
              </SelectContent>
            </Select>
            <Button
              variant="ghost"
              size="icon-xs"
              className="ml-auto"
              aria-label="Remove mock"
              onClick={() =>
                patchSelectedCase((c) => ({
                  ...c,
                  stubs: (c.stubs ?? []).filter((s) => s.id !== stub.id),
                }))
              }
            >
              <Trash2 className="size-3.5" />
            </Button>
          </div>
          {stub.behavior === "throw" ? (
            <Input
              className="h-8 text-xs"
              placeholder="Error message..."
              value={stub.errorMessage ?? ""}
              onChange={(e) =>
                patchSelectedCase((c) => ({
                  ...c,
                  stubs: (c.stubs ?? []).map((s) =>
                    s.id === stub.id ? { ...s, errorMessage: e.target.value } : s,
                  ),
                }))
              }
            />
          ) : (
            <Textarea
              rows={4}
              className="font-mono text-xs"
              spellCheck={false}
              defaultValue={JSON.stringify(stub.outputs ?? {}, null, 2)}
              onBlur={(e) => {
                try {
                  const parsed: unknown = JSON.parse(e.target.value);
                  if (!isPlainObject(parsed)) {
                    setJsonError("Mock outputs must be a JSON object.");
                    return;
                  }
                  setJsonError(null);
                  patchSelectedCase((c) => ({
                    ...c,
                    stubs: (c.stubs ?? []).map((s) =>
                      s.id === stub.id ? { ...s, outputs: parsed } : s,
                    ),
                  }));
                } catch {
                  setJsonError("Invalid JSON in mock outputs.");
                }
              }}
            />
          )}
        </div>
      );
    })}
  </div>
)}

{effectiveTab === "assertions" && (
  <div className="space-y-2.5">
    {selectedCase.assertions.map((assertion) => {
      const res = caseResult?.assertions.find((r) => r.assertionId === assertion.id);
      const needsTarget =
        assertion.kind === "headerContains" ||
        assertion.kind === "bodyField" ||
        assertion.kind === "outputField";
      const isNodePick = assertion.kind === "nodeExecuted" || assertion.kind === "nodeNotExecuted";

      return (
        <div key={assertion.id} className="space-y-1 rounded-md border p-2">
          <div className="flex flex-wrap items-center gap-1.5">
            <Select
              value={assertion.kind}
              onValueChange={(kind: AssertionKind) =>
                patchSelectedCase((c) => ({
                  ...c,
                  assertions: c.assertions.map((a) => (a.id === assertion.id ? { ...a, kind } : a)),
                }))
              }
            >
              <SelectTrigger size="sm" className="h-7 w-40 text-xs">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {assertionKinds.map((kind) => (
                  <SelectItem key={kind} value={kind}>
                    {ASSERTION_KIND_LABELS[kind]}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>

            {needsTarget && (
              <Input
                className="h-7 w-36 font-mono text-xs"
                placeholder={assertion.kind === "headerContains" ? "Set-Cookie" : "Result.Found"}
                value={assertion.target ?? ""}
                onChange={(e) =>
                  patchSelectedCase((c) => ({
                    ...c,
                    assertions: c.assertions.map((a) =>
                      a.id === assertion.id ? { ...a, target: e.target.value } : a,
                    ),
                  }))
                }
              />
            )}

            {!isNodePick && assertion.kind !== "dbQueryCountMax" && assertion.kind !== "maxDurationMs" && (
              <Select
                value={assertion.operator}
                onValueChange={(operator: AssertionOperator) =>
                  patchSelectedCase((c) => ({
                    ...c,
                    assertions: c.assertions.map((a) =>
                      a.id === assertion.id ? { ...a, operator } : a,
                    ),
                  }))
                }
              >
                <SelectTrigger size="sm" className="h-7 w-24 font-mono text-xs">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {ALL_OPERATORS.map((op) => (
                    <SelectItem key={op} value={op}>
                      {ASSERTION_OPERATOR_LABELS[op]}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}

            {isNodePick && nodeNames.length > 0 ? (
              <Select
                value={assertion.expected || undefined}
                onValueChange={(expected) =>
                  patchSelectedCase((c) => ({
                    ...c,
                    assertions: c.assertions.map((a) =>
                      a.id === assertion.id ? { ...a, expected } : a,
                    ),
                  }))
                }
              >
                <SelectTrigger size="sm" className="h-7 flex-1 font-mono text-xs">
                  <SelectValue placeholder="Pick node..." />
                </SelectTrigger>
                <SelectContent>
                  {nodeNames.map((n) => (
                    <SelectItem key={n} value={n}>
                      {n}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : (
              assertion.operator !== "exists" && (
                <Input
                  className="h-7 min-w-28 flex-1 font-mono text-xs"
                  placeholder="Expected value"
                  value={assertion.expected}
                  onChange={(e) =>
                    patchSelectedCase((c) => ({
                      ...c,
                      assertions: c.assertions.map((a) =>
                        a.id === assertion.id ? { ...a, expected: e.target.value } : a,
                      ),
                    }))
                  }
                />
              )
            )}

            <Button
              variant="ghost"
              size="icon-xs"
              aria-label="Remove assertion"
              onClick={() =>
                patchSelectedCase((c) => ({
                  ...c,
                  assertions: c.assertions.filter((a) => a.id !== assertion.id),
                }))
              }
            >
              <Trash2 className="size-3.5" />
            </Button>
          </div>
          {res && (
            <div
              className={cn(
                "flex items-center gap-1.5 font-mono text-[11px]",
                res.passed ? "text-emerald-700 dark:text-emerald-300" : "text-destructive",
              )}
            >
              {res.passed ? <CheckCircle2 className="size-3" /> : <XCircle className="size-3" />}
              <span>{res.message}</span>
            </div>
          )}
        </div>
      );
    })}
    <Button variant="outline" size="xs" onClick={handleAddAssertion}>
      <Plus className="size-3.5" /> Add assertion
    </Button>
  </div>
)}

{effectiveTab === "results" && (
  !caseResult ? (
    <p className="text-xs text-muted-foreground">No results yet. Click Run to execute this test case.</p>
  ) : (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2 border-b pb-2 font-mono text-xs">
        <span
          className={cn(
            "rounded px-2 py-0.5 font-semibold",
            caseResult.passed
              ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
              : "bg-destructive/15 text-destructive",
          )}
        >
          {caseResult.passed ? "PASS" : "FAIL"}
        </span>
        <span className="text-muted-foreground">{formatDurationMs(caseResult.durationMs)}</span>
        <span className="inline-flex items-center gap-1 text-muted-foreground">
          <Database className="size-3" /> {caseResult.dbCount} DB
        </span>
        {caseResult.outcome.response && (
          <span className="rounded bg-muted px-1.5 py-0.5">
            HTTP {caseResult.outcome.response.status}
          </span>
        )}
      </div>

      <div className="space-y-1.5">
        <h3 className="text-xs font-semibold text-foreground">Assertions</h3>
        {caseResult.assertions.map((res) => (
          <div
            key={res.assertionId}
            className={cn(
              "flex items-center gap-2 rounded border px-2.5 py-1.5 font-mono text-xs",
              res.passed ? "border-emerald-500/30 bg-emerald-500/5" : "border-destructive/40 bg-destructive/5",
            )}
          >
            {res.passed ? (
              <CheckCircle2 className="size-3.5 shrink-0 text-emerald-600 dark:text-emerald-400" />
            ) : (
              <XCircle className="size-3.5 shrink-0 text-destructive" />
            )}
            <span>{res.message}</span>
          </div>
        ))}
      </div>

      {isWhitebox && caseResult.outcome.executedNodes.length > 0 && (
        <div className="space-y-1.5">
          <h3 className="text-xs font-semibold text-foreground">Executed Nodes</h3>
          <div className="flex flex-wrap gap-1">
            {caseResult.outcome.executedNodes.map((nodeName) => (
              <span key={nodeName} className="rounded border bg-muted/30 px-1.5 py-0.5 font-mono text-[11px]">
                {nodeName}
              </span>
            ))}
          </div>
        </div>
      )}

      {caseResult.outcome.errorMessage && (
        <div className="space-y-1">
          <h3 className="text-xs font-semibold text-destructive">Error</h3>
          <pre className="overflow-x-auto rounded border border-destructive/30 bg-destructive/5 p-2 font-mono text-xs text-destructive">
            {caseResult.outcome.errorMessage}
          </pre>
        </div>
      )}

      <div className="space-y-1">
        <h3 className="text-xs font-semibold text-foreground">
          {caseResult.outcome.response ? "Response" : "Outputs"}
        </h3>
        <pre className="overflow-x-auto rounded border bg-muted/20 p-2 font-mono text-xs">
          {JSON.stringify(
            caseResult.outcome.response ?? caseResult.outcome.outputs,
            null,
            2,
          )}
        </pre>
      </div>
    </div>
  )
)}
    </>
  );
}
