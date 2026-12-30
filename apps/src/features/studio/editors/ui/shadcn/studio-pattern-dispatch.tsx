import type { ReactNode } from "react";
import { ACTIVITY_VARIANT_CSS } from "./activity-feed-variant";
import { StudioEmptyStateView } from "./empty-state-variant";
import { StudioNotificationCenterView } from "./notification-center-variant";
import { StudioSettingsView } from "./settings-variant";
import { StudioNavbarView } from "./navbar-variant";
import { StudioLogoCloudView } from "./logo-cloud-variant";
import { StudioFeatureGridView } from "./feature-grid-variant";
import { StudioPricingView } from "./pricing-variant";
import { StudioFooterView } from "./footer-variant";
import { StudioStatCardsView } from "./stat-cards-variant";
import { TABLE_VARIANT_CSS } from "@/domain/table-variant";

export function renderStudioPatternVariant({
  props,
  resolved,
  domId,
  className,
  domEditProps,
  isEdit,
  portalContainer,
  customImageUrl,
  notify,
  renderChildren,
}: {
  props: Record<string, string | undefined>;
  resolved: Record<string, string | undefined>;
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  isEdit: boolean;
  portalContainer?: HTMLElement | null;
  customImageUrl?: string;
  notify?: (message: string) => void;
  renderChildren: () => ReactNode;
}): ReactNode | undefined {
  const patternKey = props.patternId || props.shellRole;
  switch (patternKey) {
    case "stat-cards":
      return (
        <StudioStatCardsView domId={domId} className={className} domEditProps={domEditProps} statCardStyle={props.statCardStyle}>
          {renderChildren()}
        </StudioStatCardsView>
      );
    case "notification-center":
      return (
        <StudioNotificationCenterView
          domId={domId}
          className={className}
          domEditProps={domEditProps}
          notificationStyle={props.notificationStyle}
          isEdit={isEdit}
          portalContainer={portalContainer}
          onMarkAllRead={() => notify?.("All notifications marked as read.")}
        >
          {renderChildren()}
        </StudioNotificationCenterView>
      );
    case "settings-card":
      return (
        <StudioSettingsView
          domId={domId}
          className={className}
          domEditProps={domEditProps}
          settingsStyle={props.settingsStyle}
          tabs={resolved.tabs}
          isEdit={isEdit}
          onAction={(msg) => notify?.(msg)}
        >
          {renderChildren()}
        </StudioSettingsView>
      );
    case "empty-state":
      return (
        <StudioEmptyStateView
          domId={domId}
          className={className}
          domEditProps={domEditProps}
          emptyStyle={props.emptyStyle}
          isEdit={isEdit}
          onGuideClick={(title) => notify?.(`Opened "${title}".`)}
        >
          {renderChildren()}
        </StudioEmptyStateView>
      );
    case "data-table-card":
      return (
        <div {...domEditProps} id={domId} data-table-card="1" data-table-style={props.tableStyle || "default"} className={className}>
          <style data-ma-table-css="1">{TABLE_VARIANT_CSS}</style>
          {renderChildren()}
        </div>
      );
    case "activity-feed":
      return (
        <div {...domEditProps} id={domId} data-activity-feed="1" data-activity-style={props.activityStyle || "classic"} className={className}>
          <style data-ma-activity-css="1">{ACTIVITY_VARIANT_CSS}</style>
          {renderChildren()}
        </div>
      );
    case "site-header":
      return (
        <StudioNavbarView domId={domId} className={className} domEditProps={domEditProps} navbarStyle={props.navbarStyle} announcement={resolved.announcement}>
          {renderChildren()}
        </StudioNavbarView>
      );
    case "logo-cloud":
      return (
        <StudioLogoCloudView domId={domId} className={className} domEditProps={domEditProps} logoCloudStyle={props.logoCloudStyle}>
          {renderChildren()}
        </StudioLogoCloudView>
      );
    case "feature-grid":
      return (
        <StudioFeatureGridView
          domId={domId}
          className={className}
          domEditProps={domEditProps}
          featureStyle={props.featureStyle}
          eyebrow={resolved.eyebrow}
          ctaLabel={resolved.ctaLabel}
          imageUrl={customImageUrl}
          alt={resolved.alt}
          onCtaClick={() => notify?.(`"${resolved.ctaLabel || "See pricing"}" clicked.`)}
        >
          {renderChildren()}
        </StudioFeatureGridView>
      );
    case "pricing-section":
      return (
        <StudioPricingView
          domId={domId}
          className={className}
          domEditProps={domEditProps}
          pricingStyle={props.pricingStyle}
          billingDiscount={resolved.billingDiscount}
        >
          {renderChildren()}
        </StudioPricingView>
      );
    case "site-footer":
      return (
        <StudioFooterView
          domId={domId}
          className={className}
          domEditProps={domEditProps}
          footerStyle={props.footerStyle}
          newsletterTitle={resolved.newsletterTitle}
          newsletterCta={resolved.newsletterCta}
          onSubscribe={(email) => notify?.(`Subscribed ${email}.`)}
        >
          {renderChildren()}
        </StudioFooterView>
      );
    case "logo-item":
      if (!customImageUrl) return undefined;
      return (
        <div {...domEditProps} id={domId} data-logo-item="1" className={className}>
          <img src={customImageUrl} alt={resolved.alt || "Logo"} className="h-6 max-w-[140px] object-contain" />
        </div>
      );
    default:
      return undefined;
  }
}
