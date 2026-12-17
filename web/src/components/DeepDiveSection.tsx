import { useState } from "react";
import { Plus } from "lucide-react";
import { FAQS, TECHNICAL_DETAILS } from "@/data/site";
import { cn } from "@/lib/utils";

export function DeepDiveSection() {
  const [tab, setTab] = useState<"faq" | "tech">("faq");
  const items = tab === "faq" ? FAQS : TECHNICAL_DETAILS;

  return (
    <section
      id="details"
      className="mx-auto max-w-6xl border-x border-t border-white/[0.06] bg-canvas px-6 py-20 lg:px-10 lg:py-24"
    >
      <div className="grid gap-10 lg:grid-cols-[4fr_8fr] lg:gap-14">
        <div>
          <h2 className="text-[clamp(2rem,3.6vw,3rem)] font-medium leading-[1.08] tracking-[-0.03em] text-balance text-ink">
            Questions &amp; specs.
          </h2>

          <div
            role="tablist"
            aria-label="Details category"
            className="mt-6 inline-flex gap-1.5 rounded-full border border-white/10 bg-surface p-1.5"
          >
            <button
              type="button"
              role="tab"
              aria-selected={tab === "faq"}
              onClick={() => setTab("faq")}
              className={cn(
                "cursor-pointer rounded-full px-4 py-1.5 text-xs font-medium transition-colors",
                tab === "faq"
                  ? "bg-lime text-canvas"
                  : "text-muted hover:text-ink",
              )}
            >
              FAQ
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === "tech"}
              onClick={() => setTab("tech")}
              className={cn(
                "cursor-pointer rounded-full px-4 py-1.5 text-xs font-medium transition-colors",
                tab === "tech"
                  ? "bg-lime text-canvas"
                  : "text-muted hover:text-ink",
              )}
            >
              Technical
            </button>
          </div>
        </div>

        <div className="divide-y divide-white/[0.08] border-y border-white/[0.08]">
          {items.map((item) => (
            <details key={item.q} className="group py-5">
              <summary className="flex cursor-pointer list-none items-center justify-between gap-4 text-base font-medium text-ink [&::-webkit-details-marker]:hidden">
                {item.q}
                <Plus
                  size={16}
                  className="shrink-0 text-mint transition-transform duration-200 group-open:rotate-45"
                  aria-hidden="true"
                />
              </summary>
              <p className="mt-3 text-sm leading-relaxed text-pretty text-muted">
                {item.a}
              </p>
            </details>
          ))}
        </div>
      </div>
    </section>
  );
}
