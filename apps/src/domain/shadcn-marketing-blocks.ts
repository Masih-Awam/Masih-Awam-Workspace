import { siGithub, siJetbrains, siLinear, siStripe, siSupabase, siVercel } from "simple-icons";
import { makeModalDialog, makeNode, matchScreenId, type LayoutPatternSpec } from "./pattern-helpers";

const brandSvg = (path: string) => `<svg viewBox="0 0 24 24" fill="currentColor" xmlns="http://www.w3.org/2000/svg"><path d="${path}"/></svg>`;

export const MARKETING_BLOCKS: readonly LayoutPatternSpec[] = [
  {
    id: "site-header",
    name: "Navigation Bar",
    description: "Responsive marketing navbar with editable brand logo, navigation links, and sign-in/CTA buttons.",
    group: "blocks",
    icon: "siteHeader",
    build: (takenNames, ctx) => {
      const taken = [...takenNames];
      const loginScreenId = matchScreenId(ctx, ["login", "signin", "sign in"]);
      const signupScreenId = matchScreenId(ctx, ["signup", "sign up", "register"], false);
      const brand = makeNode(
        "container",
        "SiteBrand",
        taken,
        { layout: "row", shellRole: "brand", title: "Masih Awam", subtitle: "" },
        "flex items-center gap-2.5",
      );
      const navLink = (base: string, label: string, href: string) =>
        makeNode("link", base, taken, { label, href }, "text-sm font-medium text-muted-foreground transition-colors hover:text-foreground");
      const nav = makeNode("container", "HeaderNav", taken, { layout: "row" }, "hidden items-center gap-6 md:flex", [
        navLink("NavFeaturesLink", "Features", "#features"),
        navLink("NavPricingLink", "Pricing", "#pricing"),
        navLink("NavDocsLink", "Docs", "#cta"),
        navLink("NavBlogLink", "Blog", "#footer"),
      ]);
      const actions = makeNode("container", "HeaderActions", taken, { layout: "row" }, "flex items-center gap-2", [
        makeNode(
          "button",
          "SignInBtn",
          taken,
          { label: "Sign in", variant: "ghost", ...(loginScreenId ? { screenId: loginScreenId } : {}) },
          "inline-flex h-9 cursor-pointer items-center justify-center rounded-md px-3 text-sm font-medium text-foreground transition-colors hover:bg-accent",
        ),
        makeNode(
          "button",
          "GetStartedBtn",
          taken,
          { label: "Get Started", variant: "default", href: "#pricing", ...(signupScreenId ? { screenId: signupScreenId } : {}) },
          "inline-flex h-9 cursor-pointer items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90",
        ),
      ]);
      return makeNode("container", "SiteHeader", taken, { layout: "row", dataSlot: "nav", patternId: "site-header", navbarStyle: "classic" }, "flex w-full items-center justify-between gap-4 border-b border-border bg-background/95 px-6 py-3.5 text-foreground", [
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
    build: (takenNames, ctx) => {
      const taken = [...takenNames];
      const primaryScreenId = matchScreenId(ctx, ["signup", "sign up", "dashboard"], false);
      const secondaryScreenId = matchScreenId(ctx, ["demo", "dashboard"], false);
      return makeNode(
        "container",
        "HeroSection",
        taken,
        {
          layout: "column",
          domId: "hero",
          shellRole: "hero",
          heroStyle: "style-1",
          badge: "New · Studio v2.0 is live",
          title: "Build modern web apps without the boilerplate",
          subtitle: "Design screens visually, wire real data and logic, and publish production React apps in one click.",
          primaryLabel: "Get Started",
          secondaryLabel: "View Live Demo",
          ...(primaryScreenId ? { screenId: primaryScreenId } : {}),
          ...(secondaryScreenId ? { secondaryScreenId } : {}),
          src: "https://images.unsplash.com/photo-1522071820081-009f0129c71c?auto=format&fit=crop&w=1400&q=80",
          alt: "Product workspace preview",
        },
        "w-full bg-background text-foreground",
      );
    },
  },
  {
    id: "logo-cloud",
    name: "Logo Cloud",
    description: "Social proof logo strip, marquee, hairline bento grid, or split grid of partner brands.",
    group: "blocks",
    icon: "logoCloud",
    build: (takenNames) => {
      const taken = [...takenNames];
      const logo = (base: string, svgPath: string, label: string) =>
        makeNode("container", base, taken, { layout: "row", shellRole: "logo-item" }, "inline-flex items-center gap-2", [
          makeNode("svg", `${base}Logo`, taken, { markup: brandSvg(svgPath), ariaLabel: label }, "size-5 shrink-0"),
          makeNode("text", `${base}Name`, taken, { text: label, style: "body" }, "text-base font-semibold tracking-tight"),
        ]);
      return makeNode("container", "LogoCloud", taken, { layout: "column", patternId: "logo-cloud", logoCloudStyle: "centered-row" }, "w-full", [
        makeNode("text", "LogoCloudCaption", taken, { text: "Trusted by industry leaders and developers worldwide", style: "muted" }, "text-xs font-medium tracking-wide text-muted-foreground"),
        makeNode("container", "LogoCloudRow", taken, { layout: "row" }, "w-full", [
          logo("LogoItem1", siJetbrains.path, "JetBrains"),
          logo("LogoItem2", siLinear.path, "Linear"),
          logo("LogoItem3", siVercel.path, "Vercel"),
          logo("LogoItem4", siSupabase.path, "Supabase"),
          logo("LogoItem5", siStripe.path, "Stripe"),
          logo("LogoItem6", siGithub.path, "GitHub"),
        ]),
      ]);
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
        makeNode("container", base, taken, { layout: "column", dataSlot: "card" }, "flex flex-col gap-3 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm", [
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
      return makeNode("container", "FeatureGrid", taken, { layout: "column", domId: "features", patternId: "feature-grid", featureStyle: "cards-grid", eyebrow: "Plus and Pro", ctaLabel: "See pricing" }, "flex w-full flex-col gap-10 bg-background px-6 py-16 text-foreground", [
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
    build: (takenNames, ctx) => {
      const taken = [...takenNames];
      const planScreenId = matchScreenId(ctx, ["signup", "sign up", "login"], false);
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
          { layout: "column", dataSlot: "card" },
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
              { label: ctaLabel, variant: highlighted ? "default" : "outline", href: "#cta", ...(planScreenId ? { screenId: planScreenId } : {}) },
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
      return makeNode("container", "PricingSection", taken, { layout: "column", domId: "pricing", patternId: "pricing-section", pricingStyle: "classic-cards", billingDiscount: "Save 20%" }, "flex w-full flex-col gap-10 bg-background px-6 py-16 text-foreground", [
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
    build: (takenNames, ctx) => {
      const taken = [...takenNames];
      const signupScreenId = matchScreenId(ctx, ["signup", "sign up", "dashboard"]);
      const copy = makeNode("container", "CtaCopy", taken, { layout: "column" }, "flex max-w-xl flex-col gap-2", [
        makeNode("text", "CtaTitle", taken, { text: "Ready to launch your next app?", style: "heading" }, "text-2xl font-bold tracking-tight text-foreground sm:text-3xl"),
        makeNode("text", "CtaSubtitle", taken, { text: "Start building visually today and ship to production in minutes.", style: "muted" }, "text-sm text-muted-foreground sm:text-base"),
      ]);
      const actions = makeNode("container", "CtaActions", taken, { layout: "row" }, "flex flex-wrap items-center gap-3", [
        makeNode(
          "button",
          "CtaPrimaryBtn",
          taken,
          { label: "Create Workspace", variant: "default", ...(signupScreenId ? { screenId: signupScreenId } : {}), feedbackMessage: "Workspace ready!" },
          "inline-flex h-10 cursor-pointer items-center justify-center rounded-md bg-primary px-5 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90",
        ),
        makeNode(
          "button",
          "CtaSecondaryBtn",
          taken,
          { label: "Book a Demo", variant: "outline", openDialogId: "book-demo-modal" },
          "inline-flex h-10 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-5 text-sm font-medium text-foreground shadow-xs transition-colors hover:bg-accent",
        ),
      ]);
      const demoModal = makeModalDialog(
        "BookDemoModal",
        "book-demo-modal",
        "Book a Live Demo",
        taken,
        [
          { baseName: "DemoName", label: "Your Name", placeholder: "Alex Doe" },
          { baseName: "DemoEmail", label: "Work Email", placeholder: "alex@company.com", inputType: "email" },
        ],
        "Request Demo",
        "Demo request received! We'll reach out shortly.",
      );
      const card = makeNode("container", "CtaCard", taken, { layout: "row", dataSlot: "card" }, "mx-auto flex w-full max-w-5xl flex-col items-center justify-between gap-6 rounded-2xl border border-border bg-card px-8 py-12 text-center shadow-sm md:flex-row md:text-left", [
        copy,
        actions,
      ]);
      return makeNode("container", "CtaBanner", taken, { layout: "column", domId: "cta" }, "w-full px-6 py-12 text-foreground", [card, demoModal]);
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
          { layout: "row", shellRole: "brand", title: "Masih Awam", subtitle: "" },
          "flex items-center gap-2.5",
        ),
        makeNode("text", "FooterTagline", taken, { text: "Visual full-stack studio for modern web teams.", style: "muted" }, "text-sm leading-relaxed text-muted-foreground"),
      ]);
      const linkCol = (base: string, heading: string, items: readonly { label: string; href: string }[]) =>
        makeNode("container", base, taken, { layout: "column" }, "flex flex-col gap-2.5", [
          makeNode("text", `${base}Heading`, taken, { text: heading, style: "heading" }, "text-sm font-semibold text-foreground"),
          ...items.map((item, idx) =>
            makeNode("link", `${base}Link${idx + 1}`, taken, { label: item.label, href: item.href }, "text-sm text-muted-foreground transition-colors hover:text-foreground"),
          ),
        ]);
      const top = makeNode("container", "FooterTop", taken, { layout: "grid" }, "mx-auto grid w-full max-w-6xl grid-cols-1 gap-8 md:grid-cols-4", [
        brandCol,
        linkCol("FooterProductCol", "Product", [
          { label: "Features", href: "#features" },
          { label: "Pricing", href: "#pricing" },
          { label: "Changelog", href: "#hero" },
          { label: "Roadmap", href: "#cta" },
        ]),
        linkCol("FooterCompanyCol", "Company", [
          { label: "About", href: "#hero" },
          { label: "Blog", href: "#features" },
          { label: "Careers", href: "#cta" },
          { label: "Contact", href: "#cta" },
        ]),
        linkCol("FooterLegalCol", "Legal", [
          { label: "Privacy Policy", href: "#footer" },
          { label: "Terms of Service", href: "#footer" },
          { label: "Security", href: "#features" },
        ]),
      ]);
      const bottom = makeNode("container", "FooterBottom", taken, { layout: "row" }, "mx-auto mt-10 flex w-full max-w-6xl flex-wrap items-center justify-between gap-4 border-t border-border pt-6 text-xs text-muted-foreground", [
        makeNode("text", "FooterCopyright", taken, { text: "© 2026 Masih Awam. All rights reserved.", style: "muted" }, "text-xs text-muted-foreground"),
        makeNode("container", "FooterBottomLinks", taken, { layout: "row" }, "flex items-center gap-4", [
          makeNode("link", "FooterStatusLink", taken, { label: "Status", href: "#hero" }, "text-xs text-muted-foreground hover:text-foreground"),
          makeNode("link", "FooterDocsLink", taken, { label: "Docs", href: "#features" }, "text-xs text-muted-foreground hover:text-foreground"),
        ]),
      ]);
      return makeNode(
        "container",
        "SiteFooter",
        taken,
        { layout: "column", domId: "footer", patternId: "site-footer", footerStyle: "columns", newsletterTitle: "Stay in the loop", newsletterCta: "Subscribe" },
        "w-full border-t border-border bg-background px-6 py-12 text-foreground",
        [top, bottom],
      );
    },
  },
];
