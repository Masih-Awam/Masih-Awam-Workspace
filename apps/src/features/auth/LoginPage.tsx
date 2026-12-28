import { useCallback, useEffect, useRef, useState } from "react";
import { Navigate, useLocation } from "react-router-dom";
import { LogIn, RotateCw } from "lucide-react";
import { fetchAuthStatus, startNexusLogin } from "@/adapters/auth-api";
import {
  cancelDesktopLogin,
  isDesktopMode,
  openExternalUrl,
  pollDesktopLogin,
  startDesktopLogin,
} from "@/adapters/desktop-api";
import { authErrorMessage, safeReturnTo } from "@/domain/auth";
import { BrandMark } from "@/components/BrandMark";
import { LoginPageSkeleton } from "@/components/PageSkeletons";
import { ThemeToggle } from "@/components/theme-toggle";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { SSO_LOGGED_OUT_KEY, useAuthStore } from "@/store/auth-store";
import { LoginShowcaseCarousel } from "./LoginShowcaseCarousel";

type StatusState = "loading" | "ready" | "unreachable";

type DesktopFlowState =
  | { phase: "idle"; cancelled?: boolean }
  | { phase: "starting" }
  | { phase: "waiting"; transactionId: string; browserUrl: string }
  | { phase: "error"; code: string };

function consumeLoggedOutFlag(): boolean {
  if (typeof window === "undefined") return false;
  try {
    if (window.sessionStorage.getItem(SSO_LOGGED_OUT_KEY) === "1") {
      window.sessionStorage.removeItem(SSO_LOGGED_OUT_KEY);
      return true;
    }
  } catch {
    // Ignore storage restrictions.
  }
  return false;
}

