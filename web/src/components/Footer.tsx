import { Logo } from "@/components/Logo";
import { DOCS_URL, GITHUB_URL } from "@/data/site";

const COLUMNS = [
  {
    title: "Workspace",
    links: [
      { label: "Overview", href: "#overview" },
      { label: "Walkthrough", href: "#walkthrough" },
      { label: "Details", href: "#details" },
    ],
  },
  {
    title: "Community",
    links: [
      { label: "GitHub", href: GITHUB_URL, external: true },
      { label: "Documentation", href: DOCS_URL, external: true },
    ],
  },
] as const;

export function Footer() {
  return (
    <footer className="mx-auto max-w-6xl border-x border-t border-white/[0.06] bg-canvas px-6 py-16 lg:px-10">
      <div className="flex flex-col gap-10 md:flex-row md:justify-between">
        <div className="max-w-xs">
          <Logo />
          <p className="mt-4 text-sm leading-relaxed text-pretty text-muted">
            The visual AI workspace that turns plain-language ideas into
            software you own.
          </p>
        </div>
        <div className="flex gap-16">
          {COLUMNS.map((c) => (
            <div key={c.title}>
              <h3 className="text-sm font-medium text-ink">{c.title}</h3>
              <ul className="mt-3 space-y-2.5 text-sm text-muted">
                {c.links.map((l) => (
                  <li key={l.label}>
                    <a
                      href={l.href}
                      {...("external" in l
                        ? { target: "_blank", rel: "noopener noreferrer" }
                        : {})}
                      className="transition-colors hover:text-ink"
                    >
                      {l.label}
                    </a>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>
      </div>
      <div className="mt-12 flex flex-col gap-2 border-t border-white/[0.08] pt-6 text-xs text-faint sm:flex-row sm:items-center sm:justify-between">
        <p>© 2026 Masih Awam. All rights reserved.</p>
        <p>Open-source under GNU AGPL-3.0</p>
      </div>
    </footer>
  );
}
