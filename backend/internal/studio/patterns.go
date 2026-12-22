package studio

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// PatternMeta describes a built-in Studio UI template/pattern available in AddItemDrawer and MCP.
type PatternMeta struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Group       string `json:"group"`
	Description string `json:"description"`
}

// PatternCatalog returns the built-in Studio layout and block templates.
func PatternCatalog() []PatternMeta {
	return []PatternMeta{
		{ID: "dashboard-page", Name: "Dashboard Page", Group: "blocks", Description: "Full-height dashboard shell with editable logo, collapsible sidebar, nav buttons, theme toggle, and user logout menu."},
		{ID: "sidebar", Name: "Sidebar", Group: "blocks", Description: "Reusable dashboard sidebar with editable brand logo, left-aligned navigation buttons, and user profile menu."},
		{ID: "topbar", Name: "Top Bar", Group: "blocks", Description: "App shell top bar with 4 styles (classic, ⌘K search, env pill, floating)."},
		{ID: "user-profile", Name: "User Profile", Group: "blocks", Description: "Interactive user profile trigger and account popover menu with 4 customizable styles."},
		{ID: "login-screen", Name: "Login Screen", Group: "blocks", Description: "Full-height centered login page with editable brand logo, email/password fields, SSO button, and sign-up link."},
		{ID: "signup-screen", Name: "Sign Up Screen", Group: "blocks", Description: "Full-height centered registration page with editable brand logo, password fields, and sign-in link."},
		{ID: "reset-password-screen", Name: "Reset Password Screen", Group: "blocks", Description: "Full-height centered password recovery page with editable brand logo, email field, reset link button, and back-to-login link."},
		{ID: "page-header", Name: "Page Header", Group: "blocks", Description: "Title, subtitle, and primary/secondary action buttons."},
		{ID: "stat-cards", Name: "KPI Stat Cards", Group: "blocks", Description: "Three-column row of KPI metric cards."},
		{ID: "data-table-card", Name: "Data Table Card", Group: "blocks", Description: "Dashboard table card with search input, toolbar, rows, and pagination."},
		{ID: "activity-feed", Name: "Recent Activity", Group: "blocks", Description: "Dashboard activity feed card with avatar badges, event summaries, and timestamps."},
		{ID: "notification-center", Name: "Notification Center", Group: "blocks", Description: "Bell icon trigger with unread badge that opens an icon-based notification popover (All/Unread tabs & Mark all as read)."},
		{ID: "settings-card", Name: "Settings", Group: "blocks", Description: "Full-width multi-section workspace settings with 3 layout styles (grouped sidebar + sub-tabs, horizontal tabs, split rows), notification toggles, and danger zone."},
		{ID: "empty-state", Name: "Empty State", Group: "blocks", Description: "Centered placeholder card with icon, message, and primary action button."},
		{ID: "cols-2", Name: "2 Columns", Group: "patterns", Description: "Responsive two-column flex container."},
		{ID: "cols-3", Name: "3 Columns", Group: "patterns", Description: "Responsive three-column flex container."},
		{ID: "cols-4", Name: "4 Columns", Group: "patterns", Description: "Responsive four-column flex container."},
		{ID: "site-header", Name: "Navigation Bar", Group: "blocks", Description: "Responsive marketing navbar with brand logo, navigation links, and CTA buttons."},
		{ID: "hero-section", Name: "Hero Section", Group: "blocks", Description: "Marketing hero section with headline, subcopy, and primary/secondary CTAs."},
		{ID: "logo-cloud", Name: "Logo Cloud", Group: "blocks", Description: "Social proof logo strip, marquee, or grid of trusted partner and customer brands."},
		{ID: "feature-grid", Name: "Feature Grid", Group: "blocks", Description: "Three-column feature cards with icons, headings, and descriptions."},
		{ID: "pricing-section", Name: "Pricing Section", Group: "blocks", Description: "Three-tier SaaS pricing comparison with highlighted Pro plan."},
		{ID: "cta-banner", Name: "CTA Banner", Group: "blocks", Description: "Conversion call-to-action card with headline, copy, and action buttons."},
		{ID: "site-footer", Name: "Site Footer", Group: "blocks", Description: "Multi-column website footer with brand logo and copyright bar."},
	}
}

// CollectWidgetNames returns all widget names currently present in a widget tree.
func CollectWidgetNames(widgets []map[string]any) []string {
	var names []string
	var walk func(items []map[string]any)
	walk = func(items []map[string]any) {
		for _, w := range items {
			if name := strField(w, "name"); name != "" {
				names = append(names, name)
			}
			walk(sliceOfMaps(w["children"]))
		}
	}
	walk(widgets)
	return names
}

// CollectNamedWidgets returns a map of widget name -> widget ID across a subtree.
func CollectNamedWidgets(root map[string]any) map[string]string {
	out := map[string]string{}
	var walk func(w map[string]any)
	walk = func(w map[string]any) {
		if w == nil {
			return
		}
		if name, id := strField(w, "name"), strField(w, "id"); name != "" && id != "" {
			out[name] = id
		}
		for _, child := range sliceOfMaps(w["children"]) {
			walk(child)
		}
	}
	walk(root)
	return out
}

func uniquePatternName(base string, taken map[string]bool) string {
	if !taken[base] {
		taken[base] = true
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s%d", base, i)
		if !taken[cand] {
			taken[cand] = true
			return cand
		}
	}
}

func pNode(wtype, baseName string, taken map[string]bool, props map[string]string, classes string, children ...map[string]any) map[string]any {
	if props == nil {
		props = map[string]string{}
	}
	kids := make([]any, 0, len(children))
	for _, c := range children {
		if c != nil {
			kids = append(kids, c)
		}
	}
	return map[string]any{
		"id":       uuid.NewString(),
		"type":     wtype,
		"name":     uniquePatternName(baseName, taken),
		"props":    props,
		"classes":  classes,
		"children": kids,
	}
}

