import { Contrast, Settings2 } from "lucide-react";
import { assetPreviewUrl } from "@/adapters/assets-api";
import { WIDGET_ICONS } from "../editors/ui/widget-style";
import { InfoTip } from "@/components/info-tip";
import { SearchableSelect } from "@/components/searchable-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { scopeForWidget } from "@/domain/expression-catalog";
import type { AssetElement, BlockElement, ClientActionElement, UiElement, Widget } from "@/domain/model";
import type { Project } from "@/domain/project";
import { handlerChoices } from "@/domain/ui";
import { WIDGET_DEFS, blockReaches, blockUses, classesOf, componentOf, instanceHandler, instanceInput, patchWidget, propsOf, resetToComponent, widgetActionInput, type WidgetField } from "@/domain/widgets";
import { shadcnFieldsFor } from "@/domain/shadcn-props";
import { ContainerLayoutControls } from "./ContainerLayoutControls";
import { ContainerContentsEditor } from "./ContainerContentsEditor";
import { TABLE_STYLE_OPTIONS } from "@/features/studio/editors/ui/shadcn/table-variant";
import { ACTIVITY_STYLE_OPTIONS } from "@/features/studio/editors/ui/shadcn/activity-feed-variant";
import { NAVBAR_STYLE_OPTIONS } from "@/features/studio/editors/ui/shadcn/navbar-styles";
import { LOGO_CLOUD_STYLE_OPTIONS } from "@/features/studio/editors/ui/shadcn/logo-cloud-styles";
import { FEATURE_STYLE_OPTIONS } from "@/features/studio/editors/ui/shadcn/feature-grid-styles";
import { PRICING_STYLE_OPTIONS } from "@/features/studio/editors/ui/shadcn/pricing-styles";
import { FOOTER_STYLE_OPTIONS } from "@/features/studio/editors/ui/shadcn/footer-styles";
import { PhotoUploadField } from "./PhotoUploadField";
import { withDesignSystem } from "@/domain/design-system";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { useProjectsStore } from "@/store/projects-store";
import { DataSelect } from "../expression/DataSelect";
import { ExpressionField } from "../expression/ExpressionField";
import { Row } from "./PropertyRow";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { PANEL_TAB, PANEL_TABS_LIST } from "./panel-tabs";
import { ClassStyleEditor } from "./ClassStyleEditor";
import { ShadcnListEditor } from "./ShadcnListEditor";

const NONE = "__none__";

const BRAND_FIELDS: readonly WidgetField[] = [
  { key: "title", label: "App Name", kind: "expression" },
  { key: "subtitle", label: "Subtitle", kind: "expression" },
  { key: "asset", label: "Logo Asset", kind: "asset" },
  { key: "src", label: "Logo URL", kind: "expression", placeholder: 'https://... or "data:image/..."' },
  {
    key: "logoTint",
    label: "Custom Logo Color",
    kind: "choice",
    options: [
      { id: "none", label: "Original Colors (Recommended for colored logos)" },
      { id: "foreground", label: "Auto Light / Dark (Monochrome B&W logo only)" },
      { id: "primary", label: "Adapt to Primary Color (Monochrome B&W logo only)" },
    ],
  },
];

const USER_MENU_FIELDS: readonly WidgetField[] = [
  {
    key: "profileStyle",
    label: "Profile Style",
    kind: "choice",
    options: [
      { id: "compact-card", label: "Style 1 — Compact Row + Classic Menu" },
      { id: "avatar-pill", label: "Style 2 — Avatar Pill + Rich Card" },
      { id: "profile-card", label: "Style 3 — Elevated Card + Workspace Menu" },
      { id: "minimal-inline", label: "Style 4 — Minimal Monogram + Shortcuts" },
    ],
  },
  { key: "name", label: "Name", kind: "expression" },
  { key: "email", label: "Email", kind: "expression" },
  { key: "role", label: "Role Badge", kind: "expression", placeholder: '"Admin"' },
  { key: "asset", label: "Avatar Asset", kind: "asset" },
  { key: "src", label: "Avatar URL", kind: "expression", placeholder: 'https://... or "data:image/..."' },
  { key: "accountScreenId", label: "Account Screen", kind: "screen" },
  { key: "settingsScreenId", label: "Settings Screen", kind: "screen" },
  { key: "onClick", label: "On Logout", kind: "clientAction" },
  { key: "screenId", label: "Logout Screen", kind: "screen" },
];

