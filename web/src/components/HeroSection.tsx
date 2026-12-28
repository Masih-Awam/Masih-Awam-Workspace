import { useRef, type PointerEvent } from "react";
import { HeroCarousel } from "@/components/HeroCarousel";
import { Icon } from "@/components/icons";
import { Navbar } from "@/components/Navbar";
import { Button } from "@/components/ui/button";
import { GITHUB_URL } from "@/data/site";
import {
  useInView,
  usePrefersReducedMotion,
  useScrollParallax,
} from "@/lib/hooks";
import { useLatestRelease } from "@/lib/release";
import { cn } from "@/lib/utils";
import "@/styles/carousel.css";
import "@/styles/hero.css";

export function HeroSection() {
  const heroRef = useRef<HTMLElement>(null);
  const reducedMotion = usePrefersReducedMotion();
  const inView = useInView(heroRef, 0.12);
  const release = useLatestRelease();
  useScrollParallax(heroRef, "--scene-scroll", "hero", !reducedMotion);

  const downloadLabel =
    release.status === "ready" ? `Download ${release.release.tag}` : "Download";

  const handlePointerMove = (event: PointerEvent<HTMLElement>) => {
    if (reducedMotion || !heroRef.current) return;
    const rect = heroRef.current.getBoundingClientRect();
    const x = ((event.clientX - rect.left) / Math.max(rect.width, 1) - 0.5) * -12;
    const y = ((event.clientY - rect.top) / Math.max(rect.height, 1) - 0.5) * -10;
    heroRef.current.style.setProperty("--mx", `${x}px`);
    heroRef.current.style.setProperty("--my", `${y}px`);
  };

  const handlePointerLeave = () => {
    if (!heroRef.current) return;
    heroRef.current.style.setProperty("--mx", "0px");
    heroRef.current.style.setProperty("--my", "0px");
  };

  return (
    <section
      ref={heroRef}
      id="top"
      className={cn("hero", inView && "scene-active")}
      aria-label="Workspace introduction"
      onPointerMove={handlePointerMove}
      onPointerLeave={handlePointerLeave}
    >
      <div className="scene" aria-hidden="true">
        <img
          src="/assets/hero.webp"
          alt=""
          width={1672}
          height={941}
          fetchPriority="high"
        />
      </div>

      <Navbar />

      <div className="hero-copy wrap">
        <h1>
          Build software{" "}
          <br />
          in one{" "}
          <br />
          <span>workspace.</span>
        </h1>
        <p>
          Use AI agents, visual editors and source code in a local development
          environment.
        </p>
        <div className="ctas">
          <Button asChild className="hero-download">
            <a href="#download">
              <Icon name="download" />
              {downloadLabel}
            </a>
          </Button>
          <Button asChild variant="outline">
            <a href={GITHUB_URL} target="_blank" rel="noopener noreferrer">
              <Icon name="github" />
              View on GitHub
            </a>
          </Button>
        </div>
        <div className="platform-note">
          <Icon name="windows" />
          <Icon name="linux" />
          <Icon name="apple" />
          <i aria-hidden="true" />
          <span>Windows, Linux, macOS</span>
        </div>
      </div>

      <HeroCarousel inView={inView} />
    </section>
  );
}
