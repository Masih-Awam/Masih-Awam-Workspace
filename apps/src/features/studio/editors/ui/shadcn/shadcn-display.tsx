import type { ReactNode } from "react";
import { AlertCircle, ChevronDown, ChevronRight, ChevronsUpDown, Loader2, Terminal, X } from "lucide-react";
import { Accordion, AlertDialog, Avatar, Collapsible, ContextMenu, Dialog, DropdownMenu, HoverCard, Menubar, NavigationMenu, Popover, Progress, ScrollArea, Separator, Tabs, Tooltip } from "radix-ui";
import { cn } from "@/lib/utils";
import { CarouselWidget, ChartWidget, CommandWidget, PaginationWidget, ResizableWidget, ToastWidget } from "./shadcn-display-parts";
import { TableWidget } from "./shadcn-parts";
import {
  alertVariants,
  badgeVariants,
  buttonVariants,
  customShadcnClasses,
  parseAccordionItems,
  parseStringList,
  parseTabsItems,
  stripAxisClasses,
  typographyVariants,
  type ShadcnRenderParams,
} from "./shadcn-utils";

export function renderShadcnDisplayWidget(params: ShadcnRenderParams): ReactNode | undefined {
  const { slug, props, className, domEditProps, mode, portalContainer, children, hasChildren, onAction, onChangeAction, onChangeValue, currentValue, listData } = params;
  const isEdit = mode === "edit";

  switch (slug) {
    case "accordion": {
      const items = parseAccordionItems(props.items);
      return (
        <Accordion.Root {...domEditProps} type="single" collapsible defaultValue={items[0]?.value} className={className}>
          {items.map((item) => (
            <Accordion.Item key={item.value} value={item.value} className="border-b border-border last:border-b-0">
              <Accordion.Header className="flex">
                <Accordion.Trigger disabled={isEdit} className="group flex flex-1 items-center justify-between py-3 text-left text-sm font-medium transition-all hover:underline">
                  <span>{item.title}</span>
                  <ChevronDown className="size-4 shrink-0 text-muted-foreground transition-transform group-data-[state=open]:rotate-180" />
                </Accordion.Trigger>
              </Accordion.Header>
              <Accordion.Content className="pb-3 text-sm text-muted-foreground">
                {item.content}
                {hasChildren && item.value === items[0]?.value && <div className="pt-2">{children}</div>}
              </Accordion.Content>
            </Accordion.Item>
          ))}
        </Accordion.Root>
      );
    }

    case "tabs": {
      const items = parseTabsItems(props.items);
      const vertical = props.orientation === "vertical";
      return (
        <Tabs.Root
          {...domEditProps}
          orientation={vertical ? "vertical" : "horizontal"}
          defaultValue={props.value || items[0]?.value}
          onValueChange={(next) => {
            onChangeValue?.(next);
            if (!isEdit) onChangeAction?.();
          }}
          className={cn(stripAxisClasses(className), vertical ? "flex w-full flex-row items-start gap-4" : "flex w-full flex-col gap-2")}
        >
          <Tabs.List
            className={
              vertical
                ? "flex h-auto w-40 shrink-0 flex-col items-stretch rounded-lg bg-muted p-1 text-muted-foreground"
                : "inline-flex h-9 w-fit items-center justify-center rounded-lg bg-muted p-1 text-muted-foreground"
            }
          >
            {items.map((tab) => (
              <Tabs.Trigger
                key={tab.value}
                value={tab.value}
                className={cn(
                  "inline-flex items-center rounded-md px-3 py-1 text-sm font-medium whitespace-nowrap transition-all data-[state=active]:bg-background data-[state=active]:text-foreground data-[state=active]:shadow-sm",
                  vertical ? "justify-start" : "justify-center",
                )}
              >
                {tab.label}
              </Tabs.Trigger>
            ))}
          </Tabs.List>
          {items.map((tab, idx) => (
            <Tabs.Content key={tab.value} value={tab.value} className={cn("rounded-lg border border-border bg-card p-4 text-sm text-card-foreground", vertical && "flex-1")}>
              {tab.content}
              {hasChildren && idx === 0 && <div className="pt-3">{children}</div>}
            </Tabs.Content>
          ))}
        </Tabs.Root>
      );
    }

    case "alert": {
      const variant = (props.variant === "destructive" ? "destructive" : "default") as "default" | "destructive";
      return (
        <div {...domEditProps} role="alert" className={cn(alertVariants({ variant }), customShadcnClasses(slug, className))}>
          {variant === "destructive" ? <AlertCircle className="mt-0.5 size-4" /> : <Terminal className="mt-0.5 size-4" />}
          <div className="grid gap-1">
            <h5 className="leading-none font-medium tracking-tight">{props.title || "Heads up!"}</h5>
            <p className="text-sm text-muted-foreground">{props.description || "You can add components to your app using the Toolbox."}</p>
            {hasChildren && <div className="pt-1">{children}</div>}
          </div>
        </div>
      );
    }

    case "avatar":
      return (
        <Avatar.Root {...domEditProps} className={cn("relative flex size-10 shrink-0 overflow-hidden rounded-full border border-border bg-muted", className)}>
          {props.src && <Avatar.Image src={props.src} alt={props.alt || "Avatar"} className="aspect-square size-full object-cover" />}
          <Avatar.Fallback className="flex size-full items-center justify-center rounded-full bg-muted text-xs font-medium text-muted-foreground">
            {props.fallback || "CN"}
          </Avatar.Fallback>
        </Avatar.Root>
      );

    case "badge": {
      const variant = (props.variant || "default") as "default" | "secondary" | "destructive" | "outline";
      return (
        <span {...domEditProps} data-slot="badge" className={cn(badgeVariants({ variant }), customShadcnClasses(slug, className))}>
          {props.text || "Badge"}
        </span>
      );
    }

    case "typography": {
      const level = (props.level || "h2") as "h1" | "h2" | "h3" | "h4" | "p" | "lead" | "muted" | "blockquote";
      return (
        <p {...domEditProps} className={cn(typographyVariants({ level }), customShadcnClasses(slug, className))}>
          {props.text || "The People of the Kingdom"}
        </p>
      );
    }

    case "label":
      return (
        <label {...domEditProps} className={cn("text-sm leading-none font-medium text-foreground", className)}>
          {props.text || "Label"}
        </label>
      );

    case "kbd":
      return (
        <kbd {...domEditProps} className={cn("inline-flex h-5 items-center rounded border border-border bg-muted px-1.5 font-mono text-[11px] font-medium text-muted-foreground", className)}>
          {props.text || "⌘K"}
        </kbd>
      );

    case "code-block":
      return (
        <pre {...domEditProps} className={cn("block w-full overflow-x-auto rounded-lg border border-border bg-muted p-4 font-mono text-xs text-foreground", className)}>
          <code>{props.text || 'const greeting = "Hello, shadcn!";'}</code>
        </pre>
      );

    case "marker":
      return (
        <span {...domEditProps} className={cn("inline-flex items-center rounded-full bg-secondary px-2 py-0.5 text-xs font-medium text-secondary-foreground", className)}>
          {props.text || "1"}
        </span>
      );

    case "spinner":
      return (
        <span {...domEditProps} className={cn("inline-flex items-center gap-2 text-sm text-muted-foreground", className)}>
          <Loader2 className="size-4 animate-spin" />
          <span>{props.text || "Loading..."}</span>
        </span>
      );

    case "skeleton":
      return (
        <div {...domEditProps} className={cn("flex items-center gap-4", className)}>
          <div className="size-12 shrink-0 animate-pulse rounded-full bg-muted" />
          <div className="grid flex-1 gap-2">
            <div className="h-4 w-3/4 animate-pulse rounded-md bg-muted" />
            <div className="h-4 w-1/2 animate-pulse rounded-md bg-muted" />
          </div>
          {hasChildren && children}
        </div>
      );

    case "progress": {
      const pct = Math.max(0, Math.min(100, Number(props.value ?? 66) || 0));
      return (
        <Progress.Root {...domEditProps} value={pct} className={cn("relative h-2 w-full overflow-hidden rounded-full bg-primary/20", className)}>
          <Progress.Indicator className="h-full bg-primary transition-all" style={{ width: `${pct}%` }} />
        </Progress.Root>
      );
    }

    case "separator": {
      const vertical = props.orientation === "vertical";
      return (
        <Separator.Root
          {...domEditProps}
          orientation={vertical ? "vertical" : "horizontal"}
          className={cn("shrink-0 bg-border", vertical ? "h-6 w-px" : "h-px w-full", className)}
        />
      );
    }

    case "collapsible":
      return (
        <Collapsible.Root {...domEditProps} defaultOpen className={cn("flex w-full flex-col gap-2 rounded-md border border-border bg-card p-3 text-card-foreground", className)}>
          <div className="flex items-center justify-between gap-2">
            <span className="text-sm font-semibold">{props.title || "Starred repositories"}</span>
            <Collapsible.Trigger asChild disabled={isEdit}>
              <button type="button" aria-label="Toggle collapsible" className="inline-flex size-7 cursor-pointer items-center justify-center rounded-md hover:bg-accent">
                <ChevronsUpDown className="size-4" />
              </button>
            </Collapsible.Trigger>
          </div>
          <Collapsible.Content className="grid gap-2">
            {hasChildren ? (
              children
            ) : (
              <>
                <div className="rounded-md border border-border px-3 py-2 font-mono text-xs">@radix-ui/primitives</div>
                <div className="rounded-md border border-border px-3 py-2 font-mono text-xs">@radix-ui/colors</div>
                <div className="rounded-md border border-border px-3 py-2 font-mono text-xs">@stitches/react</div>
              </>
            )}
          </Collapsible.Content>
        </Collapsible.Root>
      );

    case "breadcrumb": {
      const items = parseStringList(props.items, ["Home", "Components", "Breadcrumb"]);
      return (
        <nav {...domEditProps} aria-label="Breadcrumb" className={cn("flex flex-wrap items-center gap-1.5 text-sm text-muted-foreground", className)}>
          {items.map((item, idx) => (
            <span key={`${item}-${idx}`} className="inline-flex items-center gap-1.5">
              {idx > 0 && <ChevronRight className="size-3.5" />}
              <span className={idx === items.length - 1 ? "font-medium text-foreground" : "hover:text-foreground"}>{item}</span>
            </span>
          ))}
          {hasChildren && children}
        </nav>
      );
    }

    case "pagination":
      return (
        <PaginationWidget
          props={props}
          className={className}
          domEditProps={domEditProps}
          isEdit={isEdit}
          currentValue={currentValue}
          onSelectPage={(p) => {
            onChangeValue?.(String(p));
            onChangeAction?.();
          }}
        />
      );

    case "menubar": {
      const items = parseStringList(props.items, ["File", "Edit", "View", "Help"]);
      return (
        <Menubar.Root {...domEditProps} className={cn("inline-flex h-9 items-center gap-1 rounded-md border border-border bg-background p-1 shadow-xs", className)}>
          {items.map((item) => (
            <Menubar.Menu key={item}>
              <Menubar.Trigger
                disabled={isEdit}
                className="flex cursor-default items-center rounded-sm px-3 py-1 text-sm font-medium text-foreground outline-none select-none hover:bg-accent hover:text-accent-foreground data-[state=open]:bg-accent"
              >
                {item}
              </Menubar.Trigger>
              <Menubar.Portal container={portalContainer ?? undefined}>
                <Menubar.Content align="start" sideOffset={6} className="z-50 min-w-40 rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md">
                  <Menubar.Item className="rounded-sm px-2 py-1.5 text-sm outline-none hover:bg-accent">New</Menubar.Item>
                  <Menubar.Item className="rounded-sm px-2 py-1.5 text-sm outline-none hover:bg-accent">Open</Menubar.Item>
                  <Menubar.Separator className="my-1 h-px bg-border" />
                  <Menubar.Item className="rounded-sm px-2 py-1.5 text-sm outline-none hover:bg-accent">Settings</Menubar.Item>
                </Menubar.Content>
              </Menubar.Portal>
            </Menubar.Menu>
          ))}
        </Menubar.Root>
      );
    }

    case "navigation-menu": {
      const items = parseStringList(props.items, ["Getting Started", "Components", "Documentation"]);
      const vertical = props.orientation === "vertical";
      return (
        <NavigationMenu.Root {...domEditProps} data-slot="nav" orientation={vertical ? "vertical" : "horizontal"} className={cn("relative flex items-start", className)}>
          <NavigationMenu.List className={vertical ? "flex w-48 flex-col items-stretch gap-1" : "flex items-center gap-1"}>
            {items.map((item) => (
              <NavigationMenu.Item key={item} className="relative">
                <NavigationMenu.Trigger
                  disabled={isEdit}
                  className={cn(
                    "group inline-flex h-9 items-center gap-1 rounded-md px-3 py-1 text-sm font-medium text-foreground transition-colors hover:bg-accent hover:text-accent-foreground",
                    vertical ? "w-full justify-between" : "justify-center",
                  )}
                >
                  <span>{item}</span>
                  <ChevronDown className="size-3.5 transition-transform group-data-[state=open]:rotate-180" aria-hidden="true" />
                </NavigationMenu.Trigger>
                <NavigationMenu.Content
                  className={cn(
                    "absolute z-50 min-w-52 rounded-md border border-border bg-popover p-3 text-popover-foreground shadow-md",
                    vertical ? "top-0 left-full ml-1.5" : "top-full left-0 mt-1.5",
                  )}
                >
                  <p className="text-xs text-muted-foreground">Explore {item} guides and examples.</p>
                </NavigationMenu.Content>
              </NavigationMenu.Item>
            ))}
          </NavigationMenu.List>
        </NavigationMenu.Root>
      );
    }

    case "command":
      return <CommandWidget props={props} className={className} domEditProps={domEditProps} isEdit={isEdit} onAction={onAction} />;

    case "table":
    case "data-table":
      return <TableWidget slug={slug} props={props} className={className} domEditProps={domEditProps} isEdit={isEdit} listData={listData} />;

    case "chart":
      return <ChartWidget props={props} className={className} domEditProps={domEditProps} listData={listData} />;

    case "carousel":
      return <CarouselWidget props={props} className={className} domEditProps={domEditProps} isEdit={isEdit} children={children} hasChildren={hasChildren} />;

    case "tooltip":
      return (
        <div {...domEditProps} className="inline-block">
          <Tooltip.Provider>
            <Tooltip.Root>
              <Tooltip.Trigger asChild>
                <button type="button" className={cn(buttonVariants({ variant: "outline" }), className)}>
                  {props.triggerLabel || "Hover"}
                </button>
              </Tooltip.Trigger>
              <Tooltip.Portal container={portalContainer ?? undefined}>
                <Tooltip.Content sideOffset={6} className="z-50 rounded-md bg-primary px-3 py-1.5 text-xs text-primary-foreground shadow-md">
                  {props.text || "Add to library"}
                </Tooltip.Content>
              </Tooltip.Portal>
            </Tooltip.Root>
          </Tooltip.Provider>
        </div>
      );

    case "popover":
    case "hover-card":
      return (
        <div {...domEditProps} className="inline-block">
          {slug === "popover" ? (
            <Popover.Root>
              <Popover.Trigger asChild disabled={isEdit}>
                <button type="button" className={buttonVariants({ variant: "outline" })}>
                  {props.triggerLabel || "Open Popover"}
                </button>
              </Popover.Trigger>
              <Popover.Portal container={portalContainer ?? undefined}>
                <Popover.Content align="start" sideOffset={6} className="z-50 w-72 rounded-md border border-border bg-popover p-4 text-popover-foreground shadow-md">
                  <div className="grid gap-1">
                    <h4 className="text-sm font-medium">{props.title || "Dimensions"}</h4>
                    <p className="text-xs text-muted-foreground">{props.description || "Set the dimensions for the layer."}</p>
                  </div>
                </Popover.Content>
              </Popover.Portal>
            </Popover.Root>
          ) : (
            <HoverCard.Root>
              <HoverCard.Trigger asChild>
                <button type="button" className={buttonVariants({ variant: "link" })}>
                  {props.triggerLabel || "@nextjs"}
                </button>
              </HoverCard.Trigger>
              <HoverCard.Portal container={portalContainer ?? undefined}>
                <HoverCard.Content sideOffset={6} className="z-50 w-64 rounded-md border border-border bg-popover p-4 text-popover-foreground shadow-md">
                  <div className="grid gap-1">
                    <h4 className="text-sm font-semibold">{props.title || "Next.js"}</h4>
                    <p className="text-xs text-muted-foreground">{props.description || "The React Framework – created and maintained by @vercel."}</p>
                  </div>
                </HoverCard.Content>
              </HoverCard.Portal>
            </HoverCard.Root>
          )}
        </div>
      );

    case "dropdown-menu": {
      const items = parseStringList(props.items, ["Profile", "Billing", "Settings"]);
      return (
        <div {...domEditProps} className="inline-block">
          <DropdownMenu.Root>
            <DropdownMenu.Trigger asChild disabled={isEdit}>
              <button type="button" className={buttonVariants({ variant: "outline" })}>
                {props.triggerLabel || "Open Menu"}
              </button>
            </DropdownMenu.Trigger>
            <DropdownMenu.Portal container={portalContainer ?? undefined}>
              <DropdownMenu.Content align="start" sideOffset={6} className="z-50 min-w-44 rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md">
                <DropdownMenu.Label className="px-2 py-1.5 text-xs font-semibold">Actions</DropdownMenu.Label>
                <DropdownMenu.Separator className="my-1 h-px bg-border" />
                {items.map((item) => (
                  <DropdownMenu.Item key={item} onSelect={() => onAction?.()} className="cursor-pointer rounded-sm px-2 py-1.5 text-sm outline-none hover:bg-accent">
                    {item}
                  </DropdownMenu.Item>
                ))}
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
        </div>
      );
    }

    case "context-menu": {
      const items = parseStringList(props.items, ["Back", "Reload", "Inspect"]);
      return (
        <ContextMenu.Root>
          <ContextMenu.Trigger asChild disabled={isEdit}>
            <div {...domEditProps} className={cn("flex min-h-24 w-full items-center justify-center rounded-md border border-dashed border-border bg-card p-4 text-sm text-muted-foreground", className)}>
              {props.triggerLabel || "Right click here"}
            </div>
          </ContextMenu.Trigger>
          <ContextMenu.Portal container={portalContainer ?? undefined}>
            <ContextMenu.Content className="z-50 min-w-40 rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md">
              {items.map((item) => (
                <ContextMenu.Item key={item} onSelect={() => onAction?.()} className="cursor-pointer rounded-sm px-2 py-1.5 text-sm outline-none hover:bg-accent">
                  {item}
                </ContextMenu.Item>
              ))}
            </ContextMenu.Content>
          </ContextMenu.Portal>
        </ContextMenu.Root>
      );
    }

    case "dialog":
    case "alert-dialog":
    case "sheet":
    case "drawer": {
      if (isEdit) {
        return (
          <div {...domEditProps} className={cn("grid w-full max-w-lg gap-3 rounded-xl border border-border bg-background p-6 text-foreground shadow-md", className)}>
            {slug === "drawer" && <div className="mx-auto h-1.5 w-12 rounded-full bg-muted" />}
            <div className="grid gap-1">
              <h3 className="text-base font-semibold">{props.title || "Edit profile"}</h3>
              {props.description && <p className="text-sm text-muted-foreground">{props.description}</p>}
            </div>
            {children}
          </div>
        );
      }
      if (slug === "alert-dialog") {
        return (
          <AlertDialog.Root>
            <AlertDialog.Trigger asChild>
              <button type="button" className={buttonVariants({ variant: "outline" })}>
                {props.triggerLabel || "Show Dialog"}
              </button>
            </AlertDialog.Trigger>
            <AlertDialog.Portal container={portalContainer ?? undefined}>
              <AlertDialog.Overlay className="fixed inset-0 z-50 bg-black/50" />
              <AlertDialog.Content className="fixed top-1/2 left-1/2 z-50 w-full max-w-lg -translate-x-1/2 -translate-y-1/2 rounded-lg border border-border bg-background p-6 text-foreground shadow-lg">
                <AlertDialog.Title className="text-base font-semibold">{props.title || "Are you absolutely sure?"}</AlertDialog.Title>
                <AlertDialog.Description className="mt-2 text-sm text-muted-foreground">{props.description}</AlertDialog.Description>
                <div className="mt-4 flex justify-end gap-2">
                  <AlertDialog.Cancel className={buttonVariants({ variant: "outline" })}>Cancel</AlertDialog.Cancel>
                  <AlertDialog.Action className={buttonVariants({ variant: "default" })} onClick={onAction}>
                    Continue
                  </AlertDialog.Action>
                </div>
              </AlertDialog.Content>
            </AlertDialog.Portal>
          </AlertDialog.Root>
        );
      }
      const side = props.side || "right";
      const contentPos =
        slug === "drawer"
          ? "fixed inset-x-0 bottom-0 z-50 rounded-t-xl border-t border-border bg-background p-6 text-foreground shadow-lg"
          : slug === "sheet"
            ? side === "left"
              ? "fixed inset-y-0 left-0 z-50 w-3/4 max-w-sm border-r border-border bg-background p-6 text-foreground shadow-lg"
              : side === "top"
                ? "fixed inset-x-0 top-0 z-50 border-b border-border bg-background p-6 text-foreground shadow-lg"
                : side === "bottom"
                  ? "fixed inset-x-0 bottom-0 z-50 border-t border-border bg-background p-6 text-foreground shadow-lg"
                  : "fixed inset-y-0 right-0 z-50 w-3/4 max-w-sm border-l border-border bg-background p-6 text-foreground shadow-lg"
            : "fixed top-1/2 left-1/2 z-50 w-full max-w-lg -translate-x-1/2 -translate-y-1/2 rounded-lg border border-border bg-background p-6 text-foreground shadow-lg";
      return (
        <Dialog.Root>
          <Dialog.Trigger asChild>
            <button type="button" className={buttonVariants({ variant: "outline" })}>
              {props.triggerLabel || (slug === "sheet" ? "Open Sheet" : slug === "drawer" ? "Open Drawer" : "Open")}
            </button>
          </Dialog.Trigger>
          <Dialog.Portal container={portalContainer ?? undefined}>
            <Dialog.Overlay className="fixed inset-0 z-50 bg-black/50" />
            <Dialog.Content className={contentPos}>
              {slug === "drawer" && <div className="mx-auto mb-3 h-1.5 w-12 rounded-full bg-muted" />}
              <div className="flex items-start justify-between gap-2">
                <Dialog.Title className="text-base font-semibold">{props.title || "Edit profile"}</Dialog.Title>
                <Dialog.Close aria-label="Close" className="rounded p-1 opacity-70 hover:opacity-100">
                  <X className="size-4" />
                </Dialog.Close>
              </div>
              {props.description && <Dialog.Description className="mt-1 text-sm text-muted-foreground">{props.description}</Dialog.Description>}
              <div className="mt-4">{children}</div>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
      );
    }

    case "toast":
    case "sonner":
      return <ToastWidget props={props} className={className} domEditProps={domEditProps} isEdit={isEdit} onAction={onAction} />;

    case "resizable":
      return <ResizableWidget props={props} className={className} domEditProps={domEditProps} isEdit={isEdit} children={children} hasChildren={hasChildren} />;

    case "scroll-area":
      return (
        <ScrollArea.Root {...domEditProps} data-slot="scroll-area" className={cn("relative overflow-hidden", className)}>
          <ScrollArea.Viewport data-slot="scroll-area-viewport" className="size-full rounded-[inherit] [&>div]:!block">
            {children}
          </ScrollArea.Viewport>
          <ScrollArea.Scrollbar
            data-slot="scroll-area-scrollbar"
            orientation="vertical"
            className="flex h-full w-2.5 touch-none border-l border-l-transparent p-px transition-colors select-none"
          >
            <ScrollArea.Thumb data-slot="scroll-area-thumb" className="relative flex-1 rounded-full bg-border transition-colors hover:bg-muted-foreground/50" />
          </ScrollArea.Scrollbar>
          <ScrollArea.Scrollbar
            data-slot="scroll-area-scrollbar"
            orientation="horizontal"
            className="flex h-2.5 touch-none flex-col border-t border-t-transparent p-px transition-colors select-none"
          >
            <ScrollArea.Thumb data-slot="scroll-area-thumb" className="relative flex-1 rounded-full bg-border transition-colors hover:bg-muted-foreground/50" />
          </ScrollArea.Scrollbar>
          <ScrollArea.Corner />
        </ScrollArea.Root>
      );

    case "card":
    case "aspect-ratio":
    case "sidebar":
    case "empty":
    case "item":
    case "direction":
    case "bubble":
    case "message":
    case "message-scroller":
    case "attachment":
    case "trace":
      return (
        <div {...domEditProps} data-slot={slug === "card" ? "card" : slug === "sidebar" ? "sidebar" : undefined} className={className}>
          {children}
        </div>
      );

    default:
      return undefined;
  }
}
