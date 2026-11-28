import { Navigate, Outlet } from "react-router-dom";
import { useAuthStore } from "@/store/auth-store";

export function RequireAuth() {
  const email = useAuthStore((state) => state.email);
  return email ? <Outlet /> : <Navigate to="/login" replace />;
}