const PASSWORD_GROUP_FIELDS: readonly WidgetField[] = [
  { key: "label", label: "Password Label", kind: "expression", placeholder: '"Password"' },
  { key: "placeholder", label: "Placeholder", kind: "expression", placeholder: '"Create a password"' },
  { key: "confirmLabel", label: "Confirm Label", kind: "expression", placeholder: '"Confirm Password"' },
  { key: "confirmPlaceholder", label: "Confirm Placeholder", kind: "expression", placeholder: '"Re-enter your password"' },
  { key: "minLength", label: "Min Length", kind: "expression", placeholder: "8" },
  { key: "variable", label: "Password Var", kind: "variable" },
  { key: "confirmVariable", label: "Confirm Var", kind: "variable" },
];

const HERO_PHOTO_STYLES = new Set(["style-3", "style-4", "style-5", "style-6"]);

const HERO_STYLE_FIELD: WidgetField = {
  key: "heroStyle",
  label: "Hero Style",
  kind: "choice",
  options: [
    { id: "style-1", label: "Style 1 — Centered Typography (No Photo)" },
    { id: "style-2", label: "Style 2 — Editorial Minimal (No Photo)" },
    { id: "style-3", label: "Style 3 — Split (Photo Right)" },
    { id: "style-4", label: "Style 4 — Split (Photo Left)" },
    { id: "style-5", label: "Style 5 — Full-Bleed Photo" },
    { id: "style-6", label: "Style 6 — Centered + Screenshot" },
  ],
};

const SIDEBAR_FIELDS: readonly WidgetField[] = [
  {
    key: "sidebarStyle",
    label: "Sidebar Style",
    kind: "choice",
    options: [
      { id: "classic", label: "Style 1 — Classic Left Sidebar" },
      { id: "top-pill", label: "Style 2 — Top Pill Navbar" },
      { id: "profile-brand", label: "Style 3 — Profile-Top Brand Sidebar" },
      { id: "icon-rail", label: "Style 4 — Compact Icon Rail" },
      { id: "floating", label: "Style 5 — Floating Card Sidebar" },
    ],
  },
];

const HERO_IMAGE_FIELDS: readonly WidgetField[] = [
  { key: "asset", label: "Hero Asset", kind: "asset" },
  { key: "src", label: "Hero Image URL", kind: "expression", placeholder: '"https://images.unsplash.com/..."' },
  { key: "alt", label: "Image Alt", kind: "expression", placeholder: '"Hero cover photo"' },
];

const AUTH_PHOTO_STYLES = new Set(["split-photo", "photo-backdrop", "boxed-split"]);
const AUTH_COVER_COPY_STYLES = new Set(["split-photo", "boxed-split"]);

const AUTH_STYLE_FIELD: WidgetField = {
  key: "authStyle",
  label: "Auth Style",
  kind: "choice",
  options: [
    { id: "centered-card", label: "Style 1 — Centered Card" },
    { id: "split-photo", label: "Style 2 — Full-Bleed Split (Photo Left)" },
    { id: "photo-backdrop", label: "Style 3 — Full-Screen Photo Backdrop" },
    { id: "boxed-split", label: "Style 4 — Boxed Split Card (Photo Right)" },
  ],
};

const AUTH_COVER_FIELDS: readonly WidgetField[] = [
  { key: "coverTitle", label: "Cover Headline", kind: "expression", placeholder: '"Build faster with clarity."' },
  { key: "coverSubtitle", label: "Cover Subcopy", kind: "expression", placeholder: '"Design interfaces visually..."' },
];

const AUTH_IMAGE_FIELDS: readonly WidgetField[] = [
  { key: "asset", label: "Cover Asset", kind: "asset" },
  { key: "src", label: "Cover Image URL", kind: "expression", placeholder: '"https://images.unsplash.com/..."' },
  { key: "alt", label: "Image Alt", kind: "expression", placeholder: '"Auth cover photo"' },
];

const HERO_COPY_FIELDS: readonly WidgetField[] = [
  { key: "badge", label: "Badge", kind: "expression", placeholder: '"New · Studio v2.0 is live"' },
  { key: "title", label: "Headline", kind: "expression" },
  { key: "subtitle", label: "Subtitle", kind: "expression" },
  { key: "primaryLabel", label: "Primary CTA", kind: "expression", placeholder: '"Get Started"' },
  { key: "onClick", label: "Primary Action", kind: "clientAction" },
  { key: "screenId", label: "Primary Screen", kind: "screen" },
  { key: "secondaryLabel", label: "Secondary CTA", kind: "expression", placeholder: '"View Live Demo"' },
  { key: "secondaryScreenId", label: "Secondary Screen", kind: "screen" },
];

const TOPBAR_STYLE_FIELD: WidgetField = {
  key: "topbarStyle",
  label: "TopBar Style",
  kind: "choice",
  options: [
    { id: "classic", label: "Style 1 — Classic Minimal (Shadcn)" },
    { id: "command-search", label: "Style 2 — Command Search ⌘K (Linear / Vercel)" },
    { id: "breadcrumb-env", label: "Style 3 — Glass + Environment Pill (Vercel)" },
    { id: "floating-bar", label: "Style 4 — Floating Card Bar (Modern SaaS)" },
  ],
};

