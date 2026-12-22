import type { CSSProperties } from "react";
import { useEffect, useRef, useState } from "react";

function safeMediaUrl(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return "";
  if (/^(https?:\/\/|\/|assets\/|blob:)/i.test(trimmed)) return trimmed;
  return "";
}

export function VideoPreviewNode({
  domEditProps,
  domId,
  motion,
  style,
  src,
  poster,
  autoPlay,
  muted,
  loop,
  controls,
  ariaLabel,
  isPreview,
  className,
}: {
  domEditProps: Record<string, unknown>;
  domId?: string;
  motion?: string;
  style?: CSSProperties;
  src: string;
  poster?: string;
  autoPlay: boolean;
  muted: boolean;
  loop: boolean;
  controls: boolean;
  ariaLabel?: string;
  isPreview: boolean;
  className: string;
}) {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const [reducedMotion, setReducedMotion] = useState(() =>
    typeof window !== "undefined" && typeof window.matchMedia === "function"
      ? window.matchMedia("(prefers-reduced-motion: reduce)").matches
      : false,
  );

  useEffect(() => {
    const mq = typeof window !== "undefined" && typeof window.matchMedia === "function"
      ? window.matchMedia("(prefers-reduced-motion: reduce)")
      : null;
    if (!mq) return;
    const onChange = (e: MediaQueryListEvent) => {
      setReducedMotion(e.matches);
      if (e.matches) videoRef.current?.pause();
    };
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);

  const safeSrc = safeMediaUrl(src);
  const safePoster = poster ? safeMediaUrl(poster) : "";
  if (!safeSrc) {
    return (
      <div
        {...domEditProps}
        id={domId}
        className={`flex min-h-24 items-center justify-center rounded-md border border-dashed bg-muted/40 p-4 text-xs text-muted-foreground ${className}`}
      >
        Video source missing
      </div>
    );
  }

  const videoStyle: CSSProperties | undefined = safePoster
    ? {
        ...style,
        backgroundImage: `url("${safePoster}")`,
        backgroundSize: "cover",
        backgroundPosition: "center",
      }
    : style;

  return (
    <video
      {...domEditProps}
      ref={videoRef}
      id={domId}
      data-motion={motion || undefined}
      style={videoStyle}
      src={safeSrc}
      poster={safePoster || undefined}
      autoPlay={isPreview && autoPlay && !reducedMotion}
      muted={muted || autoPlay}
      loop={loop}
      controls={controls}
      playsInline
      preload="metadata"
      aria-label={ariaLabel || undefined}
      aria-hidden={ariaLabel ? undefined : true}
      className={className}
    />
  );
}
