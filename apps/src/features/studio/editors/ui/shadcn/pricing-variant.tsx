import { useEffect, useRef, useState, type ReactNode } from "react";
import { PRICING_VARIANT_CSS } from "./pricing-styles";

function unquote(value?: string): string {
  return (value ?? "").trim().replace(/^"(.*)"$/, "$1");
}

function formatDiscountedPrice(raw: string): string {
  const match = raw.trim().match(/^([^0-9]*)(\d+(?:\.\d+)?)(.*)$/);
  if (!match) return raw;
  const [, prefix, numStr, suffix] = match;
  const num = Number(numStr);
  if (!Number.isFinite(num) || num <= 0) return raw;
  const discounted = Math.round(num * 0.8);
  return `${prefix}${discounted}${suffix}`;
}

export function StudioPricingView({
  domId,
  className,
  domEditProps,
  pricingStyle = "classic-cards",
  billingDiscount,
  children,
}: {
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  pricingStyle?: string;
  billingDiscount?: string;
  children: ReactNode;
}) {
  const style = pricingStyle || "classic-cards";
  const badgeText = unquote(billingDiscount) || "Save 20%";
  const [billing, setBilling] = useState<"monthly" | "annual">("monthly");
  const innerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const inner = innerRef.current;
    if (!inner) return;
    const grid = inner.children[1] as HTMLElement | undefined;
    if (!grid) return;
    const cards = Array.from(grid.children) as HTMLElement[];
    cards.forEach((card) => {
      const body = card.children[0] as HTMLElement | undefined;
      const priceRow = body?.children[1] as HTMLElement | undefined;
      const priceEl = priceRow?.children[0] as HTMLElement | undefined;
      if (!priceEl) return;
      if (!priceEl.hasAttribute("data-ma-orig-price")) {
        priceEl.setAttribute("data-ma-orig-price", priceEl.textContent ?? "");
      }
      const orig = priceEl.getAttribute("data-ma-orig-price") ?? "";
      if (style === "billing-toggle" && billing === "annual") {
        priceEl.textContent = formatDiscountedPrice(orig);
      } else {
        priceEl.textContent = orig;
      }
    });
  }, [style, billing, children]);

  return (
    <div {...domEditProps} id={domId} data-pricing-section="1" data-pricing-style={style} className={className}>
      <style data-ma-pricing-css="1">{PRICING_VARIANT_CSS}</style>
      {style === "billing-toggle" && (
        <div role="group" aria-label="Billing frequency" data-pricing-toggle-wrap="1">
          <button
            type="button"
            data-pricing-toggle-btn="1"
            data-active={billing === "monthly" ? "1" : undefined}
            onClick={(e) => {
              e.stopPropagation();
              setBilling("monthly");
            }}
          >
            Monthly
          </button>
          <button
            type="button"
            data-pricing-toggle-btn="1"
            data-active={billing === "annual" ? "1" : undefined}
            onClick={(e) => {
              e.stopPropagation();
              setBilling("annual");
            }}
          >
            <span>Annual</span>
            <span data-pricing-discount-badge="1">{badgeText}</span>
          </button>
        </div>
      )}
      <div ref={innerRef} data-pricing-inner="1">
        {children}
      </div>
      {style === "billing-toggle" && billing === "annual" && (
        <p data-pricing-annual-note="1">Billed annually — cancel anytime.</p>
      )}
      {style === "joined-table" && (
        <div data-pricing-assurance="1">
          <span>No credit card required</span>
          <span>·</span>
          <span>14-day free trial</span>
          <span>·</span>
          <span>Cancel anytime</span>
        </div>
      )}
    </div>
  );
}
