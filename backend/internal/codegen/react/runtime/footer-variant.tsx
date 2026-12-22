import { useState, type ReactNode } from "react";

const FOOTER_VARIANT_CSS = `
[data-site-footer="1"] { width: 100%; max-width: 100%; box-sizing: border-box; overflow-x: clip; background: var(--background); color: var(--foreground); border-top: 1px solid var(--border); padding: 3.5rem 1.5rem 2.5rem; }
[data-site-footer="1"] [data-footer-inner="1"] { width: 100%; max-width: 72rem; margin: 0 auto; display: flex; flex-direction: column; gap: 2.5rem; }
[data-site-footer="1"] [data-footer-inner="1"] > *:nth-child(1) { width: 100%; display: grid; grid-template-columns: 1.4fr 1fr 1fr 1fr; gap: 2.5rem; align-items: start; }
[data-site-footer="1"] [data-footer-inner="1"] > *:nth-child(1) > *:not(:first-child) > *:first-child { font-size: 0.75rem !important; font-weight: 600 !important; text-transform: uppercase; letter-spacing: 0.06em; color: var(--foreground) !important; margin-bottom: 0.25rem; }
[data-site-footer="1"] [data-footer-inner="1"] > *:nth-child(2) { width: 100%; display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 1rem; padding-top: 1.5rem; border-top: 1px solid var(--border); }
[data-site-footer="1"][data-footer-style="newsletter"] [data-footer-newsletter="1"] { width: 100%; max-width: 72rem; margin: 0 auto 2.5rem; padding-bottom: 2.25rem; border-bottom: 1px solid var(--border); display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 1.5rem; }
[data-site-footer="1"][data-footer-style="newsletter"] [data-footer-nl-copy="1"] { display: flex; flex-direction: column; gap: 0.35rem; max-width: 28rem; }
[data-site-footer="1"][data-footer-style="newsletter"] [data-footer-nl-title="1"] { font-size: 1rem; font-weight: 600; color: var(--foreground); margin: 0; }
[data-site-footer="1"][data-footer-style="newsletter"] [data-footer-nl-sub="1"] { font-size: 0.875rem; color: var(--muted-foreground); margin: 0; }
[data-site-footer="1"][data-footer-style="newsletter"] [data-footer-nl-form="1"] { display: flex; align-items: center; gap: 0.5rem; flex: 1 1 20rem; max-width: 26rem; }
[data-site-footer="1"][data-footer-style="newsletter"] [data-footer-nl-input="1"] { flex: 1; min-width: 0; height: 2.375rem; padding: 0 0.875rem; border-radius: var(--radius); border: 1px solid var(--border); background: var(--card); color: var(--foreground); font-size: 0.875rem; outline: none; }
[data-site-footer="1"][data-footer-style="newsletter"] [data-footer-nl-input="1"]:focus { border-color: var(--primary); }
[data-site-footer="1"][data-footer-style="newsletter"] [data-footer-nl-btn="1"] { height: 2.375rem; padding: 0 1.125rem; border-radius: var(--radius); border: none; background: var(--primary); color: var(--primary-foreground); font-size: 0.875rem; font-weight: 500; cursor: pointer; white-space: nowrap; }
[data-site-footer="1"][data-footer-style="minimal-centered"] { padding: 3rem 1.5rem 2.5rem; }
[data-site-footer="1"][data-footer-style="minimal-centered"] [data-footer-inner="1"] { align-items: center; text-align: center; gap: 1.75rem; }
[data-site-footer="1"][data-footer-style="minimal-centered"] [data-footer-inner="1"] > *:nth-child(1) { display: flex !important; flex-direction: column !important; align-items: center; gap: 1.25rem; }
[data-site-footer="1"][data-footer-style="minimal-centered"] [data-footer-inner="1"] > *:nth-child(1) > *:first-child { align-items: center !important; text-align: center; max-width: 30rem; }
[data-site-footer="1"][data-footer-style="minimal-centered"] [data-footer-inner="1"] > *:nth-child(1) > *:not(:first-child) { display: flex !important; flex-direction: row !important; flex-wrap: wrap; justify-content: center; align-items: center; gap: 1.25rem; }
[data-site-footer="1"][data-footer-style="minimal-centered"] [data-footer-inner="1"] > *:nth-child(1) > *:not(:first-child) > *:first-child { display: none !important; }
[data-site-footer="1"][data-footer-style="minimal-centered"] [data-footer-inner="1"] > *:nth-child(2) { justify-content: center; gap: 1.5rem; }
[data-site-footer="1"][data-footer-style="minimal-centered"] [data-footer-status="1"] { display: inline-flex; align-items: center; gap: 0.45rem; font-size: 0.75rem; color: var(--muted-foreground); border: 1px solid var(--border); background: var(--card); padding: 0.3rem 0.75rem; border-radius: 9999px; }
[data-site-footer="1"][data-footer-style="minimal-centered"] [data-footer-dot="1"] { width: 0.45rem; height: 0.45rem; border-radius: 9999px; background: var(--primary); }
[data-site-footer="1"][data-footer-style="floating-card"] { border-top: none !important; background: var(--background) !important; padding: 2rem 1.5rem 2.5rem !important; }
[data-site-footer="1"][data-footer-style="floating-card"] [data-footer-surface="1"] { position: relative; overflow: hidden; max-width: 74rem; margin: 0 auto; border: 1px solid var(--border); border-radius: calc(var(--radius) + 0.5rem); background: linear-gradient(180deg, color-mix(in srgb, var(--primary) 5%, var(--card)) 0%, var(--card) 45%); color: var(--card-foreground); padding: 3rem 2.5rem 2rem; box-shadow: 0 18px 40px -28px color-mix(in srgb, var(--foreground) 18%, transparent); }
[data-site-footer="1"][data-footer-style="floating-card"] [data-footer-watermark="1"] { margin-top: 1.75rem; text-align: center; font-size: clamp(2.5rem, 8vw, 5.5rem); font-weight: 800; letter-spacing: -0.04em; line-height: 0.9; color: color-mix(in srgb, var(--foreground) 6%, transparent); user-select: none; pointer-events: none; }
@media (max-width: 768px) {
  [data-site-footer="1"] [data-footer-inner="1"] > *:nth-child(1) { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 1.75rem; }
  [data-site-footer="1"] [data-footer-inner="1"] > *:nth-child(1) > *:first-child { grid-column: 1 / -1; }
  [data-site-footer="1"][data-footer-style="floating-card"] [data-footer-surface="1"] { padding: 2rem 1.25rem 1.5rem; }
}
`;

