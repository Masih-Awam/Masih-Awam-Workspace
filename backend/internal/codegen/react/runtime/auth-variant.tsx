import type { ReactNode } from "react";

const DEFAULT_AUTH_PHOTO =
  "https://images.unsplash.com/photo-1497366216548-37526070297c?auto=format&fit=crop&w=1400&q=80";

export const AUTH_VARIANT_CSS = `
[data-auth-cover] {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
  overflow: hidden;
  padding: 2.5rem;
}
[data-auth-cover-img] {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
}
[data-auth-cover-scrim] {
  position: absolute;
  inset: 0;
  background: linear-gradient(180deg, rgba(9, 9, 11, 0.24) 0%, rgba(9, 9, 11, 0.82) 100%);
}
[data-auth-cover-copy] {
  position: relative;
  z-index: 10;
  max-width: 26rem;
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}
[data-auth-cover-title] {
  margin: 0;
  font-size: 1.875rem;
  line-height: 1.2;
  font-weight: 700;
  letter-spacing: -0.025em;
}
[data-auth-cover-sub] {
  margin: 0;
  font-size: 0.875rem;
  line-height: 1.6;
  opacity: 0.88;
}

/* Style 2: Full-Bleed Split (Photo Left, Form Right) */
[data-auth-style="split-photo"] {
  display: grid !important;
  grid-template-columns: 1fr 1fr !important;
  padding: 0 !important;
  gap: 0 !important;
  background: var(--background) !important;
  align-items: stretch !important;
}
[data-auth-style="split-photo"] > [data-auth-cover] {
  min-height: 100vh;
}
[data-auth-style="split-photo"] > div:not([data-auth-cover]) {
  margin: auto !important;
  padding: 2rem !important;
}
[data-auth-style="split-photo"] > div:not([data-auth-cover]) > div:last-child {
  border-color: transparent !important;
  background: transparent !important;
  box-shadow: none !important;
}

/* Style 3: Full-Screen Photo Backdrop (Card Floating Above Photo) */
[data-auth-style="photo-backdrop"] {
  position: relative !important;
  overflow: hidden !important;
  background: #09090b !important;
}
[data-auth-style="photo-backdrop"] > [data-auth-cover] {
  position: absolute !important;
  inset: 0 !important;
  z-index: 0 !important;
  padding: 0 !important;
}
[data-auth-style="photo-backdrop"] [data-auth-cover-img] {
  filter: blur(2px);
  transform: scale(1.04);
}
[data-auth-style="photo-backdrop"] [data-auth-cover-scrim] {
  background: radial-gradient(circle at center, rgba(9, 9, 11, 0.48) 0%, rgba(9, 9, 11, 0.84) 100%);
}
[data-auth-style="photo-backdrop"] > [data-auth-cover] > [data-auth-cover-copy] {
  display: none !important;
}
[data-auth-style="photo-backdrop"] > div:not([data-auth-cover]) {
  position: relative !important;
  z-index: 10 !important;
}
[data-auth-style="photo-backdrop"] > div:not([data-auth-cover]) > [data-app-brand] {
  --brand-mark: #ffffff;
  --brand-mark-fill-opacity: 0.14;
  --brand-fg: #ffffff;
  --brand-muted: rgba(255, 255, 255, 0.72);
  color: #ffffff !important;
  text-shadow: 0 1px 8px rgba(0, 0, 0, 0.45);
}
[data-auth-style="photo-backdrop"] > div:not([data-auth-cover]) > div:last-child {
  background: var(--card) !important;
  border-color: color-mix(in srgb, var(--border) 70%, transparent) !important;
  box-shadow: 0 24px 48px -12px rgba(0, 0, 0, 0.5) !important;
}

/* Style 4: Boxed Split Card (Form Left, Photo Right inside centered card) */
[data-auth-style="boxed-split"] {
  display: grid !important;
  grid-template-columns: minmax(0, 26rem) minmax(0, 26rem) !important;
  justify-content: center !important;
  align-content: center !important;
  align-items: stretch !important;
  gap: 0 !important;
  padding: 2rem !important;
  background: color-mix(in srgb, var(--muted) 55%, var(--background)) !important;
}
[data-auth-style="boxed-split"] > div:not([data-auth-cover]) {
  order: 1 !important;
  max-width: none !important;
  min-height: 520px !important;
  justify-content: center !important;
  padding: 2rem 2.25rem !important;
  background: var(--card) !important;
  border: 1px solid var(--border) !important;
  border-right: none !important;
  border-radius: var(--ds-radius, var(--radius, 0.75rem)) 0 0 var(--ds-radius, var(--radius, 0.75rem)) !important;
  box-shadow: 0 20px 40px -15px rgba(0, 0, 0, 0.14) !important;
}
[data-auth-style="boxed-split"] > div:not([data-auth-cover]) > div:last-child {
  border-color: transparent !important;
  background: transparent !important;
  box-shadow: none !important;
  padding: 0 !important;
}
[data-auth-style="boxed-split"] > [data-auth-cover] {
  order: 2 !important;
  min-height: 520px !important;
  border: 1px solid var(--border) !important;
  border-left: none !important;
  border-radius: 0 var(--ds-radius, var(--radius, 0.75rem)) var(--ds-radius, var(--radius, 0.75rem)) 0 !important;
  box-shadow: 0 20px 40px -15px rgba(0, 0, 0, 0.14) !important;
}

/* Mobile Responsive */
[data-canvas="mobile"] [data-auth-style="split-photo"],
[data-canvas="mobile"] [data-auth-style="boxed-split"] {
  display: flex !important;
  flex-direction: column !important;
  padding: 1.5rem !important;
}
[data-canvas="mobile"] [data-auth-style="boxed-split"] > div:not([data-auth-cover]) {
  border-right: 1px solid var(--border) !important;
  border-radius: var(--ds-radius, var(--radius, 0.75rem)) !important;
  min-height: 0 !important;
  padding: 1.5rem !important;
}
[data-canvas="mobile"] [data-auth-style="split-photo"] > [data-auth-cover],
[data-canvas="mobile"] [data-auth-style="boxed-split"] > [data-auth-cover] {
  display: none !important;
}
@media (max-width: 767px) {
  [data-auth-style="split-photo"],
  [data-auth-style="boxed-split"] {
    display: flex !important;
    flex-direction: column !important;
    padding: 1.5rem !important;
  }
  [data-auth-style="boxed-split"] > div:not([data-auth-cover]) {
    border-right: 1px solid var(--border) !important;
    border-radius: var(--ds-radius, var(--radius, 0.75rem)) !important;
    min-height: 0 !important;
    padding: 1.5rem !important;
  }
  [data-auth-style="split-photo"] > [data-auth-cover],
  [data-auth-style="boxed-split"] > [data-auth-cover] {
    display: none !important;
  }
}
`;

