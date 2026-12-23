import { useEffect } from "react";
import { Navigate, Outlet } from "react-router-dom";
import { AlertTriangle, RotateCw } from "lucide-react";
import { PageShellSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import { useAuthStore } from "@/store/auth-store";

export function RequireAuth() {
  const user = useAuthStore((state) => state.user);
  const checked = useAuthStore((state) => state.checked);
  const sessionStatus = useAuthStore((state) => state.sessionStatus);
  const check = useAuthStore((state) => state.check);

  useEffect(() => {
    if (!checked) void check();
  }, [checked, check]);

  if (user) {
    return <Outlet />;
  }
  if (!checked) return <PageShellSkeleton />;
  if (sessionStatus === "unreachable") {
    return (
      <div className="flex min-h-dvh items-center justify-center bg-background p-6">
        <div
          role="alert"
          className="flex w-full max-w-md flex-col items-center gap-4 rounded-2xl border border-border bg-card p-6 text-center shadow-sm"
        >
          <AlertTriangle className="size-8 text-destructive" aria-hidden="true" />
          <div className="grid gap-1">
            <h1 className="text-lg font-medium">Workspace service unavailable</h1>
            <p className="text-sm text-muted-foreground">
              Unable to verify your session right now. Check that the server is reachable and try again.
            </p>
          </div>
          <Button type="button" variant="outline" onClick={() => void check()}>
            <RotateCw className="size-4" aria-hidden="true" />
            Retry
          </Button>
        </div>
      </div>
    );
  }
  return <Navigate to="/login" replace />;
}
