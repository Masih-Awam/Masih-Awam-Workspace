import { useId, useState, type ReactNode } from "react";
import { Check, ChevronsUpDown, Circle, Eye, EyeOff, LogOut, Settings, User, X } from "lucide-react";
import { DropdownMenu } from "radix-ui";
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

function initialsOf(name: string, fallback: string): string {
  return (
    name
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((w) => w[0]?.toUpperCase() ?? "")
      .join("") || fallback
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
  return (
    <div {...domEditProps} id={domId} data-app-brand="1" className={className}>
      {logoUrl ? (
        <img src={logoUrl} alt={`${brandTitle} logo`} className="size-8 shrink-0 rounded-lg object-cover" />
      ) : (
        <div className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-primary text-xs font-semibold text-primary-foreground">
          {initialsOf(brandTitle, "MA")}
        </div>
      )}
      <div className="flex min-w-0 flex-col">
        <span className="truncate text-sm leading-tight font-semibold text-foreground">{brandTitle}</span>
        {brandSubtitle ? <span className="truncate text-[11px] text-muted-foreground">{brandSubtitle}</span> : null}
      </div>
      {extraChildren}
    </div>
  );
}

export function StudioUserMenuView({
  props: p,
  domId,
  className,
  domEditProps,
  project,
  scope,
  isEdit,
  portalContainer,
  onLogout,
}: {
  props: Record<string, string>;
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  project: Project;
  scope: Scope;
  isEdit: boolean;
  portalContainer?: HTMLElement | null;
  onLogout: () => void;
}) {
  const avatarUrl = resolveImageUrl(project, scope, p.asset, p.src);
  const userName = p.name || "Alex Doe";
  const userEmail = p.email || "alex@company.com";
  const triggerBody = (
    <>
      {avatarUrl ? (
        <img src={avatarUrl} alt={`${userName} avatar`} className="size-8 shrink-0 rounded-full object-cover" />
      ) : (
        <div className="flex size-8 shrink-0 items-center justify-center rounded-full bg-primary/10 text-xs font-semibold text-primary">
          {initialsOf(userName, "AD")}
        </div>
      )}
      <div className="flex min-w-0 flex-1 flex-col text-left">
        <span className="truncate text-xs font-medium text-foreground">{userName}</span>
        {userEmail ? <span className="truncate text-[11px] text-muted-foreground">{userEmail}</span> : null}
      </div>
      <ChevronsUpDown className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
    </>
  );

  if (isEdit) {
    return (
      <div {...domEditProps} id={domId} data-user-menu="1" className={className}>
        <div className="flex w-full items-center gap-2.5 rounded-md p-1.5 transition-colors hover:bg-accent">{triggerBody}</div>
      </div>
    );
  }

  return (
    <div {...domEditProps} id={domId} data-user-menu="1" className={className}>
      <DropdownMenu.Root>
        <DropdownMenu.Trigger asChild>
          <button
            type="button"
            className={cn(
              "flex w-full cursor-pointer items-center gap-2.5 rounded-md p-1.5 text-left outline-none transition-colors hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring",
            )}
          >
            {triggerBody}
          </button>
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal container={portalContainer ?? undefined}>
          <DropdownMenu.Content
            side="top"
            align="start"
            sideOffset={6}
            className="z-50 min-w-52 rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md"
          >
            <div className="px-2 py-1.5 text-xs">
              <p className="font-medium text-foreground">{userName}</p>
              {userEmail ? <p className="text-[11px] text-muted-foreground">{userEmail}</p> : null}
            </div>
            <DropdownMenu.Separator className="my-1 h-px bg-border" />
            <DropdownMenu.Item className="flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm outline-none hover:bg-accent">
              <User className="size-4" aria-hidden="true" />
              Account
            </DropdownMenu.Item>
            <DropdownMenu.Item className="flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm outline-none hover:bg-accent">
              <Settings className="size-4" aria-hidden="true" />
              Settings
            </DropdownMenu.Item>
            <DropdownMenu.Separator className="my-1 h-px bg-border" />
            <DropdownMenu.Item
              onSelect={onLogout}
              className="flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm text-destructive outline-none hover:bg-destructive/10"
            >
              <LogOut className="size-4" aria-hidden="true" />
              Log out
            </DropdownMenu.Item>
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
    </div>
  );
}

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
            {showPassword ? <EyeOff className="size-4" aria-hidden="true" /> : <Eye className="size-4" aria-hidden="true" />}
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
                  <Check className="size-3.5 shrink-0 text-emerald-600" aria-hidden="true" />
                ) : (
                  <Circle className="size-3 shrink-0 text-muted-foreground/60" aria-hidden="true" />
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
            {showConfirm ? <EyeOff className="size-4" aria-hidden="true" /> : <Eye className="size-4" aria-hidden="true" />}
          </button>
        </div>
        <div aria-live="polite" data-password-match="1" className="min-h-4 text-xs">
          {confirm.length > 0 ? (
            isMatch ? (
              <span className="inline-flex items-center gap-1 font-medium text-emerald-600">
                <Check className="size-3.5" aria-hidden="true" />
                Passwords match
              </span>
            ) : (
              <span className="inline-flex items-center gap-1 font-medium text-destructive">
                <X className="size-3.5" aria-hidden="true" />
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
