import { DEFAULT_BRAND_LOGO_SRC, INPUT_CLS, makeNode, type LayoutPatternSpec } from "./pattern-helpers";

export const DASHBOARD_BLOCKS: readonly LayoutPatternSpec[] = [
  {
    id: "signup-screen",
    name: "Sign Up Screen",
    description: "Full-height centered registration page with editable brand logo, password strength checker, confirm password match, and sign-in link.",
    group: "blocks",
    icon: "signupScreen",
    build: (takenNames) => {
      const taken = [...takenNames];
      const brand = makeNode(
        "container",
        "SignupBrand",
        taken,
        { layout: "row", shellRole: "brand", title: "Masih Awam", subtitle: "", src: DEFAULT_BRAND_LOGO_SRC },
        "flex items-center justify-center gap-2.5 self-center",
      );
      const header = makeNode("container", "SignupHeader", taken, { layout: "column" }, "flex flex-col gap-1.5 text-center", [
        makeNode("text", "SignupTitle", taken, { text: "Create an account", style: "heading" }, "text-xl font-semibold tracking-tight text-foreground"),
        makeNode("text", "SignupSubtitle", taken, { text: "Enter your information below to get started.", style: "muted" }, "text-sm text-muted-foreground"),
      ]);
      const form = makeNode("container", "SignupForm", taken, { layout: "column" }, "flex flex-col gap-4", [
        makeNode("container", "FullNameField", taken, { layout: "column" }, "flex flex-col gap-1.5", [
          makeNode("text", "FullNameLabel", taken, { text: "Full Name", style: "body" }, "text-sm leading-none font-medium text-foreground"),
          makeNode("input", "FullNameInput", taken, { inputType: "text", placeholder: "Alex Doe", ariaLabel: "Full Name" }, INPUT_CLS),
        ]),
        makeNode("container", "SignupEmailField", taken, { layout: "column" }, "flex flex-col gap-1.5", [
          makeNode("text", "SignupEmailLabel", taken, { text: "Email", style: "body" }, "text-sm leading-none font-medium text-foreground"),
          makeNode("input", "SignupEmailInput", taken, { inputType: "email", placeholder: "name@example.com", ariaLabel: "Email" }, INPUT_CLS),
        ]),
        makeNode(
          "container",
          "SignupPasswordGroup",
          taken,
          {
            layout: "column",
            shellRole: "password-group",
            label: "Password",
            placeholder: "Create a password",
            confirmLabel: "Confirm Password",
            confirmPlaceholder: "Re-enter your password",
            minLength: "8",
          },
          "flex flex-col gap-3",
        ),
        makeNode(
          "button",
          "CreateAccountBtn",
          taken,
          { label: "Create Account", variant: "default" },
          "inline-flex h-9 w-full cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90",
        ),
      ]);
      const footer = makeNode("container", "SignupFooter", taken, { layout: "row" }, "flex items-center justify-center gap-1 text-center text-sm text-muted-foreground", [
        makeNode("text", "HaveAccountPrompt", taken, { text: "Already have an account?", style: "muted" }, "text-sm text-muted-foreground"),
        makeNode("link", "SignInLink", taken, { label: "Sign in" }, "text-sm font-medium text-foreground underline underline-offset-4 hover:text-primary"),
      ]);
      const card = makeNode("container", "SignupCard", taken, { layout: "column" }, "flex w-full flex-col gap-6 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", [
        header,
        form,
        footer,
      ]);
      const wrapper = makeNode("container", "SignupWrapper", taken, { layout: "column" }, "flex w-full max-w-sm flex-col gap-6", [
        brand,
        card,
      ]);
      return makeNode("container", "SignupScreen", taken, { layout: "column" }, "flex min-h-screen w-full flex-col items-center justify-center gap-6 bg-muted/40 p-6 md:p-10 text-foreground", [
        wrapper,
      ]);
    },
  },
  {
    id: "data-table-card",
    name: "Data Table Card",
    description: "Dashboard table card with search input, filter/add toolbar, 4-column rows, and pagination footer.",
    group: "blocks",
    icon: "dataTableCard",
    build: (takenNames) => {
      const taken = [...takenNames];
      const toolbar = makeNode("container", "TableToolbar", taken, { layout: "row" }, "flex flex-wrap items-center justify-between gap-3 border-b border-border px-5 py-4", [
        makeNode("input", "TableSearchInput", taken, { inputType: "text", placeholder: "Search records...", ariaLabel: "Search records" }, `${INPUT_CLS} max-w-xs`),
        makeNode("container", "TableActions", taken, { layout: "row" }, "flex items-center gap-2", [
          makeNode(
            "button",
            "FilterBtn",
            taken,
            { label: "Filter", variant: "outline", icon: "sliders-horizontal" },
            "inline-flex h-9 cursor-pointer items-center justify-center gap-1.5 rounded-md border border-input bg-background px-3 text-xs font-medium text-foreground shadow-xs hover:bg-accent",
          ),
          makeNode(
            "button",
            "AddRecordBtn",
            taken,
            { label: "Add Record", variant: "default", icon: "plus" },
            "inline-flex h-9 cursor-pointer items-center justify-center gap-1.5 rounded-md bg-primary px-3 text-xs font-medium text-primary-foreground shadow-xs hover:bg-primary/90",
          ),
        ]),
      ]);
      const head = makeNode("container", "TableHeadRow", taken, { layout: "grid" }, "grid grid-cols-4 gap-4 border-b border-border bg-muted/40 px-5 py-2.5 text-xs font-medium text-muted-foreground", [
        makeNode("text", "ColName", taken, { text: "Name", style: "muted" }, "text-xs font-medium text-muted-foreground"),
        makeNode("text", "ColStatus", taken, { text: "Status", style: "muted" }, "text-xs font-medium text-muted-foreground"),
        makeNode("text", "ColRole", taken, { text: "Role", style: "muted" }, "text-xs font-medium text-muted-foreground"),
        makeNode("text", "ColUpdated", taken, { text: "Updated", style: "muted" }, "text-xs font-medium text-muted-foreground"),
      ]);
      const row = (base: string, name: string, status: string, active: boolean, role: string, updated: string) =>
        makeNode("container", base, taken, { layout: "grid" }, "grid grid-cols-4 items-center gap-4 border-b border-border px-5 py-3 text-sm", [
          makeNode("text", `${base}Name`, taken, { text: name, style: "body" }, "truncate font-medium text-foreground"),
          makeNode("container", `${base}StatusWrap`, taken, { layout: "row" }, "flex items-center", [
            makeNode(
              "text",
              `${base}Status`,
              taken,
              { text: status, style: "body" },
              active
                ? "inline-flex items-center rounded-full bg-emerald-500/10 px-2 py-0.5 text-xs font-medium text-emerald-700"
                : "inline-flex items-center rounded-full bg-amber-500/10 px-2 py-0.5 text-xs font-medium text-amber-700",
            ),
          ]),
          makeNode("text", `${base}Role`, taken, { text: role, style: "muted" }, "truncate text-muted-foreground"),
          makeNode("text", `${base}Updated`, taken, { text: updated, style: "muted" }, "text-xs text-muted-foreground"),
        ]);
      const footer = makeNode("container", "TableFooter", taken, { layout: "row" }, "flex items-center justify-between gap-3 px-5 py-3 text-xs text-muted-foreground", [
        makeNode("text", "TableSummary", taken, { text: "Showing 1–3 of 12 records", style: "muted" }, "text-xs text-muted-foreground"),
        makeNode("container", "TablePagination", taken, { layout: "row" }, "flex items-center gap-2", [
          makeNode("button", "PrevPageBtn", taken, { label: "Previous", variant: "outline" }, "inline-flex h-8 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-3 text-xs font-medium text-foreground shadow-xs hover:bg-accent"),
          makeNode("button", "NextPageBtn", taken, { label: "Next", variant: "outline" }, "inline-flex h-8 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-3 text-xs font-medium text-foreground shadow-xs hover:bg-accent"),
        ]),
      ]);
      return makeNode("container", "DataTableCard", taken, { layout: "column" }, "flex w-full flex-col overflow-hidden rounded-xl border border-border bg-card text-card-foreground shadow-sm", [
        toolbar,
        head,
        row("TableRow1", "Olivia Martin", "Active", true, "Product Lead", "2h ago"),
        row("TableRow2", "Jackson Lee", "Active", true, "Backend Engineer", "5h ago"),
        row("TableRow3", "Sofia Davis", "Pending", false, "Designer", "1d ago"),
        footer,
      ]);
    },
  },
  {
    id: "activity-feed",
    name: "Recent Activity",
    description: "Dashboard activity feed card with avatar badges, event summaries, and timestamps.",
    group: "blocks",
    icon: "activityFeed",
    build: (takenNames) => {
      const taken = [...takenNames];
      const header = makeNode("container", "ActivityHeader", taken, { layout: "row" }, "flex items-center justify-between gap-2", [
        makeNode("text", "ActivityTitle", taken, { text: "Recent Activity", style: "heading" }, "text-base font-semibold text-foreground"),
        makeNode("link", "ActivityViewAllLink", taken, { label: "View all" }, "text-xs font-medium text-muted-foreground hover:text-foreground"),
      ]);
      const item = (base: string, initials: string, message: string, time: string) =>
        makeNode("container", base, taken, { layout: "row" }, "flex items-center gap-3 rounded-lg p-2 transition-colors hover:bg-muted/50", [
          makeNode("container", `${base}Avatar`, taken, { layout: "row" }, "flex size-8 shrink-0 items-center justify-center rounded-full bg-primary/10 text-xs font-semibold text-primary", [
            makeNode("text", `${base}Initials`, taken, { text: initials, style: "body" }, "text-xs font-semibold text-primary"),
          ]),
          makeNode("container", `${base}Copy`, taken, { layout: "column" }, "flex min-w-0 flex-1 flex-col gap-0.5", [
            makeNode("text", `${base}Msg`, taken, { text: message, style: "body" }, "truncate text-sm font-medium text-foreground"),
            makeNode("text", `${base}Time`, taken, { text: time, style: "muted" }, "text-xs text-muted-foreground"),
          ]),
        ]);
      return makeNode("container", "ActivityFeed", taken, { layout: "column" }, "flex w-full flex-col gap-3 rounded-xl border border-border bg-card p-5 text-card-foreground shadow-sm", [
        header,
        item("ActivityItem1", "OM", "Olivia deployed v2.4.0 to production", "12 minutes ago"),
        item("ActivityItem2", "JL", "Jackson invited 3 new team members", "2 hours ago"),
        item("ActivityItem3", "SD", "Sofia updated Brand Design Tokens", "Yesterday"),
      ]);
    },
  },
  {
    id: "settings-card",
    name: "Settings Form Card",
    description: "Profile/account settings card with display name, email, bio textarea, and save actions.",
    group: "blocks",
    icon: "settingsCard",
    build: (takenNames) => {
      const taken = [...takenNames];
      const header = makeNode("container", "SettingsHeader", taken, { layout: "column" }, "flex flex-col gap-1 border-b border-border pb-4", [
        makeNode("text", "SettingsTitle", taken, { text: "Profile Settings", style: "heading" }, "text-lg font-semibold text-foreground"),
        makeNode("text", "SettingsSubtitle", taken, { text: "Update your personal details and public workspace profile.", style: "muted" }, "text-sm text-muted-foreground"),
      ]);
      const fields = makeNode("container", "SettingsFields", taken, { layout: "column" }, "flex flex-col gap-4", [
        makeNode("container", "DisplayNameField", taken, { layout: "column" }, "flex flex-col gap-1.5", [
          makeNode("text", "DisplayNameLabel", taken, { text: "Display Name", style: "body" }, "text-sm font-medium text-foreground"),
          makeNode("input", "DisplayNameInput", taken, { inputType: "text", placeholder: "Alex Doe", ariaLabel: "Display Name" }, INPUT_CLS),
        ]),
        makeNode("container", "SettingsEmailField", taken, { layout: "column" }, "flex flex-col gap-1.5", [
          makeNode("text", "SettingsEmailLabel", taken, { text: "Email Address", style: "body" }, "text-sm font-medium text-foreground"),
          makeNode("input", "SettingsEmailInput", taken, { inputType: "email", placeholder: "alex@company.com", ariaLabel: "Email Address" }, INPUT_CLS),
        ]),
        makeNode("container", "BioField", taken, { layout: "column" }, "flex flex-col gap-1.5", [
          makeNode("text", "BioLabel", taken, { text: "Bio", style: "body" }, "text-sm font-medium text-foreground"),
          makeNode(
            "input",
            "BioInput",
            taken,
            { inputType: "textarea", rows: "3", placeholder: "Tell your team a bit about yourself...", ariaLabel: "Bio" },
            "flex min-h-20 w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground shadow-xs placeholder:text-muted-foreground outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50",
          ),
        ]),
      ]);
      const footer = makeNode("container", "SettingsFooter", taken, { layout: "row" }, "flex items-center justify-end gap-2 border-t border-border pt-4", [
        makeNode("button", "CancelSettingsBtn", taken, { label: "Cancel", variant: "outline" }, "inline-flex h-9 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-4 text-sm font-medium text-foreground shadow-xs hover:bg-accent"),
        makeNode("button", "SaveSettingsBtn", taken, { label: "Save Changes", variant: "default" }, "inline-flex h-9 cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90"),
      ]);
      return makeNode("container", "SettingsCard", taken, { layout: "column" }, "flex w-full max-w-2xl flex-col gap-5 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", [
        header,
        fields,
        footer,
      ]);
    },
  },
  {
    id: "empty-state",
    name: "Empty State",
    description: "Centered placeholder card with icon, message, and primary action button for empty views.",
    group: "blocks",
    icon: "emptyState",
    build: (takenNames) => {
      const taken = [...takenNames];
      const iconWrap = makeNode("container", "EmptyIconWrap", taken, { layout: "row" }, "flex size-12 items-center justify-center rounded-full bg-muted text-muted-foreground", [
        makeNode("icon", "EmptyIcon", taken, { name: "inbox" }, "size-6"),
      ]);
      return makeNode("container", "EmptyState", taken, { layout: "column" }, "flex w-full flex-col items-center justify-center gap-3 rounded-xl border border-dashed border-border bg-card/50 px-6 py-12 text-center text-card-foreground", [
        iconWrap,
        makeNode("text", "EmptyTitle", taken, { text: "No records yet", style: "heading" }, "text-base font-semibold text-foreground"),
        makeNode("text", "EmptySubtitle", taken, { text: "Get started by creating your first item or importing existing data.", style: "muted" }, "max-w-sm text-sm text-muted-foreground"),
        makeNode(
          "button",
          "EmptyActionBtn",
          taken,
          { label: "Create First Item", variant: "default", icon: "plus" },
          "mt-1 inline-flex h-9 cursor-pointer items-center justify-center gap-1.5 rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90",
        ),
      ]);
    },
  },
];