export function LoginPage() {
  const location = useLocation();
  const signedIn = useAuthStore((state) => state.user !== null);
  const checked = useAuthStore((state) => state.checked);
  const sessionStatus = useAuthStore((state) => state.sessionStatus);
  const check = useAuthStore((state) => state.check);

  const [statusState, setStatusState] = useState<StatusState>("loading");
  const [statusCheckNonce, setStatusCheckNonce] = useState(0);
  const [redirecting, setRedirecting] = useState(false);
  const [justLoggedOut] = useState(() => consumeLoggedOutFlag());
  const autoRedirectedRef = useRef(false);
  const desktopAutoStartedRef = useRef(false);
  const desktop = isDesktopMode();
  const [desktopFlow, setDesktopFlow] = useState<DesktopFlowState>({ phase: "idle" });
  const desktopStartSeq = useRef(0);

  const params = new URLSearchParams(location.search);
  const authError = authErrorMessage(params.get("auth_error"));
  const returnTo = safeReturnTo(params.get("return_to"));

  useEffect(() => {
    if (!checked) void check();
  }, [checked, check]);

  useEffect(() => {
    if (!checked || signedIn) return;
    let active = true;
    void fetchAuthStatus().then((result) => {
      if (!active) return;
      if (result.status === "unreachable") {
        setStatusState("unreachable");
        return;
      }
      setStatusState("ready");
    });
    return () => {
      active = false;
    };
  }, [checked, signedIn, statusCheckNonce]);

  const beginDesktopLogin = useCallback(async () => {
    const seq = ++desktopStartSeq.current;
    setRedirecting(true);
    setDesktopFlow({ phase: "starting" });
    try {
      const started = await startDesktopLogin(returnTo);
      if (seq !== desktopStartSeq.current) return;
      setRedirecting(false);
      setDesktopFlow({ phase: "waiting", transactionId: started.transactionId, browserUrl: started.browserUrl });
    } catch {
      if (seq !== desktopStartSeq.current) return;
      setRedirecting(false);
      setDesktopFlow({ phase: "error", code: "oidc_unavailable" });
    }
  }, [returnTo]);

  useEffect(() => {
    if (!checked || signedIn || statusState !== "ready" || authError || justLoggedOut) {
      return;
    }
    if (desktop) {
      if (desktopAutoStartedRef.current) return;
      desktopAutoStartedRef.current = true;
      void beginDesktopLogin();
      return;
    }
    if (autoRedirectedRef.current) return;
    autoRedirectedRef.current = true;
    setRedirecting(true);
    startNexusLogin(returnTo);
  }, [checked, signedIn, statusState, authError, justLoggedOut, returnTo, desktop, beginDesktopLogin]);

  useEffect(() => {
    if (desktopFlow.phase !== "waiting") return;
    const { transactionId } = desktopFlow;
    const controller = new AbortController();
    let active = true;
    let timer: number | undefined;
    const tick = async () => {
      if (!active || (typeof document !== "undefined" && document.hidden)) return;
      try {
        const status = await pollDesktopLogin(transactionId, controller.signal);
        if (!active) return;
        if (status.status === "complete") {
          setDesktopFlow({ phase: "idle" });
          await check();
          return;
        }
        if (status.status === "error") {
          setDesktopFlow({ phase: "error", code: status.error || "callback_failed" });
          return;
        }
        if (status.status === "cancelled") {
          setDesktopFlow({ phase: "idle", cancelled: true });
          return;
        }
        if (status.status === "expired") {
          setDesktopFlow({ phase: "error", code: "invalid_state" });
          return;
        }
        timer = window.setTimeout(() => void tick(), 1000);
      } catch {
        if (!active) return;
        timer = window.setTimeout(() => void tick(), 2000);
      }
    };
    const onVisibility = () => {
      if (typeof document === "undefined") return;
      if (document.hidden) {
        if (timer !== undefined) window.clearTimeout(timer);
        timer = undefined;
      } else if (active) {
        void tick();
      }
    };
    document.addEventListener("visibilitychange", onVisibility);
    void tick();
    return () => {
      active = false;
      controller.abort();
      if (timer !== undefined) window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [desktopFlow, check]);

  if (signedIn) return <Navigate to={returnTo} replace />;
  if (!checked || statusState === "loading") return <LoginPageSkeleton />;

  const retryCheck = () => {
    setStatusState("loading");
    if (sessionStatus === "unreachable") {
      void check();
    }
    setStatusCheckNonce((n) => n + 1);
  };

  const handleNexusLogin = () => {
    if (desktop) {
      desktopAutoStartedRef.current = true;
      void beginDesktopLogin();
      return;
    }
    setRedirecting(true);
    startNexusLogin(returnTo);
  };

  const handleCancelDesktop = () => {
    if (desktopFlow.phase !== "waiting") return;
    const txId = desktopFlow.transactionId;
    setDesktopFlow({ phase: "idle", cancelled: true });
    void cancelDesktopLogin(txId).catch(() => {});
  };

  const handleReopenBrowser = () => {
    if (desktopFlow.phase !== "waiting") return;
    if (!openExternalUrl(desktopFlow.browserUrl)) {
      setDesktopFlow({ phase: "error", code: "oidc_unavailable" });
    }
  };

  return (
    <div className="relative grid min-h-dvh grid-cols-1 bg-background lg:grid-cols-[minmax(440px,1.05fr)_1fr]">
      <div className="absolute top-4 right-4 z-20">
        <ThemeToggle />
      </div>

      <LoginShowcaseCarousel />

      <div className="flex flex-col items-center justify-center px-6 py-10">
        <Card className="w-full max-w-sm border-border/80 shadow-xs">
          <CardHeader className="space-y-3 text-center">
            <div className="flex justify-center">
              <BrandMark className="size-9" />
            </div>
            <div className="space-y-1">
              <CardTitle className="text-xl tracking-tight">Sign in to Masih Awam Workspace</CardTitle>
              <CardDescription>Sign in with your Masih Awam Nexus account.</CardDescription>
            </div>
          </CardHeader>

          <CardContent className="space-y-4">
            {statusState === "unreachable" ? (
              <div className="space-y-3 text-center">
                <p role="alert" className="text-sm text-destructive">
                  Workspace is unreachable. Please try again.
                </p>
                <Button type="button" variant="outline" onClick={retryCheck} className="w-full rounded-full">
                  <RotateCw className="size-4" aria-hidden="true" />
                  Retry
                </Button>
              </div>
            ) : (
              <>
                {justLoggedOut && !authError && (
                  <p role="status" className="rounded-lg border border-border bg-muted/50 px-3 py-2 text-center text-xs text-muted-foreground">
                    You have been signed out.
                  </p>
                )}

                {authError && (
                  <p role="alert" className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
                    {authError}
                  </p>
                )}

                {desktop && desktopFlow.phase === "waiting" && (
                  <div role="status" className="space-y-3 rounded-lg border border-border bg-muted/40 p-3 text-center text-xs text-muted-foreground">
                    <p className="text-sm text-foreground">Finish signing in with Nexus in your browser.</p>
                    <p>This window will update automatically after authorization completes.</p>
                    <div className="flex flex-wrap items-center justify-center gap-2">
                      <Button type="button" size="xs" variant="outline" onClick={handleReopenBrowser}>
                        Open browser again
                      </Button>
                      <Button type="button" size="xs" variant="ghost" onClick={handleCancelDesktop}>
                        Cancel
                      </Button>
                    </div>
                  </div>
                )}

                {desktop && desktopFlow.phase === "error" && (
                  <p role="alert" className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
                    {authErrorMessage(desktopFlow.code)}
                  </p>
                )}

                <Button
                  type="button"
                  onClick={handleNexusLogin}
                  disabled={redirecting || (desktop && desktopFlow.phase === "waiting")}
                  className="w-full rounded-full"
                >
                  <LogIn className="size-4" aria-hidden="true" />
                  {redirecting || (desktop && desktopFlow.phase === "starting")
                    ? "Signing in..."
                    : desktop && desktopFlow.phase === "error"
                      ? "Try again"
                      : "Continue with Nexus"}
                </Button>
              </>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
