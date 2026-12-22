import type { Widget } from "./model";
import { INPUT_CLS, makeModalDialog, makeNode, matchScreenId, type LayoutPatternSpec, type PatternBuildContext } from "./pattern-helpers";

export function buildDataTableCardPattern(taken: string[]): Widget {
  const toolbar = makeNode("container", "TableToolbar", taken, { layout: "row" }, "flex flex-wrap items-center justify-between gap-3 border-b border-border px-5 py-4", [
    makeNode("input", "TableSearchInput", taken, { inputType: "text", placeholder: "Search records...", ariaLabel: "Search records", variable: "TableFilterDraft.SearchQuery" }, `${INPUT_CLS} max-w-xs`),
    makeNode("container", "TableActions", taken, { layout: "row" }, "flex items-center gap-2", [
      makeNode(
        "button",
        "FilterBtn",
        taken,
        { label: "Filter", variant: "outline", icon: "sliders-horizontal", feedbackMessage: "Filter applied." },
        "inline-flex h-9 cursor-pointer items-center justify-center gap-1.5 rounded-md border border-input bg-background px-3 text-xs font-medium text-foreground shadow-xs hover:bg-accent",
      ),
      makeNode(
        "button",
        "AddRecordBtn",
        taken,
        { label: "Add Record", variant: "default", icon: "plus", openDialogId: "add-record-modal" },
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
            ? "inline-flex items-center rounded-full bg-primary/10 px-2 py-0.5 text-xs font-medium text-primary"
            : "inline-flex items-center rounded-full bg-muted px-2 py-0.5 text-xs font-medium text-muted-foreground",
        ),
      ]),
      makeNode("text", `${base}Role`, taken, { text: role, style: "muted" }, "truncate text-muted-foreground"),
      makeNode("text", `${base}Updated`, taken, { text: updated, style: "muted" }, "text-xs text-muted-foreground"),
    ]);
  const footer = makeNode("container", "TableFooter", taken, { layout: "row" }, "flex items-center justify-between gap-3 px-5 py-3 text-xs text-muted-foreground", [
    makeNode("text", "TableSummary", taken, { text: "Showing 1–3 of 12 records", style: "muted" }, "text-xs text-muted-foreground"),
    makeNode("container", "TablePagination", taken, { layout: "row" }, "flex items-center gap-2", [
      makeNode("button", "PrevPageBtn", taken, { label: "Previous", variant: "outline", feedbackMessage: "Showing previous page." }, "inline-flex h-8 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-3 text-xs font-medium text-foreground shadow-xs hover:bg-accent"),
      makeNode("button", "NextPageBtn", taken, { label: "Next", variant: "outline", feedbackMessage: "Showing next page." }, "inline-flex h-8 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-3 text-xs font-medium text-foreground shadow-xs hover:bg-accent"),
    ]),
  ]);
  const addRecordModal = makeModalDialog(
    "AddRecordModal",
    "add-record-modal",
    "Add New Record",
    taken,
    [
      { baseName: "RecordName", label: "Name", placeholder: "e.g. Liam Carter" },
      { baseName: "RecordRole", label: "Role", placeholder: "e.g. Product Manager" },
    ],
    "Add Record",
    "Record added to table.",
  );
  return makeNode("container", "DataTableCard", taken, { layout: "column", tableStyle: "classic", patternId: "data-table-card" }, "flex w-full flex-col overflow-hidden rounded-xl border border-border bg-card text-card-foreground shadow-sm", [
    toolbar,
    head,
    row("TableRow1", "Olivia Martin", "Active", true, "Product Lead", "2h ago"),
    row("TableRow2", "Jackson Lee", "Active", true, "Backend Engineer", "5h ago"),
    row("TableRow3", "Sofia Davis", "Pending", false, "Designer", "1d ago"),
    footer,
    addRecordModal,
  ]);
}

