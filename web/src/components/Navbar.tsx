import { Logo } from "@/components/Logo";
import { Button } from "@/components/ui/button";
import { Icon } from "@/components/icons";
import { GITHUB_URL, NAV_LINKS } from "@/data/site";

export function Navbar() {
  return (
    <header className="nav wrap">
      <Logo />
      <nav className="navlinks" aria-label="Main navigation">
        {NAV_LINKS.map((link) =>
          link.external ? (
            <a
              key={link.label}
              href={link.href}
              target="_blank"
              rel="noopener noreferrer"
            >
              {link.label}
            </a>
          ) : (
            <a key={link.label} href={link.href}>
              {link.label}
            </a>
          ),
        )}
      </nav>
      <div className="navright">
        <a
          className="iconbtn"
          href={GITHUB_URL}
          aria-label="GitHub"
          target="_blank"
          rel="noopener noreferrer"
        >
          <Icon name="github" />
        </a>
        <Button asChild className="nav-cta">
          <a href="#download">
            <Icon name="download" />
            Get Workspace
          </a>
        </Button>
      </div>
    </header>
  );
}
