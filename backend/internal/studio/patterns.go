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
		{ID: "settings-card", Name: "Settings Form Card", Group: "blocks", Description: "Profile/account settings card with display name, email, bio textarea, and save actions."},
		{ID: "empty-state", Name: "Empty State", Group: "blocks", Description: "Centered placeholder card with icon, message, and primary action button."},
		{ID: "cols-2", Name: "2 Columns", Group: "patterns", Description: "Responsive two-column flex container."},
		{ID: "cols-3", Name: "3 Columns", Group: "patterns", Description: "Responsive three-column flex container."},
		{ID: "cols-4", Name: "4 Columns", Group: "patterns", Description: "Responsive four-column flex container."},
		{ID: "site-header", Name: "Site Header", Group: "blocks", Description: "Responsive marketing navbar with brand logo, navigation links, and CTA buttons."},
		{ID: "hero-section", Name: "Hero Section", Group: "blocks", Description: "Marketing hero section with headline, subcopy, and primary/secondary CTAs."},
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
		if id == "cols-3" {
			n, rootName = 3, "ThreeColumns"
		} else if id == "cols-4" {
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
	case "activity-feed":
		root = buildActivityFeedPattern(taken)
	case "settings-card":
		root = buildSettingsCardPattern(taken)
	case "empty-state":
		root = buildEmptyStatePattern(taken)
	case "site-header", "hero-section", "feature-grid", "pricing-section", "cta-banner", "site-footer":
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
	footer := pNode("container", "ModalFooter", taken, map[string]string{"layout": "row"}, "flex items-center justify-end gap-2 pt-2",
		pNode("button", "ModalCancelBtn", taken, map[string]string{"label": q("Cancel"), "variant": "outline", "closeDialogId": domID}, "inline-flex h-9 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-4 text-sm font-medium text-foreground shadow-xs hover:bg-accent"),
		pNode("button", "ModalSubmitBtn", taken, map[string]string{"label": q(submitLabel), "variant": "default", "closeDialogId": domID, "feedbackMessage": feedbackMsg}, "inline-flex h-9 cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90"),
	)
	return pNode("dialog", "PatternDialog", taken, map[string]string{
		"domId":       domID,
		"title":       q(title),
		"description": q(desc),
	}, "", footer)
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
		"name":         "Alex Doe",
		"email":        "alex@company.com",
		"role":         "Admin",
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
	nav := pNode("container", "SidebarNav", taken, map[string]string{"layout": "column"}, "flex flex-1 flex-col gap-1 p-3",
		pNode("text", "NavSectionLabel", taken, map[string]string{"text": q("Platform"), "style": "muted"}, "px-2.5 pt-1 pb-1 text-[11px] font-medium tracking-wider text-muted-foreground uppercase"),
		navBtn("NavOverview", "Overview", "layout-dashboard", true),
		navBtn("NavAnalytics", "Analytics", "bar-chart-3", false),
		navBtn("NavCustomers", "Customers", "users", false),
		navBtn("NavSettings", "Settings", "settings", false),
	)
	footer := buildUserProfilePattern(taken, true, defaultScreenID)
	sidebarCls := "flex min-h-screen w-60 shrink-0 flex-col border-r border-border bg-card text-card-foreground"
	if collapseOnMobile {
		sidebarCls = "hidden md:flex w-60 shrink-0 flex-col border-r border-border bg-card text-card-foreground"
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
	return pNode("container", "DashboardPage", taken, map[string]string{"layout": "row", "shellRole": "shell"}, "flex min-h-screen w-full overflow-hidden bg-background text-foreground", sidebar, body)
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
	card := pNode("container", "LoginCard", taken, map[string]string{"layout": "column"}, "flex w-full flex-col gap-6 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", hdr, form)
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
	card := pNode("container", "SignUpCard", taken, map[string]string{"layout": "column"}, "flex w-full flex-col gap-6 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", hdr, form)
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
	card := pNode("container", "ResetCard", taken, map[string]string{"layout": "column"}, "flex w-full flex-col gap-6 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", hdr, form, footer)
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
		"layout":       "row",
		"shellRole":    "page-header",
		"headerStyle":  "classic",
		"breadcrumb":   q("Workspace / Projects"),
		"statusBadge":  q("12 Active"),
		"tabs":         q("Overview, Active, Archived, Settings"),
		"src":          q("https://images.unsplash.com/photo-1497366811353-6870744d04b2?auto=format&fit=crop&w=1400&q=80"),
		"alt":          q("Workspace cover banner"),
	}, "flex w-full flex-wrap items-center justify-between gap-4 border-b border-border pb-4", left, acts, modal)
}

