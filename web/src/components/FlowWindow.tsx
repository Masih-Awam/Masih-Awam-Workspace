import { useEffect, useState } from "react";
import { ArrowUp, Check, Plus, ShieldCheck } from "lucide-react";
import { ModernFlowchart } from "@/components/ModernFlowchart";
import { useStepProgress } from "@/lib/useStepProgress";
import { cn } from "@/lib/utils";

const PROMPT =
  "Build an invoice portal. Customers see their invoices, and finance approves anything over $5,000.";
const TASKS = [
  "Screens: Customer Portal & Invoice List",
  "Rule: ApproveInvoice (Finance over $5,000)",
  "Data: Customers & Invoices tables",
];

const VERIFY_CHECKS = [
  {
    title: "Screens & navigation",
    detail: "Customer list, detail view, and role permissions verified.",
  },
  {
    title: "Approval workflow",
    detail: "Invoices over $5,000 require Finance sign-off before approval.",
  },
  {
    title: "Data update preview",
    detail: "Safe change plan generated with instant rollback saved.",
  },
] as const;

const FILES = [
  "1 · Describe your app",
  "2 · ApproveInvoice (Visual Flow)",
  "3 · Readiness Checks",
  "4 · 1-Click Publish",
] as const;

function useTyped(text: string, play: boolean) {
  const [n, setN] = useState(0);
  useEffect(() => {
    if (!play) return;
    let i = 0;
    const id = window.setInterval(() => {
      i += 1;
      setN(i);
      if (i >= text.length) window.clearInterval(id);
    }, 20);
    return () => window.clearInterval(id);
  }, [play, text]);
  return play ? text.slice(0, n) : text;
}

function PromptView({ play }: { play: boolean }) {
  const typed = useTyped(PROMPT, play);
  const typing = play && typed.length < PROMPT.length;
  const stage = useStepProgress(5, 860, play);
  const readyCount = Math.min(TASKS.length, Math.max(0, stage - 2));

  return (
    <div className="flex h-full flex-col justify-start gap-6">
      <div className="border-b border-white/[0.08] pb-5">
        <p className="min-h-[4.5rem] text-[15px] leading-relaxed text-ink">
          {typed}
          <span
            className={cn(
              "ml-0.5 inline-block h-4 w-0.5 translate-y-0.5 bg-mint",
              typing ? "" : "a-caret",
            )}
          />
        </p>
        <div className="mt-4 flex items-center justify-between">
          <span className="flex items-center gap-1.5 text-xs text-muted">
            <Plus size={12} aria-hidden="true" /> Attach brief
          </span>
          <span
            className={cn(
              "flex size-8 items-center justify-center rounded-full transition-colors duration-300",
              typing
                ? "bg-white/10 text-muted"
                : "bg-lime text-canvas shadow-[0_0_20px_rgba(221,252,197,0.28)]",
            )}
          >
            <ArrowUp size={15} aria-hidden="true" />
          </span>
        </div>
      </div>

      <div>
        <div className="mb-3 flex items-center justify-between text-xs">
          <span className="text-faint">Workspace assistant</span>
          <span className="font-mono text-mint tabular-nums">
            {readyCount === TASKS.length
              ? "Blueprint ready · 3 / 3"
              : `Drafting · ${readyCount} / 3`}
          </span>
        </div>
        <ul className="space-y-3">
          {TASKS.map((t, i) => {
            const done = stage >= i + 3;
            const active = stage === i + 2;
            return (
              <li
                key={t}
                className={cn(
                  "relative flex items-center justify-between gap-3 overflow-hidden rounded-xl border px-3.5 py-2.5 text-sm transition-colors duration-300",
                  done
                    ? "border-mint/30 bg-[#0A1712] text-ink"
                    : active
                      ? "border-mint/50 bg-[#0B1C16] text-ink"
                      : "border-white/[0.06] bg-white/[0.02] text-faint",
                )}
              >
                {active && (
                  <span
                    aria-hidden="true"
                    className="a-scan-bar pointer-events-none absolute inset-y-0 left-0 w-1/2 bg-gradient-to-r from-transparent via-mint/15 to-transparent"
                  />
                )}
                <span className="relative flex items-center gap-2.5">
                  <Check
                    size={14}
                    className={cn(
                      "shrink-0 transition-colors",
                      done ? "text-mint" : "text-white/20",
                    )}
                    aria-hidden="true"
                  />
                  {t}
                </span>
                <span
                  className={cn(
                    "relative font-mono text-[11px]",
                    done ? "text-mint" : active ? "text-lime" : "text-faint",
                  )}
                >
                  {done ? "Ready" : active ? "Building..." : "Queued"}
                </span>
              </li>
            );
          })}
        </ul>
      </div>
    </div>
  );
}

