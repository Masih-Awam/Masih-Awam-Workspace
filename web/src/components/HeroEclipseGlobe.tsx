import type { CSSProperties } from "react";
import { HERO_ZOOM_LEVELS } from "@/data/site";

type HeroEclipseGlobeProps = {
  depth: number;
  onAdvance: () => void;
};

function layerTransitionStyle(
  targetDepth: number,
  currentDepth: number,
): CSSProperties {
  if (currentDepth === targetDepth) {
    return {
      transformOrigin: "68% 58%",
      opacity: 1,
      transform: "scale(1)",
    };
  }
  return {
    transformOrigin: "68% 58%",
    opacity: 0,
    transform: "scale(1.42)",
  };
}

export function HeroEclipseGlobe({ depth, onAdvance }: HeroEclipseGlobeProps) {
  const currentLevel = HERO_ZOOM_LEVELS[depth];

  return (
    <>
      {/* 4 photorealistic nocturnal Earth zoom layers */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 overflow-hidden"
      >
        {HERO_ZOOM_LEVELS.map((level, idx) =>
          idx <= depth ? (
            <div
              key={level.id}
              className="hero-zoom-layer absolute inset-0"
              style={layerTransitionStyle(idx, depth)}
            >
              <img
                src={level.src}
                alt={level.alt}
                fetchPriority={idx === 0 ? "high" : "auto"}
                decoding="async"
                className="h-full w-full object-cover object-center"
              />
            </div>
          ) : null,
        )}

        {/* Left scrim ensures crisp white typography readability across all zoom depths */}
        <div className="absolute inset-0 bg-gradient-to-r from-canvas via-canvas/70 to-transparent lg:w-[58%]" />
      </div>

      {/* Normal button-click pointer cursor over the clickable Earth area */}
      <button
        type="button"
        data-testid="hero-globe-trigger"
        aria-label={currentLevel.hint}
        onClick={onAdvance}
        className="absolute inset-0 z-10 cursor-pointer bg-transparent focus-visible:outline-mint"
      />
    </>
  );
}
