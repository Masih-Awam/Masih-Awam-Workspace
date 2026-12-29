import { useEffect, useState } from "react";
import { BrandMark } from "@/components/BrandMark";
import { cn } from "@/lib/utils";
import { CAROUSEL_INTERVAL_MS, LOGIN_SHOWCASE_SLIDES } from "./login-showcase-slides";

/** Infinite auto-looping editorial showcase for the left-hand split panel on the login screen. */
export function LoginShowcaseCarousel() {
  const [activeIndex, setActiveIndex] = useState(0);
  const total = LOGIN_SHOWCASE_SLIDES.length;
  const activeSlide = LOGIN_SHOWCASE_SLIDES[activeIndex] ?? LOGIN_SHOWCASE_SLIDES[0];

  useEffect(() => {
    const timer = window.setInterval(() => {
      setActiveIndex((current) => (current + 1) % total);
    }, CAROUSEL_INTERVAL_MS);
    return () => window.clearInterval(timer);
  }, [total]);

  return (
    <aside
      aria-label="Workspace highlights"
      className="relative hidden flex-col justify-between overflow-hidden border-r border-border bg-card p-10 text-foreground dark:bg-background dark:text-white lg:flex"
    >
      {LOGIN_SHOWCASE_SLIDES.map((slide, index) =>
        index === activeIndex || index === 0 ? (
          <img
            key={slide.id}
            src={slide.image}
            alt=""
            aria-hidden="true"
            loading={index === 0 ? "eager" : "lazy"}
            decoding="async"
            className={cn(
              "pointer-events-none absolute inset-0 size-full object-cover transition-opacity duration-700 motion-reduce:transition-none",
              index === activeIndex ? "opacity-15 dark:opacity-85" : "opacity-0",
            )}
          />
        ) : null,
      )}

      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 bg-gradient-to-t from-card via-card/80 to-card/40 dark:hidden"
      />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 hidden bg-gradient-to-t from-background via-background/45 to-background/70 dark:block"
      />

      <div className="relative z-10 flex items-center gap-3">
        <BrandMark className="size-8" />
        <span className="font-medium tracking-[-0.02em]">Masih Awam Workspace</span>
      </div>

      <div className="relative z-10 max-w-md space-y-5">
        <div key={activeSlide.id} aria-live="polite" className="space-y-3">
          <p className="text-[11px] font-medium tracking-[0.14em] uppercase text-primary">
            {activeSlide.eyebrow}
          </p>
          <h2 className="text-4xl font-medium leading-[1.06] tracking-[-0.035em] text-foreground">
            {activeSlide.title}
          </h2>
          <p className="min-h-[3rem] text-sm leading-relaxed text-muted-foreground">
            {activeSlide.description}
          </p>
        </div>

        <div className="flex items-center gap-2 pt-2" role="group" aria-label="Slide indicators">
          {LOGIN_SHOWCASE_SLIDES.map((slide, index) => {
            const active = index === activeIndex;
            return (
              <button
                key={slide.id}
                type="button"
                onClick={() => setActiveIndex(index)}
                aria-label={`Go to slide ${index + 1} of ${total}`}
                aria-current={active ? "true" : undefined}
                className={cn(
                  "h-1.5 rounded-full transition-all duration-300 focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none",
                  active ? "w-6 bg-primary" : "w-2 bg-foreground/20 hover:bg-foreground/40",
                )}
              />
            );
          })}
        </div>
      </div>
    </aside>
  );
}
