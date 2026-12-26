package studio

import "fmt"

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
