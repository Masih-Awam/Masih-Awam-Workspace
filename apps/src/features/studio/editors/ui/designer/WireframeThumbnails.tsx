/**
 * Lightweight miniature wireframe SVG thumbnails for Layouts & Templates in AddItemDrawer.
 * Uses `currentColor` and `var(--ring)` so every wireframe adapts cleanly to dark & light themes.
 */
export function WireframePreview({ kind, compact = false }: { kind: string; compact?: boolean }) {
  const sizeCls = compact ? "h-6 w-9" : "h-11 w-full";
  const ring = "var(--ring)";

  const renderShape = () => {
    switch (kind) {
      case "container":
        return (
          <>
            <rect x="6" y="4" width="48" height="28" rx="3" fill="none" stroke="currentColor" strokeOpacity="0.45" strokeDasharray="3 2" strokeWidth="1.5" />
            <rect x="12" y="10" width="36" height="5" rx="1.5" fill="currentColor" fillOpacity="0.35" />
            <rect x="12" y="18" width="24" height="5" rx="1.5" fill={ring} fillOpacity="0.6" />
          </>
        );
      case "section":
        return (
          <>
            <rect x="2" y="5" width="56" height="26" rx="2.5" fill="currentColor" fillOpacity="0.1" stroke="currentColor" strokeOpacity="0.35" />
            <rect x="10" y="11" width="40" height="4" rx="1.5" fill="currentColor" fillOpacity="0.45" />
            <rect x="16" y="18" width="28" height="4" rx="1.5" fill="currentColor" fillOpacity="0.25" />
          </>
        );
      case "grid":
        return (
          <>
            <rect x="6" y="5" width="22" height="11" rx="2" fill="currentColor" fillOpacity="0.22" stroke="currentColor" strokeOpacity="0.4" />
            <rect x="32" y="5" width="22" height="11" rx="2" fill={ring} fillOpacity="0.35" stroke={ring} strokeOpacity="0.7" />
            <rect x="6" y="20" width="22" height="11" rx="2" fill="currentColor" fillOpacity="0.22" stroke="currentColor" strokeOpacity="0.4" />
            <rect x="32" y="20" width="22" height="11" rx="2" fill="currentColor" fillOpacity="0.22" stroke="currentColor" strokeOpacity="0.4" />
          </>
        );
      case "cols2":
        return (
          <>
            <rect x="5" y="5" width="23" height="26" rx="2" fill="currentColor" fillOpacity="0.18" stroke="currentColor" strokeOpacity="0.4" />
            <rect x="32" y="5" width="23" height="26" rx="2" fill="currentColor" fillOpacity="0.18" stroke="currentColor" strokeOpacity="0.4" />
          </>
        );
      case "cols3":
        return (
          <>
            <rect x="4" y="5" width="15" height="26" rx="2" fill="currentColor" fillOpacity="0.18" stroke="currentColor" strokeOpacity="0.4" />
            <rect x="22.5" y="5" width="15" height="26" rx="2" fill="currentColor" fillOpacity="0.18" stroke="currentColor" strokeOpacity="0.4" />
            <rect x="41" y="5" width="15" height="26" rx="2" fill="currentColor" fillOpacity="0.18" stroke="currentColor" strokeOpacity="0.4" />
          </>
        );
      case "cols4":
        return (
          <>
            <rect x="3" y="5" width="11" height="26" rx="1.5" fill="currentColor" fillOpacity="0.18" stroke="currentColor" strokeOpacity="0.4" />
            <rect x="17" y="5" width="11" height="26" rx="1.5" fill="currentColor" fillOpacity="0.18" stroke="currentColor" strokeOpacity="0.4" />
            <rect x="31" y="5" width="11" height="26" rx="1.5" fill="currentColor" fillOpacity="0.18" stroke="currentColor" strokeOpacity="0.4" />
            <rect x="45" y="5" width="11" height="26" rx="1.5" fill="currentColor" fillOpacity="0.18" stroke="currentColor" strokeOpacity="0.4" />
          </>
        );
      case "heroSection":
        return (
          <>
            <rect x="8" y="6" width="22" height="4" rx="1.5" fill="currentColor" fillOpacity="0.65" />
            <rect x="8" y="13" width="18" height="3" rx="1" fill="currentColor" fillOpacity="0.3" />
            <rect x="8" y="21" width="14" height="5" rx="2" fill={ring} fillOpacity="0.85" />
            <rect x="34" y="6" width="20" height="24" rx="3" fill="currentColor" fillOpacity="0.16" stroke="currentColor" strokeOpacity="0.35" />
          </>
        );
      case "siteHeader":
        return (
          <>
            <rect x="4" y="11" width="52" height="14" rx="3" fill="currentColor" fillOpacity="0.12" stroke="currentColor" strokeOpacity="0.3" />
            <circle cx="11" cy="18" r="2.5" fill={ring} />
            <rect x="20" y="16.5" width="8" height="3" rx="1" fill="currentColor" fillOpacity="0.4" />
            <rect x="31" y="16.5" width="8" height="3" rx="1" fill="currentColor" fillOpacity="0.4" />
            <rect x="43" y="15" width="9" height="6" rx="2" fill={ring} fillOpacity="0.8" />
          </>
        );
      case "appShell":
        return (
          <>
            <rect x="4" y="4" width="14" height="28" rx="2" fill="currentColor" fillOpacity="0.2" stroke="currentColor" strokeOpacity="0.35" />
            <rect x="21" y="4" width="35" height="7" rx="1.5" fill="currentColor" fillOpacity="0.15" />
            <rect x="21" y="14" width="16" height="18" rx="2" fill={ring} fillOpacity="0.25" />
            <rect x="40" y="14" width="16" height="18" rx="2" fill="currentColor" fillOpacity="0.14" />
          </>
        );
      case "sidebar":
        return (
          <>
            <rect x="18" y="4" width="24" height="28" rx="2.5" fill="currentColor" fillOpacity="0.14" stroke="currentColor" strokeOpacity="0.35" />
            <rect x="21" y="7" width="18" height="3.5" rx="1" fill="currentColor" fillOpacity="0.35" />
            <rect x="21" y="13" width="18" height="3" rx="1" fill={ring} fillOpacity="0.75" />
            <rect x="21" y="17.5" width="18" height="2.5" rx="1" fill="currentColor" fillOpacity="0.25" />
            <rect x="21" y="21.5" width="18" height="2.5" rx="1" fill="currentColor" fillOpacity="0.25" />
            <rect x="21" y="26.5" width="18" height="3" rx="1" fill="currentColor" fillOpacity="0.3" />
          </>
        );
      case "topbar":
        return (
          <>
            <rect x="4" y="12" width="52" height="12" rx="2.5" fill="currentColor" fillOpacity="0.14" stroke="currentColor" strokeOpacity="0.35" />
            <rect x="7" y="15.5" width="5" height="5" rx="1" fill="currentColor" fillOpacity="0.45" />
            <rect x="14" y="16.5" width="10" height="3" rx="1" fill="currentColor" fillOpacity="0.35" />
            <rect x="27" y="15.5" width="14" height="5" rx="1.5" fill={ring} fillOpacity="0.22" stroke={ring} strokeOpacity="0.55" />
            <circle cx="46" cy="18" r="2" fill="currentColor" fillOpacity="0.35" />
            <rect x="50" y="15.5" width="4" height="5" rx="1" fill="currentColor" fillOpacity="0.35" />
          </>
        );
      case "userProfile":
        return (
          <>
            <rect x="14" y="4" width="32" height="14" rx="2.5" fill="currentColor" fillOpacity="0.14" stroke="currentColor" strokeOpacity="0.35" />
            <rect x="18" y="7.5" width="24" height="2.5" rx="1" fill="currentColor" fillOpacity="0.3" />
            <rect x="18" y="12" width="18" height="2.5" rx="1" fill="currentColor" fillOpacity="0.22" />
            <rect x="11" y="21" width="38" height="11" rx="3" fill={ring} fillOpacity="0.16" stroke={ring} strokeOpacity="0.55" />
            <circle cx="17.5" cy="26.5" r="3" fill={ring} fillOpacity="0.85" />
            <rect x="23" y="24" width="16" height="2.2" rx="1" fill="currentColor" fillOpacity="0.45" />
            <rect x="23" y="27.5" width="21" height="1.8" rx="0.9" fill="currentColor" fillOpacity="0.25" />
          </>
        );
      case "loginScreen":
      case "signupScreen":
        return (
          <>
            <rect x="15" y="4" width="30" height="28" rx="3" fill="currentColor" fillOpacity="0.12" stroke="currentColor" strokeOpacity="0.35" />
            <rect x="20" y="10" width="20" height="4" rx="1" fill="currentColor" fillOpacity="0.3" />
            <rect x="20" y="17" width="20" height="4" rx="1" fill="currentColor" fillOpacity="0.3" />
            <rect x="20" y="24" width="20" height="4" rx="1.5" fill={ring} fillOpacity="0.85" />
          </>
        );
      case "resetPasswordScreen":
        return (
          <>
            <rect x="15" y="4" width="30" height="28" rx="3" fill="currentColor" fillOpacity="0.12" stroke="currentColor" strokeOpacity="0.35" />
            <circle cx="30" cy="10.5" r="2.2" fill={ring} fillOpacity="0.85" />
            <rect x="20" y="15.5" width="20" height="4" rx="1" fill="currentColor" fillOpacity="0.3" />
            <rect x="20" y="21.5" width="20" height="4" rx="1.5" fill={ring} fillOpacity="0.85" />
            <rect x="24" y="27.5" width="12" height="2" rx="1" fill="currentColor" fillOpacity="0.28" />
          </>
        );
      case "pricingSection":
        return (
          <>
            <rect x="5" y="7" width="15" height="23" rx="2" fill="currentColor" fillOpacity="0.14" stroke="currentColor" strokeOpacity="0.3" />
            <rect x="22.5" y="4" width="15" height="28" rx="2" fill={ring} fillOpacity="0.2" stroke={ring} strokeOpacity="0.8" />
            <rect x="40" y="7" width="15" height="23" rx="2" fill="currentColor" fillOpacity="0.14" stroke="currentColor" strokeOpacity="0.3" />
          </>
        );
      case "featureGrid":
      case "statCards":
        return (
          <>
            <rect x="5" y="6" width="15" height="11" rx="2" fill={ring} fillOpacity="0.28" />
            <rect x="22.5" y="6" width="15" height="11" rx="2" fill="currentColor" fillOpacity="0.18" />
            <rect x="40" y="6" width="15" height="11" rx="2" fill="currentColor" fillOpacity="0.18" />
            <rect x="5" y="20" width="15" height="11" rx="2" fill="currentColor" fillOpacity="0.18" />
            <rect x="22.5" y="20" width="15" height="11" rx="2" fill="currentColor" fillOpacity="0.18" />
            <rect x="40" y="20" width="15" height="11" rx="2" fill="currentColor" fillOpacity="0.18" />
          </>
        );
      case "ctaBanner":
        return (
          <>
            <rect x="4" y="7" width="52" height="22" rx="3" fill={ring} fillOpacity="0.2" stroke={ring} strokeOpacity="0.55" />
            <rect x="10" y="13" width="24" height="4" rx="1.5" fill="currentColor" fillOpacity="0.55" />
            <rect x="10" y="20" width="16" height="3" rx="1" fill="currentColor" fillOpacity="0.3" />
            <rect x="38" y="14" width="13" height="8" rx="2" fill={ring} fillOpacity="0.85" />
          </>
        );
      case "logoCloud":
        return (
          <>
            <rect x="18" y="9" width="24" height="2.8" rx="1.2" fill="currentColor" fillOpacity="0.45" />
            <rect x="5" y="17" width="9" height="6" rx="1.5" fill="currentColor" fillOpacity="0.24" />
            <rect x="15.5" y="17" width="9" height="6" rx="1.5" fill={ring} fillOpacity="0.45" />
            <rect x="26" y="17" width="9" height="6" rx="1.5" fill="currentColor" fillOpacity="0.24" />
            <rect x="36.5" y="17" width="9" height="6" rx="1.5" fill="currentColor" fillOpacity="0.24" />
            <rect x="47" y="17" width="8" height="6" rx="1.5" fill="currentColor" fillOpacity="0.24" />
          </>
        );
      case "dataTableCard":
      case "activityFeed":
        return (
          <>
            <rect x="6" y="5" width="48" height="26" rx="2.5" fill="currentColor" fillOpacity="0.1" stroke="currentColor" strokeOpacity="0.3" />
            <rect x="10" y="9" width="40" height="3.5" rx="1" fill={ring} fillOpacity="0.55" />
            <rect x="10" y="16" width="40" height="3" rx="1" fill="currentColor" fillOpacity="0.28" />
            <rect x="10" y="22" width="32" height="3" rx="1" fill="currentColor" fillOpacity="0.28" />
          </>
        );
      case "notificationCenter":
        return (
          <>
            <rect x="6" y="5" width="48" height="26" rx="2.5" fill="currentColor" fillOpacity="0.1" stroke="currentColor" strokeOpacity="0.3" />
            <circle cx="12" cy="12" r="2.2" fill={ring} fillOpacity="0.8" />
            <rect x="17" y="10.5" width="27" height="3" rx="1" fill="currentColor" fillOpacity="0.45" />
            <circle cx="48" cy="12" r="1.5" fill={ring} />
            <circle cx="12" cy="20" r="2.2" fill={ring} fillOpacity="0.55" />
            <rect x="17" y="18.5" width="25" height="3" rx="1" fill="currentColor" fillOpacity="0.32" />
            <circle cx="12" cy="27" r="2.2" fill="currentColor" fillOpacity="0.35" />
            <rect x="17" y="25.5" width="22" height="3" rx="1" fill="currentColor" fillOpacity="0.22" />
          </>
        );
      default:
        return (
          <>
            <rect x="6" y="6" width="48" height="24" rx="3" fill="currentColor" fillOpacity="0.12" stroke="currentColor" strokeOpacity="0.35" />
            <rect x="12" y="12" width="24" height="4" rx="1" fill={ring} fillOpacity="0.7" />
            <rect x="12" y="19" width="34" height="4" rx="1" fill="currentColor" fillOpacity="0.3" />
          </>
        );
    }
  };

  return (
    <svg viewBox="0 0 60 36" aria-hidden="true" className={sizeCls}>
      {renderShape()}
    </svg>
  );
}
