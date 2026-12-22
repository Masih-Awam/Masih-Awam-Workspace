import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { Bot, Check, Copy, Eye, EyeOff, KeyRound, ShieldCheck } from "lucide-react";
import { changePassword } from "@/adapters/auth-api";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { buildAgentSkillInstallPrompt, normalizeWorkspaceOrigin } from "@/domain/agent-skill-setup";
import { useAuthStore } from "@/store/auth-store";

export function WorkspaceSettingsDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const user = useAuthStore((s) => s.user);
  const [copied, setCopied] = useState(false);
  const [copyError, setCopyError] = useState<string | null>(null);
  const dialogBodyRef = useRef<HTMLDivElement>(null);

  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [showCurrent, setShowCurrent] = useState(false);
  const [showNew, setShowNew] = useState(false);
  const [showConfirm, setShowConfirm] = useState(false);
  const [savingPassword, setSavingPassword] = useState(false);
  const [passwordError, setPasswordError] = useState<string | null>(null);
  const [passwordSuccess, setPasswordSuccess] = useState<string | null>(null);

  const rawOrigin = typeof window !== "undefined" ? window.location.origin : undefined;
  const origin = useMemo(() => normalizeWorkspaceOrigin(rawOrigin), [rawOrigin]);
  const prompt = useMemo(() => buildAgentSkillInstallPrompt({ origin }), [origin]);

  useEffect(() => {
    if (!copied) return;
    const timer = window.setTimeout(() => setCopied(false), 2000);
    return () => window.clearTimeout(timer);
  }, [copied]);

  function handleDialogOpenChange(isOpen: boolean) {
    if (isOpen) return;
    setCurrentPassword("");
    setNewPassword("");
    setConfirmPassword("");
    setShowCurrent(false);
    setShowNew(false);
    setShowConfirm(false);
    setPasswordError(null);
    setPasswordSuccess(null);
    onClose();
  }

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

  async function handleChangePassword(event: FormEvent) {
    event.preventDefault();
    setPasswordError(null);
    setPasswordSuccess(null);
    if (!currentPassword) {
      setPasswordError("Enter your current password.");
      return;
    }
    if (!newPassword) {
      setPasswordError("Enter a new password.");
      return;
    }
    if (newPassword === currentPassword) {
      setPasswordError("New password must be different from your current password.");
      return;
    }
    if (newPassword !== confirmPassword) {
      setPasswordError("New password and confirmation do not match.");
      return;
    }

    setSavingPassword(true);
    const result = await changePassword(currentPassword, newPassword, confirmPassword);
    setSavingPassword(false);
    if (!result.ok) {
      setPasswordError(result.message);
      return;
    }
    setCurrentPassword("");
    setNewPassword("");
    setConfirmPassword("");
    setPasswordSuccess("Password updated successfully. Other active sessions have been signed out.");
  }

  return (
    <Dialog open={open} onOpenChange={handleDialogOpenChange}>
      <DialogContent className="sm:max-w-2xl overflow-hidden">
        <DialogHeader className="min-w-0">
          <DialogTitle className="text-base">Workspace Settings</DialogTitle>
          <DialogDescription>
            Manage your AI coding agent connection and account security.
          </DialogDescription>
        </DialogHeader>

        <Tabs defaultValue="agent" className="min-w-0">
          <TabsList className="grid w-full grid-cols-2">
            <TabsTrigger value="agent" className="gap-1.5 text-xs">
              <Bot className="size-3.5" />
              Agent &amp; MCP
            </TabsTrigger>
            <TabsTrigger value="security" className="gap-1.5 text-xs">
              <ShieldCheck className="size-3.5" />
              Account &amp; Security
            </TabsTrigger>
          </TabsList>

          <TabsContent value="agent" className="mt-3">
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
          </TabsContent>

          <TabsContent value="security" className="mt-3">
            <div className="space-y-4">
              {user && (
                <div className="flex items-center justify-between gap-3 rounded-lg border border-border bg-muted/30 px-3.5 py-2.5">
                  <div className="min-w-0">
                    <p className="truncate text-xs font-semibold text-foreground">{user.name}</p>
                    <p className="truncate text-[11px] text-muted-foreground">{user.email}</p>
                  </div>
                  <Badge variant="secondary" className="shrink-0 text-[11px]">
                    Signed in
                  </Badge>
                </div>
              )}

              <form onSubmit={(e) => void handleChangePassword(e)} className="space-y-3 rounded-lg border border-border bg-card p-4">
                <div className="flex items-center gap-2">
                  <KeyRound className="size-4 text-primary" />
                  <h3 className="text-sm font-semibold text-foreground">Change Password</h3>
                </div>

                <div className="space-y-1.5">
                  <label htmlFor="ws-current-password" className="text-xs font-medium text-foreground">
                    Current Password
                  </label>
                  <div className="relative">
                    <Input
                      id="ws-current-password"
                      type={showCurrent ? "text" : "password"}
                      autoComplete="current-password"
                      value={currentPassword}
                      onChange={(e) => setCurrentPassword(e.target.value)}
                      placeholder="Enter current password"
                      className="pr-9 text-xs"
                    />
                    <button
                      type="button"
                      aria-label={showCurrent ? "Hide current password" : "Show current password"}
                      onClick={() => setShowCurrent((v) => !v)}
                      className="absolute inset-y-0 right-2 flex items-center text-muted-foreground hover:text-foreground"
                    >
                      {showCurrent ? <EyeOff className="size-3.5" /> : <Eye className="size-3.5" />}
                    </button>
                  </div>
                </div>

                <div className="grid gap-3 sm:grid-cols-2">
                  <div className="space-y-1.5">
                    <label htmlFor="ws-new-password" className="text-xs font-medium text-foreground">
                      New Password
                    </label>
                    <div className="relative">
                      <Input
                        id="ws-new-password"
                        type={showNew ? "text" : "password"}
                        autoComplete="new-password"
                        value={newPassword}
                        onChange={(e) => setNewPassword(e.target.value)}
                        placeholder="Enter new password"
                        className="pr-9 text-xs"
                      />
                      <button
                        type="button"
                        aria-label={showNew ? "Hide new password" : "Show new password"}
                        onClick={() => setShowNew((v) => !v)}
                        className="absolute inset-y-0 right-2 flex items-center text-muted-foreground hover:text-foreground"
                      >
                        {showNew ? <EyeOff className="size-3.5" /> : <Eye className="size-3.5" />}
                      </button>
                    </div>
                  </div>

                  <div className="space-y-1.5">
                    <label htmlFor="ws-confirm-password" className="text-xs font-medium text-foreground">
                      Confirm New Password
                    </label>
                    <div className="relative">
                      <Input
                        id="ws-confirm-password"
                        type={showConfirm ? "text" : "password"}
                        autoComplete="new-password"
                        value={confirmPassword}
                        onChange={(e) => setConfirmPassword(e.target.value)}
                        placeholder="Re-enter new password"
                        className="pr-9 text-xs"
                      />
                      <button
                        type="button"
                        aria-label={showConfirm ? "Hide confirm password" : "Show confirm password"}
                        onClick={() => setShowConfirm((v) => !v)}
                        className="absolute inset-y-0 right-2 flex items-center text-muted-foreground hover:text-foreground"
                      >
                        {showConfirm ? <EyeOff className="size-3.5" /> : <Eye className="size-3.5" />}
                      </button>
                    </div>
                  </div>
                </div>

                {passwordError && (
                  <p role="alert" className="text-xs text-destructive">
                    {passwordError}
                  </p>
                )}
                {passwordSuccess && (
                  <p role="status" className="text-xs text-primary">
                    {passwordSuccess}
                  </p>
                )}

                <div className="flex justify-end pt-1">
                  <Button type="submit" size="sm" disabled={savingPassword}>
                    {savingPassword ? "Updating..." : "Update Password"}
                  </Button>
                </div>
              </form>
            </div>
          </TabsContent>
        </Tabs>
      </DialogContent>
    </Dialog>
  );
}
