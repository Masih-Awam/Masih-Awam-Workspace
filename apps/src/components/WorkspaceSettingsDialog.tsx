import { useEffect, useMemo, useRef, useState } from "react";
import { Check, Copy } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { buildAgentSkillInstallPrompt, normalizeWorkspaceOrigin } from "@/domain/agent-skill-setup";

export function WorkspaceSettingsDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [copied, setCopied] = useState(false);
  const [copyError, setCopyError] = useState<string | null>(null);
  const dialogBodyRef = useRef<HTMLDivElement>(null);

  const rawOrigin = typeof window !== "undefined" ? window.location.origin : undefined;
  const origin = useMemo(() => normalizeWorkspaceOrigin(rawOrigin), [rawOrigin]);
  const prompt = useMemo(() => buildAgentSkillInstallPrompt({ origin }), [origin]);

  useEffect(() => {
    if (!copied) return;
    const timer = window.setTimeout(() => setCopied(false), 2000);
    return () => window.clearTimeout(timer);
  }, [copied]);

  async function handleCopy() {
    setCopyError(null);
    try {
      if (window.isSecureContext && navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(prompt);
        setCopied(true);
        return;
      }
    } catch {
      // Fall through to legacy textarea copy for non-HTTPS origins (e.g. Tailscale HTTP).
    }
    try {
      const mountTarget = dialogBodyRef.current ?? document.body;
      const ta = document.createElement("textarea");
      ta.value = prompt;
      ta.setAttribute("readonly", "");
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      ta.style.pointerEvents = "none";
      mountTarget.appendChild(ta);
      ta.focus({ preventScroll: true });
      ta.select();
      ta.setSelectionRange(0, prompt.length);
      const ok = document.execCommand("copy");
      mountTarget.removeChild(ta);
      if (!ok) throw new Error("execCommand failed");
      setCopied(true);
    } catch {
      setCopied(false);
      setCopyError("Could not access clipboard. Select the prompt text and copy it manually.");
    }
  }

  return (
    <Dialog open={open} onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-2xl overflow-hidden">
        <DialogHeader className="min-w-0">
          <DialogTitle className="text-base">Workspace Settings</DialogTitle>
          <DialogDescription>
            Copy this prompt into your AI coding agent. It connects via OAuth 2.1 / OIDC and installs all built-in skills over HTTP.
          </DialogDescription>
        </DialogHeader>

        <div ref={dialogBodyRef} className="min-w-0 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-muted/30 px-3.5 py-2.5">
            <div className="flex min-w-0 items-center gap-2.5">
              <span className="shrink-0 text-xs font-medium text-muted-foreground">MCP Endpoint</span>
              <code className="truncate font-mono text-xs text-foreground">{origin}/mcp</code>
            </div>
            <Badge variant="secondary" className="shrink-0 font-mono text-[11px]">
              Streamable HTTP · OAuth 2.1
            </Badge>
          </div>

          <div className="min-w-0 overflow-hidden rounded-lg border border-border bg-card">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/40 px-3.5 py-2">
              <span className="text-xs font-medium text-muted-foreground">Agent Setup Prompt</span>
              <Button
                type="button"
                size="xs"
                variant="ghost"
                aria-label={copied ? "Copied prompt" : "Copy prompt"}
                onClick={() => void handleCopy()}
              >
                {copied ? <Check className="size-3.5 text-primary" /> : <Copy className="size-3.5" />}
                {copied ? "Copied" : "Copy"}
              </Button>
            </div>
            <pre className="max-h-72 overflow-y-auto overflow-x-hidden bg-background/60 p-4 font-mono text-xs leading-relaxed whitespace-pre-wrap break-all text-foreground">
              {prompt}
            </pre>
          </div>

          {copyError && (
            <p role="alert" className="text-xs text-destructive">
              {copyError}
            </p>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
