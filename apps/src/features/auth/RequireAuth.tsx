import { useEffect } from "react";
import { Navigate, Outlet } from "react-router-dom";
import { PageShellSkeleton } from "@/components/PageSkeletons";
import { useAuthStore } from "@/store/auth-store";

export function RequireAuth() {
  const user = useAuthStore((state) => state.user);
  const checked = useAuthStore((state) => state.checked);
  const check = useAuthStore((state) => state.check);

  useEffect(() => {
    if (!checked) void check();
  }, [checked, check]);

  if (user) {
    return <Outlet />;
  }
  if (!checked) return <PageShellSkeleton />;
  return <Navigate to="/login" replace />;
}
