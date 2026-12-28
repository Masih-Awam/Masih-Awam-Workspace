export function JourneySkeleton({ id }: { id?: string }) {
  return (
    <div
      id={id}
      className="section journey journey-skeleton section-skeleton"
      aria-hidden="true"
    >
      <div className="wrap skeleton-stack">
        <span className="skeleton skeleton-heading" />
        <div className="skeleton-journey-grid">
          <span className="skeleton skeleton-card" />
          <span className="skeleton skeleton-card" />
          <span className="skeleton skeleton-card" />
        </div>
      </div>
    </div>
  );
}

export function DownloadSkeleton({ id }: { id?: string }) {
  return (
    <div
      id={id}
      className="section download-skeleton section-skeleton"
      aria-hidden="true"
    >
      <div className="skeleton-download-layout">
        <span className="skeleton skeleton-package" />
        <div className="skeleton-stack">
          <span className="skeleton skeleton-title" />
          <div className="skeleton-tab-row">
            <span className="skeleton skeleton-tab" />
            <span className="skeleton skeleton-tab" />
            <span className="skeleton skeleton-tab" />
          </div>
          <span className="skeleton skeleton-button" />
          <span className="skeleton skeleton-line" />
        </div>
      </div>
    </div>
  );
}

export function FaqSkeleton({ id }: { id?: string }) {
  return (
    <div
      id={id}
      className="section wrap faq-skeleton section-skeleton"
      aria-hidden="true"
    >
      <div className="skeleton-faq-grid">
        <div className="skeleton-stack">
          <span className="skeleton skeleton-heading" />
          <span className="skeleton skeleton-pill" />
        </div>
        <div className="skeleton-stack">
          <span className="skeleton skeleton-line" />
          <span className="skeleton skeleton-line" />
          <span className="skeleton skeleton-line" />
          <span className="skeleton skeleton-line" />
        </div>
      </div>
    </div>
  );
}

export function FooterSkeleton() {
  return (
    <div className="footer-skeleton section-skeleton" aria-hidden="true">
      <div className="skeleton-footer-row">
        <span className="skeleton skeleton-mark" />
        <span className="skeleton skeleton-line skeleton-footer-line" />
      </div>
    </div>
  );
}
