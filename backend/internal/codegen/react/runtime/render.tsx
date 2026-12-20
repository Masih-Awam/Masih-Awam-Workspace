import * as LucideIcons from "lucide-react";
import { ChevronsUpDown, LogOut, Settings, User } from "lucide-react";
import { DropdownMenu } from "radix-ui";
import { cloneElement, isValidElement, useEffect, useId, useMemo, useRef } from "react";
import type { ComponentType, CSSProperties, ReactElement, ReactNode } from "react";

import { asText, evaluate, resolveWidgetExpressionProps, truthy } from "./expression";
import type { Frame } from "./flow";
import { RuntimeHeroView } from "./hero-block";
import { RuntimePasswordGroupView } from "./password-group";
import { type Host, type Runtime, RuntimeProvider, useFrame, useGlobalsVersion, useHost, useRuntime } from "./runtime-hooks";
import { renderRuntimeUiWidget } from "./ui-renderer";
import { RuntimeLazyImage } from "./ui-display-parts";
import { buttonVariants, cn, navigateHref, sanitizeInlineSvg } from "./ui-utils";
import type { AssetDef, BlockDef, Model, ScreenDef, WidgetNode } from "./types";

export { type Runtime, RuntimeProvider };

function holds(expression: string | undefined, scope: ReadonlyMap<string, unknown>, defaultWhenEmpty = true): boolean {
  if (!expression?.trim()) return defaultWhenEmpty;
  try {
    return truthy(evaluate(expression, scope));
  } catch {
    return defaultWhenEmpty;
  }
}

type IconComponent = ComponentType<{ className?: string; "aria-hidden"?: boolean }>;

