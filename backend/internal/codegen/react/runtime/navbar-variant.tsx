import type { ReactNode } from "react";

export const NAVBAR_VARIANT_CSS = `
[data-navbar-variant="1"] {
  width: 100%;
}
[data-navbar-variant="1"][data-navbar-style="floating-pill"] {
  padding: 0.75rem 1rem;
  background: transparent;
}
[data-navbar-variant="1"][data-navbar-style="floating-pill"] [data-navbar-bar="1"] {
  max-width: 64rem;
  margin-left: auto;
  margin-right: auto;
  border-radius: 9999px;
  border: 1px solid color-mix(in srgb, var(--border) 85%, transparent);
  background: color-mix(in srgb, var(--card) 90%, transparent);
  backdrop-filter: blur(12px);
  box-shadow: 0 10px 28px -10px color-mix(in srgb, var(--foreground) 14%, transparent);
  padding: 0.625rem 1.25rem;
}
[data-navbar-variant="1"][data-navbar-style="centered-logo"] [data-navbar-bar="1"] {
  display: grid;
  grid-template-columns: 1fr auto 1fr;
  align-items: center;
  gap: 1rem;
  border-bottom: 1px solid var(--border);
  background: var(--background);
  padding: 0.95rem 1.5rem;
}
[data-navbar-variant="1"][data-navbar-style="centered-logo"] [data-navbar-bar="1"] > *:nth-child(1) {
  order: 2;
  justify-self: center;
}
[data-navbar-variant="1"][data-navbar-style="centered-logo"] [data-navbar-bar="1"] > *:nth-child(2) {
  order: 1;
  justify-self: start;
}
[data-navbar-variant="1"][data-navbar-style="centered-logo"] [data-navbar-bar="1"] > *:nth-child(3) {
  order: 3;
  justify-self: end;
}
@media (max-width: 767px) {
  [data-navbar-variant="1"][data-navbar-style="centered-logo"] [data-navbar-bar="1"] {
    display: flex;
    justify-content: space-between;
  }
  [data-navbar-variant="1"][data-navbar-style="centered-logo"] [data-navbar-bar="1"] > *:nth-child(1) {
    order: 1;
  }
  [data-navbar-variant="1"][data-navbar-style="centered-logo"] [data-navbar-bar="1"] > *:nth-child(2) {
    order: 2;
  }
}
[data-navbar-variant="1"][data-navbar-style="stacked-utility"] [data-navbar-utility="1"] {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  background: var(--primary);
  color: var(--primary-foreground);
  padding: 0.45rem 1.5rem;
  font-size: 0.75rem;
  line-height: 1rem;
}
[data-navbar-variant="1"][data-navbar-style="stacked-utility"] [data-navbar-bar="1"] {
  border-bottom: 1px solid var(--border);
  background: var(--background);
  padding: 0.85rem 1.5rem;
}
[data-navbar-variant="1"][data-navbar-style="left-aligned-minimal"] {
  background: var(--background);
}
[data-navbar-variant="1"][data-navbar-style="left-aligned-minimal"] [data-navbar-bar="1"] {
  max-width: 80rem;
  margin-left: auto;
  margin-right: auto;
  justify-content: flex-start;
  gap: 2.25rem;
  border-bottom: none;
  background: transparent;
  padding: 1rem 1.75rem;
}
[data-navbar-variant="1"][data-navbar-style="left-aligned-minimal"] [data-navbar-bar="1"] > *:nth-child(2) {
  margin-right: auto;
  gap: 1.75rem;
}
[data-navbar-variant="1"][data-navbar-style="left-aligned-minimal"] [data-navbar-bar="1"] > *:nth-child(2) > * {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
}
[data-navbar-variant="1"][data-navbar-style="left-aligned-minimal"] [data-navbar-bar="1"] > *:nth-child(2) > *:not(:last-child)::after {
  content: "";
  width: 0.36rem;
  height: 0.36rem;
  border-right: 1.5px solid currentColor;
  border-bottom: 1.5px solid currentColor;
  transform: translateY(-2px) rotate(45deg);
  opacity: 0.55;
}
[data-navbar-variant="1"][data-navbar-style="left-aligned-minimal"] [data-navbar-bar="1"] > *:nth-child(2) > *:last-child {
  color: var(--foreground);
  font-weight: 500;
}
[data-navbar-variant="1"][data-navbar-style="left-aligned-minimal"] [data-navbar-bar="1"] > *:nth-child(3) {
  gap: 1rem;
}
[data-navbar-variant="1"][data-navbar-style="left-aligned-minimal"] [data-navbar-bar="1"] > *:nth-child(3) > *:last-child {
  height: 2.5rem;
  padding-left: 1.25rem;
  padding-right: 1.25rem;
  font-weight: 600;
}
[data-navbar-variant="1"][data-navbar-style="left-aligned-minimal"] [data-navbar-bar="1"] > *:nth-child(3) > *::after {
  content: "";
  width: 0.36rem;
  height: 0.36rem;
  margin-left: 0.4rem;
  border-right: 1.5px solid currentColor;
  border-bottom: 1.5px solid currentColor;
  transform: rotate(-45deg);
  opacity: 0.8;
}
`;

export function RuntimeNavbarView({
  domId,
  className,
  navbarStyle = "classic",
  announcement,
  children,
}: {
  domId?: string;
  className: string;
  navbarStyle?: string;
  announcement?: string;
  children: ReactNode;
}) {
  const style = navbarStyle || "classic";
  const barCls =
    style === "classic"
      ? className
      : "flex w-full items-center justify-between gap-4 text-foreground";
  const utilityText = (announcement ?? "").trim() || "New release v2.4 is live — explore updated components";

  return (
    <div id={domId} data-navbar-variant="1" data-navbar-style={style} className="w-full">
      <style data-ma-navbar-css="1">{NAVBAR_VARIANT_CSS}</style>
      {style === "stacked-utility" && (
        <div data-navbar-utility="1">
          <span className="truncate font-medium">{utilityText}</span>
          <span className="hidden shrink-0 items-center gap-1.5 opacity-80 sm:inline-flex">
            <span className="size-1.5 rounded-full bg-current" />
            Status: Operational
          </span>
        </div>
      )}
      <div data-navbar-bar="1" className={barCls}>
        {children}
      </div>
    </div>
  );
}
