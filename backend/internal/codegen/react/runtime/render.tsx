import * as LucideIcons from "lucide-react";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import type { ComponentType, ReactNode } from "react";
import { asText, evaluate, truthy } from "./expression";
import { type Frame, runAction } from "./flow";
import type { Globals } from "./store";
import { defaultOf } from "./store";
import type { ActionDef, BlockDef, Model, Param, ScreenDef, WidgetNode } from "./types";

export interface Runtime {
  model: Model;
  globals: Globals;
  navigate(screenId: string, inputs: Record<string, unknown>): void;
  feedback(kind: string, text: string): void;
}

const RuntimeContext = createContext<Runtime | null>(null);
export const RuntimeProvider = RuntimeContext.Provider;

function useRuntime(): Runtime {
  const runtime = useContext(RuntimeContext);
  if (!runtime) throw new Error("The runtime is missing.");
  return runtime;
}

/** The values of a screen's or block's own inputs and locals, as a frame that actions can read and write. */
function useFrame(runtime: Runtime, params: readonly Param[], given: Record<string, unknown>) {
  const [values, setValues] = useState<ReadonlyMap<string, unknown>>(() => {
    const out = new Map<string, unknown>();
    for (const param of params) out.set(param.name, param.name in given ? given[param.name] : defaultOf(param, runtime.model.structures));
    return out;
  });
  const latest = useRef(values);
  latest.current = values;
  const frame = useMemo<Frame>(
    () => ({
      get: (name) => latest.current.get(name),
      set: (name, value) => {
        const next = new Map(latest.current);
        next.set(name, value);
        latest.current = next;
        setValues(next);
      },
    }),
    [],
  );
  return { frame, values };
}

interface Host {
  runtime: Runtime;
  ownerParams: readonly Param[];
  frame: Frame;
  /** Runs an action of this screen or block (or a shared one) by id. */
  run(actionId: string | undefined, inputs?: Record<string, unknown>): void;
  /** What runs in the parent for each event of this block, by event id. */
  handlers: Record<string, string>;
}

function useHost(
  runtime: Runtime,
  ownerParams: readonly Param[],
  frame: Frame,
  handlers: Record<string, string>,
  parentRun?: (actionId: string | undefined) => void,
): Host {
  const run = useCallback(
    (actionId: string | undefined, inputs: Record<string, unknown> = {}) => {
      if (!actionId) return;
      const action: ActionDef | undefined = runtime.model.actions.find((entry) => entry.id === actionId);
      if (!action) return;
      runAction(action, inputs, {
        model: runtime.model,
        globals: runtime.globals,
        frame,
        ownerParams,
        navigate: runtime.navigate,
        feedback: runtime.feedback,
        trigger: (eventId) => parentRun?.(handlers[eventId]),
      }).catch((error: unknown) => runtime.feedback("error", error instanceof Error ? error.message : String(error)));
    },
    [runtime, frame, ownerParams, handlers, parentRun],
  );
  return { runtime, ownerParams, frame, run, handlers };
}

