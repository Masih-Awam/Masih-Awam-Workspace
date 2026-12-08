import type { UiElement, Widget } from "./model";
import { DEFAULT_BRAND_LOGO_SRC, INPUT_CLS, makeNode, type LayoutPatternSpec } from "./pattern-helpers";
import { DASHBOARD_BLOCKS } from "./shadcn-dashboard-blocks";
import { MARKETING_BLOCKS } from "./shadcn-marketing-blocks";
import { insertWidgetAt, walkWidgets } from "./widgets";

export type { LayoutPatternIcon, LayoutPatternSpec } from "./pattern-helpers";

function colBox(baseName: string, taken: string[]): Widget {
  return makeNode(
    "container",
    baseName,
    taken,
    { layout: "column" },
    "flex min-h-24 min-w-0 flex-1 flex-col gap-3 rounded-lg border border-dashed border-border bg-card p-4 text-card-foreground",
  );
}

const CORE_PATTERNS: readonly LayoutPatternSpec[] = [
  {
    id: "cols-2",
    name: "2 Columns",
    description: "Responsive two-column flex container ready for dropping widgets.",
    group: "patterns",
    icon: "cols2",
    build: (takenNames) => {
      const taken = [...takenNames];
      return makeNode("container", "TwoColumns", taken, { layout: "row" }, "flex w-full flex-row flex-wrap gap-4", [
        colBox("LeftColumn", taken),
        colBox("RightColumn", taken),
      ]);
    },
  },
  {
    id: "cols-3",
    name: "3 Columns",
    description: "Responsive three-column flex container ready for dropping widgets.",
    group: "patterns",
    icon: "cols3",
    build: (takenNames) => {
      const taken = [...takenNames];
      return makeNode("container", "ThreeColumns", taken, { layout: "row" }, "flex w-full flex-row flex-wrap gap-4", [
        colBox("Column1", taken),
        colBox("Column2", taken),
        colBox("Column3", taken),
      ]);
    },
  },
  {
    id: "cols-4",
    name: "4 Columns",
    description: "Responsive four-column flex container for cards and dashboards.",
    group: "patterns",
    icon: "cols4",
    build: (takenNames) => {
      const taken = [...takenNames];
      return makeNode("container", "FourColumns", taken, { layout: "row" }, "flex w-full flex-row flex-wrap gap-4", [
        colBox("Column1", taken),
        colBox("Column2", taken),
        colBox("Column3", taken),
        colBox("Column4", taken),
      ]);
    },
  },
];

