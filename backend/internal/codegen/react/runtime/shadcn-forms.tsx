import { Check, ChevronDown } from "lucide-react";
import { Checkbox, RadioGroup, Select, Slider, Switch, Toggle, ToggleGroup } from "radix-ui";
import type { ReactNode } from "react";
import { CalendarRuntime, ComboboxRuntime, DatePickerRuntime, InputOtpRuntime } from "./shadcn-form-parts";
import { buttonVariants, cn, customShadcnClasses, parseOptions, parseStringList, stripAxisClasses, type ShadcnRuntimeParams } from "./shadcn-utils";

export function renderRuntimeShadcnForm(params: ShadcnRuntimeParams): ReactNode | undefined {
  const { slug, props, className, children, hasChildren, onAction, onChangeAction, onChangeValue, currentValue, disabled } = params;
  const emitChange = (val: string) => {
    onChangeValue?.(val);
    onChangeAction?.();
  };

  switch (slug) {
    case "button": {
      const variant = (props.variant || "default") as "default" | "primary" | "destructive" | "outline" | "secondary" | "ghost" | "link";
      const size = (props.size || "default") as "default" | "sm" | "lg" | "icon";
      return (
        <button type="button" data-slot="button" disabled={disabled} className={cn(buttonVariants({ variant, size }), customShadcnClasses(slug, className))} onClick={onAction}>
          {hasChildren ? children : props.label || "Button"}
        </button>
      );
    }

    case "button-group": {
      const vertical = props.orientation === "vertical";
      return (
        <fieldset
          data-orientation={vertical ? "vertical" : "horizontal"}
          className={cn(
            "m-0 p-0",
            stripAxisClasses(className),
            vertical
              ? "inline-flex flex-col divide-y divide-border overflow-hidden rounded-md border border-input shadow-xs"
              : "inline-flex flex-row divide-x divide-border overflow-hidden rounded-md border border-input shadow-xs",
          )}
        >
          {children}
        </fieldset>
      );
    }

    case "checkbox": {
      const checked = currentValue !== undefined ? currentValue === "true" : undefined;
      const controlId = `rt-checkbox-${(props.variable || props.label || "control").replace(/[^a-zA-Z0-9_-]/g, "")}`;
      return (
        <div className={cn("inline-flex items-center gap-2 text-sm font-medium text-foreground select-none", className)}>
          <Checkbox.Root
            id={controlId}
            checked={checked}
            defaultChecked={props.checked !== "false"}
            onCheckedChange={(next) => emitChange(next === true ? "true" : "false")}
            className="peer flex size-4 shrink-0 items-center justify-center rounded-[4px] border border-input bg-background shadow-xs transition-shadow outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=checked]:border-primary data-[state=checked]:bg-primary data-[state=checked]:text-primary-foreground"
          >
            <Checkbox.Indicator className="grid place-content-center text-current">
              <Check className="size-3.5" />
            </Checkbox.Indicator>
          </Checkbox.Root>
          <label htmlFor={controlId} className="cursor-pointer">
            {props.label || "Accept terms and conditions"}
          </label>
        </div>
      );
    }

    case "switch": {
      const checked = currentValue !== undefined ? currentValue === "true" : undefined;
      const controlId = `rt-switch-${(props.variable || props.label || "control").replace(/[^a-zA-Z0-9_-]/g, "")}`;
      return (
        <div className={cn("inline-flex items-center gap-2 text-sm font-medium text-foreground select-none", className)}>
          <Switch.Root
            id={controlId}
            checked={checked}
            defaultChecked={props.checked !== "false"}
            onCheckedChange={(next) => emitChange(next ? "true" : "false")}
            className="peer inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border-2 border-transparent shadow-xs transition-colors outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=checked]:bg-primary data-[state=unchecked]:bg-input"
          >
            <Switch.Thumb className="pointer-events-none block size-4 rounded-full bg-background shadow-sm ring-0 transition-transform data-[state=checked]:translate-x-4 data-[state=unchecked]:translate-x-0" />
          </Switch.Root>
          <label htmlFor={controlId} className="cursor-pointer">
            {props.label || "Airplane Mode"}
          </label>
        </div>
      );
    }

    case "slider": {
      const min = Number(props.min ?? 0) || 0;
      const max = Number(props.max ?? 100) || 100;
      const num = Number(currentValue ?? props.value ?? 50);
      const val = Number.isFinite(num) ? Math.min(max, Math.max(min, num)) : 50;
      const vertical = props.orientation === "vertical";
      return (
        <div className={cn(vertical ? "inline-flex flex-col items-center gap-2 py-1" : "grid w-full gap-2 py-1", className)}>
          {props.label && (
            <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
              <span className="font-medium text-foreground">{props.label}</span>
              <span>{val}</span>
            </div>
          )}
          <Slider.Root
            orientation={vertical ? "vertical" : "horizontal"}
            min={min}
            max={max}
            step={1}
            value={currentValue !== undefined ? [val] : undefined}
            defaultValue={[val]}
            onValueChange={(vals) => emitChange(String(vals[0] ?? val))}
            className={vertical ? "relative flex h-36 w-5 touch-none flex-col items-center select-none" : "relative flex w-full touch-none items-center select-none"}
          >
            <Slider.Track className={vertical ? "relative h-full w-1.5 grow overflow-hidden rounded-full bg-primary/20" : "relative h-1.5 w-full grow overflow-hidden rounded-full bg-primary/20"}>
              <Slider.Range className={vertical ? "absolute w-full bg-primary" : "absolute h-full bg-primary"} />
            </Slider.Track>
            <Slider.Thumb className="block size-4 rounded-full border border-primary/50 bg-background shadow-sm transition-colors focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none" />
          </Slider.Root>
        </div>
      );
    }

    case "select": {
      const options = parseOptions(props.options).filter((opt) => opt.value !== "");
      const val = currentValue || undefined;
      return (
        <Select.Root value={val} defaultValue={props.value || undefined} onValueChange={(next) => emitChange(next)}>
          <Select.Trigger
            className={cn(
              "flex h-9 w-full items-center justify-between gap-2 rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground shadow-xs outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50",
              className,
            )}
          >
            <Select.Value placeholder={props.placeholder || "Select an option"} />
            <Select.Icon>
              <ChevronDown className="size-4 opacity-50" />
            </Select.Icon>
          </Select.Trigger>
          <Select.Portal>
            <Select.Content
              position="popper"
              className="z-50 min-w-[8rem] overflow-hidden rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md"
            >
              <Select.Viewport>
                {options.map((opt) => (
                  <Select.Item
                    key={opt.value}
                    value={opt.value}
                    className="relative flex w-full cursor-pointer items-center rounded-sm py-1.5 pr-8 pl-2 text-sm outline-none select-none focus:bg-accent focus:text-accent-foreground"
                  >
                    <Select.ItemText>{opt.label}</Select.ItemText>
                    <Select.ItemIndicator className="absolute right-2 flex size-3.5 items-center justify-center">
                      <Check className="size-4" />
                    </Select.ItemIndicator>
                  </Select.Item>
                ))}
              </Select.Viewport>
            </Select.Content>
          </Select.Portal>
        </Select.Root>
      );
    }

    case "native-select": {
      const options = parseOptions(props.options);
      return (
        <div className="relative w-full">
          <select
            value={currentValue ?? props.value ?? options[0]?.value ?? ""}
            onChange={(e) => emitChange(e.target.value)}
            className={cn("h-9 w-full appearance-none rounded-md border border-input bg-background px-3 pr-8 text-sm text-foreground shadow-xs outline-none", className)}
          >
            {options.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
          <ChevronDown className="pointer-events-none absolute top-2.5 right-2.5 size-4 text-muted-foreground" />
        </div>
      );
    }

    case "combobox": {
      const options = parseOptions(props.options);
      const selected = options.find((o) => o.value === (currentValue || props.value));
      return <ComboboxRuntime className={className} placeholder={props.placeholder || "Select option..."} options={options} selected={selected?.label} onSelect={emitChange} />;
    }

    case "radio-group": {
      const options = parseOptions(props.options, [
        { value: "default", label: "Default" },
        { value: "comfortable", label: "Comfortable" },
        { value: "compact", label: "Compact" },
      ]);
      const defVal = props.value || options[0]?.value || "default";
      const horizontal = props.orientation === "horizontal";
      return (
        <RadioGroup.Root
          orientation={horizontal ? "horizontal" : "vertical"}
          value={currentValue || undefined}
          defaultValue={defVal}
          onValueChange={(next) => emitChange(next)}
          className={cn(stripAxisClasses(className), horizontal ? "flex flex-row flex-wrap items-center gap-4" : "grid gap-2")}
        >
          {options.map((opt) => {
            const itemId = `rt-radio-${(props.variable || "group").replace(/[^a-zA-Z0-9_-]/g, "")}-${opt.value.replace(/[^a-zA-Z0-9_-]/g, "")}`;
            return (
              <div key={opt.value} className="flex items-center gap-2 text-sm text-foreground">
                <RadioGroup.Item
                  id={itemId}
                  value={opt.value}
                  className="flex size-4 items-center justify-center rounded-full border border-primary text-primary shadow-xs outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
                >
                  <RadioGroup.Indicator className="flex items-center justify-center">
                    <span className="size-2 rounded-full bg-primary" />
                  </RadioGroup.Indicator>
                </RadioGroup.Item>
                <label htmlFor={itemId} className="cursor-pointer">
                  {opt.label}
                </label>
              </div>
            );
          })}
        </RadioGroup.Root>
      );
    }

    case "toggle": {
      const pressed = currentValue !== undefined ? currentValue === "true" : props.pressed === "true";
      return (
        <Toggle.Root
          pressed={pressed}
          onPressedChange={(next) => emitChange(next ? "true" : "false")}
          className={cn(
            "inline-flex h-9 items-center justify-center rounded-md border border-input bg-transparent px-3 text-sm font-medium text-foreground transition-colors hover:bg-accent hover:text-accent-foreground data-[state=on]:bg-accent data-[state=on]:text-accent-foreground",
            className,
          )}
        >
          {hasChildren ? children : props.label || "Bold"}
        </Toggle.Root>
      );
    }

    case "toggle-group": {
      const items = parseStringList(props.items, ["B", "I", "U"]);
      const vertical = props.orientation === "vertical";
      return (
        <ToggleGroup.Root
          type="single"
          orientation={vertical ? "vertical" : "horizontal"}
          defaultValue={items[0]}
          className={cn(
            stripAxisClasses(className),
            vertical
              ? "inline-flex flex-col items-stretch gap-1 rounded-md border border-border bg-background p-1"
              : "inline-flex items-center gap-1 rounded-md border border-border bg-background p-1",
          )}
        >
          {items.map((item) => (
            <ToggleGroup.Item
              key={item}
              value={item}
              className="inline-flex h-7 min-w-7 items-center justify-center rounded-sm px-2 text-xs font-medium text-foreground hover:bg-accent data-[state=on]:bg-accent data-[state=on]:text-accent-foreground"
            >
              {item}
            </ToggleGroup.Item>
          ))}
        </ToggleGroup.Root>
      );
    }

    case "input":
      return (
        <input
          data-slot="input"
          type={props.inputType || "text"}
          placeholder={props.placeholder || "Email"}
          value={currentValue ?? ""}
          onChange={(e) => emitChange(e.target.value)}
          className={cn("flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs placeholder:text-muted-foreground outline-none", className)}
        />
      );

    case "textarea":
      return (
        <textarea
          data-slot="input"
          rows={3}
          placeholder={props.placeholder || "Type your message here."}
          value={currentValue ?? ""}
          onChange={(e) => emitChange(e.target.value)}
          className={cn("flex min-h-20 w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground shadow-xs placeholder:text-muted-foreground outline-none", className)}
        />
      );

    case "input-otp": {
      const len = Math.max(4, Math.min(8, Number(props.length ?? 6) || 6));
      return <InputOtpRuntime className={className} length={len} value={currentValue ?? props.value ?? "123456"} onChange={emitChange} />;
    }

    case "calendar":
      return <CalendarRuntime className={className} currentValue={currentValue} onSelectDate={emitChange} />;

    case "date-picker":
      return <DatePickerRuntime className={className} placeholder={props.placeholder || "Pick a date"} currentValue={currentValue} onSelectDate={emitChange} />;

    case "input-group":
      return <div className={className}>{children}</div>;

    case "field": {
      const horizontal = props.orientation === "horizontal";
      return (
        <div
          data-orientation={horizontal ? "horizontal" : "vertical"}
          className={horizontal ? cn(stripAxisClasses(className), "flex flex-row flex-wrap items-center gap-3 [&>input]:flex-1") : className}
        >
          {children}
        </div>
      );
    }

    case "form":
    case "questionnaire":
      return (
        <form
          className={className}
          onSubmit={(e) => {
            e.preventDefault();
            onAction?.();
          }}
        >
          {children}
        </form>
      );

    default:
      return undefined;
  }
}