function useGlobalsVersion(globals: Globals): void {
  useSyncExternalStore(globals.subscribe, globals.getVersion, globals.getVersion);
}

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
  className,
  onClose,
  children,
}: {
  open: boolean;
  title?: string;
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
      <div className={className || "relative w-full max-w-lg rounded-xl border bg-white p-6 shadow-xl"}>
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
  const className = widget.classes ?? "";
  const kids = (inner: ReadonlyMap<string, unknown> = scope) =>
    widget.children.map((child) => <WidgetView key={child.id} widget={child} scope={inner} host={host} />);

  switch (widget.type) {
    case "container":
      return (
        <div id={props.domId || undefined} className={className}>
          {kids()}
        </div>
      );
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
      return <p className={className}>{props.text}</p>;
    case "expression":
      return <span className={className}>{show(props.value, scope)}</span>;
    case "button":
      return (
        <button
          type="button"
          className={className}
          aria-label={props.ariaLabel || undefined}
          aria-pressed={props.pressed?.trim() ? holds(props.pressed, scope, false) : undefined}
          disabled={!holds(props.enabled, scope)}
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
            }
            if (props.onClick) host.run(props.onClick);
          }}
        >
          {widget.children.length > 0 ? kids() : props.label}
        </button>
      );
    case "link":
      if (props.href?.trim().startsWith("#")) {
        return (
          <a href={props.href.trim()} className={widget.children.length > 0 ? `${className} text-left` : className}>
            {widget.children.length > 0 ? kids() : props.label}
          </a>
        );
      }
      return (
        <button
          type="button"
          className={widget.children.length > 0 ? `${className} text-left` : className}
          onClick={() => {
            if (props.screenId) host.runtime.navigate(props.screenId, {});
          }}
        >
          {widget.children.length > 0 ? kids() : props.label}
        </button>
      );
    case "image": {
      const asset = props.asset ? host.runtime.model.assets?.find((entry) => entry.id === props.asset) : undefined;
      return <img className={className} src={asset ? asset.url : show(props.src, scope)} alt={props.alt ?? ""} />;
    }
    case "input": {
      const path = (props.variable ?? "").split(".").filter(Boolean);
      const val = show(props.variable, scope);
      const updateVar = (nextValue: string) => {
        const [name, ...rest] = path as [string, ...string[]];
        if (!name) return;
        const isOwn = host.ownerParams.some((param) => param.name === name);
        const current = isOwn ? host.frame.get(name) : host.runtime.globals.get(name);
        const next = setPath(current, rest, nextValue);
        if (isOwn) host.frame.set(name, next);
        else host.runtime.globals.set(name, next);
      };
      if (props.inputType === "textarea") {
        return (
          <textarea
            className={className}
            aria-label={props.ariaLabel || undefined}
            rows={props.rows ? Number(props.rows) || undefined : undefined}
            placeholder={props.placeholder}
            value={val}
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
          <select className={className} aria-label={props.ariaLabel || undefined} value={val} onChange={(event) => updateVar(event.target.value)}>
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
          className={className}
          aria-label={props.ariaLabel || undefined}
          type={props.inputType || "text"}
          placeholder={props.placeholder}
          value={val}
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
        <div className={className}>
          {rows.length === 0 ? (
            <p>{props.emptyText}</p>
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
    case "if":
      return holds(props.condition, scope) ? <div className="contents">{kids()}</div> : null;
    case "icon": {
      const Icon = lucideIcon(props.name);
      return Icon ? <Icon className={className || "size-4 shrink-0"} aria-hidden={true} /> : null;
    }
    case "dialog":
      return (
        <DialogView
          open={holds(props.open, scope, false)}
          title={props.title}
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
  for (const input of block?.inputs ?? []) {
    const expression = (widget.props[`in:${input.id}`] ?? "").trim();
    if (!expression) continue;
    try {
      given[input.name] = evaluate(expression, scope);
    } catch {
      // An input that cannot be worked out keeps the block's own default.
    }
  }
  const params = useMemo(() => [...(block?.inputs ?? []), ...(block?.locals ?? [])], [block]);
  const { frame, values } = useFrame(runtime, params, given);
  const handlers = useMemo(() => {
    const out: Record<string, string> = {};
    for (const event of block?.events ?? []) {
      const id = widget.props[`on:${event.id}`];
      if (id) out[event.id] = id;
    }
    return out;
  }, [block, widget.props]);
  const inner = useHost(runtime, params, frame, handlers, host.run);
  const started = useRef(false);
  useEffect(() => {
    if (started.current || !block) return;
    started.current = true;
    inner.run(block.handlers.onInitialize);
    inner.run(block.handlers.onReady);
  });
  if (!block) return null;
  const blockScope = new Map(runtime.globals.snapshot());
  for (const [name, value] of values) blockScope.set(name, value);
  for (const [name, value] of Object.entries(given)) blockScope.set(name, value);
  return (
    <>
      {block.widgets.map((child) => (
        <WidgetView key={child.id} widget={child} scope={blockScope} host={inner} />
      ))}
    </>
  );
}

/** One screen: its own variables, its start-up actions, and its widgets. */
export function ScreenView({ screen, inputs }: { screen: ScreenDef; inputs: Record<string, unknown> }): ReactNode {
  const runtime = useRuntime();
  useGlobalsVersion(runtime.globals);
  const params = useMemo(() => [...screen.inputs, ...screen.locals], [screen]);
  const { frame, values } = useFrame(runtime, params, inputs);
  const host = useHost(runtime, params, frame, {});
  const started = useRef(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    host.run(screen.handlers.onInitialize);
    host.run(screen.handlers.onReady);
  });
  const scope = new Map(runtime.globals.snapshot());
  for (const [name, value] of values) scope.set(name, value);
  return (
    <>
      {screen.widgets.map((widget) => (
        <WidgetView key={widget.id} widget={widget} scope={scope} host={host} />
      ))}
    </>
  );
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
