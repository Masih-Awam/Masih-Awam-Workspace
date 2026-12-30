import { useCallback, useEffect, useRef, useState, type MouseEvent } from "react";
import { Navigate, useLocation } from "react-router-dom";
import { Check, Copy, ExternalLink, Loader2, LogIn, RotateCw } from "lucide-react";
import {
  DeviceAuthError,
  cancelDevicePairing,
  fetchAuthStatus,
  pollDevicePairing,
  startDevicePairing,
  type AuthStatusResult,
} from "@/adapters/auth-api";
import { isDesktopMode, openExternalUrl, waitForDesktopBridge } from "@/adapters/desktop-api";
import { authErrorMessage, safeReturnTo, type DevicePairingStart } from "@/domain/auth";
import { BrandMark } from "@/components/BrandMark";
import { LoginPageSkeleton } from "@/components/PageSkeletons";
import { ThemeToggle } from "@/components/theme-toggle";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { SSO_LOGGED_OUT_KEY, useAuthStore } from "@/store/auth-store";
import { LoginShowcaseCarousel } from "./LoginShowcaseCarousel";

type StatusState = "loading" | "ready" | "unreachable";

type PairingState =
  | { phase: "idle" }
  | { phase: "starting" }
  | ({ phase: "waiting" } & DevicePairingStart)
  | { phase: "completing" }
  | { phase: "terminal"; kind: "expired" | "denied" | "error"; code: string; message?: string };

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

function formatRemaining(totalSeconds: number): string {
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;
  return `${minutes}:${String(seconds).padStart(2, "0")}`;
}

async function openInSystemBrowser(url: string): Promise<boolean> {
  if (!(await waitForDesktopBridge())) return false;
  return openExternalUrl(url);
}

