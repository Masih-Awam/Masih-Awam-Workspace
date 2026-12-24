import { type DragEvent, type MouseEvent, type ReactNode } from "react";
import { Plus } from "lucide-react";
import { assetPreviewUrl } from "@/adapters/assets-api";
import { Button } from "@/components/ui/button";
import type { BlockElement, UiElement, Viewport, Widget } from "@/domain/model";
import type { Scope } from "@/domain/expression";
import { evaluate, resolveWidgetExpressionProps } from "@/domain/expression";
import { WIDGET_DEFS, classesOf, componentOf, instanceHandler, instanceInput, propsOf } from "@/domain/widgets";
import { isShown, listRows, previewScope, resolveClickActionInputs, showValue, withItem } from "@/domain/preview";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { renderShadcnWidget } from "./shadcn/shadcn-renderer";
import { buttonVariants } from "./shadcn/shadcn-utils";
import { StudioHeroView } from "./shadcn/hero-block";
import { StudioBrandView, StudioPasswordGroupView, StudioUserMenuView } from "./shadcn/shell-blocks";
import { StudioPageHeaderView } from "./shadcn/page-header-variant";
import { StudioTopBarView } from "./shadcn/topbar-variant";
import { renderStudioPatternVariant } from "./shadcn/studio-pattern-dispatch";
import { StudioDialogNode } from "./shadcn/dialog-node";
import { dispatchDialogToggle } from "./shadcn/dialog-events";
import { AuthCoverPanel } from "./shadcn/auth-variant";
import { MobileBottomBar } from "./shadcn/mobile-bottom-bar";
import { SIDEBAR_VARIANT_CSS, activateSidebarNavButton, collectSidebarNavWidgets, sidebarDataAttrs, toggleSidebarFromButton } from "./shadcn/sidebar-variant";
import { attachDomPreviewAttrs, calculateDropPosition, motionVarsStyle, navigateHref, safeImage, toggleDocumentTheme, withDomPreviewProps } from "./motion-vars";
import { VideoPreviewNode } from "./VideoPreviewNode";
import { ImagePreviewNode, InlineTextEditor, LucideIconView, SvgPreviewNode, Value } from "./widget-media-nodes";
import { WIDGET_MOVE_TYPE, isWidgetDrag } from "./use-widget-actions";

/** A block inside a block inside a block, no deeper: a block that holds itself is a mistake flagged elsewhere, not a loop here. */
const MAX_DEPTH = 6;