const TOPBAR_SEARCH_FIELD: WidgetField = { key: "searchPlaceholder", label: "Search Placeholder", kind: "expression", placeholder: '"Search anything..."' };
const TOPBAR_ENV_FIELD: WidgetField = { key: "envBadge", label: "Environment Pill", kind: "expression", placeholder: '"Production"' };

function topbarFieldsFor(topbarStyle?: string): readonly WidgetField[] {
  const style = topbarStyle || "classic";
  if (style === "command-search" || style === "floating-bar") {
    return [TOPBAR_STYLE_FIELD, TOPBAR_SEARCH_FIELD];
  }
  if (style === "breadcrumb-env") {
    return [TOPBAR_STYLE_FIELD, TOPBAR_ENV_FIELD];
  }
  return [TOPBAR_STYLE_FIELD];
}

const PAGE_HEADER_STYLE_FIELD: WidgetField = {
  key: "headerStyle",
  label: "Header Style",
  kind: "choice",
  options: [
    { id: "classic", label: "Style 1 — Classic Split (Title + Actions)" },
    { id: "breadcrumb-badge", label: "Style 2 — Breadcrumb + Status (Linear)" },
    { id: "tabbed", label: "Style 3 — Tabbed Navigation (Stripe)" },
    { id: "banner-card", label: "Style 4 — Tinted Card Banner (Untitled UI)" },
    { id: "cover-banner", label: "Style 5 — Cover Photo Banner (Workspace)" },
  ],
};

const PAGE_HEADER_BREADCRUMB_FIELD: WidgetField = { key: "breadcrumb", label: "Breadcrumb", kind: "expression", placeholder: '"Workspace / Projects"' };
const PAGE_HEADER_STATUS_FIELD: WidgetField = { key: "statusBadge", label: "Status Badge", kind: "expression", placeholder: '"12 Active"' };
const PAGE_HEADER_TABS_FIELD: WidgetField = { key: "tabs", label: "Tabs (Comma-separated)", kind: "expression", placeholder: '"Overview, Active, Archived, Settings"' };
const PAGE_HEADER_COVER_FIELDS: readonly WidgetField[] = [
  { key: "asset", label: "Cover Asset", kind: "asset" },
  { key: "src", label: "Cover Image URL", kind: "expression", placeholder: '"https://images.unsplash.com/..."' },
  { key: "alt", label: "Cover Alt", kind: "expression", placeholder: '"Workspace cover banner"' },
];

const STAT_CARD_STYLE_FIELD: WidgetField = {
  key: "statCardStyle",
  label: "KPI Card Style",
  kind: "choice",
  options: [
    { id: "classic", label: "Style 1 — Classic Cards (Default)" },
    { id: "divided-strip", label: "Style 2 — Divided Strip (Linear)" },
    { id: "sparkline", label: "Style 3 — Trend Sparkline (Stripe)" },
    { id: "progress-bar", label: "Style 4 — Goal Progress Bar (Tremor)" },
    { id: "icon-badge", label: "Style 5 — Icon Badge + Accent (ERP)" },
    { id: "spotlight", label: "Style 6 — Primary Spotlight (Bento)" },
  ],
};

const TABLE_CARD_STYLE_FIELD: WidgetField = {
  key: "tableStyle",
  label: "Table Style",
  kind: "choice",
  options: [...TABLE_STYLE_OPTIONS],
};

const ACTIVITY_FEED_STYLE_FIELD: WidgetField = {
  key: "activityStyle",
  label: "Activity Style",
  kind: "choice",
  options: [...ACTIVITY_STYLE_OPTIONS],
};

const NAVBAR_STYLE_FIELD: WidgetField = {
  key: "navbarStyle",
  label: "Navbar Style",
  kind: "choice",
  options: [...NAVBAR_STYLE_OPTIONS],
};

const NAVBAR_ANNOUNCEMENT_FIELD: WidgetField = {
  key: "announcement",
  label: "Utility Bar Text",
  kind: "expression",
  placeholder: '"New release v2.4 is live"',
};

const LOGO_CLOUD_STYLE_FIELD: WidgetField = {
  key: "logoCloudStyle",
  label: "Logo Cloud Style",
  kind: "choice",
  options: [...LOGO_CLOUD_STYLE_OPTIONS],
};

const FEATURE_STYLE_FIELD: WidgetField = {
  key: "featureStyle",
  label: "Feature Style",
  kind: "choice",
  options: [...FEATURE_STYLE_OPTIONS],
};

