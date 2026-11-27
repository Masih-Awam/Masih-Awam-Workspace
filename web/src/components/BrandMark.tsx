export function BrandMark({ className = "h-8 w-8" }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 32 32"
      fill="none"
      className={className}
      aria-hidden="true"
    >
      <rect
        x="0.5"
        y="0.5"
        width="31"
        height="31"
        stroke="currentColor"
        strokeOpacity="0.22"
        strokeWidth="1"
      />
      {/* Dotted 0 */}
      <rect
        x="5"
        y="12.3"
        width="4.4"
        height="7.4"
        rx="2.2"
        stroke="currentColor"
        strokeWidth="1.25"
      />
      <rect
        x="6.65"
        y="14.9"
        width="1.1"
        height="2.2"
        rx="0.55"
        fill="currentColor"
      />
      {/* Three baseline dots (...) */}
      <circle cx="13" cy="19.45" r="0.85" fill="currentColor" />
      <circle cx="16" cy="19.45" r="0.85" fill="currentColor" />
      <circle cx="19" cy="19.45" r="0.85" fill="currentColor" />
      {/* Geometric monospace n */}
      <path
        d="M22.6 14.1V20.3M22.6 15.9C22.8 14.7 23.7 14.25 24.8 14.25C26.15 14.25 27 15.05 27 16.4V20.3"
        stroke="currentColor"
        strokeWidth="1.25"
        strokeLinecap="butt"
        strokeLinejoin="round"
      />
    </svg>
  );
}
