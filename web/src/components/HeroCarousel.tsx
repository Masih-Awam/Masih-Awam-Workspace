import { useEffect, useState, type CSSProperties, type KeyboardEvent } from "react";
import { Pause, Play } from "lucide-react";
import { FeaturePanel } from "@/components/FeaturePanel";
import { Icon } from "@/components/icons";
import { CAROUSEL_FEATURES } from "@/data/features";
import { useFeatureCarousel } from "@/lib/useFeatureCarousel";
import { cn } from "@/lib/utils";

interface PanelStyle extends CSSProperties {
  "--x": string;
  "--y": string;
  "--depth": string;
  "--yaw": string;
  "--roll": string;
  "--scale": string;
  "--opacity": string;
  "--dim": string;
  "--saturate": string;
}

function useIsMobile(): boolean {
  const [isMobile, setIsMobile] = useState(
    () => typeof window !== "undefined" && window.innerWidth <= 720,
  );

  useEffect(() => {
    const onResize = () => setIsMobile(window.innerWidth <= 720);
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);

  return isMobile;
}

function panelStyle(
  offset: number,
  layer: number,
  isMobile: boolean,
): PanelStyle {
  const distance = Math.abs(offset);
  const spread = isMobile ? 76 : 67;
  const yStep = isMobile ? 10 : 14;
  const depthStep = isMobile ? 90 : 83;
  const yawStep = isMobile ? 15 : 17;
  const rollStep = isMobile ? 2 : 2.1;
  const opacity = distance >= 3 ? 0 : distance === 2 ? 0.22 : distance === 1 ? 0.58 : 1;
  const dim = distance === 0 ? 1 : distance === 1 ? 0.82 : 0.66;
  const saturate = distance === 0 ? 1 : distance === 1 ? 0.86 : 0.68;
  return {
    "--x": `${offset * spread}%`,
    "--y": `${distance * yStep}px`,
    "--depth": `${-distance * depthStep}px`,
    "--yaw": `${offset * yawStep}deg`,
    "--roll": `${-offset * rollStep}deg`,
    "--scale": `${1 - distance * 0.025}`,
    "--opacity": `${opacity}`,
    "--dim": `${dim}`,
    "--saturate": `${saturate}`,
    zIndex: layer,
  };
}

export function HeroCarousel({ inView }: { inView: boolean }) {
  const { view, paused, select, selectRelative, togglePause } = useFeatureCarousel(inView);
  const isMobile = useIsMobile();

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key !== "ArrowRight" && event.key !== "ArrowLeft") return;
    event.preventDefault();
    selectRelative(event.key === "ArrowRight" ? 1 : -1);
  };

  return (
    <div className="orbit-stage" onKeyDown={handleKeyDown}>
      <div className="orbit" aria-hidden="true" />
      <div className="fan" role="group" aria-label="Product feature previews">
        {CAROUSEL_FEATURES.map((feature, index) => {
          const offset = view.positions[index] ?? 0;
          const hidden = Math.abs(offset) >= 3;
          const active = offset === 0;
          return (
            <div
              key={feature.id}
              role="button"
              className={cn(
                "panel",
                active && "active",
                view.noMotion === index && "no-motion",
              )}
              style={panelStyle(offset, view.layers[index] ?? 17, isMobile)}
              aria-label={feature.title}
              aria-pressed={active}
              aria-hidden={hidden || undefined}
              tabIndex={hidden ? -1 : 0}
              onClick={() => select(index)}
              onKeyDown={(event) => {
                if (event.key !== "Enter" && event.key !== " ") return;
                event.preventDefault();
                select(index);
              }}
            >
              <FeaturePanel feature={feature} />
            </div>
          );
        })}
      </div>

      <div className="feature-tabs" role="group" aria-label="Select feature">
        {CAROUSEL_FEATURES.map((feature, index) => {
          const active = index === view.active;
          return (
            <button
              key={feature.id}
              type="button"
              className={cn(active && "active")}
              aria-pressed={active}
              onClick={() => select(index)}
            >
              <Icon name={feature.id} />
              <span>{feature.label}</span>
            </button>
          );
        })}
      </div>

      <div className="dots" role="group" aria-label="Carousel pages">
        {CAROUSEL_FEATURES.map((feature, index) => {
          const active = index === view.active;
          return (
            <button
              key={feature.id}
              type="button"
              aria-label={feature.label}
              aria-pressed={active}
              aria-current={active ? "true" : undefined}
              className={cn(active && "active")}
              onClick={() => select(index)}
            />
          );
        })}
      </div>

      <button
        type="button"
        className="pause"
        aria-label={paused ? "Play automatic carousel" : "Pause automatic carousel"}
        title={paused ? "Play" : "Pause"}
        onClick={togglePause}
      >
        {paused ? (
          <Play size={11} aria-hidden="true" />
        ) : (
          <Pause size={11} aria-hidden="true" />
        )}
      </button>
    </div>
  );
}