const FEATURE_PHOTO_STYLES = new Set(["split-spotlight", "centered-screenshot", "split-checklist", "interactive-tabs"]);

const FEATURE_SPOTLIGHT_FIELDS: readonly WidgetField[] = [
  { key: "eyebrow", label: "Eyebrow Text", kind: "expression", placeholder: '"Plus and Pro"' },
  { key: "ctaLabel", label: "CTA Label", kind: "expression", placeholder: '"See pricing"' },
  { key: "asset", label: "Photo Asset", kind: "asset" },
  { key: "src", label: "Photo URL", kind: "expression", placeholder: '"https://..."' },
  { key: "alt", label: "Photo Alt", kind: "expression", placeholder: '"Product showcase"' },
];

const FEATURE_PHOTO_FIELDS: readonly WidgetField[] = [
  { key: "eyebrow", label: "Eyebrow Text", kind: "expression", placeholder: '"Platform"' },
  { key: "asset", label: "Photo Asset", kind: "asset" },
  { key: "src", label: "Photo URL", kind: "expression", placeholder: '"https://..."' },
  { key: "alt", label: "Photo Alt", kind: "expression", placeholder: '"Product showcase"' },
];

const PRICING_STYLE_FIELD: WidgetField = {
  key: "pricingStyle",
  label: "Pricing Style",
  kind: "choice",
  options: [...PRICING_STYLE_OPTIONS],
};

const PRICING_DISCOUNT_FIELD: WidgetField = {
  key: "billingDiscount",
  label: "Annual Badge",
  kind: "expression",
  placeholder: '"Save 20%"',
};

const FOOTER_STYLE_FIELD: WidgetField = {
  key: "footerStyle",
  label: "Footer Style",
  kind: "choice",
  options: [...FOOTER_STYLE_OPTIONS],
};

const FOOTER_NEWSLETTER_FIELDS: readonly WidgetField[] = [
  { key: "newsletterTitle", label: "Newsletter Heading", kind: "expression", placeholder: '"Stay in the loop"' },
  { key: "newsletterCta", label: "Subscribe Button", kind: "expression", placeholder: '"Subscribe"' },
];

const NOTIFICATION_STYLE_FIELD: WidgetField = {
  key: "notificationStyle",
  label: "Notification Style",
  kind: "choice",
  options: [
    { id: "inbox", label: "Style 1 — Inbox Panel (Linear)" },
    { id: "cards", label: "Style 2 — Floating Alert Cards (Stripe)" },
    { id: "compact-tray", label: "Style 3 — Compact Bell Tray (GitHub)" },
  ],
};

const SETTINGS_STYLE_FIELD: WidgetField = {
  key: "settingsStyle",
  label: "Settings Style",
  kind: "choice",
  options: [
    { id: "nested-sidebar", label: "Style 1 — Grouped Sidebar + Sub-Tabs (Enterprise)" },
    { id: "top-tabs", label: "Style 2 — Full-Width Horizontal Tabs (SEGA / Stripe)" },
    { id: "split-rows", label: "Style 3 — Full-Width Split Label–Form (Shopify)" },
  ],
};

const SETTINGS_TABS_FIELD: WidgetField = {
  key: "tabs",
  label: "Settings Tabs (Comma-separated)",
  kind: "expression",
  placeholder: '"Profile, Notifications, Security"',
};

const EMPTY_STATE_STYLE_FIELD: WidgetField = {
  key: "emptyStyle",
  label: "Empty State Style",
  kind: "choice",
  options: [
    { id: "dashed-centered", label: "Style 1 — Dashed Centered Card (Default)" },
    { id: "left-banner", label: "Style 2 — Horizontal Banner (Stripe)" },
    { id: "spotlight-grid", label: "Style 3 — Dot-Grid Spotlight (Linear / Vercel)" },
    { id: "guide-cards", label: "Style 4 — Onboarding Starter Cards (Notion)" },
  ],
};

function settingsFieldsFor(settingsStyle?: string): readonly WidgetField[] {
  const style = settingsStyle || "nested-sidebar";
  return style === "nested-sidebar" || style === "sidebar-nav" || style === "top-tabs"
    ? [SETTINGS_STYLE_FIELD, SETTINGS_TABS_FIELD]
    : [SETTINGS_STYLE_FIELD];
}

function pageHeaderFieldsFor(headerStyle?: string): readonly WidgetField[] {
  const style = headerStyle || "classic";
  if (style === "breadcrumb-badge" || style === "banner-card") {
    return [PAGE_HEADER_STYLE_FIELD, PAGE_HEADER_BREADCRUMB_FIELD, PAGE_HEADER_STATUS_FIELD];
  }
  if (style === "tabbed") {
    return [PAGE_HEADER_STYLE_FIELD, PAGE_HEADER_TABS_FIELD];
  }
  if (style === "cover-banner") {
    return [PAGE_HEADER_STYLE_FIELD, ...PAGE_HEADER_COVER_FIELDS];
  }
  return [PAGE_HEADER_STYLE_FIELD];
}

