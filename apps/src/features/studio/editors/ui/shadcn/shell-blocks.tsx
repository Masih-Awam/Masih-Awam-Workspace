import { useId, useState, type ReactNode } from "react";
import { DesignSystemIcon } from "@/components/DesignSystemIcon";
import { assetPreviewUrl } from "@/adapters/assets-api";
import type { Scope } from "@/domain/expression";
import { showValue } from "@/domain/preview";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";

const safeImage = (value: string): boolean => /^(https:\/\/|data:image\/|\/)/i.test(value.trim());

function resolveImageUrl(project: Project, scope: Scope, assetId?: string, srcExpr?: string): string {
  const asset = assetId ? project.elements.find((entry) => entry.kind === "asset" && entry.id === assetId) : undefined;
  const assetUrl = asset?.kind === "asset" ? assetPreviewUrl(project.id, asset) : "";
  if (assetUrl && safeImage(assetUrl)) return assetUrl;
  if (!srcExpr) return "";
  const src = showValue(srcExpr, scope);
  return src.text && !src.failed && safeImage(src.text) ? src.text : "";
}

export function MasihAwamLogoMark({ className = "size-8" }: { className?: string }) {
  const ink = "var(--brand-mark, var(--primary))";
  return (
    <span
      className={className}
      aria-hidden="true"
      style={{
        display: "inline-flex",
        alignItems: "center",
        justifyContent: "center",
        borderRadius: "var(--ds-radius, 0.5rem)",
      }}
    >
      <svg viewBox="0 0 32 32" fill="none" className="size-full">
        <rect width="32" height="32" rx="5" fill={`color-mix(in srgb, ${ink} 10%, transparent)`} />
        <rect x="3.6" y="9.6" width="6" height="12.4" rx="3" stroke={ink} strokeWidth="2" />
        <rect x="5.9" y="13.6" width="1.4" height="4.4" rx="0.7" fill={ink} />
        <circle cx="13.4" cy="21" r="1.15" fill={ink} />
        <circle cx="16.4" cy="21" r="1.15" fill={ink} />
        <circle cx="19.4" cy="21" r="1.15" fill={ink} />
        <path d="M23.2 12.6V22M23.2 15.2C23.4 13.4 24.7 12.6 26.2 12.6C28 12.6 28.9 13.7 28.9 15.6V22" stroke={ink} strokeWidth="2" strokeLinecap="butt" strokeLinejoin="round" />
      </svg>
    </span>
  );
}