function unquote(value?: string): string {
  return (value ?? "").trim().replace(/^"(.*)"$/, "$1");
}

export function RuntimeFooterView({
  domId,
  className,
  footerStyle = "columns",
  newsletterTitle,
  newsletterCta,
  children,
}: {
  domId?: string;
  className: string;
  footerStyle?: string;
  newsletterTitle?: string;
  newsletterCta?: string;
  children: ReactNode;
}) {
  const style = footerStyle || "columns";
  const [email, setEmail] = useState("");
  const [subscribed, setSubscribed] = useState(false);
  const heading = unquote(newsletterTitle) || "Stay in the loop";
  const cta = unquote(newsletterCta) || "Subscribe";

  const content = (
    <>
      {style === "newsletter" && (
        <div data-footer-newsletter="1">
          <div data-footer-nl-copy="1">
            <p data-footer-nl-title="1">{heading}</p>
            <p data-footer-nl-sub="1">Product updates, release notes, and engineering guides.</p>
          </div>
          <form
            data-footer-nl-form="1"
            onSubmit={(e) => {
              e.preventDefault();
              if (!email.trim()) return;
              setSubscribed(true);
              setEmail("");
            }}
          >
            <input
              type="email"
              value={email}
              onChange={(e) => {
                setEmail(e.target.value);
                if (subscribed) setSubscribed(false);
              }}
              placeholder={subscribed ? "Subscribed!" : "you@company.com"}
              aria-label="Email address"
              data-footer-nl-input="1"
            />
            <button type="submit" data-footer-nl-btn="1">
              {subscribed ? "Joined" : cta}
            </button>
          </form>
        </div>
      )}
      <div data-footer-inner="1">{children}</div>
      {style === "minimal-centered" && (
        <div style={{ display: "flex", justifyContent: "center", marginTop: "1.25rem" }}>
          <span data-footer-status="1">
            <span data-footer-dot="1" />
            <span>All systems operational</span>
          </span>
        </div>
      )}
      {style === "floating-card" && (
        <div data-footer-watermark="1" aria-hidden="true">
          WORKSPACE
        </div>
      )}
    </>
  );

  return (
    <footer id={domId} data-site-footer="1" data-footer-style={style} className={className}>
      <style data-ma-footer-css="1">{FOOTER_VARIANT_CSS}</style>
      {style === "floating-card" ? <div data-footer-surface="1">{content}</div> : content}
    </footer>
  );
}
