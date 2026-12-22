import { useEffect, useState } from "react";
import { FlowWindow } from "@/components/FlowWindow";
import { WALKTHROUGH_STEPS } from "@/data/site";
import { cn } from "@/lib/utils";

const STEP_DURATIONS_MS = [5600, 5200, 4600, 5400] as const;

export function WalkthroughSection() {
  const [active, setActive] = useState(0);

  useEffect(() => {
    const id = window.setTimeout(() => {
      setActive((prev) => (prev + 1) % WALKTHROUGH_STEPS.length);
    }, STEP_DURATIONS_MS[active]);
    return () => window.clearTimeout(id);
  }, [active]);

  return (
    <section
      id="walkthrough"
      className="mx-auto max-w-6xl border-x border-t border-white/[0.06] bg-canvas"
    >
      {/* Better Stack-style architectural hatched divider */}
      <div
        aria-hidden="true"
        className="section-hatch h-5 border-b border-white/[0.06]"
      />

      <div className="px-6 py-20 lg:px-10 lg:py-24">
        <h2 className="text-[clamp(2rem,3.6vw,3rem)] font-medium leading-[1.08] tracking-[-0.03em] text-balance text-ink">
          Watch one app take shape.
        </h2>
        <p className="mt-2 max-w-2xl text-base font-light text-muted">
          Describe in plain words, refine visually, verify, and ship in one
          workspace.
        </p>

        {/* Attached folder-style tab strip */}
        <div
          role="tablist"
          aria-label="Walkthrough steps"
          className="mt-8 inline-flex flex-wrap items-center gap-1 rounded-t-xl border border-b-0 border-white/[0.09] bg-[#070C0A] p-1.5"
        >
          {WALKTHROUGH_STEPS.map((step, i) => {
            const selected = active === i;
            return (
              <button
                key={step.label}
                type="button"
                role="tab"
                aria-selected={selected}
                onClick={() => setActive(i)}
                className={cn(
                  "cursor-pointer rounded-lg px-3.5 py-1.5 text-xs font-medium transition-colors",
                  selected
                    ? "bg-[#0E1915] text-ink"
                    : "text-muted hover:text-ink",
                )}
              >
                <span
                  className={cn(
                    "mr-1.5 font-mono tabular-nums",
                    selected ? "text-mint" : "text-faint",
                  )}
                >
                  0{i + 1} ·
                </span>{" "}
                {step.label}
              </button>
            );
          })}
        </div>

        {/* Luminous obsidian-emerald rimmed showcase frame */}
        <div className="stage-emerald-rim rounded-b-2xl rounded-tr-2xl p-3 sm:p-5">
          <div className="h-[470px]">
            <FlowWindow step={active} play />
          </div>
        </div>

        {/* Better Stack 4-column typographic breakdown strip underneath */}
        <div className="mt-8 grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-4">
          {WALKTHROUGH_STEPS.map((step, i) => {
            const selected = active === i;
            return (
              <button
                key={step.label}
                type="button"
                onClick={() => setActive(i)}
                className="relative cursor-pointer border-t border-white/[0.08] pt-4 text-left transition-colors hover:border-white/20"
              >
                {selected && (
                  <span
                    key={`progress-${active}`}
                    aria-hidden="true"
                    className="a-walkthrough-progress absolute inset-x-0 -top-px h-[2px] bg-mint"
                    style={{ animationDuration: `${STEP_DURATIONS_MS[active]}ms` }}
                  />
                )}
                <p className="text-sm font-medium text-ink">
                  <span
                    className={cn(
                      "mr-2 font-mono text-xs tabular-nums",
                      selected ? "text-mint" : "text-faint",
                    )}
                  >
                    0{i + 1}
                  </span>{" "}
                  {step.title}
                </p>
                <p className="mt-1.5 text-xs leading-relaxed text-pretty text-muted">
                  {step.summary}
                </p>
              </button>
            );
          })}
        </div>
      </div>
    </section>
  );
}
