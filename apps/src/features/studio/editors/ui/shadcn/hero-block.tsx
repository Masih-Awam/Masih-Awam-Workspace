import { DesignSystemIcon } from "@/components/DesignSystemIcon";
import { assetPreviewUrl } from "@/adapters/assets-api";
import type { Scope } from "@/domain/expression";
import { showValue } from "@/domain/preview";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";

const DEFAULT_HERO_PHOTO = "https://images.unsplash.com/photo-1522071820081-009f0129c71c?auto=format&fit=crop&w=1400&q=80";
const DEFAULT_HERO_SCREENSHOT = "https://images.unsplash.com/photo-1551288049-bebda4e38f71?auto=format&fit=crop&w=1400&q=80";

const safeImage = (value: string): boolean => /^(https:\/\/|data:image\/|\/)/i.test(value.trim());

function resolveHeroImageUrl(project: Project, scope: Scope, assetId: string | undefined, srcExpr: string | undefined, fallback: string): string {
  const asset = assetId ? project.elements.find((entry) => entry.kind === "asset" && entry.id === assetId) : undefined;
  const assetUrl = asset?.kind === "asset" ? assetPreviewUrl(project.id, asset) : "";
  if (assetUrl && safeImage(assetUrl)) return assetUrl;
  if (srcExpr?.trim()) {
    if (safeImage(srcExpr)) return srcExpr.trim();
    const src = showValue(srcExpr, scope);
    if (src.text && !src.failed && safeImage(src.text)) return src.text;
  }
  return fallback;
}

