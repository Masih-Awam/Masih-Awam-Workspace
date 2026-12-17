import { useEffect, useState, type FormEvent } from "react";
import { Navigate } from "react-router-dom";
import { ArrowLeft, Check, Eye, EyeOff, X } from "lucide-react";
import { checkEmail } from "@/adapters/auth-api";
import {
  CHECK_EMAIL_MESSAGES,
  isValidEmail,
  LOGIN_MESSAGES,
  SETUP_MESSAGES,
  validateNewPassword,
} from "@/domain/auth";
import { BrandMark } from "@/components/BrandMark";
import { ThemeToggle } from "@/components/theme-toggle";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useAuthStore } from "@/store/auth-store";

type AuthStep = "email" | "setup" | "password";

interface PasswordInputFieldProps {
  id: string;
  label: string;
  value: string;
  onChange: (value: string) => void;
  visible: boolean;
  onToggleVisible: () => void;
  toggleLabel: string;
  autoComplete: string;
  autoFocus?: boolean;
  placeholder?: string;
}

function PasswordInputField({
  id,
  label,
  value,
  onChange,
  visible,
  onToggleVisible,
  toggleLabel,
  autoComplete,
  autoFocus,
  placeholder,
}: PasswordInputFieldProps) {
  return (
    <div className="grid gap-2">
      <Label htmlFor={id}>{label}</Label>
      <div className="relative">
        <Input
          id={id}
          type={visible ? "text" : "password"}
          autoComplete={autoComplete}
          autoFocus={autoFocus}
          placeholder={placeholder}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          className="pr-10"
        />
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label={toggleLabel}
          onClick={onToggleVisible}
          className="absolute top-1/2 right-1 -translate-y-1/2 text-muted-foreground hover:text-foreground"
        >
          {visible ? <EyeOff className="size-4" aria-hidden="true" /> : <Eye className="size-4" aria-hidden="true" />}
        </Button>
      </div>
    </div>
  );
}

