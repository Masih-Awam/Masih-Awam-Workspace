import type { ReactNode } from "react";
import { NAVBAR_VARIANT_CSS } from "./navbar-styles";

export function StudioNavbarView({
  domId,
  className,
  domEditProps,
  navbarStyle = "classic",
  announcement,
  children,
}: {
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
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
    <div {...domEditProps} id={domId} data-navbar-variant="1" data-navbar-style={style} className="w-full">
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
