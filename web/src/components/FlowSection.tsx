import { useEffect, useRef, useState } from "react";
import { FlowWindow } from "@/components/FlowWindow";
import { FLOW_STEPS } from "@/data/site";
import { cn } from "@/lib/utils";

export function FlowSection() {
  const [active, setActive] = useState(0);
  const blocks = useRef<(HTMLLIElement | null)[]>([]);

  useEffect(() => {
    const io = new IntersectionObserver(
      (entries) => {
        for (const e of entries) {
          if (e.isIntersecting) setActive(Number(e.target.getAttribute("data-step")));
        }
      },
      { rootMargin: "-45% 0px -45% 0px" },
    );
    blocks.current.forEach((el) => el && io.observe(el));
    return () => io.disconnect();
  }, []);

  return (
    <section id="flow" className="border-t border-line px-5 pt-24 pb-12">
      <div className="mx-auto max-w-6xl">
        <h2 className="max-w-2xl text-3xl font-semibold tracking-tight text-balance md:text-5xl">
          One flow, from idea to running app
        </h2>
        <p className="mt-4 max-w-2xl text-muted">
          Low-code speed with AI, and without the lock-in. Scroll to watch a
          prompt become a live app.
        </p>

        <div className="mt-16 lg:grid lg:grid-cols-[5fr_7fr] lg:gap-16">
          <ol>
            {FLOW_STEPS.map((s, i) => (
              <li
                key={s.title}
                data-step={i}
                ref={(el) => {
                  blocks.current[i] = el;
                }}
                className={cn(
                  "mb-16 border-l-2 pl-6 transition-colors duration-300 lg:mb-0 lg:flex lg:min-h-[75vh] lg:flex-col lg:justify-center",
                  active === i ? "border-accent" : "border-line",
                )}
              >
                <div
                  className={cn(
                    "transition-opacity duration-300 lg:py-10",
                    active === i ? "opacity-100" : "lg:opacity-40",
                  )}
                >
                  <span className="font-mono text-xs text-accent">
                    0{i + 1} / {s.label}
                  </span>
                  <h3 className="mt-3 text-2xl font-semibold">{s.title}</h3>
                  <p className="mt-3 max-w-md leading-relaxed text-muted">{s.body}</p>
                </div>
                <div className="mt-6 h-[26rem] lg:hidden">
                  <FlowWindow step={i} play={active === i} />
                </div>
              </li>
            ))}
          </ol>

          <div className="hidden lg:block">
            <div className="sticky top-24 h-[min(36rem,calc(100vh-8rem))]">
              <FlowWindow step={active} play />
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