function lucideIcon(name: string | undefined): IconComponent | null {
  const raw = (name ?? "").trim();
  if (!raw) return null;
  const pascal = raw
    .split(/[^a-zA-Z0-9]+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join("");
  const registry = LucideIcons as unknown as Record<string, IconComponent | undefined>;
  return registry[pascal] ?? registry.Circle ?? null;
}

function DialogView({
  open,
  title,
  domId,
  className,
  onClose,
  children,
}: {
  open: boolean;
  title?: string;
  domId?: string;
  className: string;
  onClose?: () => void;
  children: ReactNode;
}): ReactNode {
  useEffect(() => {
    if (!open || !onClose) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open) return null;
  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={title || undefined}
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
      onClick={(event) => {
        if (event.target === event.currentTarget) onClose?.();
      }}
      onKeyDown={(event) => {
        if (event.key === "Escape") onClose?.();
      }}
    >
      <div id={domId || undefined} className={className || "relative w-full max-w-lg rounded-xl border bg-white p-6 shadow-xl"}>
        {(title || onClose) && (
          <div className="mb-3 flex items-center justify-between gap-2">
            {title ? <h2 className="text-base font-semibold">{title}</h2> : <span />}
            {onClose && (
              <button
                type="button"
                aria-label="Close dialog"
                onClick={onClose}
                className="rounded p-1 text-sm opacity-70 hover:opacity-100"
              >
                ×
              </button>
            )}
          </div>
        )}
        {children}
      </div>
    </div>
  );
}

function show(expression: string | undefined, scope: ReadonlyMap<string, unknown>): string {
  if (!expression?.trim()) return "";
  try {
    return asText(evaluate(expression, scope));
  } catch {
    return "";
  }
}

function resolveImageSrc(props: Record<string, string>, scope: ReadonlyMap<string, unknown>, assets?: readonly AssetDef[]): string {
  const asset = props.asset ? assets?.find((entry) => entry.id === props.asset) : undefined;
  if (asset?.url) return asset.url;
  const rawSrc = (props.src ?? "").trim();
  if (!rawSrc) return "";
  if (/^(https?:\/\/|data:image\/|\/|assets\/)/i.test(rawSrc)) return rawSrc;
  return show(rawSrc, scope);
}

function resolveClickActionInputs(
  props: Record<string, string>,
  actionId: string | undefined,
  actions: readonly { id: string; inputs: readonly { id: string; name: string; dataType?: string; refStructureId?: string }[] }[],
  scope: ReadonlyMap<string, unknown>,
  structures?: readonly { id: string; attributes: readonly { name: string }[] }[],
): Record<string, unknown> {
  if (!actionId) return {};
  const action = actions.find((entry) => entry.id === actionId);
  if (!action || action.inputs.length === 0) return {};
  const out: Record<string, unknown> = {};
  for (const input of action.inputs) {
    const raw = (props[`in:${input.id}`] ?? props[`in:${input.name}`] ?? "").trim();
    if (!raw) continue;
    try {
      let val = evaluate(raw, scope);
      if (input.dataType === "structure" && (typeof val !== "object" || val === null)) {
        const struct = structures?.find((s) => s.id === input.refStructureId);
        const attrName = struct && struct.attributes.length === 1 ? struct.attributes[0].name : "value";
        val = { [attrName]: val };
      }
      out[input.name] = val;
    } catch {
      // Ignore unevaluated click input.
    }
  }
  return out;
}

function setPath(current: unknown, path: string[], value: unknown): unknown {
  if (path.length === 0) return value;
  const base = current !== null && typeof current === "object" && !Array.isArray(current) ? { ...(current as Record<string, unknown>) } : {};
  const [head, ...rest] = path as [string, ...string[]];
  const key = Object.keys(base).find((entry) => entry.toLowerCase() === head.toLowerCase()) ?? head;
  base[key] = setPath(base[key], rest, value);
  return base;
}

function WidgetView({ widget, scope, host }: { widget: WidgetNode; scope: ReadonlyMap<string, unknown>; host: Host }): ReactNode {
  const props = widget.props;
  if (!holds(props.visible, scope)) return null;
  const resolved = resolveWidgetExpressionProps(props, widget.type, scope);
  const className = widget.classes ?? "";
  const kids = (inner: ReadonlyMap<string, unknown> = scope) =>
    widget.children.map((child) => <WidgetView key={child.id} widget={child} scope={inner} host={host} />);

  const shadcnSlug = widget.shadcn ?? props.shadcn;
  if (shadcnSlug) {
    const path = (props.variable ?? "").split(".").filter(Boolean);
    const updateVar = (nextValue: string) => {
      const [name, ...rest] = path as [string, ...string[]];
      if (!name) return;
      const isOwn = host.ownerParams.some((param) => param.name === name);
      const current = isOwn ? host.frame.get(name) : host.runtime.globals.get(name);
      const next = setPath(current, rest, nextValue);
      if (isOwn) host.frame.set(name, next);
      else host.runtime.globals.set(name, next);
    };
    let listData: unknown[] | undefined;
    if (props.source?.trim()) {
      try {
        const evaluated = evaluate(props.source, scope);
        if (Array.isArray(evaluated)) listData = evaluated;
      } catch {
        listData = undefined;
      }
    }
    const rendered = renderRuntimeUiWidget({
      slug: shadcnSlug,
      props: shadcnSlug === "avatar" ? { ...resolved, src: resolveImageSrc(props, scope, host.runtime.model.assets) } : resolved,
      className,
      children: kids(),
      hasChildren: widget.children.length > 0,
      currentValue: path.length > 0 ? show(props.variable, scope) : undefined,
      listData,
      onChangeValue: updateVar,
      onChangeAction: () => {
        if (props.onChange) host.run(props.onChange);
      },
      disabled: widget.type === "button" ? !holds(props.enabled, scope) : false,
      onAction: () => {
        if (props.onClick) host.run(props.onClick, resolveClickActionInputs(props, props.onClick, host.runtime.model.actions, scope, host.runtime.model.structures));
        else if (props.onSubmit) host.run(props.onSubmit);
        else if (props.onClose) host.run(props.onClose);
        else if (props.screenId) host.runtime.navigate(props.screenId, {});
        else if (props.href) navigateHref(document, props.href);
      },
    });
    if (rendered !== undefined) {
      return props.domId && isValidElement(rendered) ? cloneElement(rendered as ReactElement<{ id?: string }>, { id: props.domId }) : rendered;
    }
  }

  switch (widget.type) {
    case "container": {
      if (props.shellRole === "brand") {
        const logoUrl = resolveImageSrc(props, scope, host.runtime.model.assets);
        const brandTitle = resolved.title || "Masih Awam";
        const brandSubtitle = resolved.subtitle ?? "";
        const initials = brandTitle
          .split(/\s+/)
          .filter(Boolean)
          .slice(0, 2)
          .map((w) => w[0]?.toUpperCase() ?? "")
          .join("");
        return (
          <div id={props.domId || undefined} data-app-brand="1" className={className}>
            {logoUrl ? (
              <img src={logoUrl} alt={`${brandTitle} logo`} className="size-8 shrink-0 rounded-lg object-cover" />
            ) : (
              <div className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-primary text-xs font-semibold text-primary-foreground">
                {initials || "MA"}
              </div>
            )}
            <div className="flex min-w-0 flex-col">
              <span className="truncate text-sm leading-tight font-semibold text-foreground">{brandTitle}</span>
              {brandSubtitle ? <span className="truncate text-[11px] text-muted-foreground">{brandSubtitle}</span> : null}
            </div>
            {widget.children.length > 0 ? kids() : null}
          </div>
        );
      }
      if (props.shellRole === "user-menu") {
        const avatarUrl = resolveImageSrc(props, scope, host.runtime.model.assets);
        const userName = resolved.name || "Alex Doe";
        const userEmail = resolved.email || "alex@company.com";
        const initials =
          userName
            .split(/\s+/)
            .filter(Boolean)
            .slice(0, 2)
            .map((w) => w[0]?.toUpperCase() ?? "")
            .join("") || "AD";
        return (
          <div id={props.domId || undefined} data-user-menu="1" className={className}>
            <DropdownMenu.Root>
              <DropdownMenu.Trigger asChild>
                <button
                  type="button"
                  className="flex w-full cursor-pointer items-center gap-2.5 rounded-md p-1.5 text-left outline-none transition-colors hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
                >
                  {avatarUrl ? (
                    <img src={avatarUrl} alt={`${userName} avatar`} className="size-8 shrink-0 rounded-full object-cover" />
                  ) : (
                    <div className="flex size-8 shrink-0 items-center justify-center rounded-full bg-primary/10 text-xs font-semibold text-primary">
                      {initials}
                    </div>
                  )}
                  <div className="flex min-w-0 flex-1 flex-col text-left">
                    <span className="truncate text-xs font-medium text-foreground">{userName}</span>
                    {userEmail ? <span className="truncate text-[11px] text-muted-foreground">{userEmail}</span> : null}
                  </div>
                  <ChevronsUpDown className="size-4 shrink-0 text-muted-foreground" aria-hidden={true} />
                </button>
              </DropdownMenu.Trigger>
              <DropdownMenu.Portal>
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
                    <User className="size-4" aria-hidden={true} />
                    Account
                  </DropdownMenu.Item>
                  <DropdownMenu.Item className="flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm outline-none hover:bg-accent">
                    <Settings className="size-4" aria-hidden={true} />
                    Settings
                  </DropdownMenu.Item>
                  <DropdownMenu.Separator className="my-1 h-px bg-border" />
                  <DropdownMenu.Item
                    onSelect={() => {
                      if (props.onClick) host.run(props.onClick);
                      else if (props.screenId) host.runtime.navigate(props.screenId, {});
                      else host.runtime.feedback("info", "Signed out");
                    }}
                    className="flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm text-destructive outline-none hover:bg-destructive/10"
                  >
                    <LogOut className="size-4" aria-hidden={true} />
                    Log out
                  </DropdownMenu.Item>
                </DropdownMenu.Content>
              </DropdownMenu.Portal>
            </DropdownMenu.Root>
          </div>
        );
      }
      if (props.shellRole === "password-group") {
        const updateField = (varExpr: string | undefined, nextValue: string) => {
          const path = (varExpr ?? "").split(".").filter(Boolean);
          const [name, ...rest] = path as [string, ...string[]];
          if (!name) return;
          const isOwn = host.ownerParams.some((param) => param.name === name);
          const current = isOwn ? host.frame.get(name) : host.runtime.globals.get(name);
          const next = setPath(current, rest, nextValue);
          if (isOwn) host.frame.set(name, next);
          else host.runtime.globals.set(name, next);
        };
        const hasPwdVar = Boolean(props.variable?.trim());
        const hasConfirmVar = Boolean(props.confirmVariable?.trim());
        return (
          <RuntimePasswordGroupView
            props={resolved}
            domId={props.domId || undefined}
            className={className}
            passwordValue={hasPwdVar ? show(props.variable, scope) : undefined}
            confirmValue={hasConfirmVar ? show(props.confirmVariable, scope) : undefined}
            onPasswordChange={hasPwdVar ? (val) => updateField(props.variable, val) : undefined}
            onConfirmChange={hasConfirmVar ? (val) => updateField(props.confirmVariable, val) : undefined}
          />
        );
      }
      if (props.shellRole === "hero") {
        const imageUrl = resolveImageSrc(props, scope, host.runtime.model.assets);
        return (
          <RuntimeHeroView
            props={resolved}
            domId={props.domId || undefined}
            className={className}
            imageUrl={imageUrl}
            onPrimary={() => {
              if (props.onClick) host.run(props.onClick);
              else if (props.screenId) host.runtime.navigate(props.screenId, {});
            }}
            onSecondary={() => {
              if (props.secondaryScreenId) host.runtime.navigate(props.secondaryScreenId, {});
            }}
          />
        );
      }
      const motionStyle = (props.motionDelay || props.motionDuration)
        ? ({
            ...(props.motionDelay ? { "--ma-motion-delay": props.motionDelay } : {}),
            ...(props.motionDuration ? { "--ma-motion-duration": props.motionDuration } : {}),
          } as CSSProperties)
        : undefined;
      const isInteractive = props.interactive === "true" || Boolean(props.onClick || props.screenId || props.href);
      const triggerContainer = (doc: Document) => {
        if (props.onClick) host.run(props.onClick, resolveClickActionInputs(props, props.onClick, host.runtime.model.actions, scope, host.runtime.model.structures));
        else if (props.screenId) host.runtime.navigate(props.screenId, {});
        else if (props.href) navigateHref(doc, props.href);
      };
      return (
        <div
          id={props.domId || undefined}
          data-app-shell={props.shellRole === "shell" ? "1" : undefined}
          data-sidebar={props.shellRole === "sidebar" ? "1" : undefined}
          data-motion={props.motion || undefined}
          data-interactive={isInteractive ? "true" : undefined}
          role={isInteractive ? "button" : undefined}
          tabIndex={isInteractive ? 0 : undefined}
          style={motionStyle}
          className={isInteractive ? cn(className, "cursor-pointer") : className}
          onClick={isInteractive ? (event) => {
            event.stopPropagation();
            triggerContainer(event.currentTarget.ownerDocument);
          } : undefined}
          onKeyDown={isInteractive ? (event) => {
            if (event.key === "Enter" || event.key === " ") {
              event.preventDefault();
              event.stopPropagation();
              triggerContainer(event.currentTarget.ownerDocument);
            }
          } : undefined}
        >
          {kids()}
        </div>
      );
    }
    case "form":
      return (
        <form
          id={props.domId || undefined}
          className={className}
          onSubmit={(event) => {
            event.preventDefault();
            host.run(props.onSubmit);
          }}
        >
          {kids()}
        </form>
      );
    case "text":
      return (
        <p id={props.domId || undefined} data-page-title={props.shellRole === "page-title" ? "1" : undefined} className={className}>
          {resolved.text}
        </p>
      );
    case "expression":
      return (
        <span id={props.domId || undefined} className={className}>
          {show(props.value, scope)}
        </span>
      );
    case "button": {
      const BtnIcon = resolved.icon?.trim() ? lucideIcon(resolved.icon) : undefined;
      const btnVariant = (props.variant || "primary") as "default" | "primary" | "destructive" | "outline" | "secondary" | "ghost" | "link";
      const btnSize = (props.size || "default") as "default" | "sm" | "lg" | "icon" | "icon-sm" | "icon-lg";
      const btnClassName = cn(buttonVariants({ variant: btnVariant, size: btnSize }), className);
      return (
        <button
          id={props.domId || undefined}
          type="button"
          data-slot="button"
          data-variant={btnVariant}
          className={btnClassName}
          aria-label={resolved.ariaLabel || undefined}
          data-nav-item={props.navItem === "true" ? "1" : undefined}
          aria-pressed={props.pressed?.trim() ? holds(props.pressed, scope, false) : undefined}
          disabled={!holds(props.enabled, scope)}
          onClick={(event) => {
            if (props.sidebarToggle === "true") {
              const sidebar = event.currentTarget.closest("[data-app-shell]")?.querySelector("[data-sidebar]");
              if (sidebar instanceof HTMLElement) {
                const collapsed = sidebar.classList.toggle("hidden");
                event.currentTarget.setAttribute("aria-expanded", String(!collapsed));
              }
            }
            if (props.themeToggle === "true") {
              const root = document.documentElement;
              const next = root.dataset.theme === "dark" ? "light" : "dark";
              root.dataset.theme = next;
              try {
                localStorage.setItem("theme", next);
              } catch {
                // Ignore storage errors in restricted contexts.
              }
            }
            if (props.navItem === "true") {
              const shell = event.currentTarget.closest("[data-app-shell]");
              const navButtons = shell?.querySelectorAll("[data-nav-item]") ?? [];
              for (const btn of navButtons) {
                const active = btn === event.currentTarget;
                btn.classList.toggle("bg-accent", active);
                btn.classList.toggle("font-medium", active);
                btn.classList.toggle("text-accent-foreground", active);
                btn.classList.toggle("text-muted-foreground", !active);
              }
              const titleEl = shell?.querySelector("[data-page-title]");
              if (titleEl && resolved.label) titleEl.textContent = resolved.label;
            }
            if (props.onClick) host.run(props.onClick, resolveClickActionInputs(props, props.onClick, host.runtime.model.actions, scope, host.runtime.model.structures));
            else if (props.screenId) host.runtime.navigate(props.screenId, {});
            else if (props.href) navigateHref(event.currentTarget.ownerDocument, props.href);
          }}
        >
          {widget.children.length > 0 ? (
            kids()
          ) : BtnIcon ? (
            <>
              <BtnIcon className="size-4 shrink-0" aria-hidden={true} />
              {resolved.label ? <span>{resolved.label}</span> : null}
            </>
          ) : (
            resolved.label
          )}
        </button>
      );
    }
    case "link":
      if (props.href?.trim().startsWith("#")) {
        const targetId = props.href.trim().slice(1);
        return (
          <button
            id={props.domId || undefined}
            type="button"
            className={widget.children.length > 0 ? `${className} text-left` : className}
            onClick={() => {
              document.getElementById(targetId)?.scrollIntoView({ behavior: "smooth" });
            }}
          >
            {widget.children.length > 0 ? kids() : resolved.label}
          </button>
        );
      }
      return (
        <button
          id={props.domId || undefined}
          type="button"
          className={widget.children.length > 0 ? `${className} text-left` : className}
          onClick={() => {
            if (props.themeToggle === "true") {
              const root = document.documentElement;
              const next = root.dataset.theme === "dark" ? "light" : "dark";
              root.dataset.theme = next;
              try {
                localStorage.setItem("theme", next);
              } catch {
                // Ignore storage errors in restricted contexts.
              }
              if (!props.screenId) return;
            }
            if (!props.screenId) return;
            const targetScreen = host.runtime.model.screens.find((entry) => entry.id === props.screenId);
            const passedInputs: Record<string, unknown> = {};
            if (targetScreen) {
              for (const input of targetScreen.inputs) {
                const expr = (props[`in:${input.id}`] ?? "").trim();
                if (!expr) continue;
                try {
                  passedInputs[input.name] = evaluate(expr, scope);
                } catch {
                  // Ignore unevaluated link param.
                }
              }
            }
            host.runtime.navigate(props.screenId, passedInputs);
          }}
        >
          {widget.children.length > 0 ? kids() : resolved.label}
        </button>
      );
    case "image":
      return (
        <RuntimeLazyImage
          domId={props.domId || undefined}
          motion={props.motion || undefined}
          src={resolveImageSrc(props, scope, host.runtime.model.assets)}
          alt={resolved.alt ?? ""}
          eager={props.eager === "true"}
          className={className}
        />
      );
    case "video": {
      const reducedMotion =
        typeof window !== "undefined" &&
        typeof window.matchMedia === "function" &&
        window.matchMedia("(prefers-reduced-motion: reduce)").matches;
      const autoPlay = props.autoPlay === "true" && !reducedMotion;
      const muted = props.muted !== "false" || autoPlay;
      const videoLabel = resolved.ariaLabel?.trim();
      const rawPoster = (props.poster ?? "").trim();
      const posterUrl = /^(https?:\/\/|data:image\/|\/|assets\/)/i.test(rawPoster) ? rawPoster : (resolved.poster?.trim() || "");
      const videoStyle: CSSProperties | undefined = posterUrl
        ? {
            backgroundImage: `url("${posterUrl}")`,
            backgroundSize: "cover",
            backgroundPosition: "center",
          }
        : undefined;
      return (
        <video
          id={props.domId || undefined}
          data-motion={props.motion || undefined}
          style={videoStyle}
          src={resolveImageSrc(props, scope, host.runtime.model.assets)}
          poster={posterUrl || undefined}
          autoPlay={autoPlay}
          muted={muted}
          loop={props.loop !== "false"}
          controls={props.controls === "true"}
          playsInline
          preload="metadata"
          aria-label={videoLabel || undefined}
          aria-hidden={videoLabel ? undefined : true}
          className={className}
        />
      );
    }
    case "svg": {
      const cleanSvg = sanitizeInlineSvg(props.markup ?? "");
      if (!cleanSvg) return null;
      const label = resolved.ariaLabel?.trim();
      const svgStyle: CSSProperties | undefined =
        props.motionDelay || props.motionDuration
          ? ({
              ...(props.motionDelay ? { "--ma-motion-delay": props.motionDelay } : {}),
              ...(props.motionDuration ? { "--ma-motion-duration": props.motionDuration } : {}),
            } as CSSProperties)
          : undefined;
      return (
        <span
          id={props.domId || undefined}
          data-motion={props.motion || undefined}
          style={svgStyle}
          className={["inline-flex shrink-0", className].filter(Boolean).join(" ")}
          role={label ? "img" : undefined}
          aria-label={label || undefined}
          aria-hidden={label ? undefined : true}
          dangerouslySetInnerHTML={{ __html: cleanSvg }}
        />
      );
    }
    case "input": {
      const path = (props.variable ?? "").split(".").filter(Boolean);
      const hasVar = path.length > 0;
      const val = hasVar ? show(props.variable, scope) : "";
      const updateVar = (nextValue: string | boolean) => {
        const [name, ...rest] = path as [string, ...string[]];
        if (!name) return;
        const isOwn = host.ownerParams.some((param) => param.name === name);
        const current = isOwn ? host.frame.get(name) : host.runtime.globals.get(name);
        const next = setPath(current, rest, nextValue);
        if (isOwn) host.frame.set(name, next);
        else host.runtime.globals.set(name, next);
        if (props.onChange) host.run(props.onChange);
      };
      if (props.inputType === "checkbox") {
        return (
          <input
            id={props.domId || undefined}
            data-slot="input"
            className={className}
            aria-label={resolved.ariaLabel || props.label || undefined}
            type="checkbox"
            checked={hasVar ? holds(props.variable, scope, false) : false}
            onChange={(event) => updateVar(event.target.checked)}
          />
        );
      }
      if (props.inputType === "textarea") {
        return (
          <textarea
            id={props.domId || undefined}
            data-slot="input"
            className={className}
            aria-label={resolved.ariaLabel || props.label || undefined}
            rows={props.rows ? Number(props.rows) || undefined : undefined}
            placeholder={resolved.placeholder}
            value={hasVar ? val : undefined}
            defaultValue={hasVar ? undefined : ""}
            onChange={(event) => updateVar(event.target.value)}
          />
        );
      }
      if (props.inputType === "select") {
        let opts: { value: string; label: string }[] = [];
        if (props.options) {
          try {
            const parsed = JSON.parse(props.options);
            if (Array.isArray(parsed)) opts = parsed;
          } catch {
            opts = [];
          }
        }
        return (
          <select id={props.domId || undefined} className={className} aria-label={resolved.ariaLabel || props.label || undefined} value={val} onChange={(event) => updateVar(event.target.value)}>
            {opts.map((opt, idx) => (
              <option key={`${opt.value}-${idx}`} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
        );
      }
      return (
        <input
          id={props.domId || undefined}
          data-slot="input"
          className={className}
          aria-label={resolved.ariaLabel || props.label || undefined}
          type={props.inputType || "text"}
          placeholder={resolved.placeholder}
          value={hasVar ? val : undefined}
          defaultValue={hasVar ? undefined : ""}
          onChange={(event) => updateVar(event.target.value)}
        />
      );
    }
    case "list": {
      let rows: unknown[] = [];
      try {
        const value = evaluate(props.source ?? "", scope);
        rows = Array.isArray(value) ? value : [];
      } catch {
        rows = [];
      }
      return (
        <div id={props.domId || undefined} className={className}>
          {rows.length === 0 ? (
            <p>{resolved.emptyText}</p>
          ) : (
            rows.map((row, index) => {
              const inner = new Map(scope);
              inner.set("Current", row);
              inner.set("Index", index);
              return (
                <div key={index} className="contents">
                  {kids(inner)}
                </div>
              );
            })
          )}
        </div>
      );
    }
    case "folder":
      return <>{kids()}</>;
    case "if":
      return holds(props.condition, scope) ? <div className="contents">{kids()}</div> : null;
    case "icon": {
      const Icon = lucideIcon(resolved.name);
      return Icon ? (
        <span id={props.domId || undefined} className="inline-flex contents">
          <Icon className={className || "size-4 shrink-0"} aria-hidden={true} />
        </span>
      ) : null;
    }
    case "dialog":
      return (
        <DialogView
          open={holds(props.open, scope, false)}
          title={resolved.title}
          domId={props.domId || undefined}
          className={className}
          onClose={props.onClose ? () => host.run(props.onClose) : undefined}
        >
          {kids()}
        </DialogView>
      );
    case "blockInstance":
      return <BlockView widget={widget} scope={scope} host={host} />;
    default:
      return null;
  }
}

function BlockView({
  widget,
  scope,
  host,
  given: provided,
}: { widget: WidgetNode; scope: ReadonlyMap<string, unknown>; host: Host; given?: Record<string, unknown> }): ReactNode {
  const runtime = host.runtime;
  const block: BlockDef | undefined = runtime.model.blocks.find((entry) => entry.id === widget.props.blockId);
  const given: Record<string, unknown> = { ...(provided ?? {}) };
  const singleInFallback =
    block && block.inputs.length === 1
      ? Object.entries(widget.props).filter(([k, v]) => k.startsWith("in:") && v.trim() !== "")
      : [];
  for (const input of block?.inputs ?? []) {
    let expression = (widget.props[`in:${input.id}`] ?? widget.props[`in:${input.name}`] ?? "").trim();
    if (!expression && singleInFallback.length === 1) expression = (singleInFallback[0]?.[1] ?? "").trim();
    if (!expression) continue;
    try {
      given[input.name] = evaluate(expression, scope);
    } catch {
      // An input that cannot be worked out keeps the block's own default.
    }
  }
  const params = useMemo(() => [...(block?.inputs ?? []), ...(block?.locals ?? [])], [block]);
  const { frame, values } = useFrame(runtime, params, given);
  const givenKey = JSON.stringify(given);
  const paramsMounted = useRef(false);
  const handlers = useMemo(() => {
    const out: Record<string, string> = {};
    for (const event of block?.events ?? []) {
      const id = widget.props[`on:${event.id}`];
      if (id) out[event.id] = id;
    }
    return out;
  }, [block, widget.props]);
  const acRef = useRef<AbortController | null>(null);
  const instanceId = useId();
  const innerRef = useRef<Host | null>(null);
  const inner = useHost(runtime, params, frame, handlers, host.run, () => void innerRef.current?.run(block?.handlers.onAfterFetch), acRef, instanceId);
  innerRef.current = inner;
  useEffect(() => {
    for (const input of block?.inputs ?? []) {
      if (input.name in given) frame.set(input.name, given[input.name]);
    }
    if (paramsMounted.current) void inner.run(block?.handlers.onParametersChanged);
    else paramsMounted.current = true;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [givenKey, block?.id]);
  useEffect(() => {
    const ac = new AbortController();
    acRef.current = ac;
    void (async () => {
      if (!block) return;
      await inner.run(block.handlers.onInitialize);
      if (!ac.signal.aborted) await inner.run(block.handlers.onReady);
      if (!ac.signal.aborted) await inner.run(block.handlers.onRender);
    })();
    return () => { ac.abort(); if (block?.handlers.onDestroy) void inner.run(block.handlers.onDestroy, {}, { ignoreAbort: true }); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [block?.id]);
  if (!block) return null;
  const blockScope = new Map(runtime.globals.snapshot());
  for (const [name, value] of values) blockScope.set(name, value);
  for (const [name, value] of Object.entries(given)) blockScope.set(name, value);
  return (
    <div id={widget.props.domId || undefined} className={block.widgets.length === 1 && !widget.classes ? "contents" : (widget.classes ?? "")}>
      {block.widgets.map((child) => (
        <WidgetView key={child.id} widget={child} scope={blockScope} host={inner} />
      ))}
    </div>
  );
}

/** One screen: its own variables, its start-up actions, and its widgets. */
export function ScreenView({ screen, inputs }: { screen: ScreenDef; inputs: Record<string, unknown> }): ReactNode {
  const runtime = useRuntime();
  useGlobalsVersion(runtime.globals);
  const params = useMemo(() => [...screen.inputs, ...screen.locals], [screen]);
  const { frame, values } = useFrame(runtime, params, inputs);
  const acRef = useRef<AbortController | null>(null);
  const instanceId = useId();
  const hostRef = useRef<Host | null>(null);
  const host = useHost(runtime, params, frame, {}, undefined, () => void hostRef.current?.run(screen.handlers.onAfterFetch), acRef, instanceId);
  hostRef.current = host;
  useEffect(() => {
    const ac = new AbortController();
    acRef.current = ac;
    void (async () => {
      await host.run(screen.handlers.onInitialize);
      if (!ac.signal.aborted) await host.run(screen.handlers.onReady);
      if (!ac.signal.aborted) await host.run(screen.handlers.onRender);
    })();
    return () => { ac.abort(); if (screen.handlers.onDestroy) void host.run(screen.handlers.onDestroy, {}, { ignoreAbort: true }); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [screen.id]);
  const scope = new Map(runtime.globals.snapshot());
  for (const [name, value] of values) scope.set(name, value);
  const nodes = screen.widgets.map((widget) => <WidgetView key={widget.id} widget={widget} scope={scope} host={host} />);
  if (!screen.colorMode) return <>{nodes}</>;
  return <div data-theme={screen.colorMode} className={screen.colorMode === "dark" ? "dark min-h-screen bg-background text-foreground" : "min-h-screen bg-background text-foreground"}>{nodes}</div>;
}

/** A block used on its own, outside any screen: it is given its inputs as values. */
export function BlockById({ model, blockId, inputs }: { model: Model; blockId: string; inputs: Record<string, unknown> }): ReactNode {
  const runtime = useRuntime();
  void model;
  useGlobalsVersion(runtime.globals);
  const frame = useMemo<Frame>(() => ({ get: () => undefined, set: () => undefined }), []);
  const host = useHost(runtime, [], frame, {});
  const widget = useMemo<WidgetNode>(() => ({ id: `block:${blockId}`, type: "blockInstance", name: "Block", props: { blockId }, children: [] }), [blockId]);
  return <BlockView widget={widget} scope={runtime.globals.snapshot()} host={host} given={inputs} />;
}