export function buildActivityFeedPattern(taken: string[], ctx?: PatternBuildContext): Widget {
  const activityScreenId = matchScreenId(ctx, ["activity", "log", "analytics"]);
  const header = makeNode("container", "ActivityHeader", taken, { layout: "row" }, "flex items-center justify-between gap-2", [
    makeNode("text", "ActivityTitle", taken, { text: "Recent Activity", style: "heading" }, "text-base font-semibold text-foreground"),
    makeNode("link", "ActivityViewAllLink", taken, { label: "View all", ...(activityScreenId ? { screenId: activityScreenId } : { href: "#" }) }, "text-xs font-medium text-muted-foreground hover:text-foreground"),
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
  return makeNode("container", "ActivityFeed", taken, { layout: "column", patternId: "activity-feed", activityStyle: "classic" }, "flex w-full flex-col gap-3 rounded-xl border border-border bg-card p-5 text-card-foreground shadow-sm", [
    header,
    item("ActivityItem1", "OM", "Olivia deployed v2.4.0 to production", "12 minutes ago"),
    item("ActivityItem2", "JL", "Jackson invited 3 new team members", "2 hours ago"),
    item("ActivityItem3", "SD", "Sofia updated Brand Design Tokens", "Yesterday"),
  ]);
}

export function buildNotificationCenterPattern(taken: string[]): Widget {
  const row = (base: string, iconName: string, title: string, desc: string, time: string) =>
    makeNode("container", base, taken, { layout: "row" }, "flex items-start gap-3 px-4 py-3.5 transition-colors hover:bg-muted/40", [
      makeNode("container", `${base}IconWrap`, taken, { layout: "row" }, "mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary", [
        makeNode("icon", `${base}Icon`, taken, { name: iconName }, "size-4"),
      ]),
      makeNode("container", `${base}Copy`, taken, { layout: "column" }, "flex min-w-0 flex-1 flex-col gap-0.5", [
        makeNode("text", `${base}Title`, taken, { text: title, style: "body" }, "text-sm font-medium text-foreground"),
        makeNode("text", `${base}Desc`, taken, { text: desc, style: "muted" }, "text-xs text-muted-foreground"),
        makeNode("text", `${base}Time`, taken, { text: time, style: "muted" }, "mt-0.5 text-[11px] text-muted-foreground/80"),
      ]),
    ]);
  return makeNode("container", "NotificationCenter", taken, { layout: "column", patternId: "notification-center", notificationStyle: "inbox" }, "inline-flex items-center", [
    row("NotifItem1", "check-circle", "Production deployment succeeded", "v2.4.0 is live across all edge regions.", "2m ago"),
    row("NotifItem2", "alert-triangle", "API rate limit approaching 85%", "Webhook worker is nearing its hourly quota.", "18m ago"),
    row("NotifItem3", "message-square", "Sofia mentioned you in Design Tokens", "Requested review on updated icon weight rules.", "1h ago"),
  ]);
}

export const DASHBOARD_BLOCKS: readonly LayoutPatternSpec[] = [
  {
    id: "signup-screen",
    name: "Sign Up Screen",
    description: "Full-height centered registration page with editable brand logo, password strength checker, confirm password match, and sign-in link.",
    group: "blocks",
    icon: "signupScreen",
    build: (takenNames, ctx) => {
      const taken = [...takenNames];
      const homeScreenId = matchScreenId(ctx, ["dashboard", "overview", "home"]);
      const loginScreenId = matchScreenId(ctx, ["login", "signin"]);
      const brand = makeNode(
        "container",
        "SignupBrand",
        taken,
        { layout: "row", shellRole: "brand", title: "Masih Awam", subtitle: "" },
        "flex items-center justify-center gap-2.5 self-center",
      );
      const header = makeNode("container", "SignupHeader", taken, { layout: "column" }, "flex flex-col gap-1.5 text-center", [
        makeNode("text", "SignupTitle", taken, { text: "Create an account", style: "heading" }, "text-xl font-semibold tracking-tight text-foreground"),
        makeNode("text", "SignupSubtitle", taken, { text: "Enter your information below to get started.", style: "muted" }, "text-sm text-muted-foreground"),
      ]);
      const form = makeNode("container", "SignupForm", taken, { layout: "column" }, "flex flex-col gap-4", [
        makeNode("container", "FullNameField", taken, { layout: "column" }, "flex flex-col gap-1.5", [
          makeNode("text", "FullNameLabel", taken, { text: "Full Name", style: "body" }, "text-sm leading-none font-medium text-foreground"),
          makeNode("input", "FullNameInput", taken, { inputType: "text", placeholder: "Alex Doe", ariaLabel: "Full Name", variable: "SignupFormDraft.FullName" }, INPUT_CLS),
        ]),
        makeNode("container", "SignupEmailField", taken, { layout: "column" }, "flex flex-col gap-1.5", [
          makeNode("text", "SignupEmailLabel", taken, { text: "Email", style: "body" }, "text-sm leading-none font-medium text-foreground"),
          makeNode("input", "SignupEmailInput", taken, { inputType: "email", placeholder: "name@example.com", ariaLabel: "Email", variable: "SignupFormDraft.Email" }, INPUT_CLS),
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
          { label: "Create Account", variant: "default", ...(homeScreenId ? { screenId: homeScreenId } : {}), feedbackMessage: "Account created successfully." },
          "inline-flex h-9 w-full cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90",
        ),
      ]);
      const footer = makeNode("container", "SignupFooter", taken, { layout: "row" }, "flex items-center justify-center gap-1 text-center text-sm text-muted-foreground", [
        makeNode("text", "HaveAccountPrompt", taken, { text: "Already have an account?", style: "muted" }, "text-sm text-muted-foreground"),
        makeNode("link", "SignInLink", taken, { label: "Sign in", ...(loginScreenId ? { screenId: loginScreenId } : {}) }, "text-sm font-medium text-foreground underline underline-offset-4 hover:text-primary"),
      ]);
      const card = makeNode("container", "SignupCard", taken, { layout: "column", dataSlot: "card" }, "flex w-full flex-col gap-6 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", [
        header,
        form,
        footer,
      ]);
      const wrapper = makeNode("container", "SignupWrapper", taken, { layout: "column" }, "flex w-full max-w-sm flex-col gap-6", [
        brand,
        card,
      ]);
      return makeNode(
        "container",
        "SignupScreen",
        taken,
        {
          layout: "column",
          shellRole: "auth-screen",
          authStyle: "centered-card",
          coverTitle: "Build faster with clarity.",
          coverSubtitle: "Design interfaces visually, wire real data and logic, and ship production apps in one click.",
          src: "https://images.unsplash.com/photo-1497366216548-37526070297c?auto=format&fit=crop&w=1400&q=80",
          alt: "Modern workspace interior",
        },
        "flex min-h-screen w-full flex-col items-center justify-center gap-6 bg-muted/40 p-6 md:p-10 text-foreground",
        [wrapper],
      );
    },
  },
  {
    id: "reset-password-screen",
    name: "Reset Password Screen",
    description: "Full-height centered password recovery page with editable brand logo, email field, reset link CTA, and back-to-login link.",
    group: "blocks",
    icon: "resetPasswordScreen",
    build: (takenNames, ctx) => {
      const taken = [...takenNames];
      const loginScreenId = matchScreenId(ctx, ["login", "signin"]);
      const brand = makeNode(
        "container",
        "ResetBrand",
        taken,
        { layout: "row", shellRole: "brand", title: "Masih Awam", subtitle: "" },
        "flex items-center justify-center gap-2.5 self-center",
      );
      const header = makeNode("container", "ResetHeader", taken, { layout: "column" }, "flex flex-col gap-1.5 text-center", [
        makeNode("text", "ResetTitle", taken, { text: "Reset your password", style: "heading" }, "text-xl font-semibold tracking-tight text-foreground"),
        makeNode("text", "ResetSubtitle", taken, { text: "Enter your email address and we'll send you a secure link to reset your password.", style: "muted" }, "text-sm text-muted-foreground"),
      ]);
      const form = makeNode("container", "ResetForm", taken, { layout: "column" }, "flex flex-col gap-4", [
        makeNode("container", "ResetEmailField", taken, { layout: "column" }, "flex flex-col gap-1.5", [
          makeNode("text", "ResetEmailLabel", taken, { text: "Email", style: "body" }, "text-sm leading-none font-medium text-foreground"),
          makeNode("input", "ResetEmailInput", taken, { inputType: "email", placeholder: "name@example.com", ariaLabel: "Email", variable: "ResetPasswordDraft.Email" }, INPUT_CLS),
        ]),
        makeNode(
          "button",
          "SendResetLinkBtn",
          taken,
          { label: "Send reset link", variant: "default", feedbackMessage: "If an account exists for that email, a reset link has been sent." },
          "inline-flex h-9 w-full cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90",
        ),
      ]);
      const footer = makeNode("container", "ResetFooter", taken, { layout: "row" }, "flex items-center justify-center text-center text-sm text-muted-foreground", [
        makeNode("link", "BackToLoginLink", taken, { label: "Back to sign in", ...(loginScreenId ? { screenId: loginScreenId } : { href: "#" }) }, "text-sm font-medium text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"),
      ]);
      const card = makeNode("container", "ResetCard", taken, { layout: "column", dataSlot: "card" }, "flex w-full flex-col gap-6 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", [
        header,
        form,
        footer,
      ]);
      const wrapper = makeNode("container", "ResetWrapper", taken, { layout: "column" }, "flex w-full max-w-sm flex-col gap-6", [
        brand,
        card,
      ]);
      return makeNode(
        "container",
        "ResetPasswordScreen",
        taken,
        {
          layout: "column",
          shellRole: "auth-screen",
          authStyle: "centered-card",
          coverTitle: "Build faster with clarity.",
          coverSubtitle: "Design interfaces visually, wire real data and logic, and ship production apps in one click.",
          src: "https://images.unsplash.com/photo-1497366216548-37526070297c?auto=format&fit=crop&w=1400&q=80",
          alt: "Modern workspace interior",
        },
        "flex min-h-screen w-full flex-col items-center justify-center gap-6 bg-muted/40 p-6 md:p-10 text-foreground",
        [wrapper],
      );
    },
  },
  {
    id: "data-table-card",
    name: "Data Table Card",
    description: "Dashboard table card with search input, filter/add toolbar, 4-column rows, and pagination footer.",
    group: "blocks",
    icon: "dataTableCard",
    build: (takenNames) => buildDataTableCardPattern([...takenNames]),
  },
  {
    id: "modal-dialog",
    name: "Modal Dialog",
    description: "Reusable modal dialog template inheriting the Design System's active modal archetype.",
    group: "blocks",
    icon: "settingsCard",
    build: (takenNames) =>
      makeModalDialog(
        "ModalDialog",
        "modal-dialog",
        "Create Item",
        [...takenNames],
        [
          { baseName: "ItemName", label: "Name", placeholder: "e.g. New Record" },
          { baseName: "ItemNotes", label: "Notes", placeholder: "Optional details..." },
        ],
        "Save",
        "Saved successfully.",
      ),
  },
  {
    id: "activity-feed",
    name: "Recent Activity",
    description: "Dashboard activity feed card with avatar badges, event summaries, and timestamps.",
    group: "blocks",
    icon: "activityFeed",
    build: (takenNames, ctx) => buildActivityFeedPattern([...takenNames], ctx),
  },
  {
    id: "notification-center",
    name: "Notification Center",
    description: "Bell icon trigger with unread badge that opens an icon-based notification popover (All/Unread tabs & Mark all as read).",
    group: "blocks",
    icon: "notificationCenter",
    build: (takenNames) => buildNotificationCenterPattern([...takenNames]),
  },
  {
    id: "settings-card",
    name: "Settings",
    description: "Full-width multi-section workspace settings with 3 layout styles (grouped sidebar + sub-tabs, horizontal tabs, split rows), notification toggles, and danger zone.",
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
          makeNode("input", "DisplayNameInput", taken, { inputType: "text", placeholder: "Alex Doe", ariaLabel: "Display Name", variable: "ProfileSettingsDraft.DisplayName" }, INPUT_CLS),
        ]),
        makeNode("container", "SettingsEmailField", taken, { layout: "column" }, "flex flex-col gap-1.5", [
          makeNode("text", "SettingsEmailLabel", taken, { text: "Email Address", style: "body" }, "text-sm font-medium text-foreground"),
          makeNode("input", "SettingsEmailInput", taken, { inputType: "email", placeholder: "alex@company.com", ariaLabel: "Email Address", variable: "ProfileSettingsDraft.Email" }, INPUT_CLS),
        ]),
        makeNode("container", "BioField", taken, { layout: "column" }, "flex flex-col gap-1.5", [
          makeNode("text", "BioLabel", taken, { text: "Bio", style: "body" }, "text-sm font-medium text-foreground"),
          makeNode(
            "input",
            "BioInput",
            taken,
            { inputType: "textarea", rows: "3", placeholder: "Tell your team a bit about yourself...", ariaLabel: "Bio", variable: "ProfileSettingsDraft.Bio" },
            "flex min-h-20 w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground shadow-xs placeholder:text-muted-foreground outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50",
          ),
        ]),
      ]);
      const footer = makeNode("container", "SettingsFooter", taken, { layout: "row" }, "flex items-center justify-end gap-2 border-t border-border pt-4", [
        makeNode("button", "CancelSettingsBtn", taken, { label: "Cancel", variant: "outline", feedbackMessage: "Changes discarded." }, "inline-flex h-9 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-4 text-sm font-medium text-foreground shadow-xs hover:bg-accent"),
        makeNode("button", "SaveSettingsBtn", taken, { label: "Save Changes", variant: "default", feedbackMessage: "Settings saved successfully." }, "inline-flex h-9 cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90"),
      ]);
      return makeNode("container", "SettingsCard", taken, { layout: "column", patternId: "settings-card", settingsStyle: "nested-sidebar", tabs: "Profile, Notifications, Security" }, "w-full", [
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
      const createModal = makeModalDialog(
        "CreateItemModal",
        "create-first-item-modal",
        "Create First Item",
        taken,
        [{ baseName: "FirstItemName", label: "Item Name", placeholder: "Enter name..." }],
        "Create Item",
        "First item created!",
      );
      return makeNode("container", "EmptyState", taken, { layout: "column", patternId: "empty-state", emptyStyle: "dashed-centered" }, "flex w-full flex-col items-center justify-center gap-3 rounded-xl border border-dashed border-border bg-card/50 px-6 py-12 text-center text-card-foreground", [
        iconWrap,
        makeNode("text", "EmptyTitle", taken, { text: "No records yet", style: "heading" }, "text-base font-semibold text-foreground"),
        makeNode("text", "EmptySubtitle", taken, { text: "Get started by creating your first item or importing existing data.", style: "muted" }, "max-w-sm text-sm text-muted-foreground"),
        makeNode(
          "button",
          "EmptyActionBtn",
          taken,
          { label: "Create First Item", variant: "default", icon: "plus", openDialogId: "create-first-item-modal" },
          "mt-1 inline-flex h-9 cursor-pointer items-center justify-center gap-1.5 rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90",
        ),
        createModal,
      ]);
    },
  },
];