func q(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

const patternInputCls = "flex h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs transition-colors placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"

// BuildPatternWidget instantiates a built-in Studio pattern widget tree by ID.
func BuildPatternWidget(patternID string, existingNames []string, defaultScreenID string) (map[string]any, error) {
	id := strings.TrimSpace(strings.ToLower(patternID))
	if id == "app-shell" {
		id = "dashboard-page"
	}
	taken := make(map[string]bool, len(existingNames)+32)
	for _, n := range existingNames {
		taken[n] = true
	}

	var root map[string]any
	switch id {
	case "cols-2", "cols-3", "cols-4":
		n := 2
		rootName := "TwoColumns"
		switch id {
		case "cols-3":
			n, rootName = 3, "ThreeColumns"
		case "cols-4":
			n, rootName = 4, "FourColumns"
		}
		cols := make([]map[string]any, 0, n)
		for i := 1; i <= n; i++ {
			colName := fmt.Sprintf("Column%d", i)
			if n == 2 && i == 1 {
				colName = "LeftColumn"
			} else if n == 2 && i == 2 {
				colName = "RightColumn"
			}
			cols = append(cols, pNode("container", colName, taken, map[string]string{"layout": "column"}, "flex min-h-24 min-w-0 flex-1 flex-col gap-3 rounded-lg border border-dashed border-border bg-card p-4 text-card-foreground"))
		}
		return pNode("container", rootName, taken, map[string]string{"layout": "row"}, "flex w-full flex-row flex-wrap gap-4", cols...), nil

	case "dashboard-page":
		root = buildDashboardPagePattern(taken, defaultScreenID)
	case "sidebar":
		root = buildSidebarPattern(taken, defaultScreenID, false)
	case "topbar":
		root = buildTopBarPattern(taken)
	case "user-profile":
		root = buildUserProfilePattern(taken, false, defaultScreenID)
	case "login-screen":
		root = buildLoginScreenPattern(taken, defaultScreenID)
	case "signup-screen":
		root = buildSignupScreenPattern(taken, defaultScreenID)
	case "reset-password-screen":
		root = buildResetPasswordScreenPattern(taken, defaultScreenID)
	case "page-header":
		root = buildPageHeaderPattern(taken)
	case "stat-cards":
		root = buildStatCardsPattern(taken)
	case "data-table-card":
		root = buildDataTableCardPattern(taken)
	case "modal-dialog":
		root = pModalDialog(taken, "modal-dialog", "Create Item", "Fill in the details below.", "Save", "Saved successfully.")
	case "activity-feed":
		root = buildActivityFeedPattern(taken)
	case "notification-center":
		root = buildNotificationCenterPattern(taken)
	case "settings-card":
		root = buildSettingsCardPattern(taken)
	case "empty-state":
		root = buildEmptyStatePattern(taken)
	case "site-header", "hero-section", "logo-cloud", "feature-grid", "pricing-section", "cta-banner", "site-footer":
		root = buildMarketingPattern(id, taken, defaultScreenID)
	default:
		return nil, fmt.Errorf("unknown patternId %q: read workspace://catalogs/patterns for valid built-in templates", patternID)
	}
	if props, ok := root["props"].(map[string]string); ok {
		props["patternId"] = id
	}
	return root, nil
}

func pModalDialog(taken map[string]bool, domID, title, desc, submitLabel, feedbackMsg string) map[string]any {
	content := pNode("container", "ModalContent", taken, map[string]string{"layout": "column"}, "flex flex-col gap-3 px-5 py-4",
		pNode("text", "ModalDesc", taken, map[string]string{"text": q(desc), "style": "muted"}, "text-sm text-muted-foreground"),
	)
	footer := pNode("container", "ModalFooter", taken, map[string]string{"layout": "row"}, "flex items-center justify-end gap-2 border-t border-border bg-muted/30 px-5 py-3.5",
		pNode("button", "ModalCancelBtn", taken, map[string]string{"label": q("Cancel"), "variant": "outline", "closeDialogId": domID}, "inline-flex h-9 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-4 text-sm font-medium text-foreground shadow-xs hover:bg-accent"),
		pNode("button", "ModalSubmitBtn", taken, map[string]string{"label": q(submitLabel), "variant": "default", "closeDialogId": domID, "feedbackMessage": feedbackMsg}, "inline-flex h-9 cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90"),
	)
	return pNode("dialog", "PatternDialog", taken, map[string]string{
		"domId":       domID,
		"title":       q(title),
		"description": q(desc),
		"patternId":   "modal-dialog",
	}, "", content, footer)
}

func buildUserProfilePattern(taken map[string]bool, inSidebar bool, defaultScreenID string) map[string]any {
	cls := "inline-flex w-fit max-w-64"
	if inSidebar {
		cls = "mt-auto border-t border-border p-3"
	}
	props := map[string]string{
		"layout":       "row",
		"shellRole":    "user-menu",
		"patternId":    "user-profile",
		"name":         q("Alex Doe"),
		"email":        q("alex@company.com"),
		"role":         q("Admin"),
		"profileStyle": "compact-card",
	}
	if defaultScreenID != "" {
		props["accountScreenId"] = defaultScreenID
		props["settingsScreenId"] = defaultScreenID
	}
	return pNode("container", "UserProfile", taken, props, cls)
}

func buildSidebarPattern(taken map[string]bool, defaultScreenID string, collapseOnMobile bool) map[string]any {
	navBtn := func(name, label, icon string, active bool) map[string]any {
		props := map[string]string{
			"label":           q(label),
			"icon":            q(icon),
			"navItem":         "true",
			"variant":         "ghost",
			"feedbackMessage": fmt.Sprintf("Navigated to %s.", label),
		}
		if active {
			props["variant"] = "secondary"
		}
		if defaultScreenID != "" {
			props["screenId"] = defaultScreenID
		}
		cls := "flex w-full cursor-pointer items-center justify-start gap-2.5 rounded-md px-2.5 py-2 text-left text-sm text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground"
		if active {
			cls = "flex w-full cursor-pointer items-center justify-start gap-2.5 rounded-md bg-accent px-2.5 py-2 text-left text-sm font-medium text-accent-foreground transition-colors"
		}
		return pNode("button", name, taken, props, cls)
	}
	brand := pNode("container", "AppBrand", taken, map[string]string{"layout": "row", "shellRole": "brand", "title": "Masih Awam", "subtitle": "Workspace"}, "flex h-14 items-center gap-2.5 border-b border-border px-4")
	nav := pNode("container", "SidebarNav", taken, map[string]string{"layout": "column"}, "flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto p-3",
		pNode("text", "NavSectionLabel", taken, map[string]string{"text": q("Platform"), "style": "muted"}, "px-2.5 pt-1 pb-1 text-[11px] font-medium tracking-wider text-muted-foreground uppercase"),
		navBtn("NavOverview", "Overview", "layout-dashboard", true),
		navBtn("NavAnalytics", "Analytics", "bar-chart-3", false),
		navBtn("NavCustomers", "Customers", "users", false),
		navBtn("NavSettings", "Settings", "settings", false),
	)
	footer := buildUserProfilePattern(taken, true, defaultScreenID)
	sidebarCls := "flex h-dvh sticky top-0 self-start w-60 shrink-0 flex-col overflow-y-auto border-r border-border bg-card text-card-foreground"
	if collapseOnMobile {
		sidebarCls = "hidden md:flex md:sticky md:top-0 md:h-dvh md:self-start w-60 shrink-0 flex-col overflow-y-auto border-r border-border bg-card text-card-foreground"
	}
	return pNode("container", "Sidebar", taken, map[string]string{"layout": "column", "shellRole": "sidebar", "sidebarStyle": "classic", "patternId": "sidebar"}, sidebarCls, brand, nav, footer)
}

func buildTopBarPattern(taken map[string]bool) map[string]any {
	topLeft := pNode("container", "TopBarLeft", taken, map[string]string{"layout": "row"}, "flex items-center gap-2.5",
		pNode("button", "SidebarToggleBtn", taken, map[string]string{"label": q(""), "icon": q("panel-left"), "variant": "outline", "ariaLabel": q("Toggle sidebar"), "sidebarToggle": "true"}, "inline-flex size-8 items-center justify-center rounded-md border border-border bg-background text-foreground shadow-xs transition-colors hover:bg-accent hover:text-accent-foreground"),
		pNode("container", "TopBarDivider", taken, map[string]string{"layout": "column"}, "h-4 w-px bg-border"),
		pNode("text", "PageTitle", taken, map[string]string{"text": q("Dashboard"), "style": "heading", "shellRole": "page-title"}, "text-sm font-semibold tracking-tight text-foreground"),
	)
	topActions := pNode("container", "TopBarActions", taken, map[string]string{"layout": "row"}, "flex items-center gap-2",
		buildNotificationCenterPattern(taken),
		pNode("button", "ThemeToggleBtn", taken, map[string]string{"label": q(""), "icon": q("sun-moon"), "variant": "outline", "ariaLabel": q("Toggle theme"), "themeToggle": "true"}, "inline-flex size-8 items-center justify-center rounded-md border border-border bg-background text-foreground shadow-xs transition-colors hover:bg-accent hover:text-accent-foreground"),
	)
	return pNode("container", "TopBar", taken, map[string]string{
		"layout":            "row",
		"shellRole":         "topbar",
		"topbarStyle":       "classic",
		"searchPlaceholder": q("Search anything..."),
		"envBadge":          q("Production"),
		"patternId":         "topbar",
	}, "flex h-14 shrink-0 items-center justify-between gap-3 border-b border-border bg-background px-4", topLeft, topActions)
}

func buildDashboardPagePattern(taken map[string]bool, defaultScreenID string) map[string]any {
	sidebar := buildSidebarPattern(taken, defaultScreenID, true)
	header := buildTopBarPattern(taken)
	overviewHeader := buildPageHeaderPattern(taken)
	overviewStats := buildStatCardsPattern(taken)
	overviewSplit := pNode("container", "OverviewSplit", taken, map[string]string{"layout": "grid"}, "grid w-full grid-cols-1 items-start gap-6 xl:grid-cols-3",
		pNode("container", "OverviewTableCol", taken, map[string]string{"layout": "column"}, "min-w-0 xl:col-span-2", buildDataTableCardPattern(taken)),
		pNode("container", "OverviewActivityCol", taken, map[string]string{"layout": "column"}, "min-w-0 xl:col-span-1", buildActivityFeedPattern(taken)),
	)
	main := pNode("container", "MainContent", taken, map[string]string{"layout": "column", "domId": "overview"}, "flex flex-1 flex-col gap-6 p-6", overviewHeader, overviewStats, overviewSplit)
	body := pNode("container", "ShellBody", taken, map[string]string{"layout": "column"}, "flex min-w-0 flex-1 flex-col bg-background", header, main)
	return pNode("container", "DashboardPage", taken, map[string]string{"layout": "row", "shellRole": "shell"}, "flex min-h-screen w-full overflow-x-clip bg-background text-foreground", sidebar, body)
}

func buildLoginScreenPattern(taken map[string]bool, defaultScreenID string) map[string]any {
	brand := pNode("container", "LoginBrand", taken, map[string]string{"layout": "row", "shellRole": "brand", "title": "Masih Awam", "subtitle": ""}, "flex items-center justify-center gap-2.5 self-center")
	hdr := pNode("container", "LoginHeader", taken, map[string]string{"layout": "column"}, "flex flex-col gap-1.5 text-center",
		pNode("text", "LoginTitle", taken, map[string]string{"text": q("Welcome back"), "style": "heading"}, "text-xl font-semibold tracking-tight text-foreground"),
		pNode("text", "LoginSubtitle", taken, map[string]string{"text": q("Enter your email below to sign in to your account."), "style": "muted"}, "text-sm text-muted-foreground"),
	)
	emailField := pNode("container", "EmailField", taken, map[string]string{"layout": "column"}, "flex flex-col gap-1.5",
		pNode("text", "EmailLabel", taken, map[string]string{"text": q("Email"), "style": "body"}, "text-sm leading-none font-medium text-foreground"),
		pNode("input", "EmailInput", taken, map[string]string{"inputType": "email", "placeholder": q("name@example.com"), "ariaLabel": q("Email"), "variable": "LoginFormDraft.Email"}, patternInputCls),
	)
	forgotProps := map[string]string{"label": q("Forgot password?"), "href": "#"}
	if defaultScreenID != "" {
		forgotProps["screenId"] = defaultScreenID
	}
	passLabelRow := pNode("container", "PasswordLabelRow", taken, map[string]string{"layout": "row"}, "flex items-center justify-between gap-2",
		pNode("text", "PasswordLabel", taken, map[string]string{"text": q("Password"), "style": "body"}, "text-sm leading-none font-medium text-foreground"),
		pNode("link", "ForgotPasswordLink", taken, forgotProps, "text-xs font-medium text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"),
	)
	passField := pNode("container", "PasswordField", taken, map[string]string{"layout": "column"}, "flex flex-col gap-1.5",
		passLabelRow,
		pNode("input", "PasswordInput", taken, map[string]string{"inputType": "password", "placeholder": q("••••••••"), "ariaLabel": q("Password"), "variable": "LoginFormDraft.Password"}, patternInputCls),
	)
	signInProps := map[string]string{"label": q("Sign in"), "variant": "default", "feedbackMessage": "Signed in successfully."}
	if defaultScreenID != "" {
		signInProps["screenId"] = defaultScreenID
	}
	form := pNode("container", "LoginForm", taken, map[string]string{"layout": "column"}, "flex flex-col gap-4",
		emailField,
		passField,
		pNode("button", "SignInBtn", taken, signInProps, "inline-flex h-9 w-full cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90"),
	)
	card := pNode("container", "LoginCard", taken, map[string]string{"layout": "column", "dataSlot": "card"}, "flex w-full flex-col gap-6 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", hdr, form)
	wrap := pNode("container", "LoginWrapper", taken, map[string]string{"layout": "column"}, "flex w-full max-w-sm flex-col gap-6", brand, card)
	return pNode("container", "LoginScreen", taken, map[string]string{
		"layout":        "column",
		"shellRole":     "auth-screen",
		"authStyle":     "centered-card",
		"coverTitle":    q("Build faster with clarity."),
		"coverSubtitle": q("Design interfaces visually, wire real data and logic, and ship production apps in one click."),
		"src":           "https://images.unsplash.com/photo-1497366216548-37526070297c?auto=format&fit=crop&w=1400&q=80",
		"alt":           q("Modern workspace interior"),
	}, "flex min-h-screen w-full flex-col items-center justify-center gap-6 bg-muted/40 p-6 md:p-10 text-foreground", wrap)
}

func buildSignupScreenPattern(taken map[string]bool, defaultScreenID string) map[string]any {
	brand := pNode("container", "SignUpBrand", taken, map[string]string{"layout": "row", "shellRole": "brand", "title": "Masih Awam", "subtitle": ""}, "flex items-center justify-center gap-2.5 self-center")
	hdr := pNode("container", "SignUpHeader", taken, map[string]string{"layout": "column"}, "flex flex-col gap-1.5 text-center",
		pNode("text", "SignUpTitle", taken, map[string]string{"text": q("Create an account"), "style": "heading"}, "text-xl font-semibold tracking-tight text-foreground"),
		pNode("text", "SignUpSubtitle", taken, map[string]string{"text": q("Enter your details below to get started."), "style": "muted"}, "text-sm text-muted-foreground"),
	)
	createProps := map[string]string{"label": q("Create account"), "variant": "default", "feedbackMessage": "Account created successfully."}
	if defaultScreenID != "" {
		createProps["screenId"] = defaultScreenID
	}
	form := pNode("container", "SignUpForm", taken, map[string]string{"layout": "column"}, "flex flex-col gap-4",
		pNode("input", "FullNameInput", taken, map[string]string{"label": q("Full Name"), "placeholder": q("Alex Doe"), "variable": "SignupFormDraft.FullName"}, patternInputCls),
		pNode("input", "EmailInput", taken, map[string]string{"label": q("Email"), "inputType": "email", "placeholder": q("name@example.com"), "variable": "SignupFormDraft.Email"}, patternInputCls),
		pNode("input", "PasswordInput", taken, map[string]string{"label": q("Password"), "inputType": "password", "placeholder": q("••••••••"), "variable": "SignupFormDraft.Password"}, patternInputCls),
		pNode("button", "CreateAccountBtn", taken, createProps, "inline-flex h-9 w-full cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90"),
	)
	card := pNode("container", "SignUpCard", taken, map[string]string{"layout": "column", "dataSlot": "card"}, "flex w-full flex-col gap-6 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", hdr, form)
	wrap := pNode("container", "SignUpWrapper", taken, map[string]string{"layout": "column"}, "flex w-full max-w-sm flex-col gap-6", brand, card)
	return pNode("container", "SignUpScreen", taken, map[string]string{
		"layout":        "column",
		"shellRole":     "auth-screen",
		"authStyle":     "centered-card",
		"coverTitle":    q("Build faster with clarity."),
		"coverSubtitle": q("Design interfaces visually, wire real data and logic, and ship production apps in one click."),
		"src":           "https://images.unsplash.com/photo-1497366216548-37526070297c?auto=format&fit=crop&w=1400&q=80",
		"alt":           q("Modern workspace interior"),
	}, "flex min-h-screen w-full flex-col items-center justify-center gap-6 bg-muted/40 p-6 md:p-10 text-foreground", wrap)
}

func buildResetPasswordScreenPattern(taken map[string]bool, defaultScreenID string) map[string]any {
	brand := pNode("container", "ResetBrand", taken, map[string]string{"layout": "row", "shellRole": "brand", "title": "Masih Awam", "subtitle": ""}, "flex items-center justify-center gap-2.5 self-center")
	hdr := pNode("container", "ResetHeader", taken, map[string]string{"layout": "column"}, "flex flex-col gap-1.5 text-center",
		pNode("text", "ResetTitle", taken, map[string]string{"text": q("Reset your password"), "style": "heading"}, "text-xl font-semibold tracking-tight text-foreground"),
		pNode("text", "ResetSubtitle", taken, map[string]string{"text": q("Enter your email address and we'll send you a secure link to reset your password."), "style": "muted"}, "text-sm text-muted-foreground"),
	)
	emailField := pNode("container", "ResetEmailField", taken, map[string]string{"layout": "column"}, "flex flex-col gap-1.5",
		pNode("text", "ResetEmailLabel", taken, map[string]string{"text": q("Email"), "style": "body"}, "text-sm leading-none font-medium text-foreground"),
		pNode("input", "ResetEmailInput", taken, map[string]string{"inputType": "email", "placeholder": q("name@example.com"), "ariaLabel": q("Email"), "variable": "ResetPasswordDraft.Email"}, patternInputCls),
	)
	form := pNode("container", "ResetForm", taken, map[string]string{"layout": "column"}, "flex flex-col gap-4",
		emailField,
		pNode("button", "SendResetLinkBtn", taken, map[string]string{"label": q("Send reset link"), "variant": "default", "feedbackMessage": "If an account exists for that email, a reset link has been sent."}, "inline-flex h-9 w-full cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90"),
	)
	linkProps := map[string]string{"label": q("Back to sign in"), "href": "#"}
	if defaultScreenID != "" {
		linkProps["screenId"] = defaultScreenID
	}
	footer := pNode("container", "ResetFooter", taken, map[string]string{"layout": "row"}, "flex items-center justify-center text-center text-sm text-muted-foreground",
		pNode("link", "BackToLoginLink", taken, linkProps, "text-sm font-medium text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"),
	)
	card := pNode("container", "ResetCard", taken, map[string]string{"layout": "column", "dataSlot": "card"}, "flex w-full flex-col gap-6 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", hdr, form, footer)
	wrap := pNode("container", "ResetWrapper", taken, map[string]string{"layout": "column"}, "flex w-full max-w-sm flex-col gap-6", brand, card)
	return pNode("container", "ResetPasswordScreen", taken, map[string]string{
		"layout":        "column",
		"shellRole":     "auth-screen",
		"authStyle":     "centered-card",
		"coverTitle":    q("Build faster with clarity."),
		"coverSubtitle": q("Design interfaces visually, wire real data and logic, and ship production apps in one click."),
		"src":           "https://images.unsplash.com/photo-1497366216548-37526070297c?auto=format&fit=crop&w=1400&q=80",
		"alt":           q("Modern workspace interior"),
	}, "flex min-h-screen w-full flex-col items-center justify-center gap-6 bg-muted/40 p-6 md:p-10 text-foreground", wrap)
}

func buildPageHeaderPattern(taken map[string]bool) map[string]any {
	left := pNode("container", "HeaderCopy", taken, map[string]string{"layout": "column"}, "flex flex-col gap-1",
		pNode("text", "Heading", taken, map[string]string{"text": q("Projects"), "style": "heading"}, "text-2xl font-bold tracking-tight text-foreground"),
		pNode("text", "Subheading", taken, map[string]string{"text": q("Manage your active deployments and team settings."), "style": "muted"}, "text-sm text-muted-foreground"),
	)
	acts := pNode("container", "HeaderActions", taken, map[string]string{"layout": "row"}, "flex items-center gap-2",
		pNode("button", "SecondaryActionBtn", taken, map[string]string{"label": q("Export"), "variant": "outline", "feedbackMessage": "Export started."}, "inline-flex h-9 items-center justify-center rounded-md border border-input bg-background px-4 text-sm font-medium text-foreground shadow-xs hover:bg-accent"),
		pNode("button", "PrimaryActionBtn", taken, map[string]string{"label": q("Create"), "variant": "default", "icon": q("plus"), "openDialogId": "page-header-modal"}, "inline-flex h-9 items-center justify-center gap-1.5 rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90"),
	)
	modal := pModalDialog(taken, "page-header-modal", "Create Record", "Fill in the details for your new record.", "Create", "Record created successfully.")
	return pNode("container", "PageHeader", taken, map[string]string{
		"layout":      "row",
		"shellRole":   "page-header",
		"headerStyle": "classic",
		"breadcrumb":  q("Workspace / Projects"),
		"statusBadge": q("12 Active"),
		"tabs":        q("Overview, Active, Archived, Settings"),
		"src":         q("https://images.unsplash.com/photo-1497366811353-6870744d04b2?auto=format&fit=crop&w=1400&q=80"),
		"alt":         q("Workspace cover banner"),
	}, "flex w-full flex-wrap items-center justify-between gap-4 border-b border-border pb-4", left, acts, modal)
}

func buildStatCardsPattern(taken map[string]bool) map[string]any {
	stat := func(base, label, val, delta string) map[string]any {
		return pNode("container", base, taken, map[string]string{"layout": "column", "dataSlot": "card"}, "flex flex-col gap-1.5 rounded-xl border border-border bg-card p-5 text-card-foreground shadow-sm",
			pNode("text", base+"Label", taken, map[string]string{"text": q(label), "style": "muted"}, "text-xs font-medium text-muted-foreground"),
			pNode("text", base+"Value", taken, map[string]string{"text": q(val), "style": "heading"}, "text-2xl font-bold tracking-tight tabular-nums text-foreground"),
			pNode("text", base+"Delta", taken, map[string]string{"text": q(delta), "style": "muted"}, "text-xs text-muted-foreground"),
		)
	}
	return pNode("container", "StatCardsRow", taken, map[string]string{"layout": "grid", "shellRole": "stat-cards", "statCardStyle": "classic"}, "grid w-full grid-cols-1 gap-4 md:grid-cols-3",
		stat("StatCard1", "Total Revenue", "$45,231.89", "+20.1% from last month"),
		stat("StatCard2", "Active Users", "+2,350", "+180.1% from last month"),
		stat("StatCard3", "Conversion Rate", "12.4%", "+2.4% from last month"),
	)
}

func buildDataTableCardPattern(taken map[string]bool) map[string]any {
	toolbar := pNode("container", "TableToolbar", taken, map[string]string{"layout": "row"}, "flex flex-wrap items-center justify-between gap-2",
		pNode("input", "TableSearchInput", taken, map[string]string{"placeholder": q("Search records..."), "ariaLabel": q("Search records"), "variable": "TableFilterDraft.SearchQuery"}, "flex h-9 w-full max-w-xs rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"),
		pNode("container", "TableToolbarActions", taken, map[string]string{"layout": "row"}, "flex items-center gap-2",
			pNode("button", "FilterBtn", taken, map[string]string{"label": q("Filter"), "variant": "outline", "icon": q("sliders-horizontal"), "feedbackMessage": "Filter applied."}, "inline-flex h-9 cursor-pointer items-center justify-center gap-1.5 rounded-md border border-input bg-background px-3 text-sm font-medium text-foreground shadow-xs hover:bg-accent"),
			pNode("button", "AddRecordBtn", taken, map[string]string{"label": q("Add Record"), "variant": "default", "icon": q("plus"), "openDialogId": "add-record-modal"}, "inline-flex h-9 cursor-pointer items-center justify-center gap-1.5 rounded-md bg-primary px-3 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90"),
		),
	)
	pagination := pNode("container", "TablePagination", taken, map[string]string{"layout": "row"}, "flex items-center justify-between gap-2 pt-1",
		pNode("text", "PaginationSummary", taken, map[string]string{"text": q("Showing 1–10 of 48 records"), "style": "muted"}, "text-xs text-muted-foreground"),
		pNode("container", "PaginationButtons", taken, map[string]string{"layout": "row"}, "flex items-center gap-2",
			pNode("button", "PrevPageBtn", taken, map[string]string{"label": q("Previous"), "variant": "outline", "feedbackMessage": "Page updated."}, "inline-flex h-8 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-3 text-xs font-medium text-foreground shadow-xs hover:bg-accent"),
			pNode("button", "NextPageBtn", taken, map[string]string{"label": q("Next"), "variant": "outline", "feedbackMessage": "Page updated."}, "inline-flex h-8 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-3 text-xs font-medium text-foreground shadow-xs hover:bg-accent"),
		),
	)
	modal := pModalDialog(taken, "add-record-modal", "Add Record", "Enter details for the new table record.", "Add record", "Record added to table.")
	cellCls := "flex-1 truncate text-sm text-foreground"
	headCls := "flex-1 truncate text-xs font-medium text-muted-foreground"
	rowCls := "flex items-center gap-3 border-b border-border px-1 py-2.5"
	tableRow := func(name string, cells ...string) map[string]any {
		kids := make([]map[string]any, 0, len(cells))
		for i, c := range cells {
			kids = append(kids, pNode("text", fmt.Sprintf("%sCell%d", name, i+1), taken, map[string]string{"text": q(c)}, cellCls))
		}
		return pNode("container", name, taken, map[string]string{"layout": "row"}, rowCls, kids...)
	}
	headKids := make([]map[string]any, 0, 3)
	for i, c := range []string{"Code", "Name", "Status"} {
		headKids = append(headKids, pNode("text", fmt.Sprintf("TableHeadCell%d", i+1), taken, map[string]string{"text": q(c), "style": "muted"}, headCls))
	}
	dataTable := pNode("container", "DataTable", taken, map[string]string{"layout": "column"}, "flex w-full flex-col",
		pNode("container", "TableHead", taken, map[string]string{"layout": "row"}, "flex items-center gap-3 border-b border-border px-1 pb-2", headKids...),
		tableRow("TableRow1", "REC-001", "Sample record", "Active"),
		tableRow("TableRow2", "REC-002", "Another record", "Pending"),
		tableRow("TableRow3", "REC-003", "Third record", "Active"),
	)
	return pNode("container", "DataTableCard", taken, map[string]string{"layout": "column", "tableStyle": "classic"}, "flex w-full flex-col gap-3 rounded-xl border border-border bg-card p-5 text-card-foreground shadow-sm",
		pNode("text", "TableCardTitle", taken, map[string]string{"text": q("Recent Records"), "style": "heading"}, "text-sm font-semibold text-foreground"),
		toolbar,
		dataTable,
		pagination,
		modal,
	)
}

func buildActivityFeedPattern(taken map[string]bool) map[string]any {
	row := func(base, title, ts string) map[string]any {
		return pNode("container", base, taken, map[string]string{"layout": "row"}, "flex items-center justify-between gap-3 border-b border-border/60 py-2.5 last:border-0",
			pNode("text", base+"Title", taken, map[string]string{"text": q(title), "style": "body"}, "text-sm text-foreground"),
			pNode("text", base+"Time", taken, map[string]string{"text": q(ts), "style": "muted"}, "text-xs text-muted-foreground tabular-nums"),
		)
	}
	return pNode("container", "ActivityFeedCard", taken, map[string]string{"layout": "column", "patternId": "activity-feed", "activityStyle": "classic"}, "flex w-full flex-col gap-2 rounded-xl border border-border bg-card p-5 text-card-foreground shadow-sm",
		pNode("text", "ActivityTitle", taken, map[string]string{"text": q("Recent Activity"), "style": "heading"}, "text-sm font-semibold text-foreground pb-1"),
		row("Activity1", "Session approved by Supervisor", "2m ago"),
		row("Activity2", "Physical count submitted", "18m ago"),
		row("Activity3", "Inventory synced", "1h ago"),
	)
}

func buildNotificationCenterPattern(taken map[string]bool) map[string]any {
	row := func(base, iconName, title, desc, ts string) map[string]any {
		return pNode("container", base, taken, map[string]string{"layout": "row"}, "flex items-start gap-3 px-4 py-3.5 transition-colors hover:bg-muted/40",
			pNode("container", base+"IconWrap", taken, map[string]string{"layout": "row"}, "mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary",
				pNode("icon", base+"Icon", taken, map[string]string{"name": q(iconName)}, "size-4"),
			),
			pNode("container", base+"Copy", taken, map[string]string{"layout": "column"}, "flex min-w-0 flex-1 flex-col gap-0.5",
				pNode("text", base+"Title", taken, map[string]string{"text": q(title), "style": "body"}, "text-sm font-medium text-foreground"),
				pNode("text", base+"Desc", taken, map[string]string{"text": q(desc), "style": "muted"}, "text-xs text-muted-foreground"),
				pNode("text", base+"Time", taken, map[string]string{"text": q(ts), "style": "muted"}, "mt-0.5 text-[11px] text-muted-foreground/80"),
			),
		)
	}
	return pNode("container", "NotificationCenter", taken, map[string]string{"layout": "column", "patternId": "notification-center", "notificationStyle": "inbox"}, "inline-flex items-center",
		row("NotifItem1", "check-circle", "Production deployment succeeded", "v2.4.0 is live across all edge regions.", "2m ago"),
		row("NotifItem2", "alert-triangle", "API rate limit approaching 85%", "Webhook worker is nearing its hourly quota.", "18m ago"),
		row("NotifItem3", "message-square", "Sofia mentioned you in Design Tokens", "Requested review on updated icon weight rules.", "1h ago"),
	)
}

func buildSettingsCardPattern(taken map[string]bool) map[string]any {
	return pNode("container", "SettingsCard", taken, map[string]string{"layout": "column", "patternId": "settings-card", "settingsStyle": "nested-sidebar", "tabs": q("Profile, Notifications, Security")}, "w-full",
		pNode("text", "SettingsTitle", taken, map[string]string{"text": q("Workspace Settings"), "style": "heading"}, "text-base font-semibold text-foreground"),
		pNode("input", "DisplayNameInput", taken, map[string]string{"label": q("Display Name"), "placeholder": q("Alex Doe"), "variable": "ProfileSettingsDraft.DisplayName"}, patternInputCls),
		pNode("input", "EmailInput", taken, map[string]string{"label": q("Email"), "placeholder": q("alex@company.com"), "variable": "ProfileSettingsDraft.Email"}, patternInputCls),
		pNode("button", "SaveSettingsBtn", taken, map[string]string{"label": q("Save changes"), "variant": "default", "feedbackMessage": "Settings saved successfully."}, "inline-flex h-9 self-end items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90"),
	)
}

func buildEmptyStatePattern(taken map[string]bool) map[string]any {
	modal := pModalDialog(taken, "empty-create-modal", "Create First Item", "Get started by adding your first item.", "Create item", "First item created!")
	return pNode("container", "EmptyStateCard", taken, map[string]string{"layout": "column", "patternId": "empty-state", "emptyStyle": "dashed-centered"}, "flex w-full flex-col items-center justify-center gap-3 rounded-xl border border-dashed border-border bg-card p-10 text-center",
		pNode("icon", "EmptyIcon", taken, map[string]string{"name": q("inbox")}, "size-8 text-muted-foreground"),
		pNode("text", "EmptyTitle", taken, map[string]string{"text": q("No records yet"), "style": "heading"}, "text-base font-semibold text-foreground"),
		pNode("text", "EmptyDesc", taken, map[string]string{"text": q("Create your first item to get started."), "style": "muted"}, "text-sm text-muted-foreground"),
		pNode("button", "EmptyCtaBtn", taken, map[string]string{"label": q("Create item"), "variant": "default", "icon": q("plus"), "openDialogId": "empty-create-modal"}, "inline-flex h-9 items-center justify-center gap-1.5 rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90"),
		modal,
	)
}

func buildMarketingPattern(id string, taken map[string]bool, defaultScreenID string) map[string]any {
	ctaProps := map[string]string{"label": q("Get Started"), "variant": "default", "href": "#pricing", "feedbackMessage": "Get started clicked."}
	if defaultScreenID != "" {
		ctaProps["screenId"] = defaultScreenID
	}
	switch id {
	case "site-header":
		return pNode("container", "SiteHeader", taken, map[string]string{"layout": "row", "dataSlot": "nav", "patternId": "site-header", "navbarStyle": "classic"}, "flex h-16 w-full items-center justify-between border-b border-border bg-background px-6",
			pNode("container", "Brand", taken, map[string]string{"layout": "row", "shellRole": "brand", "title": "Masih Awam", "subtitle": ""}, "flex items-center gap-2"),
			pNode("button", "HeaderCtaBtn", taken, ctaProps, "inline-flex h-9 items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground"),
		)
	case "hero-section":
		return pNode("container", "HeroSection", taken, map[string]string{"layout": "column"}, "flex w-full flex-col items-center gap-4 py-16 px-6 text-center",
			pNode("text", "HeroTitle", taken, map[string]string{"text": q("Ship faster with clarity"), "style": "heading"}, "text-4xl font-bold tracking-tight text-foreground max-w-2xl"),
			pNode("text", "HeroSubtitle", taken, map[string]string{"text": q("A clean starting section ready for your product copy."), "style": "muted"}, "text-base text-muted-foreground max-w-xl"),
			pNode("button", "HeroPrimaryBtn", taken, ctaProps, "inline-flex h-10 items-center justify-center rounded-md bg-primary px-5 text-sm font-medium text-primary-foreground"),
		)
	case "logo-cloud":
		logoItem := func(base, svgPath, label string) map[string]any {
			markup := `<svg viewBox="0 0 24 24" fill="currentColor" xmlns="http://www.w3.org/2000/svg"><path d="` + svgPath + `"/></svg>`
			return pNode("container", base, taken, map[string]string{"layout": "row", "shellRole": "logo-item"}, "inline-flex items-center gap-2",
				pNode("svg", base+"Logo", taken, map[string]string{"markup": markup, "ariaLabel": q(label)}, "size-5 shrink-0"),
				pNode("text", base+"Name", taken, map[string]string{"text": q(label), "style": "body"}, "text-base font-semibold tracking-tight"),
			)
		}
		return pNode("container", "LogoCloud", taken, map[string]string{"layout": "column", "patternId": "logo-cloud", "logoCloudStyle": "centered-row"}, "w-full",
			pNode("text", "LogoCloudCaption", taken, map[string]string{"text": q("Trusted by industry leaders and developers worldwide"), "style": "muted"}, "text-xs font-medium tracking-wide text-muted-foreground"),
			pNode("container", "LogoCloudRow", taken, map[string]string{"layout": "row"}, "w-full",
				logoItem("LogoItem1", "M2.345 23.997A2.347 2.347 0 0 1 0 21.652V10.988C0 9.665.535 8.37 1.473 7.433l5.965-5.961A5.01 5.01 0 0 1 10.989 0h10.666A2.347 2.347 0 0 1 24 2.345v10.664a5.056 5.056 0 0 1-1.473 3.554l-5.965 5.965A5.017 5.017 0 0 1 13.007 24v-.003H2.345Zm8.969-6.854H5.486v1.371h5.828v-1.371ZM3.963 6.514h13.523v13.519l4.257-4.257a3.936 3.936 0 0 0 1.146-2.767V2.345c0-.678-.552-1.234-1.234-1.234H10.989a3.897 3.897 0 0 0-2.767 1.145L3.963 6.514Zm-.192.192L2.256 8.22a3.944 3.944 0 0 0-1.145 2.768v10.664c0 .678.552 1.234 1.234 1.234h10.666a3.9 3.9 0 0 0 2.767-1.146l1.512-1.511H3.771V6.706Z", "JetBrains"),
				logoItem("LogoItem2", "M2.886 4.18A11.982 11.982 0 0 1 11.99 0C18.624 0 24 5.376 24 12.009c0 3.64-1.62 6.903-4.18 9.105L2.887 4.18ZM1.817 5.626l16.556 16.556c-.524.33-1.075.62-1.65.866L.951 7.277c.247-.575.537-1.126.866-1.65ZM.322 9.163l14.515 14.515c-.71.172-1.443.282-2.195.322L0 11.358a12 12 0 0 1 .322-2.195Zm-.17 4.862 9.823 9.824a12.02 12.02 0 0 1-9.824-9.824Z", "Linear"),
				logoItem("LogoItem3", "m12 1.608 12 20.784H0Z", "Vercel"),
				logoItem("LogoItem4", "M11.9 1.036c-.015-.986-1.26-1.41-1.874-.637L.764 12.05C-.33 13.427.65 15.455 2.409 15.455h9.579l.113 7.51c.014.985 1.259 1.408 1.873.636l9.262-11.653c1.093-1.375.113-3.403-1.645-3.403h-9.642z", "Supabase"),
				logoItem("LogoItem5", "M13.976 9.15c-2.172-.806-3.356-1.426-3.356-2.409 0-.831.683-1.305 1.901-1.305 2.227 0 4.515.858 6.09 1.631l.89-5.494C18.252.975 15.697 0 12.165 0 9.667 0 7.589.654 6.104 1.872 4.56 3.147 3.757 4.992 3.757 7.218c0 4.039 2.467 5.76 6.476 7.219 2.585.92 3.445 1.574 3.445 2.583 0 .98-.84 1.545-2.354 1.545-1.875 0-4.965-.921-6.99-2.109l-.9 5.555C5.175 22.99 8.385 24 11.714 24c2.641 0 4.843-.624 6.328-1.813 1.664-1.305 2.525-3.236 2.525-5.732 0-4.128-2.524-5.851-6.594-7.305h.003z", "Stripe"),
				logoItem("LogoItem6", "M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12", "GitHub"),
			),
		)
	case "feature-grid":
		header := pNode("container", "FeaturesHeader", taken, map[string]string{"layout": "column"}, "mx-auto flex max-w-2xl flex-col items-center gap-2 text-center",
			pNode("text", "FeaturesTitle", taken, map[string]string{"text": q("Everything you need to ship faster"), "style": "heading"}, "text-3xl font-bold tracking-tight text-foreground"),
			pNode("text", "FeaturesSubtitle", taken, map[string]string{"text": q("Composable blocks, clean codegen, and built-in security out of the box."), "style": "muted"}, "text-sm text-muted-foreground sm:text-base"),
		)
		fCard := func(base, icon, title, desc string) map[string]any {
			return pNode("container", base, taken, map[string]string{"layout": "column", "dataSlot": "card"}, "flex flex-col gap-3 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm",
				pNode("container", base+"IconWrap", taken, map[string]string{"layout": "row"}, "flex size-10 items-center justify-center rounded-lg bg-primary/10 text-primary",
					pNode("icon", base+"Icon", taken, map[string]string{"name": q(icon)}, "size-5"),
				),
				pNode("text", base+"Title", taken, map[string]string{"text": q(title), "style": "heading"}, "text-base font-semibold text-foreground"),
				pNode("text", base+"Desc", taken, map[string]string{"text": q(desc), "style": "muted"}, "text-sm leading-relaxed text-muted-foreground"),
			)
		}
		grid := pNode("container", "FeaturesCards", taken, map[string]string{"layout": "grid"}, "mx-auto grid w-full max-w-5xl grid-cols-1 gap-6 md:grid-cols-3",
			fCard("Feature1", "zap", "Instant Setup", "Start with production-ready templates and clean architecture."),
			fCard("Feature2", "shield-check", "Type-Safe Logic", "Validate data flows, actions, and screens before publishing."),
			fCard("Feature3", "layers", "Modular Blocks", "Compose reusable UI sections with consistent design tokens."),
		)
		return pNode("container", "FeatureGrid", taken, map[string]string{"layout": "column", "domId": "features", "patternId": "feature-grid", "featureStyle": "cards-grid", "eyebrow": "Plus and Pro", "ctaLabel": "See pricing"}, "flex w-full flex-col gap-10 bg-background px-6 py-16 text-foreground",
			header,
			grid,
		)
	case "pricing-section":
		header := pNode("container", "PricingHeader", taken, map[string]string{"layout": "column"}, "mx-auto flex max-w-2xl flex-col items-center gap-2 text-center",
			pNode("text", "PricingTitle", taken, map[string]string{"text": q("Simple, transparent pricing"), "style": "heading"}, "text-3xl font-bold tracking-tight text-foreground"),
			pNode("text", "PricingSubtitle", taken, map[string]string{"text": q("Start free and scale smoothly as your team and projects grow."), "style": "muted"}, "text-sm text-muted-foreground sm:text-base"),
		)
		featItem := func(base, label string) map[string]any {
			return pNode("container", base, taken, map[string]string{"layout": "row"}, "flex items-center gap-2 text-sm text-foreground",
				pNode("icon", base+"Icon", taken, map[string]string{"name": q("check")}, "size-4 shrink-0 text-primary"),
				pNode("text", base+"Text", taken, map[string]string{"text": q(label), "style": "body"}, "text-sm text-muted-foreground"),
			)
		}
		pCard := func(base, tier, price, period string, features []string, btnLabel string, highlighted bool) map[string]any {
			topKids := []map[string]any{pNode("text", base+"Name", taken, map[string]string{"text": q(tier), "style": "heading"}, "text-lg font-semibold text-foreground")}
			if highlighted {
				topKids = append(topKids, pNode("text", base+"Badge", taken, map[string]string{"text": q("Popular"), "style": "body"}, "rounded-full bg-primary/10 px-2.5 py-0.5 text-xs font-medium text-primary"))
			}
			featKids := make([]map[string]any, 0, len(features))
			for i, f := range features {
				featKids = append(featKids, featItem(fmt.Sprintf("%sFeat%d", base, i+1), f))
			}
			cardCls := "flex flex-col justify-between gap-6 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm"
			btnVariant := "outline"
			btnCls := "inline-flex h-9 w-full cursor-pointer items-center justify-center rounded-md border border-input bg-background px-4 text-sm font-medium text-foreground shadow-xs hover:bg-accent"
			if highlighted {
				cardCls = "flex flex-col justify-between gap-6 rounded-xl border border-primary bg-card p-6 text-card-foreground shadow-sm ring-1 ring-primary"
				btnVariant = "default"
				btnCls = "inline-flex h-9 w-full cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90"
			}
			return pNode("container", base, taken, map[string]string{"layout": "column", "dataSlot": "card"}, cardCls,
				pNode("container", base+"Body", taken, map[string]string{"layout": "column"}, "flex flex-col gap-4",
					pNode("container", base+"Top", taken, map[string]string{"layout": "row"}, "flex items-center justify-between gap-2", topKids...),
					pNode("container", base+"PriceRow", taken, map[string]string{"layout": "row"}, "flex items-baseline gap-1",
						pNode("text", base+"Price", taken, map[string]string{"text": q(price), "style": "heading"}, "text-3xl font-bold tracking-tight tabular-nums text-foreground"),
						pNode("text", base+"Period", taken, map[string]string{"text": q(period), "style": "muted"}, "text-sm text-muted-foreground"),
					),
					pNode("container", base+"List", taken, map[string]string{"layout": "column"}, "flex flex-col gap-2.5 pt-2", featKids...),
				),
				pNode("button", base+"Btn", taken, map[string]string{"label": q(btnLabel), "variant": btnVariant, "feedbackMessage": fmt.Sprintf("Selected %s plan.", tier)}, btnCls),
			)
		}
		grid := pNode("container", "PricingGrid", taken, map[string]string{"layout": "grid"}, "mx-auto grid w-full max-w-5xl grid-cols-1 gap-6 md:grid-cols-3",
			pCard("StarterPlan", "Starter", "$0", "/month", []string{"Up to 3 projects", "68+ UI components", "Community support"}, "Start Free", false),
			pCard("ProPlan", "Pro", "$29", "/month", []string{"Unlimited projects", "1-click sandbox publish", "Custom domains", "Priority support"}, "Upgrade to Pro", true),
			pCard("EnterprisePlan", "Enterprise", "Custom", "tailored", []string{"Dedicated SSO & SAML", "Audit logs & RBAC", "SLA guarantee", "Private deployment"}, "Contact Sales", false),
		)
		return pNode("container", "PricingSection", taken, map[string]string{"layout": "column", "domId": "pricing", "patternId": "pricing-section", "pricingStyle": "classic-cards", "billingDiscount": "Save 20%"}, "flex w-full flex-col gap-10 bg-background px-6 py-16 text-foreground",
			header,
			grid,
		)
	case "cta-banner":
		modal := pModalDialog(taken, "book-demo-modal", "Book a Demo", "Tell us about your team and we will reach out shortly.", "Request demo", "Demo request received!")
		return pNode("container", "CtaBanner", taken, map[string]string{"layout": "row", "domId": "cta", "dataSlot": "card"}, "flex w-full flex-wrap items-center justify-between gap-4 rounded-xl bg-primary p-8 text-primary-foreground",
			pNode("text", "CtaTitle", taken, map[string]string{"text": q("Ready to begin?"), "style": "heading"}, "text-2xl font-bold"),
			pNode("button", "CtaBtn", taken, map[string]string{"label": q("Start now"), "variant": "secondary", "openDialogId": "book-demo-modal"}, "inline-flex h-9 items-center justify-center rounded-md bg-background px-4 text-sm font-medium text-foreground"),
			modal,
		)
	default:
		brandCol := pNode("container", "FooterBrandCol", taken, map[string]string{"layout": "column"}, "flex flex-col gap-3",
			pNode("container", "FooterBrand", taken, map[string]string{"layout": "row", "shellRole": "brand", "title": q("Masih Awam"), "subtitle": q("")}, "flex items-center gap-2.5"),
			pNode("text", "FooterTagline", taken, map[string]string{"text": q("Visual full-stack studio for modern web teams."), "style": "muted"}, "text-sm leading-relaxed text-muted-foreground"),
		)
		linkCol := func(base, heading string, items [][2]string) map[string]any {
			colChildren := []map[string]any{
				pNode("text", base+"Heading", taken, map[string]string{"text": q(heading), "style": "heading"}, "text-sm font-semibold text-foreground"),
			}
			for idx, item := range items {
				colChildren = append(colChildren, pNode("link", fmt.Sprintf("%sLink%d", base, idx+1), taken, map[string]string{"label": q(item[0]), "href": item[1]}, "text-sm text-muted-foreground transition-colors hover:text-foreground"))
			}
			return pNode("container", base, taken, map[string]string{"layout": "column"}, "flex flex-col gap-2.5", colChildren...)
		}
		top := pNode("container", "FooterTop", taken, map[string]string{"layout": "grid"}, "mx-auto grid w-full max-w-6xl grid-cols-1 gap-8 md:grid-cols-4",
			brandCol,
			linkCol("FooterProductCol", "Product", [][2]string{{"Features", "#features"}, {"Pricing", "#pricing"}, {"Changelog", "#hero"}, {"Roadmap", "#cta"}}),
			linkCol("FooterCompanyCol", "Company", [][2]string{{"About", "#hero"}, {"Blog", "#features"}, {"Careers", "#cta"}, {"Contact", "#cta"}}),
			linkCol("FooterLegalCol", "Legal", [][2]string{{"Privacy Policy", "#footer"}, {"Terms of Service", "#footer"}, {"Security", "#features"}}),
		)
		bottom := pNode("container", "FooterBottom", taken, map[string]string{"layout": "row"}, "mx-auto mt-10 flex w-full max-w-6xl flex-wrap items-center justify-between gap-4 border-t border-border pt-6 text-xs text-muted-foreground",
			pNode("text", "FooterCopyright", taken, map[string]string{"text": q("© 2026 Masih Awam. All rights reserved."), "style": "muted"}, "text-xs text-muted-foreground"),
			pNode("container", "FooterBottomLinks", taken, map[string]string{"layout": "row"}, "flex items-center gap-4",
				pNode("link", "FooterStatusLink", taken, map[string]string{"label": q("Status"), "href": "#hero"}, "text-xs text-muted-foreground hover:text-foreground"),
				pNode("link", "FooterDocsLink", taken, map[string]string{"label": q("Docs"), "href": "#features"}, "text-xs text-muted-foreground hover:text-foreground"),
			),
		)
		return pNode("container", "SiteFooter", taken, map[string]string{"layout": "column", "domId": "footer", "patternId": "site-footer", "footerStyle": "columns", "newsletterTitle": q("Stay in the loop"), "newsletterCta": q("Subscribe")}, "w-full border-t border-border bg-background px-6 py-12 text-foreground",
			top,
			bottom,
		)
	}
}

// ScaffoldPatternBindings ensures any StructName.FieldName variable bindings in root
// have a matching logic-layer StructureElement and container local parameter.
func ScaffoldPatternBindings(elements []map[string]any, container map[string]any, root map[string]any) []map[string]any {
	var structOrder []string
	structFields := map[string][]string{}
	seenField := map[string]map[string]bool{}

	var collect func(w map[string]any)
	collect = func(w map[string]any) {
		if w == nil {
			return
		}
		var varStr string
		if props, ok := w["props"].(map[string]string); ok {
			varStr = props["variable"]
		} else if propsAny, ok := w["props"].(map[string]any); ok {
			varStr = strField(propsAny, "variable")
		}
		if varStr != "" {
			parts := strings.Split(strings.TrimSpace(varStr), ".")
			if len(parts) >= 2 && parts[0] != "" && parts[1] != "" {
				sName, fName := parts[0], parts[1]
				if seenField[sName] == nil {
					structOrder = append(structOrder, sName)
					seenField[sName] = map[string]bool{}
				}
				if !seenField[sName][fName] {
					seenField[sName][fName] = true
					structFields[sName] = append(structFields[sName], fName)
				}
			}
		}
		for _, child := range sliceOfMaps(w["children"]) {
			collect(child)
		}
	}
	collect(root)

	if len(structOrder) == 0 {
		return elements
	}

	locals := sliceOfMaps(container["locals"])
	for _, sName := range structOrder {
		hasExistingVar := false
		for _, el := range elements {
			k := strField(el, "kind")
			if (k == "clientVariable" || k == "sessionVariable") && strField(el, "name") == sName {
				hasExistingVar = true
				break
			}
		}
		if hasExistingVar {
			continue
		}
		fields := structFields[sName]
		var structEl map[string]any
		for _, el := range elements {
			if strField(el, "kind") == "structure" && strField(el, "name") == sName {
				structEl = el
				break
			}
		}
		var structID string
		if structEl != nil {
			structID = strField(structEl, "id")
			attrs := sliceOfMaps(structEl["attributes"])
			existing := map[string]bool{}
			for _, a := range attrs {
				existing[strField(a, "name")] = true
			}
			for _, f := range fields {
				if !existing[f] {
					attrs = append(attrs, map[string]any{
						"id":       uuid.NewString(),
						"name":     f,
						"dataType": "text",
					})
				}
			}
			structEl["attributes"] = toAnySlice(attrs)
		} else {
			structID = uuid.NewString()
			attrs := make([]map[string]any, 0, len(fields))
			for _, f := range fields {
				attrs = append(attrs, map[string]any{
					"id":       uuid.NewString(),
					"name":     f,
					"dataType": "text",
				})
			}
			structEl = map[string]any{
				"id":         structID,
				"name":       sName,
				"kind":       "structure",
				"layer":      "logic",
				"attributes": toAnySlice(attrs),
			}
			elements = append(elements, structEl)
		}

		hasLocal := false
		for _, l := range locals {
			if strField(l, "name") == sName {
				hasLocal = true
				break
			}
		}
		if !hasLocal && structID != "" {
			locals = append(locals, map[string]any{
				"id":             uuid.NewString(),
				"name":           sName,
				"dataType":       "structure",
				"refStructureId": structID,
			})
		}
	}
	container["locals"] = toAnySlice(locals)
	return elements
}
