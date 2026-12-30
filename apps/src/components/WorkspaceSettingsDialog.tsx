import { Suspense, lazy, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Bot, Check, Copy, Database, GitBranch, KeyRound, ShieldCheck, Trash2, Wrench } from "lucide-react";
import { ensureMcpToken, revokeMcpToken, type McpTokenState } from "@/adapters/mcp-api";
import { InlineStatusSkeleton, PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { buildAgentSkillInstallPrompt, normalizeWorkspaceOrigin } from "@/domain/agent-skill-setup";
import { useAuthStore } from "@/store/auth-store";
import type { WorkspaceSettingsTab } from "@/store/settings-store";

const ScopedGrantsCard = lazy(() =>
  import("@/components/ScopedGrantsCard").then((m) => ({ default: m.ScopedGrantsCard })),
);
const WorkspaceGitHubTab = lazy(() =>
  import("@/components/WorkspaceGitHubTab").then((m) => ({ default: m.WorkspaceGitHubTab })),
);
const WorkspaceToolchainsTab = lazy(() =>
  import("@/components/WorkspaceToolchainsTab").then((m) => ({ default: m.WorkspaceToolchainsTab })),
);
const WorkspaceDatabasesTab = lazy(() =>
  import("@/components/WorkspaceDatabasesTab").then((m) => ({ default: m.WorkspaceDatabasesTab })),
);

function maskBearerToken(token: string): string {
  if (token.length <= 16) return `${token.slice(0, 6)}••••`;
  return `${token.slice(0, 14)}••••${token.slice(-4)}`;
}

function formatExpiry(iso?: string): string {
  if (!iso) return "Valid for 24 hours";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "Valid for 24 hours";
  return `Expires ${d.toLocaleString()}`;
}

export type { WorkspaceSettingsTab } from "@/store/settings-store";

export function WorkspaceSettingsDialog({
  open,
  initialTab = "agent",
  tab,
  itemId = null,
  requestedProfiles = [],
  onTabChange,
  onClose,
}: {
  open: boolean;
  initialTab?: WorkspaceSettingsTab;
  /** Controlled active tab when opened by the app-level Settings store. */
  tab?: WorkspaceSettingsTab;
  itemId?: string | null;
  requestedProfiles?: string[];
  onTabChange?: (tab: WorkspaceSettingsTab) => void;
  onClose: () => void;
}) {
  const [tabOverride, setTabOverride] = useState<WorkspaceSettingsTab | null>(null);
  const controlled = tab !== undefined;
  const activeTab = controlled ? tab : (tabOverride ?? initialTab);
  const setActiveTab = (next: WorkspaceSettingsTab) => {
    if (!controlled) setTabOverride(next);
    onTabChange?.(next);
  };
  const handleClose = () => {
    setTabOverride(null);
    onClose();
  };
  const user = useAuthStore((s) => s.user);
  const [copied, setCopied] = useState(false);
  const [copyError, setCopyError] = useState<string | null>(null);
  const [tokenState, setTokenState] = useState<McpTokenState | null>(null);
  const [tokenLoading, setTokenLoading] = useState(false);
  const [tokenBusy, setTokenBusy] = useState(false);
  const [tokenError, setTokenError] = useState<string | null>(null);
  const [revokedNotice, setRevokedNotice] = useState(false);
  const dialogBodyRef = useRef<HTMLDivElement>(null);

  const rawOrigin = typeof window !== "undefined" ? window.location.origin : undefined;
  const origin = useMemo(() => normalizeWorkspaceOrigin(rawOrigin), [rawOrigin]);
  const prompt = useMemo(
    () =>
      buildAgentSkillInstallPrompt({
        origin,
        bearerToken: tokenState?.active ? tokenState.token : undefined,
        expiresAt: tokenState?.active ? tokenState.expiresAt : undefined,
      }),
    [origin, tokenState],
  );

  const tokenGenRef = useRef(0);

  const loadToken = useCallback(async () => {
    const gen = ++tokenGenRef.current;
    setTokenLoading(true);
    setTokenError(null);
    setRevokedNotice(false);
    try {
      const next = await ensureMcpToken();
      if (gen !== tokenGenRef.current) return;
      setTokenState(next);
    } catch (err) {
      if (gen !== tokenGenRef.current) return;
      setTokenError(err instanceof Error ? err.message : "Failed to load MCP Bearer token.");
    } finally {
      if (gen === tokenGenRef.current) {
        setTokenLoading(false);
      }
    }
  }, []);

  const cancelTokenLoad = useCallback(() => {
    tokenGenRef.current++;
  }, []);

  useEffect(() => {
    if (!open || activeTab !== "agent") return;
    let active = true;
    queueMicrotask(() => {
      if (active) void loadToken();
    });
    return () => {
      active = false;
      cancelTokenLoad();
    };
  }, [open, activeTab, loadToken, cancelTokenLoad]);

  useEffect(() => {
    if (!copied) return;
    const timer = window.setTimeout(() => setCopied(false), 2000);
    return () => window.clearTimeout(timer);
  }, [copied]);

  function handleDialogOpenChange(isOpen: boolean) {
    if (isOpen) return;
    handleClose();
  }

  async function handleRevoke() {
    setTokenBusy(true);
    setTokenError(null);
    try {
      await revokeMcpToken();
      setTokenState({ active: false });
      setRevokedNotice(true);
      setCopied(false);
    } catch (err) {
      setTokenError(err instanceof Error ? err.message : "Failed to revoke MCP Bearer token.");
    } finally {
      setTokenBusy(false);
    }
  }

  async function handleCopy() {
    if (!tokenState?.active || !tokenState.token) return;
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

  const hasActiveToken = Boolean(tokenState?.active && tokenState.token);

  return (
    <Dialog open={open} onOpenChange={handleDialogOpenChange}>
      <DialogContent className="flex max-h-[calc(100dvh-2rem)] w-full flex-col gap-0 overflow-hidden p-0 sm:max-w-4xl">
        <DialogHeader className="shrink-0 space-y-1.5 border-b border-border/60 px-6 py-5 pr-14">
          <DialogTitle className="text-lg font-semibold tracking-tight">Workspace Settings</DialogTitle>
          <DialogDescription className="text-xs leading-relaxed text-muted-foreground">
            Manage workspace connections, dependencies and security.
          </DialogDescription>
        </DialogHeader>

        <Tabs value={activeTab} onValueChange={(v) => setActiveTab(v as WorkspaceSettingsTab)} className="flex min-h-0 flex-1 flex-col">
          <div className="shrink-0 border-b border-border/60 bg-muted/20 px-6 py-3">
            <TabsList className="grid h-auto w-full grid-cols-2 gap-1 rounded-xl border border-border/70 bg-background/40 p-1 sm:grid-cols-5">
              <TabsTrigger value="agent" className="h-8 gap-1.5 rounded-lg px-2 text-[11px] font-medium sm:text-xs">
                <Bot className="size-3.5" />
                Agent &amp; MCP
              </TabsTrigger>
              <TabsTrigger value="github" className="h-8 gap-1.5 rounded-lg px-2 text-[11px] font-medium sm:text-xs">
                <GitBranch className="size-3.5" />
                GitHub
              </TabsTrigger>
              <TabsTrigger value="databases" className="h-8 gap-1.5 rounded-lg px-2 text-[11px] font-medium sm:text-xs">
                <Database className="size-3.5" />
                Databases
              </TabsTrigger>
              <TabsTrigger value="toolchains" className="h-8 gap-1.5 rounded-lg px-2 text-[11px] font-medium sm:text-xs">
                <Wrench className="size-3.5" />
                Toolchains &amp; LSP
              </TabsTrigger>
              <TabsTrigger value="security" className="h-8 gap-1.5 rounded-lg px-2 text-[11px] font-medium sm:text-xs">
                <ShieldCheck className="size-3.5" />
                Security
              </TabsTrigger>
            </TabsList>
          </div>

          <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
          <TabsContent value="agent" className="mt-0">
            <div ref={dialogBodyRef} className="min-w-0 space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-muted/30 px-3.5 py-2.5">
                <div className="flex min-w-0 items-center gap-2.5">
                  <span className="shrink-0 text-xs font-medium text-muted-foreground">MCP Endpoint</span>
                  <code className="truncate font-mono text-xs text-foreground">{origin}/mcp</code>
                </div>
                <Badge variant="secondary" className="shrink-0 font-mono text-[11px]">
                  Streamable HTTP · Bearer (24h)
                </Badge>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-muted/20 px-3.5 py-2.5">
                {tokenLoading ? (
                  <div className="w-full">
                    <InlineStatusSkeleton label="Loading 24h MCP Bearer token..." />
                  </div>
                ) : hasActiveToken && tokenState?.token ? (
                  <>
                    <div className="min-w-0 space-y-0.5">
                      <div className="flex items-center gap-2">
                        <KeyRound className="size-3.5 shrink-0 text-primary" aria-hidden="true" />
                        <code className="truncate font-mono text-xs text-foreground">
                          {maskBearerToken(tokenState.token)}
                        </code>
                      </div>
                      <p className="text-[11px] text-muted-foreground">
                        {formatExpiry(tokenState.expiresAt)}
                      </p>
                    </div>
                    <Button
                      type="button"
                      size="xs"
                      variant="outline"
                      disabled={tokenBusy}
                      onClick={() => void handleRevoke()}
                      className="shrink-0 text-destructive hover:text-destructive"
                    >
                      <Trash2 className="size-3.5" />
                      Revoke
                    </Button>
                  </>
                ) : (
                  <>
                    <div className="min-w-0 space-y-0.5">
                      <p className="text-xs font-medium text-foreground">
                        {revokedNotice ? "Bearer token revoked" : "No active Bearer token"}
                      </p>
                      <p className="text-[11px] text-muted-foreground">
                        {revokedNotice
                          ? "Bearer token revoked. Any AI agent using the previous token can no longer access MCP."
                          : "Generate a 24-hour Bearer token to connect your AI agent without interactive login."}
                      </p>
                    </div>
                    <Button
                      type="button"
                      size="xs"
                      disabled={tokenBusy}
                      onClick={() => void loadToken()}
                      className="shrink-0"
                    >
                      <KeyRound className="size-3.5" />
                      Generate Token (24h)
                    </Button>
                  </>
                )}
              </div>

              {tokenError && (
                <div role="alert" className="flex items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
                  <span>{tokenError}</span>
                  <Button type="button" size="xs" variant="ghost" onClick={() => void loadToken()}>
                    Retry
                  </Button>
                </div>
              )}

              <div className="min-w-0 overflow-hidden rounded-lg border border-border bg-card">
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/40 px-3.5 py-2">
                  <span className="text-xs font-medium text-muted-foreground">Agent Setup Prompt</span>
                  <Button
                    type="button"
                    size="xs"
                    variant="ghost"
                    disabled={tokenLoading || !hasActiveToken}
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

              <Suspense fallback={<PanelListSkeleton rows={3} label="Loading scoped grants..." />}>
                <ScopedGrantsCard />
              </Suspense>
            </div>
          </TabsContent>

          <TabsContent value="github" className="mt-0">
            <Suspense fallback={<PanelListSkeleton rows={3} label="Loading GitHub settings..." />}>
              <WorkspaceGitHubTab />
            </Suspense>
          </TabsContent>

          <TabsContent value="databases" className="mt-0">
            <Suspense fallback={<PanelListSkeleton rows={4} label="Loading databases..." />}>
              <WorkspaceDatabasesTab itemId={itemId} />
            </Suspense>
          </TabsContent>

          <TabsContent value="toolchains" className="mt-0">
            <Suspense fallback={<PanelListSkeleton rows={5} label="Loading toolchains..." />}>
              <WorkspaceToolchainsTab itemId={itemId} requestedProfiles={requestedProfiles} />
            </Suspense>
          </TabsContent>

          <TabsContent value="security" className="mt-0">
            <div className="space-y-4">
              {user && (
                <div className="flex items-center justify-between gap-3 rounded-lg border border-border bg-muted/30 px-3.5 py-2.5">
                  <div className="min-w-0">
                    <p className="truncate text-xs font-semibold text-foreground">{user.name}</p>
                    <p className="truncate text-[11px] text-muted-foreground">{user.email}</p>
                  </div>
                  <Badge variant="secondary" className="shrink-0 text-[11px]">
                    Nexus SSO
                  </Badge>
                </div>
              )}

              <div className="space-y-2 rounded-lg border border-border bg-card p-4">
                <div className="flex items-center gap-2">
                  <ShieldCheck className="size-4 text-primary" aria-hidden="true" />
                  <h3 className="text-sm font-semibold text-foreground">Single Sign-On (OIDC)</h3>
                </div>
                <p className="text-xs leading-relaxed text-muted-foreground">
                  Authentication and session management use built-in Masih Awam Nexus device pairing. Confirm the displayed code on the official Masih Awam page; no password is entered in Workspace.
                </p>
              </div>
            </div>
          </TabsContent>
          </div>
        </Tabs>
      </DialogContent>
    </Dialog>
  );
}