export function LoginPage() {
  const signedIn = useAuthStore((state) => state.user !== null);
  const checked = useAuthStore((state) => state.checked);
  const check = useAuthStore((state) => state.check);
  const login = useAuthStore((state) => state.login);
  const setup = useAuthStore((state) => state.setup);

  const [step, setStep] = useState<AuthStep>("email");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!checked) void check();
  }, [checked, check]);

  if (signedIn) return <Navigate to="/projects" replace />;
  if (!checked) return null;

  const returnToEmailStep = () => {
    setStep("email");
    setPassword("");
    setConfirmPassword("");
    setShowPassword(false);
    setShowConfirmPassword(false);
    setError(null);
  };

  const submitEmail = async (event: FormEvent) => {
    event.preventDefault();
    const trimmed = email.trim();
    if (!isValidEmail(trimmed)) {
      setError("Enter a valid email address.");
      return;
    }
    setBusy(true);
    setError(null);
    const result = await checkEmail(trimmed);
    setBusy(false);
    if (result.kind !== "ok") {
      setError(CHECK_EMAIL_MESSAGES[result.kind]);
      return;
    }
    setEmail(result.email);
    setPassword("");
    setConfirmPassword("");
    setShowPassword(false);
    setShowConfirmPassword(false);
    setStep(result.setupRequired ? "setup" : "password");
  };

  const submitSetup = async (event: FormEvent) => {
    event.preventDefault();
    const validationError = validateNewPassword(password, confirmPassword);
    if (validationError) {
      setError(validationError);
      return;
    }
    setBusy(true);
    setError(null);
    const result = await setup(email.trim(), password, confirmPassword);
    if (result.outcome === "ok") return;
    setBusy(false);
    if (result.outcome === "conflict") {
      setPassword("");
      setConfirmPassword("");
      setShowPassword(false);
      setShowConfirmPassword(false);
      setStep("password");
      setError(SETUP_MESSAGES.conflict);
      return;
    }
    setError(result.detail ?? SETUP_MESSAGES[result.outcome]);
  };

  const submitLogin = async (event: FormEvent) => {
    event.preventDefault();
    if (email.trim() === "" || password === "") {
      setError("Enter your email and password.");
      return;
    }
    setBusy(true);
    setError(null);
    const outcome = await login(email.trim(), password);
    if (outcome !== "ok") {
      setBusy(false);
      setError(LOGIN_MESSAGES[outcome]);
    }
  };

  const passwordsMatch = password.length > 0 && confirmPassword === password;

  const description =
    step === "email"
      ? "Enter your email address to continue."
      : step === "setup"
        ? "Create your administrator password to finish setup."
        : "Enter your password to sign in.";

  return (
    <div className="relative flex h-screen items-center justify-center p-4">
      <div className="absolute top-3 right-3">
        <ThemeToggle />
      </div>
      <Card className="w-full max-w-sm">
        <CardHeader className="items-center text-center">
          <BrandMark className="mb-2 size-10" />
          <CardTitle className="text-xl">Masih Awam Workspace</CardTitle>
          <CardDescription>{description}</CardDescription>
        </CardHeader>
        <CardContent>
          {step === "email" && (
            <form onSubmit={(event) => void submitEmail(event)} className="grid gap-4" noValidate>
              <div className="grid gap-2">
                <Label htmlFor="email">Email</Label>
                <Input
                  id="email"
                  type="email"
                  autoComplete="username"
                  autoFocus
                  placeholder="name@company.com"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                />
              </div>
              {error && (
                <p role="alert" className="text-sm text-destructive">
                  {error}
                </p>
              )}
              <Button type="submit" disabled={busy}>
                {busy ? "Checking..." : "Continue"}
              </Button>
            </form>
          )}

          {step === "setup" && (
            <form onSubmit={(event) => void submitSetup(event)} className="grid gap-4" noValidate>
              <div className="flex items-center justify-between gap-2 rounded-md border bg-muted/40 px-3 py-2 text-sm">
                <span className="truncate font-medium" title={email}>
                  {email}
                </span>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={returnToEmailStep}
                  disabled={busy}
                  className="h-7 shrink-0 px-2 text-xs"
                >
                  <ArrowLeft className="mr-1 size-3.5" aria-hidden="true" />
                  Change
                </Button>
              </div>
              <PasswordInputField
                id="password"
                label="Create password"
                value={password}
                onChange={setPassword}
                visible={showPassword}
                onToggleVisible={() => setShowPassword((prev) => !prev)}
                toggleLabel={showPassword ? "Hide password" : "Show password"}
                autoComplete="new-password"
                autoFocus
                placeholder="Enter a password"
              />
              <PasswordInputField
                id="confirm-password"
                label="Confirm password"
                value={confirmPassword}
                onChange={setConfirmPassword}
                visible={showConfirmPassword}
                onToggleVisible={() => setShowConfirmPassword((prev) => !prev)}
                toggleLabel={showConfirmPassword ? "Hide confirm password" : "Show confirm password"}
                autoComplete="new-password"
                placeholder="Re-enter your password"
              />
              {confirmPassword.length > 0 && (
                <div aria-live="polite" className="flex items-center gap-1.5 text-xs">
                  {passwordsMatch ? (
                    <>
                      <Check className="size-3.5 text-emerald-600" aria-hidden="true" />
                      <span className="font-medium text-emerald-600">Passwords match</span>
                    </>
                  ) : (
                    <>
                      <X className="size-3.5 text-destructive" aria-hidden="true" />
                      <span className="font-medium text-destructive">Passwords do not match</span>
                    </>
                  )}
                </div>
              )}
              {error && (
                <p role="alert" className="text-sm text-destructive">
                  {error}
                </p>
              )}
              <Button type="submit" disabled={busy}>
                {busy ? "Creating password..." : "Create password"}
              </Button>
            </form>
          )}

          {step === "password" && (
            <form onSubmit={(event) => void submitLogin(event)} className="grid gap-4" noValidate>
              <div className="flex items-center justify-between gap-2 rounded-md border bg-muted/40 px-3 py-2 text-sm">
                <span className="truncate font-medium" title={email}>
                  {email}
                </span>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={returnToEmailStep}
                  disabled={busy}
                  className="h-7 shrink-0 px-2 text-xs"
                >
                  <ArrowLeft className="mr-1 size-3.5" aria-hidden="true" />
                  Change
                </Button>
              </div>
              <PasswordInputField
                id="password"
                label="Password"
                value={password}
                onChange={setPassword}
                visible={showPassword}
                onToggleVisible={() => setShowPassword((prev) => !prev)}
                toggleLabel={showPassword ? "Hide password" : "Show password"}
                autoComplete="current-password"
                autoFocus
                placeholder="Enter your password"
              />
              {error && (
                <p role="alert" className="text-sm text-destructive">
                  {error}
                </p>
              )}
              <Button type="submit" disabled={busy}>
                {busy ? "Signing in..." : "Sign in"}
              </Button>
            </form>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