export function StudioHeroView({
  props: p,
  domId,
  className,
  domEditProps,
  project,
  scope,
  isEdit,
  onPrimary,
  onSecondary,
}: {
  props: Record<string, string>;
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  project: Project;
  scope: Scope;
  isEdit: boolean;
  onPrimary: () => void;
  onSecondary: () => void;
}) {
  const style = p.heroStyle || "style-1";
  const badge = p.badge ?? "New · Studio v2.0 is live";
  const title = p.title || "Build modern web apps without the boilerplate";
  const subtitle = p.subtitle || "Design screens visually, wire real data and logic, and publish production React apps in one click.";
  const primaryLabel = p.primaryLabel || "Get Started";
  const secondaryLabel = p.secondaryLabel || "View Live Demo";
  const alt = p.alt || title;
  const fallback = style === "style-6" ? DEFAULT_HERO_SCREENSHOT : DEFAULT_HERO_PHOTO;
  const imageUrl = resolveHeroImageUrl(project, scope, p.asset, p.src, fallback);

  const handlePrimaryClick = (e: React.MouseEvent) => {
    if (isEdit) return;
    e.stopPropagation();
    onPrimary();
  };
  const handleSecondaryClick = (e: React.MouseEvent) => {
    if (isEdit) return;
    e.stopPropagation();
    onSecondary();
  };

  if (style === "style-2") {
    const highlights = ["Zero boilerplate React & Go codegen", "68+ accessible shadcn/ui blocks", "1-click isolated sandbox publish"];
    return (
      <section {...domEditProps} id={domId} data-hero-style={style} className={cn(className, "px-5 py-10 sm:px-6 md:py-20 lg:py-24")}>
        <div className="mx-auto flex w-full max-w-5xl flex-col gap-5 border-t-2 border-foreground pt-6 sm:gap-8 sm:pt-8">
          {badge ? <p className="text-xs font-semibold tracking-widest text-muted-foreground uppercase">{badge}</p> : null}
          <h1 className="max-w-4xl text-[28px] leading-[1.15] font-bold tracking-tight text-foreground sm:text-4xl md:text-5xl lg:text-6xl">{title}</h1>
          <div className="grid grid-cols-1 gap-6 border-t border-border pt-6 sm:pt-8 md:grid-cols-2 md:gap-10">
            <div className="flex flex-col items-start gap-4 sm:gap-5">
              <p className="text-[15px] leading-relaxed text-muted-foreground sm:text-lg">{subtitle}</p>
              <div className="flex w-full flex-col gap-3 sm:w-auto sm:flex-row sm:items-center">
                <button
                  type="button"
                  data-slot="button"
                  data-variant="default"
                  onClick={handlePrimaryClick}
                  className="inline-flex h-11 w-full cursor-pointer items-center justify-center gap-2 rounded-md bg-primary px-6 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90 sm:h-10 sm:w-auto"
                >
                  <span>{primaryLabel}</span>
                  <DesignSystemIcon name="arrow-right" className="size-4" />
                </button>
                <button
                  type="button"
                  data-slot="button"
                  data-variant="outline"
                  onClick={handleSecondaryClick}
                  className="inline-flex h-11 w-full cursor-pointer items-center justify-center rounded-md border border-input bg-background px-6 text-sm font-medium text-foreground shadow-xs transition-colors hover:bg-accent sm:h-10 sm:w-auto"
                >
                  {secondaryLabel}
                </button>
              </div>
            </div>
            <ul className="flex flex-col justify-center gap-3">
              {highlights.map((item) => (
                <li key={item} className="flex items-center gap-2.5 text-sm font-medium text-foreground">
                  <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-primary/10 text-primary">
                    <DesignSystemIcon name="check" className="size-3.5" />
                  </span>
                  <span>{item}</span>
                </li>
              ))}
            </ul>
          </div>
        </div>
      </section>
    );
  }

  if (style === "style-3") {
    return (
      <section {...domEditProps} id={domId} data-hero-style={style} className={cn(className, "px-5 py-10 sm:px-6 md:py-20 lg:py-24")}>
        <div className="mx-auto grid w-full max-w-6xl grid-cols-1 items-center gap-8 md:grid-cols-12 md:gap-10">
          <div className="flex flex-col items-start gap-4 text-left sm:gap-5 md:col-span-6">
            {badge ? (
              <div className="inline-flex items-center gap-2 rounded-full border border-border bg-muted/60 px-3.5 py-1 text-xs font-medium text-foreground">
                <DesignSystemIcon name="sparkles" className="size-3.5 text-primary" />
                <span>{badge}</span>
              </div>
            ) : null}
            <h1 className="text-[28px] leading-[1.15] font-bold tracking-tight text-foreground sm:text-4xl md:text-5xl">{title}</h1>
            <p className="max-w-xl text-[15px] leading-relaxed text-muted-foreground sm:text-lg">{subtitle}</p>
            <div className="flex w-full flex-col gap-3 sm:w-auto sm:flex-row sm:items-center">
              <button
                type="button" data-slot="button" data-variant="default"
                onClick={handlePrimaryClick}
                className="inline-flex h-11 w-full cursor-pointer items-center justify-center gap-2 rounded-md bg-primary px-6 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90 sm:h-10 sm:w-auto"
              >
                <span>{primaryLabel}</span>
                <DesignSystemIcon name="arrow-right" className="size-4" />
              </button>
              <button
                type="button" data-slot="button" data-variant="outline"
                onClick={handleSecondaryClick}
                className="inline-flex h-11 w-full cursor-pointer items-center justify-center rounded-md border border-input bg-background px-6 text-sm font-medium text-foreground shadow-xs transition-colors hover:bg-accent sm:h-10 sm:w-auto"
              >
                {secondaryLabel}
              </button>
            </div>
            <p className="text-xs text-muted-foreground">No credit card required · Ready for production publish</p>
          </div>
          <div className="md:col-span-6">
            <img src={imageUrl} alt={alt} className="aspect-[4/3] w-full rounded-2xl border border-border object-cover shadow-md" />
          </div>
        </div>
      </section>
    );
  }

  if (style === "style-4") {
    return (
      <section {...domEditProps} id={domId} data-hero-style={style} className={cn(className, "px-5 py-10 sm:px-6 md:py-20 lg:py-24")}>
        <div className="mx-auto grid w-full max-w-6xl grid-cols-1 items-center gap-8 md:grid-cols-12 md:gap-10">
          <div className="order-2 md:order-1 md:col-span-6">
            <img src={imageUrl} alt={alt} className="aspect-[4/3] w-full rounded-2xl border border-border object-cover shadow-md" />
          </div>
          <div className="order-1 flex flex-col items-start gap-4 text-left sm:gap-5 md:order-2 md:col-span-6">
            {badge ? (
              <div className="inline-flex items-center gap-2 rounded-full border border-border bg-muted/60 px-3.5 py-1 text-xs font-medium text-foreground">
                <DesignSystemIcon name="sparkles" className="size-3.5 text-primary" />
                <span>{badge}</span>
              </div>
            ) : null}
            <h1 className="text-[28px] leading-[1.15] font-bold tracking-tight text-foreground sm:text-4xl md:text-5xl">{title}</h1>
            <p className="max-w-xl text-[15px] leading-relaxed text-muted-foreground sm:text-lg">{subtitle}</p>
            <div className="flex w-full flex-col gap-3 sm:w-auto sm:flex-row sm:items-center">
              <button
                type="button" data-slot="button" data-variant="default"
                onClick={handlePrimaryClick}
                className="inline-flex h-11 w-full cursor-pointer items-center justify-center gap-2 rounded-md bg-primary px-6 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90 sm:h-10 sm:w-auto"
              >
                <span>{primaryLabel}</span>
                <DesignSystemIcon name="arrow-right" className="size-4" />
              </button>
              <button
                type="button" data-slot="button" data-variant="outline"
                onClick={handleSecondaryClick}
                className="inline-flex h-11 w-full cursor-pointer items-center justify-center rounded-md border border-input bg-background px-6 text-sm font-medium text-foreground shadow-xs transition-colors hover:bg-accent sm:h-10 sm:w-auto"
              >
                {secondaryLabel}
              </button>
            </div>
          </div>
        </div>
      </section>
    );
  }

  if (style === "style-5") {
    return (
      <section
        {...domEditProps}
        id={domId}
        data-hero-style={style}
        className={cn(className, "relative flex min-h-[460px] items-end overflow-hidden px-5 pt-20 pb-10 text-white sm:min-h-[520px] sm:items-center sm:px-6 sm:py-24")}
      >
        <img src={imageUrl} alt={alt} className="absolute inset-0 size-full object-cover" />
        <div className="absolute inset-0 bg-gradient-to-b from-zinc-950/45 via-zinc-950/65 to-zinc-950/90" aria-hidden="true" />
        <div className="relative z-10 mx-auto flex w-full max-w-3xl flex-col items-start gap-4 text-left sm:items-center sm:gap-6 sm:text-center">
          {badge ? (
            <div className="inline-flex items-center gap-2 rounded-full border border-white/20 bg-white/10 px-3.5 py-1 text-xs font-medium text-white backdrop-blur-xs">
              <DesignSystemIcon name="sparkles" className="size-3.5" />
              <span>{badge}</span>
            </div>
          ) : null}
          <h1 className="text-[28px] leading-[1.15] font-bold tracking-tight text-white sm:text-4xl md:text-5xl lg:text-6xl">{title}</h1>
          <p className="max-w-2xl text-[15px] leading-relaxed text-zinc-200 sm:text-lg">{subtitle}</p>
          <div className="flex w-full flex-col gap-3 pt-1 sm:w-auto sm:flex-row sm:items-center sm:justify-center sm:pt-2">
            <button
              type="button"
              data-slot="button"
              data-variant="default"
              onClick={handlePrimaryClick}
              className="inline-flex h-11 w-full cursor-pointer items-center justify-center gap-2 rounded-md bg-white px-6 text-sm font-medium text-zinc-950 shadow-xs transition-colors hover:bg-zinc-200 sm:h-10 sm:w-auto"
            >
              <span>{primaryLabel}</span>
              <DesignSystemIcon name="arrow-right" className="size-4" />
            </button>
            <button
              type="button"
              data-slot="button"
              data-variant="outline"
              onClick={handleSecondaryClick}
              className="inline-flex h-11 w-full cursor-pointer items-center justify-center rounded-md border border-white/30 bg-white/10 px-6 text-sm font-medium text-white backdrop-blur-xs transition-colors hover:bg-white/20 sm:h-10 sm:w-auto"
            >
              {secondaryLabel}
            </button>
          </div>
        </div>
      </section>
    );
  }

  if (style === "style-6") {
    return (
      <section {...domEditProps} id={domId} data-hero-style={style} className={cn(className, "px-5 py-10 sm:px-6 md:py-20 lg:py-24")}>
        <div className="mx-auto flex w-full max-w-5xl flex-col items-start gap-5 text-left sm:items-center sm:gap-8 sm:text-center">
          {badge ? (
            <div className="inline-flex items-center gap-2 rounded-full border border-border bg-muted/60 px-3.5 py-1 text-xs font-medium text-foreground">
              <DesignSystemIcon name="sparkles" className="size-3.5 text-primary" />
              <span>{badge}</span>
            </div>
          ) : null}
          <div className="flex max-w-2xl flex-col items-start gap-3 sm:items-center sm:gap-4">
            <h1 className="text-[28px] leading-[1.15] font-bold tracking-tight text-foreground sm:text-4xl md:text-5xl">{title}</h1>
            <p className="text-[15px] leading-relaxed text-muted-foreground sm:text-lg">{subtitle}</p>
          </div>
          <div className="flex w-full flex-col gap-3 sm:w-auto sm:flex-row sm:items-center sm:justify-center">
            <button
              type="button"
              data-slot="button"
              data-variant="default"
              onClick={handlePrimaryClick}
              className="inline-flex h-11 w-full cursor-pointer items-center justify-center gap-2 rounded-md bg-primary px-6 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90 sm:h-10 sm:w-auto"
            >
              <span>{primaryLabel}</span>
              <DesignSystemIcon name="arrow-right" className="size-4" />
            </button>
            <button
              type="button"
              data-slot="button"
              data-variant="outline"
              onClick={handleSecondaryClick}
              className="inline-flex h-11 w-full cursor-pointer items-center justify-center rounded-md border border-input bg-background px-6 text-sm font-medium text-foreground shadow-xs transition-colors hover:bg-accent sm:h-10 sm:w-auto"
            >
              {secondaryLabel}
            </button>
          </div>
          <div className="w-full overflow-hidden rounded-2xl border border-border bg-card p-1.5 shadow-xl sm:p-2">
            <div className="flex items-center gap-1.5 border-b border-border px-3 py-2">
              <span className="size-2.5 rounded-full bg-rose-400/80" />
              <span className="size-2.5 rounded-full bg-amber-400/80" />
              <span className="size-2.5 rounded-full bg-emerald-400/80" />
              <span className="ml-2 h-2.5 w-32 rounded-full bg-muted" />
            </div>
            <img src={imageUrl} alt={alt} className="mt-2 aspect-[16/10] w-full rounded-lg object-cover sm:aspect-[16/9]" />
          </div>
        </div>
      </section>
    );
  }

  return (
    <section {...domEditProps} id={domId} data-hero-style={style} className={cn(className, "px-5 py-10 sm:px-6 md:py-20 lg:py-24")}>
      <div className="mx-auto flex w-full max-w-4xl flex-col items-start gap-5 text-left sm:items-center sm:gap-8 sm:text-center">
        {badge ? (
          <div className="inline-flex items-center gap-2 rounded-full border border-border bg-muted/60 px-3.5 py-1 text-xs font-medium text-foreground">
            <DesignSystemIcon name="sparkles" className="size-3.5 text-primary" />
            <span>{badge}</span>
          </div>
        ) : null}
        <div className="flex max-w-3xl flex-col items-start gap-3 sm:items-center sm:gap-4">
          <h1 className="text-[28px] leading-[1.15] font-bold tracking-tight text-foreground sm:text-4xl md:text-5xl lg:text-6xl">{title}</h1>
          <p className="max-w-2xl text-[15px] leading-relaxed text-muted-foreground sm:text-lg">{subtitle}</p>
        </div>
        <div className="flex w-full flex-col gap-3 sm:w-auto sm:flex-row sm:items-center sm:justify-center">
          <button
            type="button"
            data-slot="button"
            data-variant="default"
            onClick={handlePrimaryClick}
            className="inline-flex h-11 w-full cursor-pointer items-center justify-center gap-2 rounded-md bg-primary px-6 text-sm font-medium text-primary-foreground shadow-xs transition-colors hover:bg-primary/90 sm:h-10 sm:w-auto"
          >
            <span>{primaryLabel}</span>
            <DesignSystemIcon name="arrow-right" className="size-4" />
          </button>
          <button
            type="button"
            data-slot="button"
            data-variant="outline"
            onClick={handleSecondaryClick}
            className="inline-flex h-11 w-full cursor-pointer items-center justify-center rounded-md border border-input bg-background px-6 text-sm font-medium text-foreground shadow-xs transition-colors hover:bg-accent sm:h-10 sm:w-auto"
          >
            {secondaryLabel}
          </button>
        </div>
        <div className="grid w-full max-w-3xl grid-cols-3 divide-x divide-border rounded-xl border border-border bg-card p-3 text-center text-card-foreground shadow-sm sm:p-6">
          <div className="flex flex-col items-center gap-0.5 px-2 sm:gap-1">
            <span className="text-lg font-bold tracking-tight text-foreground sm:text-2xl">68+</span>
            <span className="text-[11px] text-muted-foreground sm:text-xs">Components</span>
          </div>
          <div className="flex flex-col items-center gap-0.5 px-2 sm:gap-1">
            <span className="text-lg font-bold tracking-tight text-foreground sm:text-2xl">1-Click</span>
            <span className="text-[11px] text-muted-foreground sm:text-xs">Publish</span>
          </div>
          <div className="flex flex-col items-center gap-0.5 px-2 sm:gap-1">
            <span className="text-lg font-bold tracking-tight text-foreground sm:text-2xl">100%</span>
            <span className="text-[11px] text-muted-foreground sm:text-xs">Type-Safe</span>
          </div>
        </div>
      </div>
    </section>
  );
}
