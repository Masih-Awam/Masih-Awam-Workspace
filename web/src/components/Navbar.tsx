import { Terminal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Logo } from "@/components/Logo";
import { INSTALL_ANCHOR, GITHUB_URL, NAV_LINKS } from "@/data/site";

export function Navbar() {
  return (
    <header className="sticky top-0 z-50 border-b border-line bg-canvas/90 backdrop-blur-sm">
      <div className="mx-auto flex h-14 max-w-6xl items-center justify-between px-5">
        <Logo />
        <nav className="hidden items-center gap-7 text-sm text-muted md:flex">
          {NAV_LINKS.map((l) => (
            <a key={l.href} href={l.href} className="hover:text-ink">
              {l.label}
            </a>
          ))}
          <a
            href={GITHUB_URL}
            target="_blank"
            rel="noopener noreferrer"
            className="hover:text-ink"
          >
            GitHub
          </a>
        </nav>
        <Button asChild size="sm">
          <a href={INSTALL_ANCHOR}>
            <Terminal size={14} /> Install
          </a>
        </Button>
      </div>
    </header>
  );
}
