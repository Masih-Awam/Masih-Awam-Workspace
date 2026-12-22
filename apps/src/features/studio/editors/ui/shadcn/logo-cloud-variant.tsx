import { useEffect, useRef, type ReactNode } from "react";
import { LOGO_CLOUD_VARIANT_CSS } from "./logo-cloud-styles";

export function StudioLogoCloudView({
  domId,
  className,
  domEditProps,
  logoCloudStyle = "centered-row",
  children,
}: {
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  logoCloudStyle?: string;
  children: ReactNode;
}) {
  const style = logoCloudStyle || "centered-row";
  const innerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const inner = innerRef.current;
    if (!inner) return;
    const clearClones = () => {
      inner.querySelectorAll('[data-ma-marquee-clone="1"]').forEach((el) => el.remove());
    };
    clearClones();
    if (style !== "marquee") return;
    const rowEl = inner.children[1] as HTMLElement | undefined;
    if (!rowEl) return;
    const originals = Array.from(rowEl.children).filter((el) => !el.hasAttribute("data-ma-marquee-clone"));
    if (originals.length === 0) return;
    for (let copy = 0; copy < 2; copy++) {
      for (const orig of originals) {
        const clone = orig.cloneNode(true) as HTMLElement;
        clone.setAttribute("data-ma-marquee-clone", "1");
        clone.setAttribute("aria-hidden", "true");
        clone.style.pointerEvents = "none";
        rowEl.appendChild(clone);
      }
    }
    return clearClones;
  }, [style, children]);

  return (
    <div {...domEditProps} id={domId} data-logo-cloud="1" data-logo-cloud-style={style} className={className}>
      <style data-ma-logo-cloud-css="1">{LOGO_CLOUD_VARIANT_CSS}</style>
      <div ref={innerRef} data-logo-cloud-inner="1">
        {children}
      </div>
    </div>
  );
}
