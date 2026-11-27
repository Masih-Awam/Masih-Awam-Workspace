import { useEffect, useState } from "react";
import { Check, Copy } from "lucide-react";
import { INSTALL_COMMAND, INSTALL_READY } from "@/data/site";
import { cn } from "@/lib/utils";

export function InstallCommand() {
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!copied) return;
    const id = window.setTimeout(() => setCopied(false), 1800);
    return () => window.clearTimeout(id);
  }, [copied]);

  async function copy() {
    try {
      await navigator.clipboard.writeText(INSTALL_COMMAND);
      setCopied(true);
    } catch {
      // Clipboard can be blocked; the command stays selectable in the box.
    }
  }

  return (
    <div
      aria-disabled={!INSTALL_READY}
      className={cn(
        "mx-auto flex w-full max-w-2xl items-center gap-3 rounded-lg border bg-surface px-4 py-3 text-left",
        INSTALL_READY ? "border-line-strong" : "border-line",
      )}
    >
      <code
        className={cn(
          "min-w-0 flex-1 overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden font-mono text-[13px] whitespace-nowrap md:text-sm",
          INSTALL_READY ? "text-ink" : "cursor-not-allowed text-faint select-none",
        )}
      >
        {INSTALL_COMMAND}
      </code>
      {INSTALL_READY ? (
        <button
          type="button"
          onClick={copy}
          aria-label={copied ? "Copied" : "Copy install command"}
          className="flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-md text-muted hover:bg-white/5 hover:text-ink"
        >
          {copied ? <Check size={16} className="text-accent" /> : <Copy size={16} />}
        </button>
      ) : (
        <span className="shrink-0 rounded-full border border-accent/40 bg-accent/10 px-2.5 py-1 text-xs font-medium text-accent">
          Coming soon
        </span>
      )}
    </div>
  );
}
