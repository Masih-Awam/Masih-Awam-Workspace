import { Suspense, lazy } from "react";
import { Navbar } from "@/components/Navbar";
import { HeroSection } from "@/components/HeroSection";
import { ViewportSection } from "@/components/ViewportSection";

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
        <ViewportSection anchorId="overview" minHeightClass="min-h-[640px]">
          <BentoSection />
        </ViewportSection>
        <ViewportSection anchorId="walkthrough" minHeightClass="min-h-[560px]">
          <WalkthroughSection />
        </ViewportSection>
        <ViewportSection anchorId="details" minHeightClass="min-h-[480px]">
          <DeepDiveSection />
        </ViewportSection>
        <ViewportSection anchorId="install" minHeightClass="min-h-[360px]">
          <ClosingSection />
        </ViewportSection>
      </main>
      <ViewportSection minHeightClass="min-h-[160px]">
        <Footer />
      </ViewportSection>
      {DevAgentation && (
        <Suspense fallback={null}>
          <DevAgentation />
        </Suspense>
      )}
    </>
  );
}
