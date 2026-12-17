import { lazy, Suspense, useEffect } from "react";
import { Navigate, Outlet } from "react-router-dom";
import { PageShellSkeleton } from "@/components/PageSkeletons";
import { useAuthStore } from "@/store/auth-store";

const AssistantLauncher = lazy(() =>
  import("@/features/assistant/AssistantLauncher").then((module) => ({ default: module.AssistantLauncher })),
);

export function RequireAuth() {
  const user = useAuthStore((state) => state.user);
  const checked = useAuthStore((state) => state.checked);
  const check = useAuthStore((state) => state.check);

  useEffect(() => {
    if (!checked) void check();
  }, [checked, check]);

  if (user) {
    return (
      <>
        <Outlet />
        <Suspense fallback={null}>
          <AssistantLauncher />
        </Suspense>
      </>
    );
  }
  if (!checked) return <PageShellSkeleton />;
  return <Navigate to="/login" replace />;
}