/** The settings of the widget selected in a screen or block, as its type declares them. */
export function WidgetProperties({ project: own, owner, widget, settingsOnly = false }: { project: Project; owner: UiElement; widget: Widget; settingsOnly?: boolean }) {
  const addElement = useProjectsStore((state) => state.addElement);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  // A use of a component of the project's Design System finds it as if it were the project's own.
  const project = withDesignSystem(own, projects);
  const def = WIDGET_DEFS[widget.type];
  const styled = def.styleSupports.length > 0;
  // A use of a UI Component shows what the component sets, besides what it set itself.
  const component = componentOf(widget, project.elements);
  const props = propsOf(widget, project.elements);
  const classes = classesOf(widget, project, tailwindTheme);
  const Icon = WIDGET_ICONS[widget.type];
  const scope = scopeForWidget(project, owner, widget.id, projects);
  const patch = (change: Parameters<typeof patchWidget>[2]) => updateElement<UiElement>(project.id, owner.id, (current) => patchWidget(current, widget.id, change));
  const setProp = (key: string, value: string) => patch({ props: { [key]: value } });
  const actions = handlerChoices(project.elements, owner).map((choice) => ({ value: choice.id, label: choice.own ? `${choice.name} (own)` : choice.name }));
  const screens = project.elements.filter((element) => element.kind === "screen");
  const assets = project.elements.filter((element): element is AssetElement => element.kind === "asset");
  const uses = blockUses(project.elements);
  // A block cannot hold itself, and one that holds this one cannot be put inside it.
  const blocks = project.elements.filter((element): element is BlockElement => element.kind === "block" && element.id !== owner.id && !blockReaches(uses, element.id, owner.id));
  const chosenBlock = widget.type === "blockInstance" ? project.elements.find((element): element is BlockElement => element.kind === "block" && element.id === props.blockId) : undefined;

  const actionPicker = (key: string, label: string) => (
    <SearchableSelect
      label={label}
      value={props[key] || NONE}
      placeholder="Nothing"
      options={[{ value: NONE, label: "Nothing" }, ...actions]}
      onChange={(id) => setProp(key, id === NONE ? "" : id)}
    />
  );

  const control = (field: WidgetField) => {
    const value = props[field.key] ?? "";
    switch (field.kind) {
      case "expression":
        return <ExpressionField label={field.label} value={value} scope={scope} onChange={(next) => setProp(field.key, next)} />;
      case "variable":
        return <DataSelect label={field.label} value={value} scope={scope} placeholder={field.placeholder ?? "Select data"} onChange={(next) => setProp(field.key, next)} />;
      case "clientAction":
        return actionPicker(field.key, field.label);
      case "screen":
        return <SearchableSelect label={field.label} value={value || undefined} placeholder="Select screen" options={screens.map((screen) => ({ value: screen.id, label: screen.name }))} onChange={(id) => setProp(field.key, id)} />;
      case "asset":
        return (
          <SearchableSelect
            label={field.label}
            value={value || NONE}
            placeholder="None"
            options={[{ value: NONE, label: "None" }, ...assets.map((asset) => ({ value: asset.id, label: `${asset.name} (${asset.assetKind})` }))]}
            onChange={(id) => setProp(field.key, id === NONE ? "" : id)}
          />
        );
      case "block":
        // Another block has other inputs and events, so what was set for the old one no longer applies.
        return (
          <SearchableSelect
            label={field.label}
            value={value || undefined}
            placeholder="Select block"
            options={blocks.map((block) => ({ value: block.id, label: block.name }))}
            onChange={(id) =>
              patch({ props: { blockId: id, ...Object.fromEntries(Object.keys(widget.props).filter((key) => key.startsWith("in:") || key.startsWith("on:")).map((key) => [key, ""])) } })
            }
          />
        );
      case "choice":
        return (
          <SearchableSelect
            label={field.label}
            value={value || field.options?.[0]?.id}
            options={(field.options ?? []).map((option) => ({ value: option.id, label: option.label }))}
            onChange={(id) => setProp(field.key, id)}
          />
        );
      case "listEditor":
        return <ShadcnListEditor schema={field.listSchema ?? "strings"} value={value} onChange={(next) => setProp(field.key, next)} />;
    }
  };

  return (
    <Tabs defaultValue="settings" className="min-h-full min-w-0 max-w-full gap-0 overflow-x-hidden">
      <div className="flex items-center gap-2 border-b border-border px-4 py-2.5 text-xs font-semibold text-foreground">
        <Icon className="size-3.5 text-ring" />
        {def.label}
      </div>
      {!settingsOnly && (
        <div className="p-2">
          <TabsList className={`${PANEL_TABS_LIST} grid ${styled ? "grid-cols-2" : "grid-cols-1"}`}>
            <TabsTrigger value="settings" className={PANEL_TAB}><Settings2 className="size-3.5" /> Settings</TabsTrigger>
            {styled && <TabsTrigger value="styles" className={PANEL_TAB}><Contrast className="size-3.5" /> Styles</TabsTrigger>}
          </TabsList>
        </div>
      )}
      <TabsContent value="settings" className="mt-0 min-w-0 pb-16">
      <Row label="Name">
        <Input aria-label="Widget name" className="h-8 bg-secondary/60 px-2.5 text-xs" value={widget.name} onChange={(event) => patch({ name: event.target.value })} />
      </Row>
      <Row label="Type">
        <span className="text-xs text-foreground">{def.label}</span>
      </Row>
      {widget.componentId && (
        <Row label="Component">
          <div className="flex items-center gap-2">
            <span className="min-w-0 flex-1 truncate text-xs text-foreground">{component ? component.name : "Gone"}</span>
            <Button
              type="button"
              variant="outline"
              size="xs"
              disabled={widget.classes === undefined && Object.keys(widget.props).length === 0}
              onClick={() => updateElement<UiElement>(project.id, owner.id, (current) => resetToComponent(current, widget.id))}
            >
              Reset
            </Button>
          </div>
        </Row>
      )}
      {(widget.type === "image" ||
        component?.shadcn === "avatar" ||
        (widget.type === "container" &&
          (props.shellRole === "brand" ||
            props.shellRole === "logo-item" ||
            props.shellRole === "user-menu" ||
            ((props.patternId === "feature-grid" || props.shellRole === "feature-grid") && FEATURE_PHOTO_STYLES.has(props.featureStyle || "cards-grid")) ||
            (props.shellRole === "hero" && HERO_PHOTO_STYLES.has(props.heroStyle || "style-1")) ||
            (props.shellRole === "auth-screen" && AUTH_PHOTO_STYLES.has(props.authStyle || "centered-card")) ||
            (props.shellRole === "page-header" && props.headerStyle === "cover-banner")))) && (() => {
        const matchedAsset = props.asset ? assets.find((entry) => entry.id === props.asset) : undefined;
        const assetUrl = matchedAsset ? assetPreviewUrl(own.id, matchedAsset) : "";
        const rawSrc = (props.src ?? "").trim().replace(/^"(.*)"$/, "$1");
        const directUrl = /^(https:\/\/|data:image\/|\/)/i.test(rawSrc) ? rawSrc : "";
        const previewUrl = assetUrl || directUrl;
        return (
          <PhotoUploadField
            projectId={own.id}
            previewUrl={previewUrl}
            imageFit={props.shellRole === "brand" || props.shellRole === "logo-item" ? "contain" : "cover"}
            hint={
              props.shellRole === "brand"
                ? "Tip: Monochrome (black/white) logos can adapt to Light/Dark & Primary theme colors via Custom Logo Color below. Keep Original Colors for multi-color logos."
                : props.shellRole === "logo-item"
                  ? "Upload a custom SVG/PNG logo to override the default icon, or remove to restore the default brand icon."
                  : undefined
            }
            label={
              props.shellRole === "brand"
                ? "Brand Logo"
                : props.shellRole === "logo-item"
                  ? "Custom Logo (SVG / PNG)"
                : (props.patternId === "feature-grid" || props.shellRole === "feature-grid")
                  ? "Showcase Photo / Screenshot"
                : props.shellRole === "user-menu" || component?.shadcn === "avatar"
                  ? "Avatar Photo"
                  : props.shellRole === "hero"
                    ? "Hero Photo"
                    : props.shellRole === "auth-screen"
                      ? "Cover Photo"
                      : props.shellRole === "page-header"
                        ? "Cover Banner"
                        : "Photo"
            }
            onUploaded={(uploaded) => {
              const created = addElement(own.id, "asset");
              if (created) {
                updateElement<AssetElement>(own.id, created.id, (current) => ({
                  ...current,
                  assetKind: "image",
                  fileName: uploaded.fileName,
                  mimeType: uploaded.mimeType,
                  storageKey: uploaded.storageKey,
                  size: uploaded.size,
                  dataUrl: undefined,
                  url: undefined,
                }));
                patch({
                  props: {
                    asset: created.id,
                    src: component?.shadcn === "avatar" ? uploaded.url : "",
                  },
                });
              }
            }}
            onRemove={
              previewUrl
                ? () => patch({ props: { asset: "", src: "" } })
                : undefined
            }
          />
        );
      })()}
      {(() => {
        const mergedFields: WidgetField[] = [];
        const seenKeys = new Set<string>();
        const extraFields =
          widget.type === "container" && props.shellRole === "brand"
            ? BRAND_FIELDS
            : widget.type === "container" && props.shellRole === "user-menu"
              ? USER_MENU_FIELDS
              : widget.type === "container" && props.shellRole === "password-group"
                ? PASSWORD_GROUP_FIELDS
                : widget.type === "container" && props.shellRole === "sidebar"
                  ? SIDEBAR_FIELDS
                  : widget.type === "container" && props.shellRole === "hero"
                  ? [
                      HERO_STYLE_FIELD,
                      ...(HERO_PHOTO_STYLES.has(props.heroStyle || "style-1") ? HERO_IMAGE_FIELDS : []),
                      ...HERO_COPY_FIELDS,
                    ]
                  : widget.type === "container" && props.shellRole === "topbar"
                    ? topbarFieldsFor(props.topbarStyle)
                    : widget.type === "container" && props.shellRole === "page-header"
                    ? pageHeaderFieldsFor(props.headerStyle)
                    : widget.type === "container" && (props.shellRole === "stat-cards" || props.patternId === "stat-cards")
                    ? [STAT_CARD_STYLE_FIELD]
                    : widget.type === "container" && (props.shellRole === "data-table-card" || props.patternId === "data-table-card")
                    ? [TABLE_CARD_STYLE_FIELD]
                    : widget.type === "container" && (props.shellRole === "activity-feed" || props.patternId === "activity-feed")
                    ? [ACTIVITY_FEED_STYLE_FIELD]
                    : widget.type === "container" && (props.shellRole === "notification-center" || props.patternId === "notification-center")
                    ? [NOTIFICATION_STYLE_FIELD]
                    : widget.type === "container" && (props.shellRole === "settings-card" || props.patternId === "settings-card")
                    ? settingsFieldsFor(props.settingsStyle)
                    : widget.type === "container" && (props.shellRole === "empty-state" || props.patternId === "empty-state")
                    ? [EMPTY_STATE_STYLE_FIELD]
                    : widget.type === "container" && (props.shellRole === "site-header" || props.patternId === "site-header")
                    ? (props.navbarStyle === "stacked-utility" ? [NAVBAR_STYLE_FIELD, NAVBAR_ANNOUNCEMENT_FIELD] : [NAVBAR_STYLE_FIELD])
                    : widget.type === "container" && (props.shellRole === "logo-cloud" || props.patternId === "logo-cloud")
                    ? [LOGO_CLOUD_STYLE_FIELD]
                    : widget.type === "container" && (props.shellRole === "feature-grid" || props.patternId === "feature-grid")
                    ? (props.featureStyle === "split-spotlight"
                        ? [FEATURE_STYLE_FIELD, ...FEATURE_SPOTLIGHT_FIELDS]
                        : FEATURE_PHOTO_STYLES.has(props.featureStyle || "cards-grid")
                          ? [FEATURE_STYLE_FIELD, ...FEATURE_PHOTO_FIELDS]
                          : [FEATURE_STYLE_FIELD])
                    : widget.type === "container" && (props.shellRole === "pricing-section" || props.patternId === "pricing-section")
                    ? (props.pricingStyle === "billing-toggle"
                        ? [PRICING_STYLE_FIELD, PRICING_DISCOUNT_FIELD]
                        : [PRICING_STYLE_FIELD])
                    : widget.type === "container" && (props.shellRole === "site-footer" || props.patternId === "site-footer")
                    ? (props.footerStyle === "newsletter"
                        ? [FOOTER_STYLE_FIELD, ...FOOTER_NEWSLETTER_FIELDS]
                        : [FOOTER_STYLE_FIELD])
                    : widget.type === "container" && props.shellRole === "auth-screen"
                    ? [
                        AUTH_STYLE_FIELD,
                        ...(AUTH_COVER_COPY_STYLES.has(props.authStyle || "centered-card") ? AUTH_COVER_FIELDS : []),
                        ...(AUTH_PHOTO_STYLES.has(props.authStyle || "centered-card") ? AUTH_IMAGE_FIELDS : []),
                      ]
                    : shadcnFieldsFor(component?.shadcn);
        for (const f of [...def.fields, ...extraFields]) {
          if (seenKeys.has(f.key)) continue;
          seenKeys.add(f.key);
          mergedFields.push(f);
        }
        const visibleFields = mergedFields.filter((field) => !(field.manualOnly && (widget.classes !== undefined || widget.componentId)));
        const boundActions = visibleFields.flatMap((field) => {
          if (field.kind !== "clientAction") return [];
          const action = project.elements.find((element): element is ClientActionElement => element.kind === "clientAction" && element.id === props[field.key]);
          return action?.inputs.length ? [{ field, action }] : [];
        });
        return (
          <>
            {visibleFields.map((field) => (
              <Row key={field.key} label={field.label} stacked>
                {control(field)}
              </Row>
            ))}
            {boundActions.map(({ field, action }) => (
              <div key={`${field.key}:${action.id}`} className="grid gap-2.5 border-b border-border/70 px-4 py-3">
                <div className="flex items-center gap-1 text-xs font-semibold text-foreground">
                  {field.label} Inputs
                  <InfoTip label="About action inputs">Expressions here are passed to this Client Action when the widget event runs. List row values such as Current are available inside a List.</InfoTip>
                </div>
                {action.inputs.map((input) => {
                  const binding = widgetActionInput(input, props);
                  return (
                    <div key={input.id} className="grid gap-1.5">
                      <span className="text-[11px] font-medium text-muted-foreground">{input.name}</span>
                      <ExpressionField label={`${field.label} ${input.name} input`} value={binding.value} scope={scope} onChange={(next) => setProp(binding.key, next)} />
                    </div>
                  );
                })}
              </div>
            ))}
          </>
        );
      })()}
      {widget.type === "container" && !component?.shadcn && widget.children.length > 0 && props.shellRole !== "brand" && props.shellRole !== "user-menu" && props.shellRole !== "password-group" && props.patternId !== "data-table-card" && props.shellRole !== "data-table-card" && props.patternId !== "activity-feed" && props.shellRole !== "activity-feed" && props.patternId !== "notification-center" && props.shellRole !== "notification-center" && (
        <ContainerContentsEditor
          projectId={project.id}
          ownerId={owner.id}
          widget={widget}
          classes={classes}
        />
      )}
      {widget.type === "container" && !component?.shadcn && props.shellRole !== "brand" && props.shellRole !== "user-menu" && props.shellRole !== "password-group" && props.shellRole !== "hero" && props.shellRole !== "sidebar" && props.shellRole !== "auth-screen" && props.shellRole !== "page-header" && props.shellRole !== "topbar" && (
        <ContainerLayoutControls
          classes={classes}
          props={props}
          onChange={(next) =>
            patch({
              classes: next.classes,
              ...(next.layoutProp ? { props: { layout: next.layoutProp } } : {}),
            })
          }
        />
      )}
      {widget.type === "blockInstance" && props.blockId && !chosenBlock && (
        <p role="status" className="border-b border-border/70 px-4 py-2.5 text-xs text-muted-foreground">
          This Block source is missing. Choose another source above or remove this instance from List View.
        </p>
      )}
      {chosenBlock && chosenBlock.inputs.length > 0 && (
        <div className="grid gap-2.5 border-b border-border/70 px-4 py-3">
          <div className="flex items-center gap-1 text-xs font-semibold text-foreground">
            Inputs
            <InfoTip label="About inputs">What this use of the block is given. The block reads them and cannot change them.</InfoTip>
          </div>
          {chosenBlock.inputs.map((input) => (
            <div key={input.id} className="grid gap-1.5">
              <span className="text-[11px] font-medium text-muted-foreground">{input.name}</span>
              <ExpressionField label={`${input.name} input`} value={props[instanceInput(input)] ?? ""} scope={scope} onChange={(next) => setProp(instanceInput(input), next)} />
            </div>
          ))}
        </div>
      )}
      {chosenBlock && chosenBlock.events.length > 0 && (
        <div className="grid gap-2.5 border-b border-border/70 px-4 py-3">
          <div className="flex items-center gap-1 text-xs font-semibold text-foreground">
            Events
            <InfoTip label="About events">What runs when the block tells this screen something happened. A mandatory event must have one.</InfoTip>
          </div>
          {chosenBlock.events.map((event) => (
            <div key={event.id} className="grid gap-1.5">
              <span className="text-[11px] font-medium text-muted-foreground">
                {event.name}
                {event.mandatory && " (mandatory)"}
              </span>
              {actionPicker(instanceHandler(event.id), `${event.name} handler`)}
            </div>
          ))}
        </div>
      )}
      </TabsContent>
      {styled && <TabsContent value="styles" className="mt-0">
        <ClassStyleEditor
          project={project}
          type={widget.type}
          classes={classes}
          defaultClasses={component?.classes ?? def.classes}
          layoutFallback={widget.type === "container" ? props.layout : undefined}
          onChange={(next) => patch({ classes: next })}
        />
      </TabsContent>}
    </Tabs>
  );
}
