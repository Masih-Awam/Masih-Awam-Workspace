export function BrandMark({ className = "h-8 w-8" }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 32 32"
      fill="none"
      className={className}
      aria-hidden="true"
      focusable="false"
    >
      <rect width="32" height="32" rx="5" fill="var(--brand-mark-background)" />
      <rect x="3.6" y="9.6" width="6" height="12.4" rx="3" stroke="var(--brand-mark-foreground)" strokeWidth="2" />
      <rect x="5.9" y="13.6" width="1.4" height="4.4" rx="0.7" fill="var(--brand-mark-foreground)" />
      <circle cx="13.4" cy="21" r="1.15" fill="var(--brand-mark-foreground)" />
      <circle cx="16.4" cy="21" r="1.15" fill="var(--brand-mark-foreground)" />
      <circle cx="19.4" cy="21" r="1.15" fill="var(--brand-mark-foreground)" />
      <path d="M23.2 12.6V22M23.2 15.2C23.4 13.4 24.7 12.6 26.2 12.6C28 12.6 28.9 13.7 28.9 15.6V22" stroke="var(--brand-mark-foreground)" strokeWidth="2" strokeLinecap="butt" strokeLinejoin="round" />
    </svg>
  );
}
