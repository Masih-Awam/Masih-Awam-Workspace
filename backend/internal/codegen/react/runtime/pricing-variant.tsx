import { useEffect, useRef, useState, type ReactNode } from "react";

export const PRICING_VARIANT_CSS = `
[data-pricing-section="1"] { width: 100%; max-width: 100%; box-sizing: border-box; overflow-x: clip; background: var(--background); }
[data-pricing-section="1"] [data-pricing-inner="1"] { display: flex; flex-direction: column; align-items: center; gap: 2.25rem; width: 100%; max-width: 72rem; margin: 0 auto; }
[data-pricing-section="1"] [data-pricing-inner="1"] > *:nth-child(1) { display: flex; flex-direction: column; align-items: center; text-align: center; max-width: 42rem; gap: 0.625rem; }
[data-pricing-section="1"] [data-pricing-inner="1"] > *:nth-child(2) > * { text-align: left !important; min-width: 0; }
[data-pricing-toggle-wrap="1"] { display: inline-flex; align-items: center; gap: 0.25rem; padding: 0.25rem; border-radius: 9999px; border: 1px solid var(--border); background: var(--muted); margin: 0 auto 0.25rem auto; }
[data-pricing-toggle-btn="1"] { display: inline-flex; align-items: center; gap: 0.45rem; height: 2rem; padding: 0 1rem; border-radius: 9999px; border: none; background: transparent; color: var(--muted-foreground); font-size: 0.8rem; font-weight: 500; cursor: pointer; transition: background-color 150ms ease, color 150ms ease, box-shadow 150ms ease; }
[data-pricing-toggle-btn="1"][data-active="1"] { background: var(--background); color: var(--foreground); box-shadow: 0 1px 3px color-mix(in srgb, var(--foreground) 12%, transparent); }
[data-pricing-discount-badge="1"] { display: inline-flex; align-items: center; border-radius: 9999px; background: color-mix(in srgb, var(--primary) 14%, transparent); color: var(--primary); font-size: 0.68rem; font-weight: 600; padding: 0.1rem 0.5rem; }
[data-pricing-annual-note="1"] { text-align: center; font-size: 0.75rem; color: var(--muted-foreground); margin-top: -1rem; }
[data-pricing-assurance="1"] { display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 0.5rem 1.5rem; width: 100%; max-width: 66rem; margin: 0 auto; padding: 0.9rem 1.5rem; border: 1px solid var(--border); border-top: none; border-radius: 0 0 calc(var(--radius) + 0.5rem) calc(var(--radius) + 0.5rem); background: color-mix(in srgb, var(--muted) 45%, var(--card)); font-size: 0.78rem; color: var(--muted-foreground); }
[data-pricing-section="1"][data-pricing-style="classic-cards"] [data-pricing-inner="1"] > *:nth-child(2) { display: grid; width: 100%; max-width: 66rem; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 1.5rem; align-items: stretch; }
[data-pricing-section="1"][data-pricing-style="classic-cards"] [data-pricing-inner="1"] > *:nth-child(2) > * { display: flex; flex-direction: column; justify-content: space-between; border-radius: calc(var(--radius) + 0.25rem); padding: 1.75rem; }
[data-pricing-section="1"][data-pricing-style="billing-toggle"] { display: flex; flex-direction: column; align-items: center; gap: 1.5rem !important; }
[data-pricing-section="1"][data-pricing-style="billing-toggle"] [data-pricing-inner="1"] { display: contents; }
[data-pricing-section="1"][data-pricing-style="billing-toggle"] [data-pricing-inner="1"] > *:nth-child(1) { order: 0; }
[data-pricing-section="1"][data-pricing-style="billing-toggle"] [data-pricing-toggle-wrap="1"] { order: 1; margin: 0 auto; }
[data-pricing-section="1"][data-pricing-style="billing-toggle"] [data-pricing-inner="1"] > *:nth-child(2) { order: 2; display: grid; width: 100%; max-width: 66rem; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 1.25rem; align-items: stretch; }
[data-pricing-section="1"][data-pricing-style="billing-toggle"] [data-pricing-annual-note="1"] { order: 3; margin-top: -0.5rem; }
[data-pricing-section="1"][data-pricing-style="billing-toggle"] [data-pricing-inner="1"] > *:nth-child(2) > * { display: flex; flex-direction: column; justify-content: space-between; border: 1px solid var(--border) !important; border-radius: calc(var(--radius) + 0.35rem); background: var(--card); padding: 1.75rem; box-shadow: 0 1px 2px color-mix(in srgb, var(--foreground) 5%, transparent); }
[data-pricing-section="1"][data-pricing-style="billing-toggle"] [data-pricing-inner="1"] > *:nth-child(2) > *:nth-child(2) { border-color: color-mix(in srgb, var(--primary) 42%, var(--border)) !important; border-top: 3px solid var(--primary) !important; background: linear-gradient(180deg, color-mix(in srgb, var(--primary) 7%, var(--card)) 0%, var(--card) 55%) !important; box-shadow: 0 16px 36px -22px color-mix(in srgb, var(--primary) 35%, transparent) !important; }
[data-pricing-section="1"][data-pricing-style="joined-table"] { gap: 0 !important; }
[data-pricing-section="1"][data-pricing-style="joined-table"] [data-pricing-inner="1"] { gap: 0; }
[data-pricing-section="1"][data-pricing-style="joined-table"] [data-pricing-inner="1"] > *:nth-child(1) { margin-bottom: 2.25rem; }
[data-pricing-section="1"][data-pricing-style="joined-table"] [data-pricing-inner="1"] > *:nth-child(2) { display: grid; width: 100%; max-width: 66rem; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 0 !important; border: 1px solid var(--border); border-radius: calc(var(--radius) + 0.5rem) calc(var(--radius) + 0.5rem) 0 0; overflow: hidden; background: var(--card); }
[data-pricing-section="1"][data-pricing-style="joined-table"] [data-pricing-inner="1"] > *:nth-child(2) > * { display: flex; flex-direction: column; justify-content: space-between; border: none !important; border-radius: 0 !important; box-shadow: none !important; --tw-ring-shadow: 0 0 #0000 !important; padding: 2.25rem 2rem; background: var(--card); }
[data-pricing-section="1"][data-pricing-style="joined-table"] [data-pricing-inner="1"] > *:nth-child(2) > * + * { border-left: 1px solid var(--border) !important; }
[data-pricing-section="1"][data-pricing-style="joined-table"] [data-pricing-inner="1"] > *:nth-child(2) > *:nth-child(2) { background: linear-gradient(180deg, color-mix(in srgb, var(--primary) 8%, var(--card)) 0%, color-mix(in srgb, var(--primary) 3%, var(--card)) 100%) !important; }
[data-pricing-section="1"][data-pricing-style="horizontal-tiers"] [data-pricing-inner="1"] { align-items: flex-start; max-width: 68rem; }
[data-pricing-section="1"][data-pricing-style="horizontal-tiers"] [data-pricing-inner="1"] > *:nth-child(1) { align-items: flex-start; text-align: left; margin: 0; }
[data-pricing-section="1"][data-pricing-style="horizontal-tiers"] [data-pricing-inner="1"] > *:nth-child(2) { display: flex !important; flex-direction: column !important; width: 100%; max-width: none; gap: 1rem; }
[data-pricing-section="1"][data-pricing-style="horizontal-tiers"] [data-pricing-inner="1"] > *:nth-child(2) > * { display: grid !important; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: 1.5rem 2.5rem; width: 100%; border-radius: calc(var(--radius) + 0.35rem); padding: 1.75rem 2rem; }
[data-pricing-section="1"][data-pricing-style="horizontal-tiers"] [data-pricing-inner="1"] > *:nth-child(2) > * > *:nth-child(1) { display: grid !important; grid-template-columns: minmax(0, 15rem) minmax(0, 1fr); align-items: center; gap: 0.5rem 2.5rem; }
[data-pricing-section="1"][data-pricing-style="horizontal-tiers"] [data-pricing-inner="1"] > *:nth-child(2) > * > *:nth-child(1) > *:nth-child(1) { grid-column: 1; grid-row: 1; }
[data-pricing-section="1"][data-pricing-style="horizontal-tiers"] [data-pricing-inner="1"] > *:nth-child(2) > * > *:nth-child(1) > *:nth-child(2) { grid-column: 1; grid-row: 2; }
[data-pricing-section="1"][data-pricing-style="horizontal-tiers"] [data-pricing-inner="1"] > *:nth-child(2) > * > *:nth-child(1) > *:nth-child(3) { grid-column: 2; grid-row: 1 / span 2; display: grid !important; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0.625rem 1.5rem; padding-top: 0 !important; }
[data-pricing-section="1"][data-pricing-style="horizontal-tiers"] [data-pricing-inner="1"] > *:nth-child(2) > * > *:nth-child(2) { min-width: 10.5rem; width: auto !important; }
@media (max-width: 1024px) {
  [data-pricing-section="1"][data-pricing-style="horizontal-tiers"] [data-pricing-inner="1"] > *:nth-child(2) > *, [data-pricing-section="1"][data-pricing-style="horizontal-tiers"] [data-pricing-inner="1"] > *:nth-child(2) > * > *:nth-child(1) { display: flex !important; flex-direction: column !important; align-items: flex-start !important; gap: 1rem; }
  [data-pricing-section="1"][data-pricing-style="horizontal-tiers"] [data-pricing-inner="1"] > *:nth-child(2) > * > *:nth-child(1) > *:nth-child(3) { grid-template-columns: minmax(0, 1fr); }
  [data-pricing-section="1"][data-pricing-style="horizontal-tiers"] [data-pricing-inner="1"] > *:nth-child(2) > * > *:nth-child(2) { width: 100% !important; }
}
@media (max-width: 768px) {
  [data-pricing-section="1"][data-pricing-style="classic-cards"] [data-pricing-inner="1"] > *:nth-child(2), [data-pricing-section="1"][data-pricing-style="billing-toggle"] [data-pricing-inner="1"] > *:nth-child(2), [data-pricing-section="1"][data-pricing-style="joined-table"] [data-pricing-inner="1"] > *:nth-child(2) { grid-template-columns: minmax(0, 1fr); }
  [data-pricing-section="1"][data-pricing-style="joined-table"] [data-pricing-inner="1"] > *:nth-child(2) > * + * { border-left: none !important; border-top: 1px solid var(--border) !important; }
  [data-pricing-assurance="1"] { flex-direction: column; align-items: center; text-align: center; gap: 0.375rem; }
}
`;

