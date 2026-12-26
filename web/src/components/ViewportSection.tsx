import { Suspense, useEffect, useRef, useState, type ReactNode } from "react";

interface ViewportSectionProps {
  minHeightClass: string;
  anchorId?: string;
  children: ReactNode;
}

function hashMatchesAnchor(anchorId?: string): boolean {
  return Boolean(anchorId && typeof window !== "undefined" && window.location.hash === `#${anchorId}`);
}

/**
 * Defers mounting below-the-fold lazy sections (and downloading their JS chunks)
 * until the reserved placeholder approaches the viewport or its anchor is navigated to.
 */
export function ViewportSection({ minHeightClass, anchorId, children }: ViewportSectionProps) {
  const [visible, setVisible] = useState(
    () => typeof IntersectionObserver === "undefined" || hashMatchesAnchor(anchorId),
  );
  const ref = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!anchorId || visible || typeof window === "undefined") return;
    const onHashChange = () => {
      if (hashMatchesAnchor(anchorId)) setVisible(true);
    };
    window.addEventListener("hashchange", onHashChange);
    return () => window.removeEventListener("hashchange", onHashChange);
  }, [anchorId, visible]);

  useEffect(() => {
    const el = ref.current;
    if (visible || !el || typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          setVisible(true);
          observer.disconnect();
        }
      },
      { rootMargin: "250px 0px", threshold: 0 },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [visible]);

  const fallback = <div id={anchorId} className={`${minHeightClass} bg-canvas`} aria-hidden="true" />;

  return (
    <div id={visible ? undefined : anchorId} ref={ref} className={visible ? undefined : minHeightClass}>
      {visible ? (
        <Suspense fallback={fallback}>{children}</Suspense>
      ) : (
        <div className={`${minHeightClass} bg-canvas`} aria-hidden="true" />
      )}
    </div>
  );
}
