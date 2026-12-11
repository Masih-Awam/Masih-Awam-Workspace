import type { ReactNode } from "react";
import { Check, ChevronDown } from "lucide-react";
import { Checkbox, RadioGroup, Select, Slider, Switch, Toggle, ToggleGroup } from "radix-ui";
import { cn } from "@/lib/utils";
import { CalendarWidget, ComboboxWidget, DatePickerWidget, InputOtpWidget } from "./shadcn-parts";
import { buttonVariants, customShadcnClasses, parseOptions, parseStringList, stripAxisClasses, type ShadcnRenderParams } from "./shadcn-utils";

export function renderShadcnFormWidget(params: ShadcnRenderParams): ReactNode | undefined {
  const { slug, props, className, domEditProps, mode, portalContainer, children, hasChildren, onAction, onChangeAction, onChangeValue, currentValue } = params;
  const isEdit = mode === "edit";
  const emitChange = (val: string) => {
    onChangeValue?.(val);
    onChangeAction?.();
  };

  switch (slug) {
    case "button": {
      const variant = (props.variant || "default") as "default" | "primary" | "destructive" | "outline" | "secondary" | "ghost" | "link";
      const size = (props.size || "default") as "default" | "sm" | "lg" | "icon";
      return (
        <button
          {...domEditProps}
          type="button"
          data-slot="button"
          className={cn(buttonVariants({ variant, size }), customShadcnClasses(slug, className))}
          onClick={(e) => {
            if (isEdit && typeof domEditProps.onClick === "function") {
              domEditProps.onClick(e);
              return;
            }
            e.stopPropagation();
            onAction?.();
          }}
        >
          {hasChildren ? children : props.label || "Button"}
        </button>
      );
    }

    case "button-group": {
      const vertical = props.orientation === "vertical";
      return (
        <div
          {...domEditProps}
          role="group"
          data-orientation={vertical ? "vertical" : "horizontal"}
          className={cn(
            stripAxisClasses(className),
            vertical
              ? "inline-flex flex-col divide-y divide-border overflow-hidden rounded-md border border-input shadow-xs"
              : "inline-flex flex-row divide-x divide-border overflow-hidden rounded-md border border-input shadow-xs",
          )}
        >
          {children}
        </div>
      );
    }

    case "checkbox": {
      const checked = currentValue !== undefined ? currentValue === "true" : undefined;
      return (
        <label {...domEditProps} className={cn("inline-flex cursor-pointer items-center gap-2 text-sm font-medium text-foreground select-none", className)}>
          <Checkbox.Root
            checked={checked}
            defaultChecked={props.checked !== "false"}
            disabled={isEdit}
            onCheckedChange={(next) => emitChange(next === true ? "true" : "false")}
            className="peer flex size-4 shrink-0 items-center justify-center rounded-[4px] border border-input bg-background shadow-xs transition-shadow outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=checked]:border-primary data-[state=checked]:bg-primary data-[state=checked]:text-primary-foreground"
          >
            <Checkbox.Indicator className="grid place-content-center text-current">
              <Check className="size-3.5" />
            </Checkbox.Indicator>
          </Checkbox.Root>
          <span>{props.label || "Accept terms and conditions"}</span>
        </label>
      );
    }

    case "switch": {
      const checked = currentValue !== undefined ? currentValue === "true" : undefined;
      return (
        <label {...domEditProps} className={cn("inline-flex cursor-pointer items-center gap-2 text-sm font-medium text-foreground select-none", className)}>
          <Switch.Root
            checked={checked}
            defaultChecked={props.checked !== "false"}
            disabled={isEdit}
            onCheckedChange={(next) => emitChange(next ? "true" : "false")}
            className="peer inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border-2 border-transparent shadow-xs transition-colors outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=checked]:bg-primary data-[state=unchecked]:bg-input"
          >
            <Switch.Thumb className="pointer-events-none block size-4 rounded-full bg-background shadow-sm ring-0 transition-transform data-[state=checked]:translate-x-4 data-[state=unchecked]:translate-x-0" />
          </Switch.Root>
          <span>{props.label || "Airplane Mode"}</span>
        </label>
      );
    }

    case "slider": {
      const min = Number(props.min ?? 0) || 0;
      const max = Number(props.max ?? 100) || 100;
      const num = Number(currentValue ?? props.value ?? 50);
      const val = Number.isFinite(num) ? Math.min(max, Math.max(min, num)) : 50;
      const vertical = props.orientation === "vertical";
      return (
        <div {...domEditProps} className={cn(vertical ? "inline-flex flex-col items-center gap-2 py-1" : "grid w-full gap-2 py-1", className)}>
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
            disabled={isEdit}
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
        <div {...domEditProps} className="w-full">
          <Select.Root value={val} defaultValue={props.value || undefined} onValueChange={(next) => emitChange(next)} disabled={isEdit}>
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
            <Select.Portal container={portalContainer ?? undefined}>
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
        </div>
      );
    }

    case "native-select": {
      const options = parseOptions(props.options);
      return (
        <div {...domEditProps} className="relative w-full">
          <select
            disabled={isEdit}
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
      return <ComboboxWidget domEditProps={domEditProps} className={className} isEdit={isEdit} placeholder={props.placeholder || "Select option..."} options={options} selected={selected?.label} portalContainer={portalContainer} onSelect={emitChange} />;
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
          {...domEditProps}
          orientation={horizontal ? "horizontal" : "vertical"}
          value={currentValue || undefined}
          defaultValue={defVal}
          disabled={isEdit}
          onValueChange={(next) => emitChange(next)}
          className={cn(stripAxisClasses(className), horizontal ? "flex flex-row flex-wrap items-center gap-4" : "grid gap-2")}
        >
          {options.map((opt) => (
            <label key={opt.value} className="flex cursor-pointer items-center gap-2 text-sm text-foreground">
              <RadioGroup.Item
                value={opt.value}
                className="flex size-4 items-center justify-center rounded-full border border-primary text-primary shadow-xs outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
              >
                <RadioGroup.Indicator className="flex items-center justify-center">
                  <span className="size-2 rounded-full bg-primary" />
                </RadioGroup.Indicator>
              </RadioGroup.Item>
              <span>{opt.label}</span>
            </label>
          ))}
        </RadioGroup.Root>
      );
    }

    case "toggle": {
      const pressed = currentValue !== undefined ? currentValue === "true" : props.pressed === "true";
      return (
        <Toggle.Root
          {...domEditProps}
          pressed={pressed}
          disabled={isEdit}
          onPressedChange={(next) => emitChange(next ? "true" : "false")}
          onClick={(e) => {
            if (isEdit && typeof domEditProps.onClick === "function") domEditProps.onClick(e);
          }}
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
          {...domEditProps}
          type="single"
          orientation={vertical ? "vertical" : "horizontal"}
          defaultValue={items[0]}
          disabled={isEdit}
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
          {...domEditProps}
          data-slot="input"
          readOnly={isEdit}
          tabIndex={isEdit ? -1 : 0}
          type={props.inputType || "text"}
          placeholder={props.placeholder || "Email"}
          value={currentValue ?? ""}
          onChange={(e) => !isEdit && emitChange(e.target.value)}
          className={cn("flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs placeholder:text-muted-foreground outline-none", className)}
        />
      );

    case "textarea":
      return (
        <textarea
          {...domEditProps}
          data-slot="input"
          readOnly={isEdit}
          tabIndex={isEdit ? -1 : 0}
          rows={3}
          placeholder={props.placeholder || "Type your message here."}
          value={currentValue ?? ""}
          onChange={(e) => !isEdit && emitChange(e.target.value)}
          className={cn("flex min-h-20 w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground shadow-xs placeholder:text-muted-foreground outline-none", className)}
        />
      );

    case "input-otp": {
      const len = Math.max(4, Math.min(8, Number(props.length ?? 6) || 6));
      return (
        <InputOtpWidget
          domEditProps={domEditProps}
          className={className}
          isEdit={isEdit}
          length={len}
          value={currentValue ?? props.value ?? "123456"}
          onChange={emitChange}
        />
      );
    }

    case "calendar":
      return (
        <CalendarWidget
          domEditProps={domEditProps}
          className={className}
          isEdit={isEdit}
          currentValue={currentValue}
          onSelectDate={emitChange}
        />
      );

    case "date-picker":
      return (
        <DatePickerWidget
          domEditProps={domEditProps}
          className={className}
          isEdit={isEdit}
          placeholder={props.placeholder || "Pick a date"}
          portalContainer={portalContainer}
          currentValue={currentValue}
          onSelectDate={emitChange}
        />
      );

    case "input-group":
      return (
        <div {...domEditProps} className={className}>
          {children}
        </div>
      );

    case "field": {
      const horizontal = props.orientation === "horizontal";
      return (
        <div
          {...domEditProps}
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
          {...domEditProps}
          className={className}
          onSubmit={(e) => {
            e.preventDefault();
            if (!isEdit) onAction?.();
          }}
        >
          {children}
        </form>
      );

    default:
      return undefined;
  }
}
