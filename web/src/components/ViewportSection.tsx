import {
  Suspense,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";

interface ViewportSectionProps {
  anchorId?: string;
  renderFallback: (id?: string) => ReactNode;
  children: ReactNode;
  rootMargin?: string;
}

function hashMatchesAnchor(anchorId?: string): boolean {
  return Boolean(
    anchorId &&
      typeof window !== "undefined" &&
      window.location.hash === `#${anchorId}`,
  );
}

/**
 * Defers mounting below-the-fold lazy sections (and downloading their JS/CSS
 * chunks) until the reserved placeholder approaches the viewport or its
 * anchor is navigated to. Fallbacks are content-shaped skeletons.
 */
export function ViewportSection({
  anchorId,
  renderFallback,
  children,
  rootMargin = "300px 0px",
}: ViewportSectionProps) {
  const [visible, setVisible] = useState(
    () =>
      typeof IntersectionObserver === "undefined" || hashMatchesAnchor(anchorId),
  );
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!anchorId || visible || typeof window === "undefined") return;
    const onHashChange = () => {
      if (hashMatchesAnchor(anchorId)) setVisible(true);
    };
    window.addEventListener("hashchange", onHashChange);
    return () => window.removeEventListener("hashchange", onHashChange);
  }, [anchorId, visible]);

  useEffect(() => {
    const element = ref.current;
    if (visible || !element || typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          setVisible(true);
          observer.disconnect();
        }
      },
      { rootMargin, threshold: 0 },
    );
    observer.observe(element);
    return () => observer.disconnect();
  }, [visible, rootMargin]);

  return (
    <div ref={ref}>
      {visible ? (
        <Suspense fallback={renderFallback(anchorId)}>{children}</Suspense>
      ) : (
        renderFallback(anchorId)
      )}
    </div>
  );
}
