import { useEffect } from "react";
import { Navigate, Outlet } from "react-router-dom";
import { AssistantLauncher } from "@/features/assistant/AssistantLauncher";
import { useAuthStore } from "@/store/auth-store";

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
        <AssistantLauncher />
      </>
    );
  }
  if (!checked) return null;
  return <Navigate to="/login" replace />;
}
