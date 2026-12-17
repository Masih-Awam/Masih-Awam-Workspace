import { useEffect, useState, type FormEvent } from "react";
import { Navigate } from "react-router-dom";
import { ArrowLeft, Check, Eye, EyeOff, X } from "lucide-react";
import { checkEmail, fetchAuthStatus } from "@/adapters/auth-api";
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

type AuthStep = "signin" | "email" | "setup";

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

  const [step, setStep] = useState<AuthStep>("signin");
  const [statusLoaded, setStatusLoaded] = useState(false);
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

  useEffect(() => {
    if (!checked || signedIn) return;
    let active = true;
    void fetchAuthStatus().then(({ setupRequired }) => {
      if (!active) return;
      setStep(setupRequired ? "email" : "signin");
      setStatusLoaded(true);
    });
    return () => {
      active = false;
    };
  }, [checked, signedIn]);

  if (signedIn) return <Navigate to="/projects" replace />;
  if (!checked || !statusLoaded) return null;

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
    setStep(result.setupRequired ? "setup" : "signin");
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
      setStep("signin");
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
        : "Enter your email and password to sign in.";

  return (
    <div className="grid min-h-dvh bg-background lg:grid-cols-12">
      <div className="relative hidden flex-col justify-between overflow-hidden border-r border-border bg-[#020202] p-10 text-white lg:col-span-6 lg:flex">
        <img
          src="/assets/auth-studio-horizon.jpg"
          alt=""
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 size-full object-cover opacity-85"
        />
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 bg-gradient-to-t from-[#020202] via-[#020202]/45 to-[#020202]/70"
        />
        <div className="relative z-10 flex items-center gap-3">
          <BrandMark className="size-8 text-white" />
          <span className="font-medium tracking-[-0.02em]">Masih Awam Workspace</span>
        </div>
        <div className="relative z-10 max-w-md space-y-3">
          <h2 className="text-4xl font-medium leading-[1.06] tracking-[-0.035em] text-white">
            Turn ideas into real software.
          </h2>
          <p className="text-sm leading-relaxed text-[#A6B4AE]">
            One local-first workspace for screens, rules, and shared data you own.
          </p>
        </div>
      </div>

      <div className="relative flex items-center justify-center p-6 lg:col-span-6">
        <div className="absolute top-4 right-4">
          <ThemeToggle />
        </div>
        <Card className="workspace-tile w-full max-w-sm">
          <CardHeader className="items-center text-center">
            <BrandMark className="mb-2 size-10 text-foreground" />
            <CardTitle className="text-xl font-medium tracking-[-0.025em]">Masih Awam Workspace</CardTitle>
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
                <Button type="submit" disabled={busy} className="rounded-full">
                  {busy ? "Checking..." : "Continue"}
                </Button>
              </form>
            )}

            {step === "setup" && (
              <form onSubmit={(event) => void submitSetup(event)} className="grid gap-4" noValidate>
                <div className="flex items-center justify-between gap-2 rounded-lg border bg-muted/40 px-3 py-2 text-sm">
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
                        <Check className="size-3.5 text-success" aria-hidden="true" />
                        <span className="font-medium text-success">Passwords match</span>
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
                <Button type="submit" disabled={busy} className="rounded-full">
                  {busy ? "Creating password..." : "Create password"}
                </Button>
              </form>
            )}

            {step === "signin" && (
              <form onSubmit={(event) => void submitLogin(event)} className="grid gap-4" noValidate>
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
                <PasswordInputField
                  id="password"
                  label="Password"
                  value={password}
                  onChange={setPassword}
                  visible={showPassword}
                  onToggleVisible={() => setShowPassword((prev) => !prev)}
                  toggleLabel={showPassword ? "Hide password" : "Show password"}
                  autoComplete="current-password"
                  placeholder="Enter your password"
                />
                {error && (
                  <p role="alert" className="text-sm text-destructive">
                    {error}
                  </p>
                )}
                <Button type="submit" disabled={busy} className="rounded-full">
                  {busy ? "Signing in..." : "Sign in"}
                </Button>
              </form>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
