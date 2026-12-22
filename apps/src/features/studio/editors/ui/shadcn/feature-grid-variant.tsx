import { useEffect, useRef, useState, type ReactNode } from "react";
import { DesignSystemIcon } from "@/components/DesignSystemIcon";
import { cn } from "@/lib/utils";
import { FEATURE_VARIANT_CSS } from "./feature-grid-styles";

const DEFAULT_DASHBOARD_IMG = "https://images.unsplash.com/photo-1551288049-bebda4e38f71?auto=format&fit=crop&w=1400&q=80";
const DEFAULT_CODE_IMG = "https://images.unsplash.com/photo-1555066931-4365d14bab8c?auto=format&fit=crop&w=1400&q=80";
const DEFAULT_WORKSPACE_IMG = "https://images.unsplash.com/photo-1460925895917-afdab827c52f?auto=format&fit=crop&w=1400&q=80";
const DEFAULT_OFFICE_IMG = "https://images.unsplash.com/photo-1497366811353-6870744d04b2?auto=format&fit=crop&w=1400&q=80";

const TAB_PHOTOS = [DEFAULT_DASHBOARD_IMG, DEFAULT_CODE_IMG, DEFAULT_WORKSPACE_IMG];

function unquote(value?: string): string {
  const trimmed = (value ?? "").trim();
  return trimmed.replace(/^"(.*)"$/, "$1");
}

function SpotlightWaveBackdrop({ idPrefix }: { idPrefix: string }) {
  const baseId = `${idPrefix}-wave-base`;
  const r1Id = `${idPrefix}-wave-r1`;
  const r2Id = `${idPrefix}-wave-r2`;
  const r3Id = `${idPrefix}-wave-r3`;
  const blurId = `${idPrefix}-wave-blur`;
  return (
    <div aria-hidden="true" data-spotlight-wave="1">
      <svg viewBox="0 0 900 700" preserveAspectRatio="none" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id={baseId} x1="0%" y1="0%" x2="100%" y2="100%">
            <stop offset="0%" style={{ stopColor: "color-mix(in srgb, var(--primary) 16%, var(--card))" }} />
            <stop offset="48%" style={{ stopColor: "color-mix(in srgb, var(--primary) 54%, var(--card))" }} />
            <stop offset="100%" style={{ stopColor: "color-mix(in srgb, var(--primary) 88%, var(--card))" }} />
          </linearGradient>
          <linearGradient id={r1Id} x1="0%" y1="15%" x2="95%" y2="80%">
            <stop offset="0%" style={{ stopColor: "var(--card)", stopOpacity: 0.72 }} />
            <stop offset="45%" style={{ stopColor: "color-mix(in srgb, var(--primary) 72%, var(--card))", stopOpacity: 0.52 }} />
            <stop offset="100%" style={{ stopColor: "var(--primary)", stopOpacity: 0.92 }} />
          </linearGradient>
          <linearGradient id={r2Id} x1="15%" y1="100%" x2="92%" y2="8%">
            <stop offset="0%" style={{ stopColor: "var(--card)", stopOpacity: 0.88 }} />
            <stop offset="38%" style={{ stopColor: "color-mix(in srgb, var(--primary) 38%, var(--card))", stopOpacity: 0.65 }} />
            <stop offset="100%" style={{ stopColor: "var(--primary)", stopOpacity: 0.95 }} />
          </linearGradient>
          <linearGradient id={r3Id} x1="0%" y1="80%" x2="100%" y2="20%">
            <stop offset="0%" style={{ stopColor: "var(--card)", stopOpacity: 0.92 }} />
            <stop offset="50%" style={{ stopColor: "var(--card)", stopOpacity: 0.16 }} />
            <stop offset="100%" style={{ stopColor: "color-mix(in srgb, var(--primary) 92%, var(--foreground))", stopOpacity: 0.35 }} />
          </linearGradient>
          <filter id={blurId} x="-15%" y="-15%" width="130%" height="130%">
            <feGaussianBlur stdDeviation="20" />
          </filter>
        </defs>
        <rect width="900" height="700" fill={`url(#${baseId})`} />
        <g filter={`url(#${blurId})`}>
          <path d="M-60,640 C160,540 280,190 540,120 C720,72 820,40 960,-20 L960,760 L-60,760 Z" fill={`url(#${r1Id})`} />
          <path d="M80,740 C260,580 440,340 690,210 C800,152 880,115 960,80 L960,760 L80,760 Z" fill={`url(#${r2Id})`} />
          <path d="M-40,180 C180,110 380,-10 620,60 C770,104 860,220 960,280 L960,-40 L-40,-40 Z" fill={`url(#${r3Id})`} />
          <path d="M220,760 C410,610 560,480 960,360 L960,520 C700,600 540,680 420,760 Z" fill={`url(#${r3Id})`} />
        </g>
        <path d="M-40,680 C210,560 400,260 950,60" fill="none" stroke="var(--card)" strokeOpacity="0.45" strokeWidth="18" filter={`url(#${blurId})`} />
        <path d="M180,740 C420,560 620,390 960,265" fill="none" stroke="var(--card)" strokeOpacity="0.52" strokeWidth="26" filter={`url(#${blurId})`} />
      </svg>
    </div>
  );
}

