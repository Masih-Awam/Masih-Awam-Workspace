import type { ReactNode } from "react";

export function MasihAwamLogoMark({ className = "size-8" }: { className?: string }) {
  return (
    <span
      className={className}
      aria-hidden="true"
      style={{
        display: "inline-flex",
        alignItems: "center",
        justifyContent: "center",
        borderRadius: "var(--ds-radius, var(--radius, 0.5rem))",
        border: "1.5px solid color-mix(in srgb, var(--brand-mark, var(--primary)) 45%, transparent)",
        backgroundColor: "color-mix(in srgb, var(--brand-mark, var(--primary)) 8%, transparent)",
      }}
    >
      <svg viewBox="0 0 32 32" fill="none" className="size-full">
        <text
          x="16"
          y="16.5"
          textAnchor="middle"
          dominantBaseline="central"
          fill="var(--brand-mark, var(--primary))"
          fontSize="9"
          fontWeight="700"
          letterSpacing="-0.03em"
          style={{ fontFamily: "var(--ds-font-sans, var(--font-sans, inherit))" }}
        >
          0...n
        </text>
      </svg>
    </span>
  );
}

export function RuntimeBrandView({
  domId,
  className,
  logoUrl,
  logoTint = "none",
  brandTitle,
  brandSubtitle,
  extraChildren,
}: {
  domId?: string;
  className: string;
  logoUrl: string;
  logoTint?: string;
  brandTitle: string;
  brandSubtitle: string;
  extraChildren: ReactNode;
}) {
  let logoNode: ReactNode;
  if (!logoUrl) {
    logoNode = (
      <div
        data-brand-logo="default"
        className="flex size-8 shrink-0 items-center justify-center"
      >
        <MasihAwamLogoMark className="size-8" />
      </div>
    );
  } else if (logoTint === "primary" || logoTint === "foreground") {
    const safeUrl = logoUrl.replace(/"/g, '\\"');
    logoNode = (
      <div
        data-brand-logo="tinted"
        role="img"
        aria-label={`${brandTitle} logo`}
        className="size-8 shrink-0"
        style={{
          backgroundColor: logoTint === "foreground" ? "var(--brand-fg, var(--foreground))" : "var(--brand-mark, var(--primary))",
          WebkitMaskImage: `url("${safeUrl}")`,
          maskImage: `url("${safeUrl}")`,
          WebkitMaskRepeat: "no-repeat",
          maskRepeat: "no-repeat",
          WebkitMaskPosition: "center",
          maskPosition: "center",
          WebkitMaskSize: "contain",
          maskSize: "contain",
        }}
      />
    );
  } else {
    logoNode = (
      <img
        data-brand-logo="custom"
        src={logoUrl}
        alt={`${brandTitle} logo`}
        className="size-8 shrink-0 rounded-lg object-contain"
      />
    );
  }

  return (
    <div id={domId} data-app-brand="1" className={className}>
      {logoNode}
      <div className="flex min-w-0 flex-col">
        <span className="truncate text-sm leading-tight font-semibold text-foreground" style={{ color: "var(--brand-fg, var(--foreground))" }}>{brandTitle}</span>
        {brandSubtitle ? (
          <span className="truncate text-[11px] text-muted-foreground" style={{ color: "var(--brand-muted, var(--muted-foreground))" }}>
            {brandSubtitle}
          </span>
        ) : null}
      </div>
      {extraChildren}
    </div>
  );
}
