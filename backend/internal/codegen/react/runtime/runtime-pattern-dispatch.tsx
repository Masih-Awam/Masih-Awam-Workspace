import type { ReactNode } from "react";
import { ACTIVITY_VARIANT_CSS } from "./activity-feed-variant";
import { RuntimeEmptyStateView } from "./empty-state-variant";
import { RuntimeNotificationCenterView } from "./notification-center-variant";
import { RuntimeSettingsView } from "./settings-variant";
import { RuntimeNavbarView } from "./navbar-variant";
import { RuntimeLogoCloudView } from "./logo-cloud-variant";
import { RuntimeFeatureGridView } from "./feature-grid-variant";
import { RuntimePricingView } from "./pricing-variant";
import { RuntimeFooterView } from "./footer-variant";
import { RuntimeStatCardsView } from "./stat-cards-variant";
import { TABLE_VARIANT_CSS } from "./table-variant";

export function renderRuntimePatternVariant({
  props,
  resolved,
  domId,
  className,
  iconLibrary,
  iconWeight,
  customImageUrl,
  renderChildren,
}: {
  props: Record<string, string | undefined>;
  resolved: Record<string, string | undefined>;
  domId?: string;
  className: string;
  iconLibrary?: string;
  iconWeight?: string;
  customImageUrl?: string;
  renderChildren: () => ReactNode;
}): ReactNode | undefined {
  const patternKey = props.patternId || props.shellRole;
  switch (patternKey) {
    case "stat-cards":
      return (
        <RuntimeStatCardsView domId={domId} className={className} statCardStyle={props.statCardStyle}>
          {renderChildren()}
        </RuntimeStatCardsView>
      );
    case "notification-center":
      return (
        <RuntimeNotificationCenterView
          domId={domId}
          className={className}
          notificationStyle={props.notificationStyle}
          iconLibrary={iconLibrary}
          iconWeight={iconWeight}
        >
          {renderChildren()}
        </RuntimeNotificationCenterView>
      );
    case "settings-card":
      return (
        <RuntimeSettingsView domId={domId} className={className} settingsStyle={props.settingsStyle} tabs={resolved.tabs}>
          {renderChildren()}
        </RuntimeSettingsView>
      );
    case "empty-state":
      return (
        <RuntimeEmptyStateView domId={domId} className={className} emptyStyle={props.emptyStyle}>
          {renderChildren()}
        </RuntimeEmptyStateView>
      );
    case "data-table-card":
      return (
        <div id={domId} data-table-card="1" data-table-style={props.tableStyle || "default"} className={className}>
          <style data-ma-table-css="1">{TABLE_VARIANT_CSS}</style>
          {renderChildren()}
        </div>
      );
    case "activity-feed":
      return (
        <div id={domId} data-activity-feed="1" data-activity-style={props.activityStyle || "classic"} className={className}>
          <style data-ma-activity-css="1">{ACTIVITY_VARIANT_CSS}</style>
          {renderChildren()}
        </div>
      );
    case "site-header":
      return (
        <RuntimeNavbarView domId={domId} className={className} navbarStyle={props.navbarStyle} announcement={resolved.announcement}>
          {renderChildren()}
        </RuntimeNavbarView>
      );
    case "logo-cloud":
      return (
        <RuntimeLogoCloudView domId={domId} className={className} logoCloudStyle={props.logoCloudStyle}>
          {renderChildren()}
        </RuntimeLogoCloudView>
      );
    case "feature-grid":
      return (
        <RuntimeFeatureGridView
          domId={domId}
          className={className}
          featureStyle={props.featureStyle}
          eyebrow={resolved.eyebrow}
          ctaLabel={resolved.ctaLabel}
          imageUrl={customImageUrl}
          alt={resolved.alt}
          iconLibrary={iconLibrary}
          iconWeight={iconWeight}
        >
          {renderChildren()}
        </RuntimeFeatureGridView>
      );
    case "pricing-section":
      return (
        <RuntimePricingView
          domId={domId}
          className={className}
          pricingStyle={props.pricingStyle}
          billingDiscount={resolved.billingDiscount}
        >
          {renderChildren()}
        </RuntimePricingView>
      );
    case "site-footer":
      return (
        <RuntimeFooterView
          domId={domId}
          className={className}
          footerStyle={props.footerStyle}
          newsletterTitle={resolved.newsletterTitle}
          newsletterCta={resolved.newsletterCta}
        >
          {renderChildren()}
        </RuntimeFooterView>
      );
    case "logo-item":
      if (!customImageUrl) return undefined;
      return (
        <div id={domId} data-logo-item="1" className={className}>
          <img src={customImageUrl} alt={resolved.alt || "Logo"} className="h-6 max-w-[140px] object-contain" />
        </div>
      );
    default:
      return undefined;
  }
}