func buildStatCardsPattern(taken map[string]bool) map[string]any {
	stat := func(base, label, val, delta string) map[string]any {
		return pNode("container", base, taken, map[string]string{"layout": "column"}, "flex flex-col gap-1.5 rounded-xl border border-border bg-card p-5 text-card-foreground shadow-sm",
			pNode("text", base+"Label", taken, map[string]string{"text": q(label), "style": "muted"}, "text-xs font-medium text-muted-foreground"),
			pNode("text", base+"Value", taken, map[string]string{"text": q(val), "style": "heading"}, "text-2xl font-bold tracking-tight tabular-nums text-foreground"),
			pNode("text", base+"Delta", taken, map[string]string{"text": q(delta), "style": "muted"}, "text-xs text-muted-foreground"),
		)
	}
	return pNode("container", "StatCardsRow", taken, map[string]string{"layout": "grid"}, "grid w-full grid-cols-1 gap-4 md:grid-cols-3",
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
	return pNode("container", "DataTableCard", taken, map[string]string{"layout": "column"}, "flex w-full flex-col gap-3 rounded-xl border border-border bg-card p-5 text-card-foreground shadow-sm",
		pNode("text", "TableCardTitle", taken, map[string]string{"text": q("Recent Records"), "style": "heading"}, "text-sm font-semibold text-foreground"),
		toolbar,
		pNode("table", "DataTable", taken, map[string]string{"columns": `["code","name","status"]`}, ""),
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
	return pNode("container", "ActivityFeedCard", taken, map[string]string{"layout": "column"}, "flex w-full flex-col gap-2 rounded-xl border border-border bg-card p-5 text-card-foreground shadow-sm",
		pNode("text", "ActivityTitle", taken, map[string]string{"text": q("Recent Activity"), "style": "heading"}, "text-sm font-semibold text-foreground pb-1"),
		row("Activity1", "Session approved by Supervisor", "2m ago"),
		row("Activity2", "Physical count submitted", "18m ago"),
		row("Activity3", "Inventory synced", "1h ago"),
	)
}

func buildSettingsCardPattern(taken map[string]bool) map[string]any {
	return pNode("container", "SettingsCard", taken, map[string]string{"layout": "column"}, "flex w-full max-w-2xl flex-col gap-4 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm",
		pNode("text", "SettingsTitle", taken, map[string]string{"text": q("Workspace Settings"), "style": "heading"}, "text-base font-semibold text-foreground"),
		pNode("input", "DisplayNameInput", taken, map[string]string{"label": q("Display Name"), "placeholder": q("Alex Doe"), "variable": "ProfileSettingsDraft.DisplayName"}, patternInputCls),
		pNode("input", "EmailInput", taken, map[string]string{"label": q("Email"), "placeholder": q("alex@company.com"), "variable": "ProfileSettingsDraft.Email"}, patternInputCls),
		pNode("button", "SaveSettingsBtn", taken, map[string]string{"label": q("Save changes"), "variant": "default", "feedbackMessage": "Settings saved successfully."}, "inline-flex h-9 self-end items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs hover:bg-primary/90"),
	)
}

func buildEmptyStatePattern(taken map[string]bool) map[string]any {
	modal := pModalDialog(taken, "empty-create-modal", "Create First Item", "Get started by adding your first item.", "Create item", "First item created!")
	return pNode("container", "EmptyStateCard", taken, map[string]string{"layout": "column"}, "flex w-full flex-col items-center justify-center gap-3 rounded-xl border border-dashed border-border bg-card p-10 text-center",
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
		return pNode("container", "SiteHeader", taken, map[string]string{"layout": "row"}, "flex h-16 w-full items-center justify-between border-b border-border bg-background px-6",
			pNode("container", "Brand", taken, map[string]string{"layout": "row", "shellRole": "brand", "title": "Masih Awam", "subtitle": ""}, "flex items-center gap-2"),
			pNode("button", "HeaderCtaBtn", taken, ctaProps, "inline-flex h-9 items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground"),
		)
	case "hero-section":
		return pNode("container", "HeroSection", taken, map[string]string{"layout": "column"}, "flex w-full flex-col items-center gap-4 py-16 px-6 text-center",
			pNode("text", "HeroTitle", taken, map[string]string{"text": q("Ship faster with clarity"), "style": "heading"}, "text-4xl font-bold tracking-tight text-foreground max-w-2xl"),
			pNode("text", "HeroSubtitle", taken, map[string]string{"text": q("A clean starting section ready for your product copy."), "style": "muted"}, "text-base text-muted-foreground max-w-xl"),
			pNode("button", "HeroPrimaryBtn", taken, ctaProps, "inline-flex h-10 items-center justify-center rounded-md bg-primary px-5 text-sm font-medium text-primary-foreground"),
		)
	case "feature-grid":
		fCard := func(base, icon, title, desc string) map[string]any {
			return pNode("container", base, taken, map[string]string{"layout": "column"}, "flex flex-col gap-2.5 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm",
				pNode("icon", base+"Icon", taken, map[string]string{"name": q(icon)}, "size-5 text-primary"),
				pNode("text", base+"Title", taken, map[string]string{"text": q(title), "style": "heading"}, "text-base font-semibold text-foreground"),
				pNode("text", base+"Desc", taken, map[string]string{"text": q(desc), "style": "muted"}, "text-sm text-muted-foreground"),
			)
		}
		return pNode("container", "FeatureGrid", taken, map[string]string{"layout": "grid", "domId": "features"}, "grid w-full grid-cols-1 gap-4 md:grid-cols-3",
			fCard("Feature1", "zap", "Instant Setup", "Start with production-ready templates and clean architecture."),
			fCard("Feature2", "shield-check", "Type-Safe Logic", "Validate data flows, actions, and screens before publishing."),
			fCard("Feature3", "layers", "Modular Blocks", "Compose reusable UI sections with consistent design tokens."),
		)
	case "pricing-section":
		pCard := func(base, tier, price, desc, btnLabel string) map[string]any {
			return pNode("container", base, taken, map[string]string{"layout": "column"}, "flex flex-col justify-between gap-4 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm",
				pNode("container", base+"Body", taken, map[string]string{"layout": "column"}, "flex flex-col gap-1.5",
					pNode("text", base+"Tier", taken, map[string]string{"text": q(tier), "style": "heading"}, "text-base font-semibold text-foreground"),
					pNode("text", base+"Price", taken, map[string]string{"text": q(price), "style": "heading"}, "text-3xl font-bold tracking-tight tabular-nums text-foreground"),
					pNode("text", base+"Desc", taken, map[string]string{"text": q(desc), "style": "muted"}, "text-sm text-muted-foreground"),
				),
				pNode("button", base+"Btn", taken, map[string]string{"label": q(btnLabel), "variant": "default", "feedbackMessage": fmt.Sprintf("Selected %s plan.", tier)}, "inline-flex h-9 w-full items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground"),
			)
		}
		return pNode("container", "PricingSection", taken, map[string]string{"layout": "grid", "domId": "pricing"}, "grid w-full grid-cols-1 gap-4 md:grid-cols-3",
			pCard("StarterPlan", "Starter", "$0/mo", "For personal prototypes and small apps.", "Start free"),
			pCard("ProPlan", "Pro", "$29/mo", "For growing teams shipping production workflows.", "Choose Pro"),
			pCard("EnterprisePlan", "Enterprise", "Custom", "Dedicated support, SSO, and custom SLAs.", "Contact sales"),
		)
	case "cta-banner":
		modal := pModalDialog(taken, "book-demo-modal", "Book a Demo", "Tell us about your team and we will reach out shortly.", "Request demo", "Demo request received!")
		return pNode("container", "CtaBanner", taken, map[string]string{"layout": "row", "domId": "cta"}, "flex w-full flex-wrap items-center justify-between gap-4 rounded-xl bg-primary p-8 text-primary-foreground",
			pNode("text", "CtaTitle", taken, map[string]string{"text": q("Ready to begin?"), "style": "heading"}, "text-2xl font-bold"),
			pNode("button", "CtaBtn", taken, map[string]string{"label": q("Start now"), "variant": "secondary", "openDialogId": "book-demo-modal"}, "inline-flex h-9 items-center justify-center rounded-md bg-background px-4 text-sm font-medium text-foreground"),
			modal,
		)
	default:
		return pNode("container", "SiteFooter", taken, map[string]string{"layout": "row", "domId": "footer"}, "flex w-full items-center justify-between border-t border-border px-6 py-8 text-sm text-muted-foreground",
			pNode("text", "CopyrightText", taken, map[string]string{"text": q("© 2026 Workspace App"), "style": "muted"}, "text-xs text-muted-foreground"),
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
