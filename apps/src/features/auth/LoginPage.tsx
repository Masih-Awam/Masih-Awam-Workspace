import { useState, type FormEvent } from "react";
import { Navigate, useNavigate } from "react-router-dom";
import { BrandMark } from "@/components/BrandMark";
import { ThemeToggle } from "@/components/theme-toggle";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useAuthStore } from "@/store/auth-store";

export function LoginPage() {
  const signedIn = useAuthStore((state) => state.email !== null);
  const login = useAuthStore((state) => state.login);
  const navigate = useNavigate();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);

  if (signedIn) return <Navigate to="/projects" replace />;

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const message = login(email, password);
    setError(message);
    if (!message) navigate("/projects");
  };

  return (
    <div className="relative flex h-screen items-center justify-center p-4">
      <div className="absolute top-3 right-3">
        <ThemeToggle />
      </div>
      <Card className="w-full max-w-sm">
        <CardHeader className="items-center text-center">
          <BrandMark className="mb-2 size-10" />
          <CardTitle className="text-xl">Masih Awam Workspace</CardTitle>
          <CardDescription>Sign in to build your apps.</CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={submit} className="grid gap-4" noValidate>
            <div className="grid gap-2">
              <Label htmlFor="email">Email</Label>
              <Input
                id="email"
                type="email"
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="password">Password</Label>
              <Input
                id="password"
                type="password"
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </div>
            {error && (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            )}
            <Button type="submit">Sign in</Button>
            <p className="text-center text-xs text-muted-foreground">
              Demo mode: any valid email and password works. There is no backend yet.
            </p>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