export function StudioBrandView({
  props: p,
  domId,
  className,
  domEditProps,
  project,
  scope,
  extraChildren,
}: {
  props: Record<string, string>;
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  project: Project;
  scope: Scope;
  extraChildren: ReactNode;
}) {
  const logoUrl = resolveImageUrl(project, scope, p.asset, p.src);
  const brandTitle = p.title || "Masih Awam";
  const brandSubtitle = p.subtitle ?? "";
  const logoTint = p.logoTint ?? "none";

  let logoNode: ReactNode;
  if (!logoUrl) {
    logoNode = (
      <div
        data-brand-logo="default"
        className="flex size-8 shrink-0 items-center justify-center"
      >
        <MasihAwamLogoMark className="size-8" />
      </div>
    );
  } else if (logoTint === "primary" || logoTint === "foreground") {
    const safeUrl = logoUrl.replace(/"/g, '\\"');
    logoNode = (
      <div
        data-brand-logo="tinted"
        role="img"
        aria-label={`${brandTitle} logo`}
        className="size-8 shrink-0"
        style={{
          backgroundColor: logoTint === "foreground" ? "var(--brand-fg, var(--foreground))" : "var(--brand-mark, var(--primary))",
          WebkitMaskImage: `url("${safeUrl}")`,
          maskImage: `url("${safeUrl}")`,
          WebkitMaskRepeat: "no-repeat",
          maskRepeat: "no-repeat",
          WebkitMaskPosition: "center",
          maskPosition: "center",
          WebkitMaskSize: "contain",
          maskSize: "contain",
        }}
      />
    );
  } else {
    logoNode = (
      <img
        data-brand-logo="custom"
        src={logoUrl}
        alt={`${brandTitle} logo`}
        className="size-8 shrink-0 rounded-lg object-contain"
      />
    );
  }

  return (
    <div {...domEditProps} id={domId} data-app-brand="1" className={className}>
      {logoNode}
      <div className="flex min-w-0 flex-col">
        <span className="truncate text-sm leading-tight font-semibold text-foreground" style={{ color: "var(--brand-fg, var(--foreground))" }}>{brandTitle}</span>
        {brandSubtitle ? (
          <span className="truncate text-[11px] text-muted-foreground" style={{ color: "var(--brand-muted, var(--muted-foreground))" }}>
            {brandSubtitle}
          </span>
        ) : null}
      </div>
      {extraChildren}
    </div>
  );
}

export { StudioUserMenuView } from "./user-profile-block";

const PWD_INPUT_CLS =
  "flex h-9 w-full rounded-md border border-input bg-background py-1 pr-9 pl-3 text-sm text-foreground shadow-xs placeholder:text-muted-foreground outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50";

export function StudioPasswordGroupView({
  props: p,
  domId,
  className,
  domEditProps,
  isEdit,
  passwordValue,
  confirmValue,
  onPasswordChange,
  onConfirmChange,
}: {
  props: Record<string, string>;
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  isEdit: boolean;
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
    <div {...domEditProps} id={domId} data-password-group="1" className={className}>
      <div className="flex flex-col gap-1.5">
        <label htmlFor={pwdId} className="text-sm leading-none font-medium text-foreground">
          {p.label || "Password"}
        </label>
        <div className="relative">
          <input
            data-slot="input"
            id={pwdId}
            readOnly={isEdit}
            tabIndex={isEdit ? -1 : 0}
            type={showPassword ? "text" : "password"}
            placeholder={p.placeholder || "Create a password"}
            value={pwd}
            onChange={(e) => {
              if (isEdit) return;
              if (passwordValue === undefined) setLocalPassword(e.target.value);
              onPasswordChange?.(e.target.value);
            }}
            className={PWD_INPUT_CLS}
          />
          <button
            type="button"
            disabled={isEdit}
            aria-label={showPassword ? "Hide password" : "Show password"}
            onClick={(e) => {
              e.stopPropagation();
              if (!isEdit) setShowPassword((prev) => !prev);
            }}
            className="absolute top-1/2 right-2.5 -translate-y-1/2 text-muted-foreground transition-colors hover:text-foreground disabled:pointer-events-none"
          >
            {showPassword ? <DesignSystemIcon name="eye-off" className="size-4" /> : <DesignSystemIcon name="eye" className="size-4" />}
          </button>
        </div>
        <div data-password-strength="1" className="mt-1 flex flex-col gap-2 rounded-lg border border-border/70 bg-muted/30 p-2.5">
          <div className="flex items-center justify-between text-xs">
            <span className="text-muted-foreground">Password strength</span>
            <span className={cn("font-medium", strengthTextCls)}>{strengthLabel}</span>
          </div>
          <div className="grid grid-cols-4 gap-1.5" aria-hidden="true">
            {rules.map((rule, idx) => (
              <div
                key={rule.id}
                className={cn("h-1.5 rounded-full transition-colors", pwd.length > 0 && idx < metCount ? barColorCls : "bg-muted")}
              />
            ))}
          </div>
          <ul className="grid grid-cols-1 gap-1 text-xs sm:grid-cols-2">
            {rules.map((rule) => (
              <li key={rule.id} className={cn("flex items-center gap-1.5", rule.met ? "font-medium text-foreground" : "text-muted-foreground")}>
                {rule.met ? (
                  <DesignSystemIcon name="check" className="size-3.5 shrink-0 text-emerald-600" />
                ) : (
                  <DesignSystemIcon name="circle" className="size-3 shrink-0 text-muted-foreground/60" />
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
            readOnly={isEdit}
            tabIndex={isEdit ? -1 : 0}
            type={showConfirm ? "text" : "password"}
            placeholder={p.confirmPlaceholder || "Re-enter your password"}
            value={confirm}
            onChange={(e) => {
              if (isEdit) return;
              if (confirmValue === undefined) setLocalConfirm(e.target.value);
              onConfirmChange?.(e.target.value);
            }}
            className={PWD_INPUT_CLS}
          />
          <button
            type="button"
            disabled={isEdit}
            aria-label={showConfirm ? "Hide confirm password" : "Show confirm password"}
            onClick={(e) => {
              e.stopPropagation();
              if (!isEdit) setShowConfirm((prev) => !prev);
            }}
            className="absolute top-1/2 right-2.5 -translate-y-1/2 text-muted-foreground transition-colors hover:text-foreground disabled:pointer-events-none"
          >
            {showConfirm ? <DesignSystemIcon name="eye-off" className="size-4" /> : <DesignSystemIcon name="eye" className="size-4" />}
          </button>
        </div>
        <div aria-live="polite" data-password-match="1" className="min-h-4 text-xs">
          {confirm.length > 0 ? (
            isMatch ? (
              <span className="inline-flex items-center gap-1 font-medium text-emerald-600">
                <DesignSystemIcon name="check" className="size-3.5" />
                Passwords match
              </span>
            ) : (
              <span className="inline-flex items-center gap-1 font-medium text-destructive">
                <DesignSystemIcon name="x" className="size-3.5" />
                Passwords do not match
              </span>
            )
          ) : isEdit ? (
            <span className="text-muted-foreground">Re-enter password to verify match</span>
          ) : null}
        </div>
      </div>
    </div>
  );
}
