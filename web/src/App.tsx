import { Suspense, lazy } from "react";
import { Navbar } from "@/components/Navbar";
import { HeroSection } from "@/components/HeroSection";

const BentoSection = lazy(() =>
  import("@/components/BentoSection").then((m) => ({ default: m.BentoSection })),
);
const WalkthroughSection = lazy(() =>
  import("@/components/WalkthroughSection").then((m) => ({ default: m.WalkthroughSection })),
);
const DeepDiveSection = lazy(() =>
  import("@/components/DeepDiveSection").then((m) => ({ default: m.DeepDiveSection })),
);
const ClosingSection = lazy(() =>
  import("@/components/ClosingSection").then((m) => ({ default: m.ClosingSection })),
);
const Footer = lazy(() =>
  import("@/components/Footer").then((m) => ({ default: m.Footer })),
);
const DevAgentation = import.meta.env.MODE === "development"
  ? lazy(() => import("agentation").then((m) => ({ default: m.Agentation })))
  : null;

export default function App() {
  return (
    <>
      <Navbar />
      <main>
        <HeroSection />
        <Suspense fallback={<div className="min-h-[640px] bg-canvas" aria-hidden="true" />}>
          <BentoSection />
          <WalkthroughSection />
          <DeepDiveSection />
          <ClosingSection />
        </Suspense>
      </main>
      <Suspense fallback={<div className="min-h-[160px] bg-canvas" aria-hidden="true" />}>
        <Footer />
      </Suspense>
      {DevAgentation && (
        <Suspense fallback={null}>
          <DevAgentation />
        </Suspense>
      )}
    </>
  );
}
