export function BrandMark({ className = "h-8 w-8" }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 32 32"
      fill="none"
      className={className}
      aria-hidden="true"
    >
      <rect
        x="1"
        y="1"
        width="30"
        height="30"
        rx="8"
        fill="currentColor"
        fillOpacity="0.06"
        stroke="currentColor"
        strokeOpacity="0.38"
        strokeWidth="1.5"
      />
      <text
        x="16"
        y="16.6"
        textAnchor="middle"
        dominantBaseline="central"
        fill="currentColor"
        fontFamily='"Plus Jakarta Sans", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif'
        fontSize="8.8"
        fontWeight="700"
        letterSpacing="-0.03em"
      >
        0...n
      </text>
    </svg>
  );
}
