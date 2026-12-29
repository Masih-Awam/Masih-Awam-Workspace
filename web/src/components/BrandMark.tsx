export function BrandMark({ className = "h-8 w-8" }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 32 32"
      fill="none"
      className={className}
      aria-hidden="true"
      focusable="false"
    >
      <rect
        x="1"
        y="1"
        width="30"
        height="30"
        rx="8"
        fill="var(--brand-accent)"
        fillOpacity="0.06"
        stroke="var(--brand-accent)"
        strokeOpacity="0.45"
        strokeWidth="1.5"
      />
      <text
        x="16"
        y="16.5"
        textAnchor="middle"
        dominantBaseline="central"
        fill="var(--brand-accent)"
        fontSize="8.8"
        fontWeight="700"
        letterSpacing="-0.03em"
        style={{ fontFamily: "var(--font-brand)" }}
      >
        0...n
      </text>
    </svg>
  );
}