const PHOTO_AUTH_STYLES = new Set(["split-photo", "photo-backdrop", "boxed-split"]);

export function AuthCoverPanel({
  authStyle,
  coverTitle,
  coverSubtitle,
  imageUrl,
  alt,
}: {
  authStyle?: string;
  coverTitle?: string;
  coverSubtitle?: string;
  imageUrl?: string;
  alt?: string;
}): ReactNode {
  const style = authStyle || "centered-card";
  if (!PHOTO_AUTH_STYLES.has(style)) {
    return <style data-ma-auth-css="1">{AUTH_VARIANT_CSS}</style>;
  }

  const headline = coverTitle?.trim() || "Build faster with clarity.";
  const subcopy =
    coverSubtitle?.trim() ||
    "Design interfaces visually, wire real data and logic, and ship production apps in one click.";
  const resolvedImg = imageUrl?.trim() || DEFAULT_AUTH_PHOTO;

  return (
    <>
      <style data-ma-auth-css="1">{AUTH_VARIANT_CSS}</style>
      <div data-auth-cover="1" style={{ background: "#18181b", color: "#ffffff" }}>
        <img
          data-auth-cover-img="1"
          src={resolvedImg}
          alt={alt?.trim() || "Authentication cover"}
        />
        <div data-auth-cover-scrim="1" />
        <div data-auth-cover-copy="1">
          <h2 data-auth-cover-title="1">{headline}</h2>
          <p data-auth-cover-sub="1">{subcopy}</p>
        </div>
      </div>
    </>
  );
}