export function LoginPage() {
  const location = useLocation();
  const signedIn = useAuthStore((state) => state.user !== null);
  const checked = useAuthStore((state) => state.checked);
  const sessionStatus = useAuthStore((state) => state.sessionStatus);
  const check = useAuthStore((state) => state.check);

  const [statusState, setStatusState] = useState<StatusState>("loading");
  const [authStatus, setAuthStatus] = useState<AuthStatusResult | null>(null);
  const [statusCheckNonce, setStatusCheckNonce] = useState(0);
  const [pairing, setPairing] = useState<PairingState>({ phase: "idle" });
  const [cancelledNotice, setCancelledNotice] = useState(false);
  const [copied, setCopied] = useState(false);
  const [copyFailed, setCopyFailed] = useState(false);
  const [openError, setOpenError] = useState(false);
  const [completedReturnTo, setCompletedReturnTo] = useState<string | null>(null);
  const [nowMs, setNowMs] = useState(() => Date.now());
  const [justLoggedOut] = useState(() => consumeLoggedOutFlag());
  const desktop = isDesktopMode();
  const startSeq = useRef(0);
  const startingRef = useRef(false);
  const mountedRef = useRef(true);

  const params = new URLSearchParams(location.search);
  const authError = authErrorMessage(params.get("auth_error"));
  const returnTo = safeReturnTo(params.get("return_to"));

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      startSeq.current += 1;
    };
  }, []);

  useEffect(() => {
    if (!checked) void check();
  }, [checked, check]);

  useEffect(() => {
    if (!checked || signedIn) return;
    let active = true;
    void fetchAuthStatus().then((result) => {
      if (!active) return;
      setAuthStatus(result);
      setStatusState(result.status === "ok" ? "ready" : "unreachable");
    });
    return () => {
      active = false;
    };
  }, [checked, signedIn, statusCheckNonce]);

  const handleStart = useCallback(async () => {
    if (startingRef.current) return;
    if (authStatus?.status === "ok" && !authStatus.available) return;
    startingRef.current = true;
    const seq = ++startSeq.current;
    setCancelledNotice(false);
    setCopied(false);
    setCopyFailed(false);
    setOpenError(false);
    setPairing({ phase: "starting" });
    try {
      const desktopMode = isDesktopMode();
      const started = await startDevicePairing(returnTo, desktopMode);
      if (seq !== startSeq.current) {
        void cancelDevicePairing(started.transactionId).catch(() => {});
        return;
      }
      setNowMs(Date.now());
      setPairing({ phase: "waiting", ...started });
      if (desktopMode || started.desktop) {
        const bridgeReady = await waitForDesktopBridge();
        if (seq !== startSeq.current) return;
        const opened = bridgeReady && openExternalUrl(started.verificationUri);
        if (seq === startSeq.current) setOpenError(!opened);
      }
    } catch (error) {
      if (seq !== startSeq.current) return;
      if (error instanceof DeviceAuthError) {
        setPairing({
          phase: "terminal",
          kind: "error",
          code: error.code,
          ...(error.code === "https_required" ? { message: error.message } : {}),
        });
      } else {
        setPairing({ phase: "terminal", kind: "error", code: "oidc_unavailable" });
      }
    } finally {
      if (seq === startSeq.current) startingRef.current = false;
    }
  }, [authStatus, returnTo]);

  // Countdown and expiry are client-side only; the backend also expires the transaction.
  useEffect(() => {
    if (pairing.phase !== "waiting") return;
    const expiresMs = Date.parse(pairing.expiresAt);
    const timer = window.setInterval(() => {
      const current = Date.now();
      setNowMs(current);
      if (Number.isFinite(expiresMs) && current >= expiresMs) {
        window.clearInterval(timer);
        setPairing((prev) =>
          prev.phase === "waiting" && prev.transactionId === pairing.transactionId
            ? { phase: "terminal", kind: "expired", code: "invalid_state" }
            : prev,
        );
      }
    }, 1000);
    return () => window.clearInterval(timer);
  }, [pairing]);

  // Lazy, visibility-aware, non-overlapping polling. Only active while waiting.
  useEffect(() => {
    if (pairing.phase !== "waiting") return;
    const txID = pairing.transactionId;
    const expiresMs = Date.parse(pairing.expiresAt);
    const controller = new AbortController();
    let active = true;
    let inFlight = false;
    let timer: number | undefined;
    let transientFailures = 0;

    const schedule = (seconds: number) => {
      if (!active) return;
      if (timer !== undefined) window.clearTimeout(timer);
      timer = window.setTimeout(() => void tick(), Math.max(1, seconds) * 1000);
    };

    const tick = async () => {
      if (!active || inFlight) return;
      if (typeof document !== "undefined" && document.hidden) return;
      if (Number.isFinite(expiresMs) && Date.now() >= expiresMs) return;
      inFlight = true;
      try {
        const result = await pollDevicePairing(txID, controller.signal);
        if (!active) return;
        transientFailures = 0;
        if (result.status === "pending") {
          schedule(result.retryAfter);
          return;
        }
        if (result.status === "complete") {
          const nextReturn = safeReturnTo(result.returnTo ?? pairing.returnTo);
          setCompletedReturnTo(nextReturn);
          setPairing({ phase: "completing" });
          void check().then(() => {
            if (!mountedRef.current) return;
            const state = useAuthStore.getState();
            if (!state.user) {
              setPairing({ phase: "terminal", kind: "error", code: "session_failed" });
            } else {
              // Re-render explicitly so tests/mocks that do not subscribe to
              // the store observe the signed-in state as well.
              setPairing({ phase: "completing" });
            }
          });
          return;
        }
        if (result.status === "denied") {
          setPairing({ phase: "terminal", kind: "denied", code: result.error ?? "access_denied" });
          return;
        }
        if (result.status === "expired") {
          setPairing({ phase: "terminal", kind: "expired", code: "invalid_state" });
          return;
        }
        setPairing({ phase: "terminal", kind: "error", code: result.error ?? "callback_failed" });
      } catch (error) {
        if (!active || controller.signal.aborted) return;
        if (error instanceof DeviceAuthError) {
          if (error.status === 403 || error.status === 410 || error.code === "pairing_binding_invalid") {
            setPairing({ phase: "terminal", kind: "expired", code: "invalid_state" });
            return;
          }
          if (error.status >= 400 && error.status < 500 && error.status !== 429) {
            setPairing({ phase: "terminal", kind: "error", code: error.code });
            return;
          }
        }
        transientFailures += 1;
        if (transientFailures >= 4) {
          setPairing({ phase: "terminal", kind: "error", code: "oidc_unavailable" });
          return;
        }
        schedule(Math.min(15, 2 ** (transientFailures - 1) * 2));
      } finally {
        inFlight = false;
      }
    };

    const onVisibility = () => {
      if (typeof document === "undefined") return;
      if (document.hidden) {
        if (timer !== undefined) {
          window.clearTimeout(timer);
          timer = undefined;
        }
      } else if (active && !inFlight) {
        if (timer !== undefined) {
          window.clearTimeout(timer);
          timer = undefined;
        }
        void tick();
      }
    };
    document.addEventListener("visibilitychange", onVisibility);
    schedule(pairing.interval);
    return () => {
      active = false;
      controller.abort();
      if (timer !== undefined) window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [pairing, check]);

  if (signedIn) return <Navigate to={completedReturnTo ?? returnTo} replace />;
  if (!checked || statusState === "loading") return <LoginPageSkeleton />;

  const retryCheck = () => {
    setStatusState("loading");
    if (sessionStatus === "unreachable") {
      void check();
    }
    setStatusCheckNonce((n) => n + 1);
  };

  const handleCancel = () => {
    if (pairing.phase !== "waiting") return;
    const txID = pairing.transactionId;
    startSeq.current += 1;
    startingRef.current = false;
    setPairing({ phase: "idle" });
    setCancelledNotice(true);
    setOpenError(false);
    setCopied(false);
    void cancelDevicePairing(txID).catch(() => {});
  };

  const handleCopy = async () => {
    if (pairing.phase !== "waiting") return;
    try {
      if (!navigator.clipboard?.writeText) throw new Error("clipboard unavailable");
      await navigator.clipboard.writeText(pairing.userCode);
      setCopied(true);
      setCopyFailed(false);
    } catch {
      setCopied(false);
      setCopyFailed(true);
    }
  };

  const handleContinue = async (event: MouseEvent<HTMLAnchorElement>) => {
    if (pairing.phase !== "waiting" || !desktop) return;
    event.preventDefault();
    const opened = await openInSystemBrowser(pairing.verificationUri);
    setOpenError(!opened);
  };

  const readyUnavailable = authStatus?.status === "ok" && !authStatus.available;
  const remainingSeconds =
    pairing.phase === "waiting"
      ? Math.max(0, Math.ceil((Date.parse(pairing.expiresAt) - nowMs) / 1000))
      : 0;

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
              <CardDescription>Pair this Workspace with your Masih Awam Nexus account.</CardDescription>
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
            ) : readyUnavailable && authStatus?.status === "ok" ? (
              <div className="space-y-3">
                <p role="alert" className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
                  {authStatus.message ?? "Sign-in is not available for this Workspace configuration."}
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

                {cancelledNotice && !authError && pairing.phase === "idle" && (
                  <p role="status" className="rounded-lg border border-border bg-muted/50 px-3 py-2 text-center text-xs text-muted-foreground">
                    Sign-in canceled.
                  </p>
                )}

                {authError && (
                  <p role="alert" className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
                    {authError}
                  </p>
                )}

                {pairing.phase === "waiting" && (
                  <div role="status" aria-live="polite" className="space-y-3 rounded-lg border border-border bg-muted/40 p-3 text-center text-xs text-muted-foreground">
                    <p className="text-sm font-medium text-foreground">Finish signing in at Masih Awam</p>
                    <p>
                      Open the official Masih Awam page, match this code, and confirm it only for a Workspace instance you trust. Pair only a Workspace you trust; starting the request alone does not verify the host.
                    </p>
                    <div className="flex items-center justify-center gap-2">
                      <code
                        aria-label="Verification code"
                        className="rounded-md border border-border bg-background px-3 py-1.5 font-mono text-base font-semibold tracking-[0.2em] text-foreground"
                      >
                        {pairing.userCode}
                      </code>
                      <Button
                        type="button"
                        size="xs"
                        variant="outline"
                        onClick={() => void handleCopy()}
                        aria-label="Copy verification code"
                      >
                        {copied ? <Check className="size-3" aria-hidden="true" /> : <Copy className="size-3" aria-hidden="true" />}
                        {copied ? "Copied" : "Copy"}
                      </Button>
                    </div>
                    {copyFailed && (
                      <p role="alert" className="text-xs text-destructive">
                        Could not copy the code. Select it and copy manually.
                      </p>
                    )}
                    <p aria-live="off">
                      Code expires in {formatRemaining(remainingSeconds)}
                    </p>
                    <p className="flex items-center justify-center gap-1.5">
                      <Loader2 className="size-3.5 animate-spin" aria-hidden="true" />
                      Waiting for approval in Nexus…
                    </p>
                    {openError && (
                      <p role="alert" className="rounded-md border border-destructive/30 bg-destructive/10 px-2 py-1.5 text-xs text-destructive">
                        Could not open your browser. Use the Continue to Masih Awam button below.
                      </p>
                    )}
                    <div className="flex flex-col gap-2 pt-1">
                      <Button asChild variant="outline" className="w-full rounded-full">
                        <a
                          href={pairing.verificationUri}
                          target="_blank"
                          rel="noopener noreferrer"
                          onClick={(event) => void handleContinue(event)}
                        >
                          <ExternalLink className="size-4" aria-hidden="true" />
                          Continue to Masih Awam
                        </a>
                      </Button>
                      <Button type="button" size="sm" variant="ghost" onClick={handleCancel} className="w-full rounded-full">
                        Cancel
                      </Button>
                    </div>
                  </div>
                )}

                {pairing.phase === "completing" && (
                  <div role="status" className="flex items-center justify-center gap-2 rounded-lg border border-border bg-muted/40 px-3 py-3 text-sm text-muted-foreground">
                    <Loader2 className="size-4 animate-spin" aria-hidden="true" />
                    Finishing sign-in…
                  </div>
                )}

                {pairing.phase === "terminal" && (
                  <p role="alert" className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
                    {pairing.kind === "expired"
                      ? "Your verification code expired or this sign-in request is no longer valid. Start sign-in again to get a new code."
                      : pairing.kind === "denied"
                        ? authErrorMessage("access_denied")
                        : pairing.message ?? authErrorMessage(pairing.code)}
                  </p>
                )}

                {pairing.phase !== "waiting" && pairing.phase !== "completing" && (
                  <Button
                    type="button"
                    onClick={() => void handleStart()}
                    disabled={pairing.phase === "starting"}
                    className="w-full rounded-full"
                  >
                    {pairing.phase === "starting" ? (
                      <Loader2 className="size-4 animate-spin" aria-hidden="true" />
                    ) : (
                      <LogIn className="size-4" aria-hidden="true" />
                    )}
                    {pairing.phase === "starting"
                      ? "Starting sign-in…"
                      : pairing.phase === "terminal"
                        ? "Try again"
                        : "Sign in with Nexus"}
                  </Button>
                )}
              </>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
