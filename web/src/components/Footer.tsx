import { Logo } from "@/components/Logo";
import { GITHUB_URL } from "@/data/site";
import "@/styles/footer.css";

export function Footer() {
  return (
    <footer className="footer wrap">
      <Logo variant="footer" />
      <span>Open source under AGPL-3.0</span>
      <a href={GITHUB_URL} target="_blank" rel="noopener noreferrer">
        GitHub ↗
      </a>
    </footer>
  );
}
