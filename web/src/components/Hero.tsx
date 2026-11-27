import { ArrowRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import { InstallCommand } from "@/components/InstallCommand";
import { GITHUB_URL } from "@/data/site";

export function Hero() {
  return (
    <section id="top" className="px-5 pt-20 pb-24 text-center md:pt-28 md:pb-28">
      <div className="mx-auto max-w-4xl">
        <a
          href="#flow"
          className="mb-8 inline-flex items-center gap-2 rounded-full border border-line px-3.5 py-1.5 text-xs text-muted hover:border-line-strong hover:text-ink"
        >
          <span className="rounded bg-accent px-1.5 py-0.5 text-[10px] font-semibold text-canvas">
            New
          </span>
          Prompt to low-code to code, in one workspace
          <ArrowRight size={12} />
        </a>

        <h1 className="text-4xl font-semibold tracking-tight text-balance md:text-6xl">
          From prompt to production code
        </h1>
        <p className="mx-auto mt-6 max-w-2xl text-base leading-relaxed text-pretty text-muted md:text-lg">
          Describe what you want. AI agents turn it into an editable low-code
          model, then into real code you own, orchestrated end to end.
        </p>

        <div className="mt-10">
          <InstallCommand />
          <p className="mt-3 text-xs text-faint">
            Not released yet. Will support macOS, Linux, and WSL.
          </p>
        </div>

        <div className="mt-6">
          <Button asChild variant="outline">
            <a href={GITHUB_URL} target="_blank" rel="noopener noreferrer">
              View on GitHub
            </a>
          </Button>
        </div>
      </div>
    </section>
  );
}
