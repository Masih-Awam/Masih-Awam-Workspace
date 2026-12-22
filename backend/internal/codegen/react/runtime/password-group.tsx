import { Check, Circle, Eye, EyeOff, X } from "lucide-react";
import { useId, useState } from "react";

const PWD_INPUT_CLS =
  "flex h-9 w-full rounded-md border border-input bg-background py-1 pr-9 pl-3 text-sm text-foreground shadow-xs placeholder:text-muted-foreground outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50";

export function RuntimePasswordGroupView({
  props: p,
  domId,
  className,
  passwordValue,
  confirmValue,
  onPasswordChange,
  onConfirmChange,
}: {
  props: Record<string, string>;
  domId?: string;
  className: string;
  passwordValue?: string;
  confirmValue?: string;
  onPasswordChange?: (val: string) => void;
  onConfirmChange?: (val: string) => void;
}) {
  const pwdId = useId();
  const confirmId = useId();
  const [localPassword, setLocalPassword] = useState("");
  const [localConfirm, setLocalConfirm] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirm, setShowConfirm] = useState(false);

  const pwd = passwordValue ?? localPassword;
  const confirm = confirmValue ?? localConfirm;
  const minLength = Math.max(4, Number(p.minLength) || 8);

  const rules = [
    { id: "len", label: `At least ${minLength} characters`, met: pwd.length >= minLength },
    { id: "upper", label: "One uppercase letter", met: /[A-Z]/.test(pwd) },
    { id: "num", label: "One number", met: /[0-9]/.test(pwd) },
    { id: "special", label: "One special character", met: /[^A-Za-z0-9]/.test(pwd) },
  ];
  const metCount = rules.filter((r) => r.met).length;
  const strengthLabel = pwd.length === 0 ? "Enter password" : metCount <= 1 ? "Weak" : metCount === 2 ? "Fair" : metCount === 3 ? "Good" : "Strong";
  const strengthTextCls =
    pwd.length === 0 ? "text-muted-foreground" : metCount <= 1 ? "text-destructive" : metCount <= 3 ? "text-amber-600" : "text-emerald-600";
  const barColorCls = metCount <= 1 ? "bg-destructive" : metCount <= 3 ? "bg-amber-500" : "bg-emerald-500";
  const isMatch = pwd.length > 0 && confirm === pwd;

  return (
    <div id={domId} data-password-group="1" className={className}>
      <div className="flex flex-col gap-1.5">
        <label htmlFor={pwdId} className="text-sm leading-none font-medium text-foreground">
          {p.label || "Password"}
        </label>
        <div className="relative">
          <input
            data-slot="input"
            id={pwdId}
            type={showPassword ? "text" : "password"}
            placeholder={p.placeholder || "Create a password"}
            value={pwd}
            onChange={(e) => {
              if (passwordValue === undefined) setLocalPassword(e.target.value);
              onPasswordChange?.(e.target.value);
            }}
            className={PWD_INPUT_CLS}
          />
          <button
            type="button"
            aria-label={showPassword ? "Hide password" : "Show password"}
            onClick={() => setShowPassword((prev) => !prev)}
            className="absolute top-1/2 right-2.5 -translate-y-1/2 text-muted-foreground transition-colors hover:text-foreground"
          >
            {showPassword ? <EyeOff className="size-4" aria-hidden={true} /> : <Eye className="size-4" aria-hidden={true} />}
          </button>
        </div>
        <div data-password-strength="1" className="mt-1 flex flex-col gap-2 rounded-lg border border-border/70 bg-muted/30 p-2.5">
          <div className="flex items-center justify-between text-xs">
            <span className="text-muted-foreground">Password strength</span>
            <span className={`font-medium ${strengthTextCls}`}>{strengthLabel}</span>
          </div>
          <div className="grid grid-cols-4 gap-1.5" aria-hidden={true}>
            {rules.map((rule, idx) => (
              <div
                key={rule.id}
                className={`h-1.5 rounded-full transition-colors ${pwd.length > 0 && idx < metCount ? barColorCls : "bg-muted"}`}
              />
            ))}
          </div>
          <ul className="grid grid-cols-1 gap-1 text-xs sm:grid-cols-2">
            {rules.map((rule) => (
              <li key={rule.id} className={`flex items-center gap-1.5 ${rule.met ? "font-medium text-foreground" : "text-muted-foreground"}`}>
                {rule.met ? (
                  <Check className="size-3.5 shrink-0 text-emerald-600" aria-hidden={true} />
                ) : (
                  <Circle className="size-3 shrink-0 text-muted-foreground/60" aria-hidden={true} />
                )}
                <span>{rule.label}</span>
              </li>
            ))}
          </ul>
        </div>
      </div>

      <div className="flex flex-col gap-1.5">
        <label htmlFor={confirmId} className="text-sm leading-none font-medium text-foreground">
          {p.confirmLabel || "Confirm Password"}
        </label>
        <div className="relative">
          <input
            data-slot="input"
            id={confirmId}
            type={showConfirm ? "text" : "password"}
            placeholder={p.confirmPlaceholder || "Re-enter your password"}
            value={confirm}
            onChange={(e) => {
              if (confirmValue === undefined) setLocalConfirm(e.target.value);
              onConfirmChange?.(e.target.value);
            }}
            className={PWD_INPUT_CLS}
          />
          <button
            type="button"
            aria-label={showConfirm ? "Hide confirm password" : "Show confirm password"}
            onClick={() => setShowConfirm((prev) => !prev)}
            className="absolute top-1/2 right-2.5 -translate-y-1/2 text-muted-foreground transition-colors hover:text-foreground"
          >
            {showConfirm ? <EyeOff className="size-4" aria-hidden={true} /> : <Eye className="size-4" aria-hidden={true} />}
          </button>
        </div>
        <div aria-live="polite" data-password-match="1" className="min-h-4 text-xs">
          {confirm.length > 0 ? (
            isMatch ? (
              <span className="inline-flex items-center gap-1 font-medium text-emerald-600">
                <Check className="size-3.5" aria-hidden={true} />
                Passwords match
              </span>
            ) : (
              <span className="inline-flex items-center gap-1 font-medium text-destructive">
                <X className="size-3.5" aria-hidden={true} />
                Passwords do not match
              </span>
            )
          ) : null}
        </div>
      </div>
    </div>
  );
}