function BrowserFrame({
  src,
  alt,
  urlLabel = "app.workspace.dev",
  wide = false,
}: {
  src: string;
  alt: string;
  urlLabel?: string;
  wide?: boolean;
}) {
  return (
    <div data-fg-browser="1" data-fg-browser-wide={wide ? "1" : undefined}>
      <div data-fg-browser-bar="1">
        <div data-fg-browser-dots="1">
          <span />
          <span />
          <span />
        </div>
        <div data-fg-browser-url="1">{urlLabel}</div>
        <div style={{ width: "2.4rem", flexShrink: 0 }} />
      </div>
      <div data-fg-browser-media="1">
        <img src={src} alt={alt} />
      </div>
    </div>
  );
}

export function StudioFeatureGridView({
  domId,
  className,
  domEditProps,
  featureStyle = "cards-grid",
  eyebrow,
  ctaLabel,
  imageUrl,
  alt,
  onCtaClick,
  children,
}: {
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  featureStyle?: string;
  eyebrow?: string;
  ctaLabel?: string;
  imageUrl?: string;
  alt?: string;
  onCtaClick?: () => void;
  children: ReactNode;
}) {
  const style = featureStyle || "cards-grid";
  const eyebrowText = unquote(eyebrow);
  const altText = unquote(alt) || "Product showcase";
  const [activeTab, setActiveTab] = useState(0);
  const innerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const inner = innerRef.current;
    if (!inner || style !== "interactive-tabs") return;
    const listEl = inner.children[1] as HTMLElement | undefined;
    if (!listEl) return;
    const items = Array.from(listEl.children) as HTMLElement[];
    items.forEach((el, idx) => {
      if (idx === activeTab) el.setAttribute("data-fg-active", "1");
      else el.removeAttribute("data-fg-active");
    });
    const handleClick = (event: MouseEvent) => {
      const target = event.target as HTMLElement | null;
      if (!target) return;
      const idx = items.findIndex((item) => item === target || item.contains(target));
      if (idx >= 0) setActiveTab(idx);
    };
    listEl.addEventListener("click", handleClick);
    return () => listEl.removeEventListener("click", handleClick);
  }, [style, activeTab, children]);

  if (style === "split-spotlight") {
    const label = unquote(ctaLabel) || "See pricing";
    return (
      <div {...domEditProps} id={domId} data-feature-grid="1" data-feature-style="split-spotlight" className={cn(className, "bg-transparent")}>
        <style data-ma-feature-grid-css="1">{FEATURE_VARIANT_CSS}</style>
        <div data-feature-spotlight-card="1">
          <SpotlightWaveBackdrop idPrefix={`st-${domId || "fg"}`} />
          <div data-spotlight-copy="1">
            <span data-spotlight-eyebrow-plain="1">{eyebrowText || "Plus and Pro"}</span>
            <div data-spotlight-main="1">
              <div data-feature-grid-inner="1">{children}</div>
              <button
                type="button"
                data-slot="button"
                data-spotlight-cta="1"
                onClick={(e) => {
                  if (!onCtaClick) return;
                  e.stopPropagation();
                  onCtaClick();
                }}
              >
                <span>{label}</span>
                <DesignSystemIcon name="chevron-right" className="size-4" />
              </button>
            </div>
            <div aria-hidden="true" style={{ height: "0.25rem" }} />
          </div>
          <div data-spotlight-stage="1">
            <BrowserFrame src={imageUrl || DEFAULT_DASHBOARD_IMG} alt={altText} urlLabel="studio.workspace.dev" />
          </div>
        </div>
      </div>
    );
  }

  if (style === "centered-screenshot") {
    return (
      <div {...domEditProps} id={domId} data-feature-grid="1" data-feature-style="centered-screenshot" className={className}>
        <style data-ma-feature-grid-css="1">{FEATURE_VARIANT_CSS}</style>
        <div data-fg-centered-grid="1">
          {eyebrowText ? (
            <div data-fg-eyebrow-wrap="1">
              <span data-fg-eyebrow="1">{eyebrowText}</span>
            </div>
          ) : null}
          <div data-feature-grid-inner="1">{children}</div>
          <BrowserFrame src={imageUrl || DEFAULT_WORKSPACE_IMG} alt={altText} urlLabel="overview.workspace.dev" wide />
        </div>
      </div>
    );
  }

  if (style === "split-checklist") {
    return (
      <div {...domEditProps} id={domId} data-feature-grid="1" data-feature-style="split-checklist" className={className}>
        <style data-ma-feature-grid-css="1">{FEATURE_VARIANT_CSS}</style>
        <div data-fg-split-shell="1">
          <div data-fg-photo-mat="1">
            <img src={imageUrl || DEFAULT_OFFICE_IMG} alt={altText} />
          </div>
          <div data-feature-grid-inner="1">{children}</div>
        </div>
      </div>
    );
  }

  if (style === "interactive-tabs") {
    const activePhoto = imageUrl || TAB_PHOTOS[activeTab % TAB_PHOTOS.length];
    return (
      <div {...domEditProps} id={domId} data-feature-grid="1" data-feature-style="interactive-tabs" className={className}>
        <style data-ma-feature-grid-css="1">{FEATURE_VARIANT_CSS}</style>
        <div data-fg-tabs-shell="1">
          <div ref={innerRef} data-feature-grid-inner="1">{children}</div>
          <div data-fg-tabs-preview="1">
            <BrowserFrame src={activePhoto} alt={altText} urlLabel={`feature-0${(activeTab % 3) + 1}.workspace.dev`} />
            <div data-fg-tabs-footer="1">
              <span>Preview 0{(activeTab % 3) + 1} / 03</span>
              <div data-fg-dots="1">
                {TAB_PHOTOS.map((_, idx) => (
                  <button
                    key={idx}
                    type="button"
                    aria-label={`Show feature preview ${idx + 1}`}
                    data-fg-dot="1"
                    data-active={activeTab % 3 === idx ? "1" : undefined}
                    onClick={(e) => {
                      e.stopPropagation();
                      setActiveTab(idx);
                    }}
                  />
                ))}
              </div>
            </div>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div {...domEditProps} id={domId} data-feature-grid="1" data-feature-style={style} className={className}>
      <style data-ma-feature-grid-css="1">{FEATURE_VARIANT_CSS}</style>
      <div data-feature-grid-inner="1">{children}</div>
    </div>
  );
}
