import { Suspense, useEffect, useRef, useState, type ReactNode } from "react";

interface ViewportSectionProps {
  minHeightClass: string;
  children: ReactNode;
}

/**
 * Defers mounting below-the-fold lazy sections (and downloading their JS chunks)
 * until the reserved placeholder approaches the viewport.
 */
export function ViewportSection({ minHeightClass, children }: ViewportSectionProps) {
  const [visible, setVisible] = useState(() => typeof IntersectionObserver === "undefined");
  const ref = useRef<HTMLDivElement | null>(null);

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

  const fallback = <div className={`${minHeightClass} bg-canvas`} aria-hidden="true" />;

  return (
    <div ref={ref} className={visible ? undefined : minHeightClass}>
      {visible ? <Suspense fallback={fallback}>{children}</Suspense> : fallback}
    </div>
  );
}
