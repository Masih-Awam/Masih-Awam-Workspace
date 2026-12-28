import { BrandMark } from "@/components/BrandMark";

export function Logo({ variant = "nav" }: { variant?: "nav" | "footer" }) {
  if (variant === "footer") {
    return (
      <a
        href="#top"
        className="brand footer-brand"
        aria-label="Masih Awam Workspace home"
      >
        <BrandMark className="mark footer-mark" />
        <span className="footer-brand-copy">
          <b>Masih Awam</b>
          <small>Workspace</small>
        </span>
      </a>
    );
  }

  return (
    <a
      href="#top"
      className="brand nav-brand"
      aria-label="Masih Awam Workspace home"
    >
      <BrandMark className="mark nav-mark" />
      <span className="nav-wordmark">
        Masih Awam <span>Workspace</span>
      </span>
    </a>
  );
}
