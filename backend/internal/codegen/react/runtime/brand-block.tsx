import type { ReactNode } from "react";

export function MasihAwamLogoMark({ className = "size-8" }: { className?: string }) {
  const ink = "var(--brand-mark, var(--primary))";
  return (
    <span
      className={className}
      aria-hidden="true"
      style={{
        display: "inline-flex",
        alignItems: "center",
        justifyContent: "center",
        borderRadius: "var(--ds-radius, var(--radius, 0.5rem))",
      }}
    >
      <svg viewBox="0 0 32 32" fill="none" className="size-full">
        <rect x="1" y="1" width="30" height="30" rx="8" fill={ink} fillOpacity="0.06" stroke={ink} strokeOpacity="0.45" strokeWidth="1.5" />
        <text x="16" y="16.5" textAnchor="middle" dominantBaseline="central" fill={ink} fontSize="8.8" fontWeight="700" letterSpacing="-0.03em" style={{ fontFamily: 'var(--font-brand, var(--font-sans, "Plus Jakarta Sans", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif))' }}>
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
