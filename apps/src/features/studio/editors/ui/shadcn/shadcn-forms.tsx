import type { ReactNode } from "react";
import { Check, ChevronDown, Loader2, Minus } from "lucide-react";
import { Checkbox, RadioGroup, Select, Slider, Switch, Toggle, ToggleGroup } from "radix-ui";
import { cn } from "@/lib/utils";
import { CalendarWidget, ComboboxWidget, DatePickerWidget, InputOtpWidget } from "./shadcn-parts";
import { buttonVariants, customShadcnClasses, parseOptions, parseStringList, stripAxisClasses, toggleVariants, type ShadcnRenderParams } from "./shadcn-utils";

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
      const size = (props.size || "default") as "default" | "sm" | "lg" | "icon" | "icon-sm" | "icon-lg";
      const isDisabled = props.disabled === "true";
      const isLoading = props.loading === "true";
      return (
        <button
          {...domEditProps}
          type="button"
          data-slot="button"
          data-variant={variant}
          disabled={isDisabled || isLoading}
          aria-busy={isLoading || undefined}
          className={cn(buttonVariants({ variant, size }), customShadcnClasses(slug, className))}
          onClick={(e) => {
            if (isEdit && typeof domEditProps.onClick === "function") {
              domEditProps.onClick(e);
              return;
            }
            if (isDisabled || isLoading) return;
            e.stopPropagation();
            onAction?.();
          }}
        >
          {isLoading && <Loader2 className="size-4 animate-spin" aria-hidden="true" />}
          {hasChildren ? children : props.label || "Button"}
        </button>
      );
    }

    case "button-group": {
      const vertical = props.orientation === "vertical";
      const isDisabled = props.disabled === "true";
      return (
        <div
          {...domEditProps}
          data-slot="input-group"
          role="group"
          data-orientation={vertical ? "vertical" : "horizontal"}
          data-disabled={isDisabled ? "true" : undefined}
          className={cn(
            stripAxisClasses(className),
            vertical
              ? "inline-flex flex-col divide-y divide-border overflow-hidden rounded-md border border-input shadow-xs"
              : "inline-flex flex-row divide-x divide-border overflow-hidden rounded-md border border-input shadow-xs",
            isDisabled && "pointer-events-none opacity-50",
          )}
        >
          {children}
        </div>
      );
    }

    case "checkbox": {
      const rawChecked = currentValue ?? props.checked;
      const checked: boolean | "indeterminate" | undefined =
        rawChecked === "indeterminate" ? "indeterminate" : currentValue !== undefined ? currentValue === "true" : undefined;
      const isDisabled = props.disabled === "true";
      const isInvalid = props.invalid === "true";
      return (
        <label
          {...domEditProps}
          className={cn(
            "inline-flex items-center gap-2 text-sm font-medium text-foreground select-none",
            isDisabled ? "cursor-not-allowed opacity-50" : "cursor-pointer",
            className,
          )}
        >
          <Checkbox.Root
            data-slot="checkbox"
            checked={checked}
            defaultChecked={props.checked === "indeterminate" ? "indeterminate" : props.checked !== "false"}
            disabled={isEdit || isDisabled}
            aria-invalid={isInvalid || undefined}
            onCheckedChange={(next) => emitChange(next === "indeterminate" ? "indeterminate" : next === true ? "true" : "false")}
            className={cn(
              "peer flex size-4 shrink-0 items-center justify-center rounded-[4px] border border-input bg-background shadow-xs transition-shadow outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=checked]:border-primary data-[state=checked]:bg-primary data-[state=checked]:text-primary-foreground data-[state=indeterminate]:border-primary data-[state=indeterminate]:bg-primary data-[state=indeterminate]:text-primary-foreground",
              isInvalid && "border-destructive focus-visible:ring-destructive/30",
            )}
          >
            <Checkbox.Indicator className="grid place-content-center text-current">
              {rawChecked === "indeterminate" ? <Minus className="size-3.5" /> : <Check className="size-3.5" />}
            </Checkbox.Indicator>
          </Checkbox.Root>
          <span>{props.label || "Accept terms and conditions"}</span>
        </label>
      );
    }

    case "switch": {
      const checked = currentValue !== undefined ? currentValue === "true" : undefined;
      const isDisabled = props.disabled === "true";
      const isInvalid = props.invalid === "true";
      const isSmall = props.size === "sm";
      return (
        <label
          {...domEditProps}
          className={cn(
            "inline-flex items-center gap-2 text-sm font-medium text-foreground select-none",
            isDisabled ? "cursor-not-allowed opacity-50" : "cursor-pointer",
            className,
          )}
        >
          <Switch.Root
            data-slot="switch"
            checked={checked}
            defaultChecked={props.checked !== "false"}
            disabled={isEdit || isDisabled}
            aria-invalid={isInvalid || undefined}
            onCheckedChange={(next) => emitChange(next ? "true" : "false")}
            className={cn(
              "peer inline-flex shrink-0 cursor-pointer items-center rounded-full border-2 border-transparent shadow-xs transition-colors outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=checked]:bg-primary data-[state=unchecked]:bg-input disabled:cursor-not-allowed",
              isSmall ? "h-4 w-7" : "h-5 w-9",
              isInvalid && "ring-2 ring-destructive/50",
            )}
          >
            <Switch.Thumb
              className={cn(
                "pointer-events-none block rounded-full bg-background shadow-sm ring-0 transition-transform data-[state=unchecked]:translate-x-0",
                isSmall ? "size-3 data-[state=checked]:translate-x-3" : "size-4 data-[state=checked]:translate-x-4",
              )}
            />
          </Switch.Root>
          <span>{props.label || "Airplane Mode"}</span>
        </label>
      );
    }

    case "slider": {
      const min = Number(props.min ?? 0) || 0;
      const max = Number(props.max ?? 100) || 100;
      const step = Math.max(0.01, Number(props.step ?? 1) || 1);
      const num = Number(currentValue ?? props.value ?? 50);
      const val = Number.isFinite(num) ? Math.min(max, Math.max(min, num)) : 50;
      const vertical = props.orientation === "vertical";
      const isDisabled = props.disabled === "true";
      return (
        <div {...domEditProps} className={cn(vertical ? "inline-flex flex-col items-center gap-2 py-1" : "grid w-full gap-2 py-1", isDisabled && "opacity-50", className)}>
          {props.label && (
            <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
              <span className="font-medium text-foreground">{props.label}</span>
              <span>{val}</span>
            </div>
          )}
          <Slider.Root
            data-slot="slider"
            orientation={vertical ? "vertical" : "horizontal"}
            min={min}
            max={max}
            step={step}
            value={currentValue !== undefined ? [val] : undefined}
            defaultValue={[val]}
            disabled={isEdit || isDisabled}
            onValueChange={(vals) => emitChange(String(vals[0] ?? val))}
            className={vertical ? "relative flex h-36 w-5 touch-none flex-col items-center select-none" : "relative flex w-full touch-none items-center select-none"}
          >
            <Slider.Track data-slot="slider-track" className={vertical ? "relative h-full w-1.5 grow overflow-hidden rounded-full bg-primary/20" : "relative h-1.5 w-full grow overflow-hidden rounded-full bg-primary/20"}>
              <Slider.Range className={vertical ? "absolute w-full bg-primary" : "absolute h-full bg-primary"} />
            </Slider.Track>
            <Slider.Thumb data-slot="slider-thumb" className="block size-4 rounded-full border border-primary/50 bg-background shadow-sm transition-colors focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none" />
          </Slider.Root>
        </div>
      );
    }

    case "select": {
      const options = parseOptions(props.options).filter((opt) => opt.value !== "");
      const val = currentValue || undefined;
      const isDisabled = props.disabled === "true";
      const isInvalid = props.invalid === "true";
      const isSmall = props.size === "sm";
      return (
        <div {...domEditProps} className="w-full">
          <Select.Root value={val} defaultValue={props.value || undefined} onValueChange={(next) => emitChange(next)} disabled={isEdit || isDisabled}>
            <Select.Trigger
              data-slot="select-trigger"
              aria-invalid={isInvalid || undefined}
              className={cn(
                "flex w-full items-center justify-between gap-2 rounded-md border border-input bg-background px-3 py-2 text-foreground shadow-xs outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50",
                isSmall ? "h-8 text-xs" : "h-9 text-sm",
                isInvalid && "border-destructive focus-visible:ring-destructive/30",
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
                data-slot="popover"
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
      const isDisabled = props.disabled === "true";
      const isInvalid = props.invalid === "true";
      const isSmall = props.size === "sm";
      return (
        <div {...domEditProps} className="relative w-full">
          <select
            data-slot="select-trigger"
            disabled={isEdit || isDisabled}
            aria-invalid={isInvalid || undefined}
            value={currentValue ?? props.value ?? options[0]?.value ?? ""}
            onChange={(e) => emitChange(e.target.value)}
            className={cn(
              "w-full appearance-none rounded-md border border-input bg-background px-3 pr-8 text-foreground shadow-xs outline-none disabled:cursor-not-allowed disabled:opacity-50",
              isSmall ? "h-8 text-xs" : "h-9 text-sm",
              isInvalid && "border-destructive focus-visible:ring-destructive/30",
              className,
            )}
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
      return (
        <ComboboxWidget
          domEditProps={domEditProps}
          className={className}
          isEdit={isEdit}
          disabled={props.disabled === "true"}
          invalid={props.invalid === "true"}
          size={props.size === "sm" ? "sm" : "default"}
          placeholder={props.placeholder || "Select option..."}
          options={options}
          selected={selected?.label}
          portalContainer={portalContainer}
          onSelect={emitChange}
        />
      );
    }

    case "radio-group": {
      const options = parseOptions(props.options, [
        { value: "default", label: "Default" },
        { value: "comfortable", label: "Comfortable" },
        { value: "compact", label: "Compact" },
      ]);
      const defVal = props.value || options[0]?.value || "default";
      const horizontal = props.orientation === "horizontal";
      const isDisabled = props.disabled === "true";
      const isInvalid = props.invalid === "true";
      return (
        <RadioGroup.Root
          {...domEditProps}
          orientation={horizontal ? "horizontal" : "vertical"}
          value={currentValue || undefined}
          defaultValue={defVal}
          disabled={isEdit || isDisabled}
          aria-invalid={isInvalid || undefined}
          onValueChange={(next) => emitChange(next)}
          className={cn(
            stripAxisClasses(className),
            horizontal ? "flex flex-row flex-wrap items-center gap-4" : "grid gap-2",
            isDisabled && "opacity-50",
          )}
        >
          {options.map((opt) => (
            <label key={opt.value} className={cn("flex items-center gap-2 text-sm text-foreground", isDisabled ? "cursor-not-allowed" : "cursor-pointer")}>
              <RadioGroup.Item
                data-slot="radio-item"
                value={opt.value}
                className={cn(
                  "flex size-4 items-center justify-center rounded-full border border-primary text-primary shadow-xs outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50",
                  isInvalid && "border-destructive",
                )}
              >
                <RadioGroup.Indicator className="flex items-center justify-center">
                  <span className={cn("size-2 rounded-full", isInvalid ? "bg-destructive" : "bg-primary")} />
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
      const variant = (props.variant || "outline") as "default" | "outline";
      const size = (props.size || "default") as "default" | "sm" | "lg";
      const isDisabled = props.disabled === "true";
      return (
        <Toggle.Root
          {...domEditProps}
          data-slot="button"
          pressed={pressed}
          disabled={isEdit || isDisabled}
          onPressedChange={(next) => emitChange(next ? "true" : "false")}
          onClick={(e) => {
            if (isEdit && typeof domEditProps.onClick === "function") domEditProps.onClick(e);
          }}
          className={cn(toggleVariants({ variant, size }), customShadcnClasses(slug, className))}
        >
          {hasChildren ? children : props.label || "Bold"}
        </Toggle.Root>
      );
    }

    case "toggle-group": {
      const items = parseStringList(props.items, ["B", "I", "U"]);
      const vertical = props.orientation === "vertical";
      const groupType = props.type === "multiple" ? "multiple" : "single";
      const variant = (props.variant || "default") as "default" | "outline";
      const size = (props.size || "sm") as "default" | "sm" | "lg";
      const isDisabled = props.disabled === "true";
      const itemClass = toggleVariants({ variant, size });
      const groupClass = cn(
        stripAxisClasses(className),
        vertical
          ? "inline-flex flex-col items-stretch gap-1 rounded-md border border-border bg-background p-1"
          : "inline-flex items-center gap-1 rounded-md border border-border bg-background p-1",
        isDisabled && "opacity-50",
      );
      if (groupType === "multiple") {
        return (
          <ToggleGroup.Root
            {...domEditProps}
            type="multiple"
            orientation={vertical ? "vertical" : "horizontal"}
            defaultValue={items[0] ? [items[0]] : []}
            disabled={isEdit || isDisabled}
            className={groupClass}
          >
            {items.map((item) => (
              <ToggleGroup.Item key={item} data-slot="button" value={item} className={itemClass}>
                {item}
              </ToggleGroup.Item>
            ))}
          </ToggleGroup.Root>
        );
      }
      return (
        <ToggleGroup.Root
          {...domEditProps}
          type="single"
          orientation={vertical ? "vertical" : "horizontal"}
          defaultValue={items[0]}
          disabled={isEdit || isDisabled}
          className={groupClass}
        >
          {items.map((item) => (
            <ToggleGroup.Item key={item} data-slot="button" value={item} className={itemClass}>
              {item}
            </ToggleGroup.Item>
          ))}
        </ToggleGroup.Root>
      );
    }

    case "input": {
      const isDisabled = props.disabled === "true";
      const isReadOnly = isEdit || props.readOnly === "true";
      const isInvalid = props.invalid === "true";
      const fieldLabel = props.label?.trim();
      const inputEl = (
        <input
          {...(fieldLabel ? {} : domEditProps)}
          data-slot="input"
          disabled={isDisabled}
          readOnly={isReadOnly}
          aria-invalid={isInvalid || undefined}
          tabIndex={isEdit ? -1 : 0}
          type={props.inputType || "text"}
          placeholder={props.placeholder || "Email"}
          value={currentValue ?? ""}
          onChange={(e) => !isEdit && !isReadOnly && emitChange(e.target.value)}
          className={cn(
            "flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs transition-colors placeholder:text-muted-foreground outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 read-only:bg-muted/40",
            isInvalid && "border-destructive focus-visible:border-destructive focus-visible:ring-destructive/30",
            className,
          )}
        />
      );
      if (!fieldLabel) return inputEl;
      return (
        <div {...domEditProps} className="grid w-full gap-1.5">
          <label className="text-sm leading-none font-medium text-foreground">{fieldLabel}</label>
          {inputEl}
        </div>
      );
    }

    case "textarea": {
      const isDisabled = props.disabled === "true";
      const isReadOnly = isEdit || props.readOnly === "true";
      const isInvalid = props.invalid === "true";
      const rows = Math.max(2, Math.min(12, Number(props.rows ?? 3) || 3));
      const fieldLabel = props.label?.trim();
      const textareaEl = (
        <textarea
          {...(fieldLabel ? {} : domEditProps)}
          data-slot="input"
          disabled={isDisabled}
          readOnly={isReadOnly}
          aria-invalid={isInvalid || undefined}
          tabIndex={isEdit ? -1 : 0}
          rows={rows}
          placeholder={props.placeholder || "Type your message here."}
          value={currentValue ?? ""}
          onChange={(e) => !isEdit && !isReadOnly && emitChange(e.target.value)}
          className={cn(
            "flex min-h-20 w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground shadow-xs transition-colors placeholder:text-muted-foreground outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 read-only:bg-muted/40",
            isInvalid && "border-destructive focus-visible:border-destructive focus-visible:ring-destructive/30",
            className,
          )}
        />
      );
      if (!fieldLabel) return textareaEl;
      return (
        <div {...domEditProps} className="grid w-full gap-1.5">
          <label className="text-sm leading-none font-medium text-foreground">{fieldLabel}</label>
          {textareaEl}
        </div>
      );
    }

    case "input-otp": {
      const len = Math.max(4, Math.min(8, Number(props.length ?? 6) || 6));
      return (
        <InputOtpWidget
          domEditProps={domEditProps}
          className={className}
          isEdit={isEdit}
          disabled={props.disabled === "true"}
          invalid={props.invalid === "true"}
          length={len}
          value={currentValue ?? props.value ?? "123456"}
          onChange={emitChange}
        />
      );
    }

    case "calendar": {
      const calMode = (props.mode || "single") as "single" | "range" | "multiple";
      return (
        <CalendarWidget
          domEditProps={domEditProps}
          className={className}
          isEdit={isEdit}
          mode={calMode}
          disabled={props.disabled === "true"}
          currentValue={currentValue}
          onSelectDate={emitChange}
        />
      );
    }

    case "date-picker":
      return (
        <DatePickerWidget
          domEditProps={domEditProps}
          className={className}
          isEdit={isEdit}
          disabled={props.disabled === "true"}
          invalid={props.invalid === "true"}
          placeholder={props.placeholder || "Pick a date"}
          portalContainer={portalContainer}
          currentValue={currentValue}
          onSelectDate={emitChange}
        />
      );

    case "input-group": {
      const isSmall = props.size === "sm";
      const isDisabled = props.disabled === "true";
      const isInvalid = props.invalid === "true";
      return (
        <div
          {...domEditProps}
          data-slot="input-group"
          data-size={isSmall ? "sm" : "default"}
          data-disabled={isDisabled ? "true" : undefined}
          data-invalid={isInvalid ? "true" : undefined}
          className={cn(
            "flex w-full items-center gap-2",
            isSmall && "[&>input]:h-8 [&>input]:text-xs",
            isDisabled && "pointer-events-none opacity-50",
            isInvalid && "rounded-md ring-1 ring-destructive",
            className,
          )}
        >
          {children}
        </div>
      );
    }

    case "field": {
      const horizontal = props.orientation === "horizontal";
      const isInvalid = props.invalid === "true";
      const isDisabled = props.disabled === "true";
      return (
        <div
          {...domEditProps}
          data-orientation={horizontal ? "horizontal" : "vertical"}
          data-invalid={isInvalid ? "true" : undefined}
          data-disabled={isDisabled ? "true" : undefined}
          className={cn(
            horizontal ? cn(stripAxisClasses(className), "flex flex-row flex-wrap items-center gap-3 [&>input]:flex-1") : className,
            isDisabled && "opacity-60",
          )}
        >
          {children}
          {!isInvalid && props.helperText && <p className="text-xs text-muted-foreground">{props.helperText}</p>}
          {isInvalid && <p className="text-xs text-destructive">{props.errorText || "This field has an error."}</p>}
        </div>
      );
    }

    case "form":
    case "questionnaire": {
      const isDisabled = props.disabled === "true";
      return (
        <form
          {...domEditProps}
          data-slot="card"
          data-disabled={isDisabled ? "true" : undefined}
          className={cn(className, isDisabled && "opacity-60")}
          onSubmit={(e) => {
            e.preventDefault();
            if (!isEdit && !isDisabled) onAction?.();
          }}
        >
          {isDisabled ? <fieldset disabled className="contents">{children}</fieldset> : children}
        </form>
      );
    }

    default:
      return undefined;
  }
}