function cleanProp(val: string | undefined): string {
  return (val ?? "").trim().replace(/^["']|["']$/g, "");
}

function resolveCoverUrl(project: Project, assetId?: string, srcText?: string): string | undefined {
  const asset = assetId ? project.elements.find((e) => e.kind === "asset" && e.id === assetId) : undefined;
  const u = asset?.kind === "asset" ? assetPreviewUrl(project.id, asset) : (srcText ?? "");
  return safeImage(u) ? u : undefined;
}

export interface RectBox {
  top: number;
  left: number;
  width: number;
  height: number;
}

export type DropPosition = "before" | "after" | "inside";

export interface DropIndicator {
  widgetId: string;
  position: DropPosition;
}

export interface Context {
  project: Project;
  projects: readonly Project[];
  owner: UiElement;
  selectedId: string | null;
  hoveredId: string | null;
  viewport: Viewport;
  mode: "edit" | "preview";
  editingTextId: string | null;
  canEditContent: boolean;
  portalContainer: HTMLElement | null;
  select: (id: string) => void;
  setHovered: (id: string | null) => void;
  selectParent: (id: string) => void;
  duplicate: (id: string) => void;
  remove: (id: string) => void;
  nudge: (id: string, by: -1 | 1) => void;
  selectRoot: () => void;
  startEditingText: (id: string) => void;
  changeText: (id: string, text: string) => void;
  finishEditingText: () => void;
  insertAt: (parentId: string | null, index: number) => void;
  /** A widget dragged from the Toolbox and dropped here, and the widget it is being dropped on. */
  place: (data: DataTransfer, parentId: string | null, index: number) => void;
  dropTarget: DropIndicator | null;
  setDropTarget: (target: DropIndicator | null) => void;
  run: (actionId: string | undefined, blockHandlers?: Record<string, string>, inputs?: Record<string, unknown>) => void;
  open: (elementId: string | undefined, inputs?: Record<string, unknown>) => void;
  changeInput: (variableExpr: string | undefined, value: string, inputType?: string) => void;
  notify?: (message: string) => void;
  toggleTheme?: () => void;
  blockHandlers?: Record<string, string>;
}

/**
 * Interactive edit-mode props applied directly to a widget's own root DOM element (zero wrapper divs),
 * so CSS Grid/Flexbox parents keep 100% identical geometry between Edit and Preview modes.
 */
function editAttrs(widget: Widget, parentId: string | null, index: number, ctx: Context, shown: boolean) {
  if (ctx.mode !== "edit" || !ctx.canEditContent) return {};
  const isSelected = ctx.selectedId === widget.id;
  const isHovered = ctx.hoveredId === widget.id && !isSelected;
  const isDrop = ctx.dropTarget?.widgetId === widget.id;
  const isContainer = WIDGET_DEFS[widget.type].container;
  return {
    "data-widget": widget.type,
    "data-widget-id": widget.id,
    "data-ma-edit": "1",
    ...(isSelected ? { "data-ma-selected": "1" } : {}),
    ...(isHovered ? { "data-ma-hovered": "1" } : {}),
    ...(isDrop ? { "data-ma-drop": "1" } : {}),
    ...(!shown ? { "data-ma-hidden": "1" } : {}),
    draggable: ctx.editingTextId !== widget.id,
    title: shown ? undefined : "Hidden when the page runs: its Visible expression is false.",
    onDragStart: (event: DragEvent) => {
      event.stopPropagation();
      event.dataTransfer.setData(WIDGET_MOVE_TYPE, widget.id);
      event.dataTransfer.effectAllowed = "move";
    },
    onDragOver: (event: DragEvent) => {
      if (!isWidgetDrag(event.dataTransfer)) return;
      event.preventDefault();
      event.stopPropagation();
      const position = calculateDropPosition(event, isContainer);
      if (ctx.dropTarget?.widgetId !== widget.id || ctx.dropTarget?.position !== position) {
        ctx.setDropTarget({ widgetId: widget.id, position });
      }
    },
    onDrop: (event: DragEvent) => {
      if (!isWidgetDrag(event.dataTransfer)) return;
      event.preventDefault();
      event.stopPropagation();
      const position = calculateDropPosition(event, isContainer);
      ctx.setDropTarget(null);
      if (position === "inside" && isContainer) ctx.place(event.dataTransfer, widget.id, widget.children?.length ?? 0);
      else if (position === "before") ctx.place(event.dataTransfer, parentId, index);
      else ctx.place(event.dataTransfer, parentId, index + 1);
    },
    onMouseEnter: (event: MouseEvent) => {
      event.stopPropagation();
      ctx.setHovered(widget.id);
    },
    onMouseLeave: (event: MouseEvent) => {
      event.stopPropagation();
      if (ctx.hoveredId === widget.id) ctx.setHovered(null);
    },
    onClick: (event: MouseEvent) => {
      event.stopPropagation();
      if (ctx.editingTextId && ctx.editingTextId !== widget.id) ctx.finishEditingText();
      ctx.select(widget.id);
    },
  };
}

export function WidgetList({
  widgets,
  parentId,
  scope,
  ctx,
  depth,
  gap = "16px",
  bare = false,
}: {
  widgets: Widget[];
  parentId: string | null;
  scope: Scope;
  ctx: Context;
  depth: number;
  gap?: string;
  bare?: boolean;
}) {
  if (bare) {
    return (
      <>
        {widgets.map((widget, index) => (
          <Node key={widget.id} widget={widget} parentId={parentId} index={index} scope={scope} ctx={ctx} depth={depth} />
        ))}
      </>
    );
  }
  if (widgets.length === 0) {
    return ctx.mode === "edit" && ctx.canEditContent ? (
      <div className="flex min-h-24 items-center justify-center rounded-lg border border-dashed border-zinc-300 p-4">
        <Button type="button" variant="outline" size="sm" aria-label="Add first block" onClick={() => ctx.insertAt(parentId, 0)}>
          <Plus className="size-3.5" /> Add block
        </Button>
      </div>
    ) : (
      <Empty>No blocks yet</Empty>
    );
  }
  return (
    <div className="grid" style={{ gap }}>
      {widgets.map((widget, index) => (
        <Node key={widget.id} widget={widget} parentId={parentId} index={index} scope={scope} ctx={ctx} depth={depth} />
      ))}
    </div>
  );
}

export function Node({
  widget,
  parentId,
  index,
  scope,
  ctx,
  depth,
}: {
  widget: Widget;
  parentId: string | null;
  index: number;
  scope: Scope;
  ctx: Context;
  depth: number;
}) {
  // A folder is only for the List View: it draws what it holds, with nothing of its own around it.
  if (widget.type === "folder") {
    if ((widget.children?.length ?? 0) === 0 && ctx.mode === "preview") return null;
    return <WidgetList widgets={widget.children ?? []} parentId={widget.id} scope={scope} ctx={ctx} depth={depth} bare />;
  }
  const shown = isShown(widget.props.visible, scope);
  if (!shown && ctx.mode === "preview") return null;

  const p = propsOf(widget, ctx.project.elements);
  const r = resolveWidgetExpressionProps(p, widget.type, scope);
  const cls = classesOf(widget, ctx.project, tailwindTheme);
  const domEditProps = withDomPreviewProps(editAttrs(widget, parentId, index, ctx, shown), p.domId || undefined, p.onClick, ctx.mode === "preview", widget.id);
  const fullCls = cls;
  const children = (inner: Scope = scope) => (
    <WidgetList widgets={widget.children ?? []} parentId={widget.id} scope={inner} ctx={ctx} depth={depth} bare />
  );

  const shadcnSlug = componentOf(widget, ctx.project.elements)?.shadcn ?? p.shadcn;
  if (shadcnSlug && !(widget.type === "text" && ctx.mode === "edit" && ctx.canEditContent && ctx.editingTextId === widget.id)) {
    const listData =
      p.source?.trim() && (shadcnSlug === "table" || shadcnSlug === "data-table" || shadcnSlug === "chart" || shadcnSlug === "carousel")
        ? listRows(ctx.project, ctx.owner, p.source, scope, ctx.projects).rows
        : undefined;
    const rendered = renderShadcnWidget({
      slug: shadcnSlug,
      props: r,
      className: fullCls,
      domEditProps,
      mode: ctx.mode,
      portalContainer: ctx.portalContainer,
      children: children(),
      hasChildren: (widget.children?.length ?? 0) > 0,
      currentValue: p.variable ? showValue(p.variable, scope).text : undefined,
      listData,
      onChangeValue: (val) => {
        if (ctx.mode === "preview" && p.variable) ctx.changeInput(p.variable, val, p.inputType);
      },
      onChangeAction: () => {
        if (ctx.mode === "preview" && p.onChange) ctx.run(p.onChange, ctx.blockHandlers);
      },
      onAction: () => {
        if (ctx.mode !== "preview") return;
        const actionId = p.onClick ?? p.onSubmit ?? p.onClose;
        const label = r.label || widget.name || "Button";
        if (actionId) ctx.run(actionId, ctx.blockHandlers, resolveClickActionInputs(ctx.project.elements, p, actionId, scope));
        else if (p.screenId) ctx.open(p.screenId, {});
        else if (p.href) {
          if (!navigateHref(ctx.portalContainer?.ownerDocument ?? document, p.href)) {
            ctx.notify?.(`"${label}" works — placeholder link (${p.href}), no target screen yet.`);
          }
        } else if (p.sidebarToggle !== "true" && p.themeToggle !== "true" && p.navItem !== "true") {
          ctx.notify?.(`"${label}" works — no action or screen linked yet.`);
        }
      },
    });
    if (rendered !== undefined) return attachDomPreviewAttrs(rendered, p.domId || undefined, p.onClick, ctx.mode === "preview", widget.id);
  }

  switch (widget.type) {
    case "container": {
      if (p.shellRole === "brand") {
        return <StudioBrandView props={r} domId={p.domId || undefined} className={fullCls} domEditProps={domEditProps} project={ctx.project} scope={scope} extraChildren={(widget.children?.length ?? 0) > 0 ? children() : null} />;
      }
      if (p.shellRole === "user-menu") {
        return (
          <StudioUserMenuView
            props={r} domId={p.domId || undefined} className={fullCls} domEditProps={domEditProps} project={ctx.project} scope={scope} isEdit={ctx.mode === "edit"} portalContainer={ctx.portalContainer}
            onLogout={() => { if (p.onClick) ctx.run(p.onClick, ctx.blockHandlers); else if (p.screenId) ctx.open(p.screenId, {}); else ctx.notify?.("Signed out."); }}
            onNavigate={(screenId, label) => { if (screenId) ctx.open(screenId, {}); else ctx.notify?.(`"${label}" clicked — pick a target screen in Settings.`); }}
          />
        );
      }
      if (p.shellRole === "password-group") {
        const hasPwdVar = Boolean(p.variable?.trim());
        const hasConfirmVar = Boolean(p.confirmVariable?.trim());
        return (
          <StudioPasswordGroupView
            props={r} domId={p.domId || undefined} className={fullCls} domEditProps={domEditProps} isEdit={ctx.mode !== "preview"}
            passwordValue={hasPwdVar ? showValue(p.variable ?? "", scope).text : undefined}
            confirmValue={hasConfirmVar ? showValue(p.confirmVariable ?? "", scope).text : undefined}
            onPasswordChange={(val) => { if (ctx.mode === "preview" && hasPwdVar) ctx.changeInput(p.variable, val, "password"); }}
            onConfirmChange={(val) => { if (ctx.mode === "preview" && hasConfirmVar) ctx.changeInput(p.confirmVariable, val, "password"); }}
          />
        );
      }
      if (p.shellRole === "hero") {
        return (
          <StudioHeroView
            props={r} domId={p.domId || undefined} className={fullCls} domEditProps={domEditProps} project={ctx.project} scope={scope} isEdit={ctx.mode !== "preview"}
            onPrimary={() => { if (p.onClick) ctx.run(p.onClick, ctx.blockHandlers); else if (p.screenId) ctx.open(p.screenId, {}); }}
            onSecondary={() => { if (p.secondaryScreenId) ctx.open(p.secondaryScreenId, {}); }}
          />
        );
      }
      if (p.shellRole === "topbar") {
        return (
          <StudioTopBarView
            domId={p.domId || undefined} className={fullCls} domEditProps={domEditProps} topbarStyle={p.topbarStyle}
            searchPlaceholder={r.searchPlaceholder} envBadge={r.envBadge} isEdit={ctx.mode !== "preview"}
            onSearchClick={() => ctx.notify?.("Quick search opened (⌘K).")}
          >
            {children()}
          </StudioTopBarView>
        );
      }
      if (p.shellRole === "page-header") {
        return (
          <StudioPageHeaderView
            domId={p.domId || undefined} className={fullCls} domEditProps={domEditProps} headerStyle={p.headerStyle}
            breadcrumb={r.breadcrumb} statusBadge={r.statusBadge} tabs={r.tabs}
            imageUrl={resolveCoverUrl(ctx.project, p.asset, r.src)} alt={r.alt} isEdit={ctx.mode !== "preview"}
            onTabSelect={(tab) => ctx.notify?.(`Switched to "${tab}" view.`)}
          >
            {children()}
          </StudioPageHeaderView>
        );
      }
      const patternNode = renderStudioPatternVariant({ props: p, resolved: r, domId: p.domId || undefined, className: fullCls, domEditProps, isEdit: ctx.mode !== "preview", portalContainer: ctx.portalContainer, customImageUrl: (p.shellRole === "logo-item" || p.patternId === "feature-grid") ? resolveCoverUrl(ctx.project, p.asset, r.src) : undefined, notify: ctx.notify, renderChildren: children });
      if (patternNode !== undefined) return patternNode;
      const isInteractive = p.interactive === "true" || Boolean(p.onClick || p.screenId || p.href);
      const triggerContainer = (doc: Document) => {
        const label = r.label || widget.name || "Card";
        if (p.onClick) ctx.run(p.onClick, ctx.blockHandlers, resolveClickActionInputs(ctx.project.elements, p, p.onClick, scope));
        else if (p.screenId) ctx.open(p.screenId, {});
        else if (p.href) {
          if (!navigateHref(doc, p.href)) {
            ctx.notify?.(`"${label}" works — placeholder link (${p.href}), no target screen yet.`);
          }
        } else {
          ctx.notify?.(`"${label}" works — no action or screen linked yet.`);
        }
      };
      const isSidebar = p.shellRole === "sidebar";
      return (
        <div
          {...domEditProps}
          id={p.domId || undefined}
          data-app-shell={p.shellRole === "shell" ? "1" : undefined}
          data-auth-screen={p.shellRole === "auth-screen" ? "1" : undefined}
          data-auth-style={p.shellRole === "auth-screen" ? (p.authStyle || "centered-card") : undefined}
          {...(isSidebar ? sidebarDataAttrs(p) : {})}
          data-motion={p.motion || undefined}
          data-interactive={isInteractive ? "true" : undefined}
          data-href={p.href || undefined}
          role={isInteractive ? "button" : undefined}
          tabIndex={isInteractive ? 0 : undefined}
          style={motionVarsStyle(p)}
          className={isInteractive ? cn(fullCls, "cursor-pointer") : fullCls}
          onClick={(event) => {
            if (ctx.mode === "edit" && ctx.canEditContent) {
              if ("onClick" in domEditProps && typeof domEditProps.onClick === "function") domEditProps.onClick(event);
              return;
            }
            if (!isInteractive) return;
            event.stopPropagation();
            triggerContainer(event.currentTarget.ownerDocument);
          }}
          onKeyDown={isInteractive ? (event) => {
            if (ctx.mode !== "preview") return;
            if (event.key === "Enter" || event.key === " ") {
              event.preventDefault();
              event.stopPropagation();
              triggerContainer(event.currentTarget.ownerDocument);
            }
          } : undefined}
        >
          {isSidebar && <style data-ma-sidebar-css="1">{SIDEBAR_VARIANT_CSS}</style>}
          {p.shellRole === "auth-screen" && <AuthCoverPanel authStyle={p.authStyle} coverTitle={r.coverTitle} coverSubtitle={r.coverSubtitle} imageUrl={resolveCoverUrl(ctx.project, p.asset, r.src)} alt={r.alt} />}
          {children()}
          {p.shellRole === "shell" && (
            <MobileBottomBar
              items={collectSidebarNavWidgets(widget, (nw, lbl) => nw.props.onClick ? ctx.run(nw.props.onClick, ctx.blockHandlers) : nw.props.screenId ? ctx.open(nw.props.screenId, {}) : nw.props.href ? navigateHref(document, nw.props.href) : ctx.notify?.(`Navigated to ${lbl}`))}
              renderIcon={(name, cls) => <LucideIconView name={name || "circle"} className={cls} />}
              isEditMode={ctx.mode === "edit"}
            />
          )}
        </div>
      );
    }
    case "form":
      return (
        <form
          {...domEditProps}
          className={fullCls}
          onSubmit={(event) => {
            event.preventDefault();
            if (ctx.mode === "preview") ctx.run(p.onSubmit, ctx.blockHandlers);
          }}
        >
          {children()}
        </form>
      );
    case "text":
      if (ctx.mode === "edit" && ctx.canEditContent && ctx.editingTextId === widget.id) {
        return <InlineTextEditor widget={widget} project={ctx.project} owner={ctx.owner} projects={ctx.projects} changeText={ctx.changeText} finishEditingText={ctx.finishEditingText} />;
      }
      return (
        <p
          {...domEditProps}
          data-page-title={p.shellRole === "page-title" ? "1" : undefined}
          className={fullCls}
          onDoubleClick={(event) => {
            if (ctx.mode === "edit" && ctx.canEditContent) {
              event.stopPropagation();
              ctx.startEditingText(widget.id);
            }
          }}
        >
          {r.text}
        </p>
      );
    case "expression":
      return p.value ? (
        <span {...domEditProps} className={fullCls}>
          <Value expression={p.value} scope={scope} />
        </span>
      ) : (
        <div {...domEditProps} className="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground">
          Expression
        </div>
      );
    case "image": {
      const asset = p.asset ? ctx.project.elements.find((entry) => entry.kind === "asset" && entry.id === p.asset) : undefined;
      const assetUrl = asset?.kind === "asset" ? assetPreviewUrl(ctx.project.id, asset) : "";
      const src = showValue(p.src ?? "", scope);
      return <ImagePreviewNode domEditProps={domEditProps} domId={p.domId || undefined} motion={p.motion} style={motionVarsStyle(p)} assetUrl={assetUrl} srcText={src.text} srcFailed={src.failed} safeSrc={assetUrl ? safeImage(assetUrl) : safeImage(src.text)} alt={r.alt ?? ""} className={fullCls} />;
    }
    case "video": {
      const asset = p.asset ? ctx.project.elements.find((entry) => entry.kind === "asset" && entry.id === p.asset) : undefined;
      const assetUrl = asset?.kind === "asset" ? assetPreviewUrl(ctx.project.id, asset) : "";
      const src = showValue(p.src ?? "", scope);
      const poster = showValue(p.poster ?? "", scope);
      return (
        <VideoPreviewNode
          domEditProps={domEditProps}
          domId={p.domId || undefined}
          motion={p.motion}
          style={motionVarsStyle(p)}
          src={assetUrl || src.text}
          poster={poster.text}
          autoPlay={p.autoPlay === "true"}
          muted={p.muted !== "false"}
          loop={p.loop !== "false"}
          controls={p.controls === "true"}
          ariaLabel={r.ariaLabel}
          isPreview={ctx.mode === "preview"}
          className={fullCls}
        />
      );
    }
    case "svg":
      return <SvgPreviewNode domEditProps={domEditProps} domId={p.domId} motion={p.motion} style={motionVarsStyle(p)} markup={p.markup} ariaLabel={r.ariaLabel} className={fullCls} />;
    case "icon":
      return <LucideIconView {...domEditProps} name={r.name} className={cls || "size-4 shrink-0"} />;
    case "dialog":
      return (
        <StudioDialogNode
          mode={ctx.mode}
          domId={p.domId}
          title={r.title}
          openExpr={p.open}
          onCloseAction={p.onClose}
          scope={scope}
          className={cls}
          fullCls={fullCls}
          domEditProps={domEditProps}
          onRunAction={(actionId) => ctx.run(actionId, ctx.blockHandlers)}
        >
          {children()}
        </StudioDialogNode>
      );
    case "button": {
      const inferredVariant =
        !r.variant && /\bbg-(background|card|white|transparent|muted|secondary)\b/.test(fullCls)
          ? /\bborder\b/.test(fullCls)
            ? "outline"
            : "ghost"
          : "primary";
      const btnVariant = (r.variant || inferredVariant) as "default" | "primary" | "destructive" | "outline" | "secondary" | "ghost" | "link";
      const btnSize = (r.size || "default") as "default" | "sm" | "lg" | "icon" | "icon-sm" | "icon-lg";
      return (
        <button
          {...domEditProps}
          type="button"
          data-slot="button"
          data-variant={btnVariant}
          data-href={p.href || undefined}
          className={cn(buttonVariants({ variant: btnVariant, size: btnSize }), p.navItem === "true" && "justify-start", fullCls)}
          aria-label={r.ariaLabel || undefined}
          data-nav-item={p.navItem === "true" ? "1" : undefined}
          data-sidebar-toggle={p.sidebarToggle === "true" ? "1" : undefined}
          data-active={p.navItem === "true" && (p.variant === "secondary" || fullCls.split(/\s+/).includes("bg-accent")) ? "1" : undefined}
          aria-pressed={p.pressed?.trim() ? isShown(p.pressed, scope) : undefined}
          disabled={ctx.mode === "preview" && !isShown(p.enabled, scope)}
          onClick={(event) => {
            if (ctx.mode === "edit" && ctx.canEditContent) {
              if ("onClick" in domEditProps && typeof domEditProps.onClick === "function") domEditProps.onClick(event);
              return;
            }
            event.stopPropagation();
            if (p.sidebarToggle === "true") toggleSidebarFromButton(event.currentTarget);
            if (p.themeToggle === "true") ctx.toggleTheme?.();
            if (p.navItem === "true") activateSidebarNavButton(event.currentTarget, r.label);
            const openId = cleanProp(r.openDialogId);
            const closeId = cleanProp(r.closeDialogId);
            const feedbackMsg = cleanProp(r.feedbackMessage);
            if (openId) {
              dispatchDialogToggle(event.currentTarget.ownerDocument, openId, true);
              if (!p.onClick) return;
            }
            if (closeId) {
              dispatchDialogToggle(event.currentTarget.ownerDocument, closeId, false);
              if (!p.onClick && !p.screenId) {
                if (feedbackMsg) ctx.notify?.(feedbackMsg);
                return;
              }
            }
            if (p.onClick) ctx.run(p.onClick, ctx.blockHandlers, resolveClickActionInputs(ctx.project.elements, p, p.onClick, scope));
            else if (p.screenId) ctx.open(p.screenId, {});
            else if (p.href) {
              if (!navigateHref(event.currentTarget.ownerDocument, p.href)) {
                ctx.notify?.(`"${r.label || widget.name || "Button"}" works — placeholder link (${p.href}), no target screen yet.`);
              }
            } else if (feedbackMsg) {
              ctx.notify?.(feedbackMsg);
            } else if (p.sidebarToggle !== "true" && p.themeToggle !== "true" && p.navItem !== "true") {
              ctx.notify?.(`"${r.label || widget.name || "Button"}" works — no action or screen linked yet.`);
            }
          }}
        >
          {(widget.children?.length ?? 0) > 0 ? (
            children()
          ) : r.icon?.trim() ? (
            <>
              <LucideIconView name={r.icon} className="size-4 shrink-0" />
              {r.label ? <span>{r.label}</span> : null}
            </>
          ) : (
            r.label
          )}
        </button>
      );
    }
    case "link":
      return (
        <button
          {...domEditProps}
          type="button"
          data-href={p.href || undefined}
          className={/\btext-(center|right)\b/.test(fullCls) ? fullCls : `${fullCls} text-left`}
          onClick={(event) => {
            if (ctx.mode === "edit" && ctx.canEditContent) {
              if ("onClick" in domEditProps && typeof domEditProps.onClick === "function") domEditProps.onClick(event);
              return;
            }
            event.stopPropagation();
            if (p.themeToggle === "true") {
              ctx.toggleTheme?.();
              toggleDocumentTheme();
              if (!p.screenId && !p.href) return;
            }
            const openId = cleanProp(r.openDialogId);
            if (openId) {
              dispatchDialogToggle(event.currentTarget.ownerDocument, openId, true);
              return;
            }
            if (p.href) {
              if (!navigateHref(event.currentTarget.ownerDocument, p.href)) {
                ctx.notify?.(`"${r.label || widget.name || "Link"}" works — placeholder link (${p.href}), no target screen yet.`);
              }
              return;
            }
            const targetScreen = ctx.project.elements.find((entry) => entry.kind === "screen" && entry.id === p.screenId);
            if (targetScreen?.kind !== "screen") {
              ctx.notify?.(`"${r.label || widget.name || "Link"}" works — no target screen linked yet.`);
              return;
            }
            const passedInputs: Record<string, unknown> = {};
            for (const input of targetScreen.inputs) {
              const expr = (p[instanceInput(input)] ?? "").trim();
              if (!expr) continue;
              try {
                passedInputs[input.name] = evaluate(expr, scope);
              } catch {
                // Ignore unevaluated link param in preview.
              }
            }
            ctx.open(p.screenId, passedInputs);
          }}
        >
          {(widget.children?.length ?? 0) > 0 ? children() : r.label}
        </button>
      );
    case "input": {
      const hasVar = Boolean(p.variable?.trim());
      const val = hasVar ? showValue(p.variable ?? "", scope).text : "";
      const fieldLabel = r.label?.trim();
      const wrapLabeled = (node: ReactNode) =>
        fieldLabel ? <div className="w-full space-y-1.5"><label className="block text-xs font-medium text-foreground">{fieldLabel}</label>{node}</div> : node;
      if (p.inputType === "textarea") {
        return wrapLabeled(
          <textarea
            {...domEditProps}
            data-slot="input"
            readOnly={ctx.mode !== "preview"}
            tabIndex={ctx.mode === "preview" ? 0 : -1}
            rows={p.rows ? Number(p.rows) || undefined : undefined}
            placeholder={r.placeholder}
            value={hasVar ? val : undefined}
            defaultValue={hasVar ? undefined : ""}
            onChange={(event) => {
              if (ctx.mode === "preview") ctx.changeInput(p.variable, event.target.value, p.inputType);
            }}
            className={cls}
          />,
        );
      }
      if (p.inputType === "select") {
        let opts: { value: string; label: string }[] = [];
        if (p.options) {
          try {
            const parsed = JSON.parse(p.options);
            if (Array.isArray(parsed)) opts = parsed;
          } catch {
            opts = [];
          }
        }
        return wrapLabeled(
          <select
            {...domEditProps}
            disabled={ctx.mode !== "preview"}
            tabIndex={ctx.mode === "preview" ? 0 : -1}
            value={val}
            onChange={(event) => {
              if (ctx.mode === "preview") ctx.changeInput(p.variable, event.target.value, p.inputType);
            }}
            className={cls}
          >
            {opts.map((opt, idx) => (
              <option key={`${opt.value}-${idx}`} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>,
        );
      }
      if (p.inputType === "checkbox") {
        const checked = hasVar ? isShown(p.variable, scope, false) : false;
        return (
          <input
            {...domEditProps}
            data-slot="input"
            type="checkbox"
            disabled={ctx.mode !== "preview"}
            tabIndex={ctx.mode === "preview" ? 0 : -1}
            checked={checked}
            onChange={(event) => {
              if (ctx.mode === "preview") ctx.changeInput(p.variable, String(event.target.checked), "checkbox");
            }}
            className={cls}
          />
        );
      }
      return wrapLabeled(
        <input
          {...domEditProps}
          data-slot="input"
          readOnly={ctx.mode !== "preview"}
          tabIndex={ctx.mode === "preview" ? 0 : -1}
          type={p.inputType || "text"}
          placeholder={r.placeholder}
          value={hasVar ? val : undefined}
          defaultValue={hasVar ? undefined : ""}
          onChange={(event) => {
            if (ctx.mode === "preview") ctx.changeInput(p.variable, event.target.value, p.inputType);
          }}
          className={[cls, /\b(px-|p-)/.test(cls) ? "" : "px-3", /\bborder\b/.test(cls) ? "" : "border border-input"].filter(Boolean).join(" ")}
        />,
      );
    }
    case "list": {
      const { rows, sample } = listRows(ctx.project, ctx.owner, p.source ?? "", scope, ctx.projects);
      const displayRows = ctx.mode === "preview" && sample ? [] : rows;
      return (
        <div {...domEditProps} className={fullCls}>
          {displayRows.length === 0 ? (
            <p className="px-4 py-3 text-sm text-muted-foreground">{r.emptyText || "Nothing to show."}</p>
          ) : (
            displayRows.map((row, rowIndex) => (
              <div key={rowIndex} className="contents">
                {children(withItem(scope, row, rowIndex))}
              </div>
            ))
          )}
        </div>
      );
    }
    case "if": {
      const holds = isShown(p.condition, scope);
      if (!holds && ctx.mode === "preview") return null;
      return (
        <div {...domEditProps} className="contents">
          {children()}
        </div>
      );
    }
    case "blockInstance": {
      const block = ctx.project.elements.find((element): element is BlockElement => element.kind === "block" && element.id === p.blockId);
      if (!block) {
        return (
          <div {...domEditProps} className="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground">
            Choose a block
          </div>
        );
      }
      if (depth >= MAX_DEPTH) {
        return (
          <div {...domEditProps} className="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground">
            Too many blocks inside blocks to draw
          </div>
        );
      }
      const own = new Map(previewScope(ctx.project, block, ctx.projects));
      for (const el of ctx.project.elements) {
        if ((el.kind === "clientVariable" || el.kind === "sessionVariable") && scope.has(el.name)) {
          own.set(el.name, scope.get(el.name));
        }
      }
      const singleInFallback =
        block.inputs.length === 1
          ? Object.entries(p).filter(([k, v]) => k.startsWith("in:") && String(v ?? "").trim() !== "")
          : [];
      for (const input of block.inputs) {
        let expression = (p[instanceInput(input)] ?? p[`in:${input.name}`] ?? "").trim();
        if (!expression && singleInFallback.length === 1) expression = String(singleInFallback[0]![1]).trim();
        if (!expression) continue;
        try {
          let val = evaluate(expression, scope);
          if (input.dataType === "structure" && (typeof val !== "object" || val === null) && input.refStructureId) {
            const st = ctx.project.elements.find((e) => e.kind === "structure" && e.id === input.refStructureId);
            if (st && st.kind === "structure" && st.attributes.length === 1) val = { [st.attributes[0].name]: val };
          }
          own.set(input.name, val);
        } catch {
          // An input that cannot be worked out keeps the block's own default.
        }
      }
      const blockHandlers: Record<string, string> = {};
      for (const event of block.events) {
        const handlerId = p[instanceHandler(event.id)];
        if (handlerId) blockHandlers[event.id] = handlerId;
      }
      const innerCtx: Context = {
        ...ctx,
        owner: block,
        selectedId: null,
        hoveredId: null,
        canEditContent: false,
        blockHandlers,
        insertAt: () => {},
        select: () => ctx.select(widget.id),
      };
      return (
        <div
          {...domEditProps}
          className={block.widgets.length === 1 && !cls ? "contents" : cls}
        >
          <WidgetList widgets={block.widgets} parentId={null} scope={own} ctx={innerCtx} depth={depth + 1} bare />
        </div>
      );
    }
  }
}

export function Empty({ children }: { children: ReactNode }) {
  return <div className="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground">{children}</div>;
}
