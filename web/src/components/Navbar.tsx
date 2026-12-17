import { Button } from "@/components/ui/button";
import { Logo } from "@/components/Logo";
import { GITHUB_URL, INSTALL_ANCHOR, NAV_LINKS } from "@/data/site";

export function Navbar() {
  return (
    <header className="sticky top-0 z-50 border-b border-white/[0.06] bg-canvas/85 backdrop-blur-xl">
      <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-6 lg:px-10">
        <div className="flex items-center gap-10">
          <Logo />
          <nav
            aria-label="Primary navigation"
            className="hidden items-center gap-7 text-[13px] text-muted md:flex"
          >
            {NAV_LINKS.map((l) => (
              <a
                key={l.href}
                href={l.href}
                className="transition-colors hover:text-ink"
              >
                {l.label}
              </a>
            ))}
          </nav>
        </div>

        <div className="flex items-center gap-4">
          <a
            href={GITHUB_URL}
            target="_blank"
            rel="noopener noreferrer"
            className="text-[13px] text-muted transition-colors hover:text-ink"
          >
            GitHub
          </a>
          <Button asChild size="sm">
            <a href={INSTALL_ANCHOR}>Get started</a>
          </Button>
        </div>
      </div>
    </header>
  );
}
