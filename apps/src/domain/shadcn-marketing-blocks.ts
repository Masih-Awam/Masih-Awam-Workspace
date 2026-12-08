import { DEFAULT_BRAND_LOGO_SRC, makeNode, type LayoutPatternSpec } from "./pattern-helpers";

export const MARKETING_BLOCKS: readonly LayoutPatternSpec[] = [
  {
    id: "site-header",
    name: "Site Header",
    description: "Responsive marketing navbar with editable brand logo, navigation links, and sign-in/CTA buttons.",
    group: "blocks",
    icon: "siteHeader",
    build: (takenNames) => {
      const taken = [...takenNames];
      const brand = makeNode(
        "container",
        "SiteBrand",
        taken,
        { layout: "row", shellRole: "brand", title: "Masih Awam", subtitle: "", src: DEFAULT_BRAND_LOGO_SRC },
        "flex items-center gap-2.5",
      );
      const navLink = (base: string, label: string) =>
        makeNode("link", base, taken, { label }, "text-sm font-medium text-muted-foreground transition-colors hover:text-foreground");
      const nav = makeNode("container", "HeaderNav", taken, { layout: "row" }, "hidden items-center gap-6 md:flex", [
        navLink("NavFeaturesLink", "Features"),
        navLink("NavPricingLink", "Pricing"),
        navLink("NavDocsLink", "Docs"),
        navLink("NavBlogLink", "Blog"),
      ]);
      const actions = makeNode("container", "HeaderActions", taken, { layout: "row" }, "flex items-center gap-2", [
        makeNode(
          "button",
          "SignInBtn",
          taken,
          { label: "Sign in", variant: "ghost" },
          "inline-flex h-9 cursor-pointer items-center justify-center rounded-md px-3 text-sm font-medium text-foreground transition-colors hover:bg-accent",
        ),
        makeNode(
          "button",
          "GetStartedBtn",
          taken,
          { label: "Get Started", variant: "default" },
          "inline-flex h-9 cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90",
        ),
      ]);
      return makeNode("container", "SiteHeader", taken, { layout: "row" }, "flex w-full items-center justify-between gap-4 border-b border-border bg-background/95 px-6 py-3.5 text-foreground", [
        brand,
        nav,
        actions,
      ]);
    },
  },
  {
    id: "hero-section",
    name: "Hero Section",
    description: "Configurable hero with 6 styles (2 typographic without photo + 4 photo/screenshot layouts) selectable in Properties.",
    group: "blocks",
    icon: "heroSection",
    build: (takenNames) => {
      const taken = [...takenNames];
      return makeNode(
        "container",
        "HeroSection",
        taken,
        {
          layout: "column",
          shellRole: "hero",
          heroStyle: "style-1",
          badge: "New · Studio v2.0 is live",
          title: "Build modern web apps without the boilerplate",
          subtitle: "Design screens visually, wire real data and logic, and publish production React apps in one click.",
          primaryLabel: "Get Started",
          secondaryLabel: "View Live Demo",
          alt: "Product workspace preview",
        },
        "w-full bg-background text-foreground",
      );
    },
  },
  {
    id: "feature-grid",
    name: "Feature Grid",
    description: "Three-column feature cards with icons, headings, and descriptions.",
    group: "blocks",
    icon: "featureGrid",
    build: (takenNames) => {
      const taken = [...takenNames];
      const header = makeNode("container", "FeaturesHeader", taken, { layout: "column" }, "mx-auto flex max-w-2xl flex-col items-center gap-2 text-center", [
        makeNode("text", "FeaturesTitle", taken, { text: "Everything you need to ship faster", style: "heading" }, "text-3xl font-bold tracking-tight text-foreground"),
        makeNode("text", "FeaturesSubtitle", taken, { text: "Composable blocks, clean codegen, and built-in security out of the box.", style: "muted" }, "text-sm text-muted-foreground sm:text-base"),
      ]);
      const card = (base: string, iconName: string, title: string, desc: string) =>
        makeNode("container", base, taken, { layout: "column" }, "flex flex-col gap-3 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", [
          makeNode("container", `${base}IconWrap`, taken, { layout: "row" }, "flex size-10 items-center justify-center rounded-lg bg-primary/10 text-primary", [
            makeNode("icon", `${base}Icon`, taken, { name: iconName }, "size-5"),
          ]),
          makeNode("text", `${base}Title`, taken, { text: title, style: "heading" }, "text-base font-semibold text-foreground"),
          makeNode("text", `${base}Desc`, taken, { text: desc, style: "muted" }, "text-sm leading-relaxed text-muted-foreground"),
        ]);
      const grid = makeNode("container", "FeaturesCards", taken, { layout: "grid" }, "mx-auto grid w-full max-w-5xl grid-cols-1 gap-6 md:grid-cols-3", [
        card("VisualBuilderFeature", "zap", "Visual Studio", "Drag, drop, and configure shadcn/ui blocks with instant live preview."),
        card("AuthSecurityFeature", "shield-check", "Built-in Security", "Role-based screens, validated forms, and clean runtime isolation."),
        card("DesignSystemFeature", "layers", "Design System Ready", "Consistent tokens, responsive grids, and editable brand themes."),
      ]);
      return makeNode("container", "FeatureGrid", taken, { layout: "column" }, "flex w-full flex-col gap-10 bg-background px-6 py-16 text-foreground", [
        header,
        grid,
      ]);
    },
  },
  {
    id: "pricing-section",
    name: "Pricing Section",
    description: "Three-tier SaaS pricing comparison with highlighted Pro plan and CTA buttons.",
    group: "blocks",
    icon: "pricingSection",
    build: (takenNames) => {
      const taken = [...takenNames];
      const header = makeNode("container", "PricingHeader", taken, { layout: "column" }, "mx-auto flex max-w-2xl flex-col items-center gap-2 text-center", [
        makeNode("text", "PricingTitle", taken, { text: "Simple, transparent pricing", style: "heading" }, "text-3xl font-bold tracking-tight text-foreground"),
        makeNode("text", "PricingSubtitle", taken, { text: "Start free and scale smoothly as your team and projects grow.", style: "muted" }, "text-sm text-muted-foreground sm:text-base"),
      ]);
      const featureItem = (base: string, label: string) =>
        makeNode("container", base, taken, { layout: "row" }, "flex items-center gap-2 text-sm text-foreground", [
          makeNode("icon", `${base}Icon`, taken, { name: "check" }, "size-4 shrink-0 text-primary"),
          makeNode("text", `${base}Text`, taken, { text: label, style: "body" }, "text-sm text-muted-foreground"),
        ]);
      const planCard = (
        base: string,
        name: string,
        price: string,
        period: string,
        features: string[],
        ctaLabel: string,
        highlighted = false,
      ) =>
        makeNode(
          "container",
          base,
          taken,
          { layout: "column" },
          highlighted
            ? "flex flex-col justify-between gap-6 rounded-xl border border-primary bg-card p-6 text-card-foreground shadow-sm ring-1 ring-primary"
            : "flex flex-col justify-between gap-6 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm",
          [
            makeNode("container", `${base}Body`, taken, { layout: "column" }, "flex flex-col gap-4", [
              makeNode("container", `${base}Top`, taken, { layout: "row" }, "flex items-center justify-between gap-2", [
                makeNode("text", `${base}Name`, taken, { text: name, style: "heading" }, "text-lg font-semibold text-foreground"),
                ...(highlighted
                  ? [
                      makeNode(
                        "text",
                        `${base}Badge`,
                        taken,
                        { text: "Popular", style: "body" },
                        "rounded-full bg-primary/10 px-2.5 py-0.5 text-xs font-medium text-primary",
                      ),
                    ]
                  : []),
              ]),
              makeNode("container", `${base}PriceRow`, taken, { layout: "row" }, "flex items-baseline gap-1", [
                makeNode("text", `${base}Price`, taken, { text: price, style: "heading" }, "text-3xl font-bold tracking-tight text-foreground"),
                makeNode("text", `${base}Period`, taken, { text: period, style: "muted" }, "text-sm text-muted-foreground"),
              ]),
              makeNode(
                "container",
                `${base}List`,
                taken,
                { layout: "column" },
                "flex flex-col gap-2.5 pt-2",
                features.map((feat, idx) => featureItem(`${base}Feat${idx + 1}`, feat)),
              ),
            ]),
            makeNode(
              "button",
              `${base}Btn`,
              taken,
              { label: ctaLabel, variant: highlighted ? "default" : "outline" },
              highlighted
                ? "inline-flex h-9 w-full cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90"
                : "inline-flex h-9 w-full cursor-pointer items-center justify-center rounded-md border border-input bg-background px-4 text-sm font-medium text-foreground shadow-xs transition-colors hover:bg-accent",
            ),
          ],
        );
      const grid = makeNode("container", "PricingGrid", taken, { layout: "grid" }, "mx-auto grid w-full max-w-5xl grid-cols-1 gap-6 md:grid-cols-3", [
        planCard("StarterPlan", "Starter", "$0", "/month", ["Up to 3 projects", "68+ UI components", "Community support"], "Start Free"),
        planCard("ProPlan", "Pro", "$29", "/month", ["Unlimited projects", "1-click sandbox publish", "Custom domains", "Priority support"], "Upgrade to Pro", true),
        planCard("EnterprisePlan", "Enterprise", "Custom", "tailored", ["Dedicated SSO & SAML", "Audit logs & RBAC", "SLA guarantee", "Private deployment"], "Contact Sales"),
      ]);
      return makeNode("container", "PricingSection", taken, { layout: "column" }, "flex w-full flex-col gap-10 bg-muted/30 px-6 py-16 text-foreground", [
        header,
        grid,
      ]);
    },
  },
  {
    id: "cta-banner",
    name: "CTA Banner",
    description: "Conversion call-to-action card with headline, supporting copy, and primary/secondary actions.",
    group: "blocks",
    icon: "ctaBanner",
    build: (takenNames) => {
      const taken = [...takenNames];
      const copy = makeNode("container", "CtaCopy", taken, { layout: "column" }, "flex max-w-xl flex-col gap-2", [
        makeNode("text", "CtaTitle", taken, { text: "Ready to launch your next app?", style: "heading" }, "text-2xl font-bold tracking-tight text-foreground sm:text-3xl"),
        makeNode("text", "CtaSubtitle", taken, { text: "Start building visually today and ship to production in minutes.", style: "muted" }, "text-sm text-muted-foreground sm:text-base"),
      ]);
      const actions = makeNode("container", "CtaActions", taken, { layout: "row" }, "flex flex-wrap items-center gap-3", [
        makeNode(
          "button",
          "CtaPrimaryBtn",
          taken,
          { label: "Create Workspace", variant: "default" },
          "inline-flex h-10 cursor-pointer items-center justify-center rounded-md bg-primary px-5 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90",
        ),
        makeNode(
          "button",
          "CtaSecondaryBtn",
          taken,
          { label: "Book a Demo", variant: "outline" },
          "inline-flex h-10 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-5 text-sm font-medium text-foreground shadow-xs transition-colors hover:bg-accent",
        ),
      ]);
      const card = makeNode("container", "CtaCard", taken, { layout: "row" }, "mx-auto flex w-full max-w-5xl flex-col items-center justify-between gap-6 rounded-2xl border border-border bg-card px-8 py-12 text-center shadow-sm md:flex-row md:text-left", [
        copy,
        actions,
      ]);
      return makeNode("container", "CtaBanner", taken, { layout: "column" }, "w-full px-6 py-12 text-foreground", [card]);
    },
  },
  {
    id: "site-footer",
    name: "Site Footer",
    description: "Multi-column website footer with editable brand logo, link directories, and copyright bar.",
    group: "blocks",
    icon: "siteFooter",
    build: (takenNames) => {
      const taken = [...takenNames];
      const brandCol = makeNode("container", "FooterBrandCol", taken, { layout: "column" }, "flex flex-col gap-3", [
        makeNode(
          "container",
          "FooterBrand",
          taken,
          { layout: "row", shellRole: "brand", title: "Masih Awam", subtitle: "", src: DEFAULT_BRAND_LOGO_SRC },
          "flex items-center gap-2.5",
        ),
        makeNode("text", "FooterTagline", taken, { text: "Visual full-stack studio for modern web teams.", style: "muted" }, "text-sm leading-relaxed text-muted-foreground"),
      ]);
      const linkCol = (base: string, heading: string, items: string[]) =>
        makeNode("container", base, taken, { layout: "column" }, "flex flex-col gap-2.5", [
          makeNode("text", `${base}Heading`, taken, { text: heading, style: "heading" }, "text-sm font-semibold text-foreground"),
          ...items.map((label, idx) =>
            makeNode("link", `${base}Link${idx + 1}`, taken, { label }, "text-sm text-muted-foreground transition-colors hover:text-foreground"),
          ),
        ]);
      const top = makeNode("container", "FooterTop", taken, { layout: "grid" }, "mx-auto grid w-full max-w-6xl grid-cols-1 gap-8 md:grid-cols-4", [
        brandCol,
        linkCol("FooterProductCol", "Product", ["Features", "Pricing", "Changelog", "Roadmap"]),
        linkCol("FooterCompanyCol", "Company", ["About", "Blog", "Careers", "Contact"]),
        linkCol("FooterLegalCol", "Legal", ["Privacy Policy", "Terms of Service", "Security"]),
      ]);
      const bottom = makeNode("container", "FooterBottom", taken, { layout: "row" }, "mx-auto mt-10 flex w-full max-w-6xl flex-wrap items-center justify-between gap-4 border-t border-border pt-6 text-xs text-muted-foreground", [
        makeNode("text", "FooterCopyright", taken, { text: "© 2026 Masih Awam. All rights reserved.", style: "muted" }, "text-xs text-muted-foreground"),
        makeNode("container", "FooterBottomLinks", taken, { layout: "row" }, "flex items-center gap-4", [
          makeNode("link", "FooterStatusLink", taken, { label: "Status" }, "text-xs text-muted-foreground hover:text-foreground"),
          makeNode("link", "FooterDocsLink", taken, { label: "Docs" }, "text-xs text-muted-foreground hover:text-foreground"),
        ]),
      ]);
      return makeNode("container", "SiteFooter", taken, { layout: "column" }, "w-full border-t border-border bg-card px-6 py-12 text-card-foreground", [
        top,
        bottom,
      ]);
    },
  },
];
