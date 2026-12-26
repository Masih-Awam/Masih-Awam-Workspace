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
      className="relative hidden flex-col justify-between overflow-hidden border-r border-border bg-[#020202] p-10 text-white lg:col-span-6 lg:flex"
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
              index === activeIndex ? "opacity-85" : "opacity-0",
            )}
          />
        ) : null,
      )}

      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 bg-gradient-to-t from-[#020202] via-[#020202]/45 to-[#020202]/70"
      />

      <div className="relative z-10 flex items-center gap-3">
        <BrandMark className="size-8 text-white" />
        <span className="font-medium tracking-[-0.02em]">Masih Awam Workspace</span>
      </div>

      <div className="relative z-10 max-w-md space-y-5">
        <div key={activeSlide.id} aria-live="polite" className="space-y-3">
          <p className="text-[11px] font-medium tracking-[0.14em] uppercase text-[#74E3AD]">
            {activeSlide.eyebrow}
          </p>
          <h2 className="text-4xl font-medium leading-[1.06] tracking-[-0.035em] text-white">
            {activeSlide.title}
          </h2>
          <p className="min-h-[3rem] text-sm leading-relaxed text-[#A6B4AE]">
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
                  "h-1.5 rounded-full transition-all duration-300 focus-visible:ring-1 focus-visible:ring-[#74E3AD] focus-visible:outline-none",
                  active ? "w-6 bg-[#74E3AD]" : "w-2 bg-white/25 hover:bg-white/45",
                )}
              />
            );
          })}
        </div>
      </div>
    </aside>
  );
}
