import { type PointerEvent, useState } from "react";
import { ChevronRight } from "lucide-react";
import { HeroEclipseGlobe } from "@/components/HeroEclipseGlobe";
import { Button } from "@/components/ui/button";
import { GITHUB_URL, HERO_ZOOM_LEVELS } from "@/data/site";

export function HeroSection() {
  const [depth, setDepth] = useState(0);

  const handleAdvance = () => {
    setDepth((prev) => (prev + 1) % HERO_ZOOM_LEVELS.length);
  };

  const handlePointerMove = (e: PointerEvent<HTMLElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const gx = Math.min(1, Math.max(0, (e.clientX - rect.left) / Math.max(rect.width, 1)));
    const gy = Math.min(1, Math.max(0, (e.clientY - rect.top) / Math.max(rect.height, 1)));

    e.currentTarget.style.setProperty("--gx", gx.toFixed(3));
    e.currentTarget.style.setProperty("--gy", gy.toFixed(3));
  };

  const handlePointerLeave = (e: PointerEvent<HTMLElement>) => {
    e.currentTarget.style.setProperty("--gx", "0.66");
    e.currentTarget.style.setProperty("--gy", "0.44");
  };

  return (
    <section
      id="top"
      onPointerMove={handlePointerMove}
      onPointerLeave={handlePointerLeave}
      className="hero-eclipse-stage relative overflow-hidden"
    >
      {/* Quiet, monumental hero copy inside continuous architectural rails */}
      <div className="pointer-events-none relative z-20 mx-auto max-w-6xl border-x border-white/[0.06] px-6 pt-20 pb-28 lg:px-10 lg:pt-28 lg:pb-36">
        <div className="pointer-events-auto max-w-xl">
          <h1 className="text-[clamp(2.85rem,5.2vw,4.6rem)] font-medium leading-[1.03] tracking-[-0.038em] text-ink">
            Turn ideas into{" "}
            <br />
            real software.
          </h1>
          <p className="mt-5 max-w-md text-[16px] font-light leading-[1.6] text-muted md:text-[17px]">
            Describe what you need, shape it visually, and publish.
            <br />
            One local-first workspace for software you actually own.
          </p>

          <div className="mt-8 flex flex-wrap items-center gap-3">
            <Button asChild>
              <a href="#walkthrough">See it work</a>
            </Button>
            <Button asChild variant="outline">
              <a href={GITHUB_URL} target="_blank" rel="noopener noreferrer">
                View on GitHub
                <ChevronRight size={14} aria-hidden="true" />
              </a>
            </Button>
          </div>
        </div>
      </div>

      {/* Interactive semantic-zoom emerald Earth globe */}
      <HeroEclipseGlobe depth={depth} onAdvance={handleAdvance} />

      {/* Soft bottom dissolve so Hero blends seamlessly into One connected workspace */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-x-0 bottom-0 z-10 h-24 bg-gradient-to-t from-canvas via-canvas/75 to-transparent"
      />
    </section>
  );
}
