import { useState, type ReactNode } from "react";
import { FOOTER_VARIANT_CSS } from "./footer-styles";

function unquote(value?: string): string {
  return (value ?? "").trim().replace(/^"(.*)"$/, "$1");
}

export function StudioFooterView({
  domId,
  className,
  domEditProps,
  footerStyle = "columns",
  newsletterTitle,
  newsletterCta,
  onSubscribe,
  children,
}: {
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  footerStyle?: string;
  newsletterTitle?: string;
  newsletterCta?: string;
  onSubscribe?: (email: string) => void;
  children: ReactNode;
}) {
  const style = footerStyle || "columns";
  const [email, setEmail] = useState("");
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
              e.stopPropagation();
              const trimmed = email.trim();
              if (!trimmed) return;
              onSubscribe?.(trimmed);
              setEmail("");
            }}
          >
            <input
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              onClick={(e) => e.stopPropagation()}
              placeholder="you@company.com"
              aria-label="Email address"
              data-footer-nl-input="1"
            />
            <button type="submit" onClick={(e) => e.stopPropagation()} data-footer-nl-btn="1">
              {cta}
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
    <footer {...domEditProps} id={domId} data-site-footer="1" data-footer-style={style} className={className}>
      <style data-ma-footer-css="1">{FOOTER_VARIANT_CSS}</style>
      {style === "floating-card" ? <div data-footer-surface="1">{content}</div> : content}
    </footer>
  );
}