function VerifyView({ play }: { play: boolean }) {
  const passedCount = useStepProgress(3, 950, play);
  const allPassed = passedCount === VERIFY_CHECKS.length;

  return (
    <div className="flex h-full flex-col justify-between gap-4">
      <div className="border-b border-white/[0.08] pb-4">
        <div className="flex items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <ShieldCheck size={18} className="shrink-0 text-mint" aria-hidden="true" />
            <div>
              <p className="text-sm font-medium text-ink">Pre-launch verification</p>
              <p className="text-xs text-muted">
                {allPassed
                  ? "Isolated preview · Zero issues found"
                  : `Running sandbox checks · ${passedCount} / 3`}
              </p>
            </div>
          </div>
          <span
            className={cn(
              "rounded-full px-3 py-1 text-xs font-medium transition-colors duration-300",
              allPassed
                ? "bg-lime text-canvas"
                : "border border-white/12 bg-white/[0.04] text-muted",
            )}
          >
            {allPassed ? "Ready to publish" : "Checking..."}
          </span>
        </div>

        <div className="mt-3 h-1 w-full overflow-hidden rounded-full bg-white/[0.08]">
          <div
            className="h-full rounded-full bg-mint transition-all duration-500"
            style={{ width: `${(passedCount / VERIFY_CHECKS.length) * 100}%` }}
          />
        </div>
      </div>

      <ul className="divide-y divide-white/[0.08]">
        {VERIFY_CHECKS.map((item, i) => {
          const passed = i < passedCount;
          const active = i === passedCount;
          return (
            <li
              key={item.title}
              className="relative overflow-hidden py-3.5 transition-opacity duration-300"
              style={{ opacity: passed || active ? 1 : 0.42 }}
            >
              {active && (
                <span
                  aria-hidden="true"
                  className="a-scan-bar pointer-events-none absolute inset-y-0 left-0 w-1/2 bg-gradient-to-r from-transparent via-mint/10 to-transparent"
                />
              )}
              <div className="relative flex items-center justify-between">
                <span className="text-sm font-medium text-ink">{item.title}</span>
                <span
                  className={cn(
                    "inline-flex items-center gap-1 text-xs font-medium",
                    passed ? "text-mint" : active ? "text-lime" : "text-faint",
                  )}
                >
                  {passed && <Check size={13} aria-hidden="true" />}
                  {passed ? "Passed" : active ? "Checking..." : "Queued"}
                </span>
              </div>
              <p className="relative mt-1 text-xs leading-relaxed text-pretty text-muted">
                {item.detail}
              </p>
            </li>
          );
        })}
      </ul>

      <p className="border-t border-white/[0.08] pt-3 text-xs text-faint">
        Every check runs automatically before your app goes live.
      </p>
    </div>
  );
}

const PUBLISH_STEPS = [
  ["Data updates", "Transactional migration · Rollback saved"],
  ["Project files", "Standard React & Node.js source generated"],
  ["Local sandbox", "Isolated preview & API docs live"],
] as const;

const SANDBOX_OUTPUTS = [
  { name: "Frontend app", detail: "React + Vite", readyAt: 3, doneLabel: "Running" },
  { name: "Backend API", detail: "REST + /docs", readyAt: 3, doneLabel: "Running" },
  { name: "Migration journal", detail: "Rollback SQL saved", readyAt: 2, doneLabel: "Recorded" },
  { name: "Project export", detail: "Standard files you own", readyAt: 4, doneLabel: "Ready" },
] as const;

function ServeView({ play }: { play: boolean }) {
  const stage = useStepProgress(5, 780, play);

  return (
    <div className="flex h-full flex-col gap-4">
      <ul className="space-y-1.5 border-b border-white/[0.08] pb-4 text-xs">
        {PUBLISH_STEPS.map(([s, v], i) => {
          const done = stage >= i + 1;
          const active = stage === i;
          return (
            <li
              key={s}
              className={cn(
                "flex items-center justify-between gap-2.5 transition-opacity duration-300",
                done || active ? "opacity-100" : "opacity-35",
              )}
            >
              <span className="flex items-center gap-2.5">
                <Check
                  size={13}
                  className={done ? "text-mint" : "text-white/20"}
                  aria-hidden="true"
                />
                <span className="w-24 font-medium text-ink">{s}</span>
                <span className="text-muted">{v}</span>
              </span>
              <span className="font-mono text-[11px] text-mint">
                {done ? "Done" : active ? "Running..." : "Queued"}
              </span>
            </li>
          );
        })}
      </ul>

      <div
        className="flex-1 transition-opacity duration-500"
        style={{ opacity: stage >= 2 ? 1 : 0.45 }}
      >
        <div className="flex items-center justify-between pb-3 text-xs text-muted">
          <span className="font-medium text-ink">
            Published outputs · Local OS sandbox
          </span>
          <span className="flex items-center gap-1.5 text-mint">
            <span className="size-1.5 rounded-full bg-mint" aria-hidden="true" />
            {stage >= 3 ? "Live" : "Starting..."}
          </span>
        </div>
        {SANDBOX_OUTPUTS.map((item) => {
          const ready = stage >= item.readyAt;
          return (
            <div
              key={item.name}
              className="flex items-center justify-between border-t border-white/[0.08] py-2.5 text-xs"
            >
              <span className="font-medium text-ink">{item.name}</span>
              <span className="text-muted">{item.detail}</span>
              <span
                className={cn(
                  "rounded-full px-2.5 py-0.5 text-[11px] transition-colors duration-300",
                  ready
                    ? "bg-lime/20 text-lime"
                    : "border border-white/10 text-faint",
                )}
              >
                {ready ? item.doneLabel : "Pending"}
              </span>
            </div>
          );
        })}
        {stage >= 4 && (
          <p className="mt-2.5 text-[11px] text-mint">
            Published in local OS sandbox · Instant rollback ready
          </p>
        )}
      </div>
    </div>
  );
}

export function FlowWindow({ step, play }: { step: number; play: boolean }) {
  const View = [PromptView, ModernFlowchart, VerifyView, ServeView][step];

  return (
    <div className="bento-tile flex h-full flex-col overflow-hidden rounded-2xl">
      <div className="flex items-center border-b border-white/[0.08] px-5 py-3">
        <div className="flex items-center gap-2">
          <span className="size-2.5 rounded-full bg-white/15" />
          <span className="size-2.5 rounded-full bg-white/15" />
          <span className="size-2.5 rounded-full bg-white/15" />
          <span className="ml-3 text-xs text-muted">{FILES[step]}</span>
        </div>
      </div>
      <div className="min-h-0 flex-1 p-5">
        <View play={play} key={`${step}-${play ? "play" : "static"}`} />
      </div>
    </div>
  );
}