function unquote(value?: string): string {
  return (value ?? "").trim().replace(/^"(.*)"$/, "$1");
}

function formatDiscountedPrice(raw: string): string {
  const match = raw.trim().match(/^([^0-9]*)(\d+(?:\.\d+)?)(.*)$/);
  if (!match) return raw;
  const [, prefix, numStr, suffix] = match;
  const num = Number(numStr);
  if (!Number.isFinite(num) || num <= 0) return raw;
  return `${prefix}${Math.round(num * 0.8)}${suffix}`;
}

export function RuntimePricingView({
  domId,
  className,
  pricingStyle = "classic-cards",
  billingDiscount,
  children,
}: {
  domId?: string;
  className: string;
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
      priceEl.textContent = style === "billing-toggle" && billing === "annual" ? formatDiscountedPrice(orig) : orig;
    });
  }, [style, billing, children]);

  return (
    <div id={domId} data-pricing-section="1" data-pricing-style={style} className={className}>
      <style data-ma-pricing-css="1">{PRICING_VARIANT_CSS}</style>
      {style === "billing-toggle" && (
        <div role="group" aria-label="Billing frequency" data-pricing-toggle-wrap="1">
          <button type="button" data-pricing-toggle-btn="1" data-active={billing === "monthly" ? "1" : undefined} onClick={() => setBilling("monthly")}>
            Monthly
          </button>
          <button type="button" data-pricing-toggle-btn="1" data-active={billing === "annual" ? "1" : undefined} onClick={() => setBilling("annual")}>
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
