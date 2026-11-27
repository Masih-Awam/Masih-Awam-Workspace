import { Logo } from "@/components/Logo";
import { GITHUB_URL } from "@/data/site";

const COLUMNS = [
  {
    title: "Product",
    links: [
      { label: "Flow", href: "#flow" },
      { label: "Features", href: "#features" },
      { label: "Install", href: "#install" },
    ],
  },
  {
    title: "Community",
    links: [{ label: "GitHub", href: GITHUB_URL, external: true }],
  },
] as const;

export function Footer() {
  return (
    <footer className="border-t border-line px-5 py-14">
      <div className="mx-auto flex max-w-6xl flex-col gap-10 md:flex-row md:justify-between">
        <div className="max-w-xs">
          <Logo />
          <p className="mt-3 text-sm text-muted">
            The agentic workspace that takes you from prompt to low-code to
            code.
          </p>
        </div>
        <div className="flex gap-16">
          {COLUMNS.map((c) => (
            <div key={c.title}>
              <h3 className="text-sm font-semibold">{c.title}</h3>
              <ul className="mt-3 space-y-2 text-sm text-muted">
                {c.links.map((l) => (
                  <li key={l.label}>
                    <a
                      href={l.href}
                      {...("external" in l
                        ? { target: "_blank", rel: "noopener noreferrer" }
                        : {})}
                      className="hover:text-ink"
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
      <p className="mx-auto mt-12 max-w-6xl text-xs text-faint">
        © 2026 Masih Awam. All rights reserved.
      </p>
    </footer>
  );
}
