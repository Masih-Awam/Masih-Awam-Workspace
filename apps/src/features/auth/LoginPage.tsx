import { useEffect, useRef, useState } from "react";
import { Navigate, useLocation } from "react-router-dom";
import { LogIn, RotateCw, ShieldCheck } from "lucide-react";
import { fetchAuthStatus, startNexusLogin } from "@/adapters/auth-api";
import { authErrorMessage, safeReturnTo } from "@/domain/auth";
import { BrandMark } from "@/components/BrandMark";
import { LoginPageSkeleton } from "@/components/PageSkeletons";
import { ThemeToggle } from "@/components/theme-toggle";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { SSO_LOGGED_OUT_KEY, useAuthStore } from "@/store/auth-store";
import { LoginShowcaseCarousel } from "./LoginShowcaseCarousel";

type StatusState = "loading" | "ready" | "unreachable";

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
  const [issuer, setIssuer] = useState("");
  const [redirecting, setRedirecting] = useState(false);
  const [justLoggedOut] = useState(() => consumeLoggedOutFlag());
  const autoRedirectedRef = useRef(false);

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
      setIssuer(result.issuer);
      setStatusState("ready");
    });
    return () => {
      active = false;
    };
  }, [checked, signedIn, statusCheckNonce]);

  useEffect(() => {
    if (!checked || signedIn || statusState !== "ready" || authError || justLoggedOut || autoRedirectedRef.current) {
      return;
    }
    autoRedirectedRef.current = true;
    setRedirecting(true);
    startNexusLogin(returnTo);
  }, [checked, signedIn, statusState, authError, justLoggedOut, returnTo]);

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
    setRedirecting(true);
    startNexusLogin(returnTo);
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
              <CardDescription>
                Continue with your Masih Awam Nexus account via Single Sign-On (OIDC).
              </CardDescription>
            </div>
          </CardHeader>

          <CardContent className="space-y-4">
            {statusState === "unreachable" ? (
              <div className="space-y-3 text-center">
                <p role="alert" className="text-sm text-destructive">
                  Cannot reach the Workspace server. Check that the backend is running and try again.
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

                <Button
                  type="button"
                  onClick={handleNexusLogin}
                  disabled={redirecting}
                  className="w-full rounded-full"
                >
                  <LogIn className="size-4" aria-hidden="true" />
                  {redirecting ? "Redirecting to Masih Awam Nexus..." : "Continue with Masih Awam Nexus"}
                </Button>

                <div className="flex items-center justify-center gap-1.5 text-[11px] text-muted-foreground">
                  <ShieldCheck className="size-3.5 shrink-0 text-primary" aria-hidden="true" />
                  <span>Protected by OIDC Authorization Code + PKCE (S256)</span>
                </div>
                {issuer && (
                  <p className="truncate text-center font-mono text-[10px] text-muted-foreground" title={issuer}>
                    Provider: {issuer}
                  </p>
                )}
              </>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
