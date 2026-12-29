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
        <rect width="32" height="32" rx="5" fill={`color-mix(in srgb, ${ink} 10%, transparent)`} />
        <rect x="3.6" y="9.6" width="6" height="12.4" rx="3" stroke={ink} strokeWidth="2" />
        <rect x="5.9" y="13.6" width="1.4" height="4.4" rx="0.7" fill={ink} />
        <circle cx="13.4" cy="21" r="1.15" fill={ink} />
        <circle cx="16.4" cy="21" r="1.15" fill={ink} />
        <circle cx="19.4" cy="21" r="1.15" fill={ink} />
        <path d="M23.2 12.6V22M23.2 15.2C23.4 13.4 24.7 12.6 26.2 12.6C28 12.6 28.9 13.7 28.9 15.6V22" stroke={ink} strokeWidth="2" strokeLinecap="butt" strokeLinejoin="round" />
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