const CORE_APP_BLOCKS: readonly LayoutPatternSpec[] = [
  {
    id: "dashboard-page",
    name: "Dashboard Page",
    description: "Full-height dashboard shell with editable logo, collapsible sidebar, nav buttons, theme toggle, and user logout menu.",
    group: "blocks",
    icon: "appShell",
    build: (takenNames, defaultScreenId) => {
      const taken = [...takenNames];
      const navItem = (base: string, label: string, iconName: string, active = false) =>
        makeNode(
          "button",
          base,
          taken,
          {
            label,
            icon: iconName,
            navItem: "true",
            ...(active && defaultScreenId ? { screenId: defaultScreenId } : {}),
          },
          active
            ? "flex w-full cursor-pointer items-center gap-2.5 rounded-md bg-accent px-2.5 py-2 text-left text-sm font-medium text-accent-foreground transition-colors"
            : "flex w-full cursor-pointer items-center gap-2.5 rounded-md px-2.5 py-2 text-left text-sm text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground",
        );
      const brand = makeNode(
        "container",
        "AppBrand",
        taken,
        { layout: "row", shellRole: "brand", title: "Masih Awam", subtitle: "Workspace", src: DEFAULT_BRAND_LOGO_SRC },
        "flex h-14 items-center gap-2.5 border-b border-border px-4",
      );
      const nav = makeNode("container", "SidebarNav", taken, { layout: "column" }, "flex flex-1 flex-col gap-1 p-3", [
        makeNode("text", "NavSectionLabel", taken, { text: "Platform", style: "muted" }, "px-2.5 pt-1 pb-1 text-[11px] font-medium tracking-wider text-muted-foreground uppercase"),
        navItem("NavOverview", "Overview", "layout-dashboard", true),
        navItem("NavAnalytics", "Analytics", "bar-chart-3"),
        navItem("NavCustomers", "Customers", "users"),
        navItem("NavSettings", "Settings", "settings"),
      ]);
      const footer = makeNode(
        "container",
        "UserProfile",
        taken,
        { layout: "row", shellRole: "user-menu", name: "Alex Doe", email: "alex@company.com" },
        "mt-auto border-t border-border p-3",
      );
      const sidebar = makeNode("container", "Sidebar", taken, { layout: "column", shellRole: "sidebar" }, "flex w-60 shrink-0 flex-col border-r border-border bg-card text-card-foreground", [
        brand,
        nav,
        footer,
      ]);
      const topBarLeft = makeNode("container", "TopBarLeft", taken, { layout: "row" }, "flex items-center gap-2.5", [
        makeNode(
          "button",
          "SidebarToggleBtn",
          taken,
          { label: "", icon: "panel-left", ariaLabel: "Toggle sidebar", sidebarToggle: "true" },
          "inline-flex size-8 items-center justify-center rounded-md border border-border bg-background text-foreground shadow-xs transition-colors hover:bg-accent",
        ),
        makeNode("container", "TopBarDivider", taken, { layout: "column" }, "h-4 w-px bg-border"),
        makeNode("text", "PageTitle", taken, { text: "Dashboard", style: "heading", shellRole: "page-title" }, "text-sm font-semibold tracking-tight text-foreground"),
      ]);
      const topBarActions = makeNode("container", "TopBarActions", taken, { layout: "row" }, "flex items-center gap-2", [
        makeNode(
          "button",
          "ThemeToggleBtn",
          taken,
          { label: "", icon: "sun-moon", ariaLabel: "Toggle theme", themeToggle: "true" },
          "inline-flex size-8 items-center justify-center rounded-md border border-border bg-background text-foreground shadow-xs transition-colors hover:bg-accent",
        ),
        makeNode(
          "button",
          "NewItemBtn",
          taken,
          { label: "New Item", icon: "plus", variant: "default" },
          "inline-flex h-8 items-center justify-center gap-1.5 rounded-md bg-primary px-3 text-xs font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90",
        ),
      ]);
      const header = makeNode("container", "TopBar", taken, { layout: "row" }, "flex h-14 shrink-0 items-center justify-between gap-3 border-b border-border bg-background px-4", [
        topBarLeft,
        topBarActions,
      ]);
      const main = makeNode("container", "MainContent", taken, { layout: "column", domId: "overview" }, "flex flex-1 flex-col gap-4 p-6", [
        makeNode("container", "ContentPlaceholder", taken, { layout: "column" }, "flex min-h-48 flex-1 flex-col items-center justify-center gap-1.5 rounded-lg border border-dashed border-border bg-muted/20 p-6 text-center", [
          makeNode("text", "ContentTitle", taken, { text: "Main Content", style: "heading" }, "text-sm font-medium text-foreground"),
          makeNode("text", "ContentHint", taken, { text: "Drop KPI cards, tables, forms, or columns here.", style: "muted" }, "text-xs text-muted-foreground"),
        ]),
      ]);
      const body = makeNode("container", "ShellBody", taken, { layout: "column" }, "flex min-w-0 flex-1 flex-col bg-background", [header, main]);
      return makeNode("container", "DashboardPage", taken, { layout: "row", shellRole: "shell" }, "flex min-h-screen w-full overflow-hidden bg-background text-foreground", [
        sidebar,
        body,
      ]);
    },
  },
  {
    id: "login-screen",
    name: "Login Screen",
    description: "Full-height centered login page with editable brand logo, email/password fields, SSO button, and sign-up link.",
    group: "blocks",
    icon: "loginScreen",
    build: (takenNames) => {
      const taken = [...takenNames];
      const brand = makeNode(
        "container",
        "LoginBrand",
        taken,
        { layout: "row", shellRole: "brand", title: "Masih Awam", subtitle: "", src: DEFAULT_BRAND_LOGO_SRC },
        "flex items-center justify-center gap-2.5 self-center",
      );
      const header = makeNode("container", "LoginHeader", taken, { layout: "column" }, "flex flex-col gap-1.5 text-center", [
        makeNode("text", "LoginTitle", taken, { text: "Welcome back", style: "heading" }, "text-xl font-semibold tracking-tight text-foreground"),
        makeNode("text", "LoginSubtitle", taken, { text: "Enter your email below to sign in to your account.", style: "muted" }, "text-sm text-muted-foreground"),
      ]);
      const emailField = makeNode("container", "EmailField", taken, { layout: "column" }, "flex flex-col gap-1.5", [
        makeNode("text", "EmailLabel", taken, { text: "Email", style: "body" }, "text-sm leading-none font-medium text-foreground"),
        makeNode("input", "EmailInput", taken, { inputType: "email", placeholder: "name@example.com", ariaLabel: "Email" }, INPUT_CLS),
      ]);
      const passwordField = makeNode("container", "PasswordField", taken, { layout: "column" }, "flex flex-col gap-1.5", [
        makeNode("container", "PasswordLabelRow", taken, { layout: "row" }, "flex items-center justify-between gap-2", [
          makeNode("text", "PasswordLabel", taken, { text: "Password", style: "body" }, "text-sm leading-none font-medium text-foreground"),
          makeNode("link", "ForgotPasswordLink", taken, { label: "Forgot password?" }, "text-xs font-medium text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"),
        ]),
        makeNode("input", "PasswordInput", taken, { inputType: "password", placeholder: "••••••••", ariaLabel: "Password" }, INPUT_CLS),
      ]);
      const divider = makeNode("container", "LoginDivider", taken, { layout: "row" }, "flex items-center gap-3", [
        makeNode("container", "DividerLeft", taken, { layout: "column" }, "h-px flex-1 bg-border"),
        makeNode("text", "DividerText", taken, { text: "Or continue with", style: "muted" }, "text-xs text-muted-foreground uppercase"),
        makeNode("container", "DividerRight", taken, { layout: "column" }, "h-px flex-1 bg-border"),
      ]);
      const form = makeNode("container", "LoginForm", taken, { layout: "column" }, "flex flex-col gap-4", [
        emailField,
        passwordField,
        makeNode(
          "button",
          "SignInBtn",
          taken,
          { label: "Sign in", variant: "default" },
          "inline-flex h-9 w-full cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90",
        ),
        divider,
        makeNode(
          "button",
          "SsoBtn",
          taken,
          { label: "Continue with SSO", variant: "outline", icon: "key-round" },
          "inline-flex h-9 w-full cursor-pointer items-center justify-center gap-2 rounded-md border border-input bg-background px-4 text-sm font-medium text-foreground shadow-xs transition-colors hover:bg-accent hover:text-accent-foreground",
        ),
      ]);
      const footer = makeNode("container", "LoginFooter", taken, { layout: "row" }, "flex items-center justify-center gap-1 text-center text-sm text-muted-foreground", [
        makeNode("text", "SignUpPrompt", taken, { text: "Don't have an account?", style: "muted" }, "text-sm text-muted-foreground"),
        makeNode("link", "SignUpLink", taken, { label: "Sign up" }, "text-sm font-medium text-foreground underline underline-offset-4 hover:text-primary"),
      ]);
      const card = makeNode("container", "LoginCard", taken, { layout: "column" }, "flex w-full flex-col gap-6 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", [
        header,
        form,
        footer,
      ]);
      const wrapper = makeNode("container", "LoginWrapper", taken, { layout: "column" }, "flex w-full max-w-sm flex-col gap-6", [
        brand,
        card,
      ]);
      return makeNode("container", "LoginScreen", taken, { layout: "column" }, "flex min-h-screen w-full flex-col items-center justify-center gap-6 bg-muted/40 p-6 md:p-10 text-foreground", [
        wrapper,
      ]);
    },
  },
  DASHBOARD_BLOCKS[0]!,
  {
    id: "page-header",
    name: "Page Header",
    description: "Title, subtitle, and primary/secondary action buttons.",
    group: "blocks",
    icon: "pageHeader",
    build: (takenNames) => {
      const taken = [...takenNames];
      const left = makeNode("container", "HeaderCopy", taken, { layout: "column" }, "flex flex-col gap-1", [
        makeNode("text", "Heading", taken, { text: "Projects", style: "heading" }, "text-2xl font-bold tracking-tight text-foreground"),
        makeNode("text", "Subheading", taken, { text: "Manage your active deployments and team settings.", style: "muted" }, "text-sm text-muted-foreground"),
      ]);
      const actions = makeNode("container", "HeaderActions", taken, { layout: "row" }, "flex items-center gap-2", [
        makeNode("button", "ExportBtn", taken, { label: "Export", variant: "outline" }, "inline-flex h-9 items-center justify-center rounded-md border border-input bg-background px-4 text-sm font-medium text-foreground shadow-xs hover:bg-accent"),
        makeNode("button", "CreateBtn", taken, { label: "Create New", variant: "default" }, "inline-flex h-9 items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90"),
      ]);
      return makeNode("container", "PageHeader", taken, { layout: "row" }, "flex w-full flex-wrap items-center justify-between gap-4 border-b border-border px-6 py-4", [
        left,
        actions,
      ]);
    },
  },
  {
    id: "stat-cards",
    name: "KPI Stat Cards",
    description: "Three-column row of KPI metric cards.",
    group: "blocks",
    icon: "statCards",
    build: (takenNames) => {
      const taken = [...takenNames];
      const stat = (base: string, label: string, val: string, delta: string) =>
        makeNode("container", base, taken, { layout: "column" }, "flex flex-col gap-1.5 rounded-xl border border-border bg-card p-5 text-card-foreground shadow-sm", [
          makeNode("text", `${base}Label`, taken, { text: label, style: "muted" }, "text-xs font-medium text-muted-foreground"),
          makeNode("text", `${base}Value`, taken, { text: val, style: "heading" }, "text-2xl font-bold tracking-tight text-foreground"),
          makeNode("text", `${base}Delta`, taken, { text: delta, style: "muted" }, "text-xs text-muted-foreground"),
        ]);
      return makeNode("container", "StatCardsRow", taken, { layout: "grid" }, "grid w-full grid-cols-1 gap-4 md:grid-cols-3", [
        stat("RevenueCard", "Total Revenue", "$45,231.89", "+20.1% from last month"),
        stat("UsersCard", "Active Users", "+2,350", "+180.1% from last month"),
        stat("ConversionCard", "Conversion Rate", "12.4%", "+2.4% from last month"),
      ]);
    },
  },
  ...DASHBOARD_BLOCKS.slice(1),
];

export const LAYOUT_PATTERNS: readonly LayoutPatternSpec[] = [
  ...CORE_PATTERNS,
  ...CORE_APP_BLOCKS,
  ...MARKETING_BLOCKS,
];

/** Inserts an OutSystems-style layout pattern at an exact sibling position. */
export function addPatternAt<T extends UiElement>(
  owner: T,
  patternId: string,
  parentId: string | null,
  index: number,
): { owner: T; widget?: Widget } {
  const normalizedId = patternId === "app-shell" ? "dashboard-page" : patternId;
  const spec = LAYOUT_PATTERNS.find((p) => p.id === normalizedId);
  if (!spec) return { owner };
  const names = walkWidgets(owner.widgets).map((entry) => entry.widget.name);
  const widget = spec.build(names, owner.kind === "screen" ? owner.id : undefined);
  return { owner: insertWidgetAt(owner, widget, parentId, index), widget };
}
