import { Suspense, lazy } from "react";
import { HeroSection } from "@/components/HeroSection";
import {
  DownloadSkeleton,
  FaqSkeleton,
  FooterSkeleton,
  JourneySkeleton,
} from "@/components/SectionSkeletons";
import { ViewportSection } from "@/components/ViewportSection";

const JourneySection = lazy(() =>
  import("@/components/JourneySection").then((module) => ({
    default: module.JourneySection,
  })),
);
const DownloadSection = lazy(() =>
  import("@/components/DownloadSection").then((module) => ({
    default: module.DownloadSection,
  })),
);
const FaqSection = lazy(() =>
  import("@/components/FaqSection").then((module) => ({
    default: module.FaqSection,
  })),
);
const Footer = lazy(() =>
  import("@/components/Footer").then((module) => ({
    default: module.Footer,
  })),
);
const DevAgentation =
  import.meta.env.MODE === "development"
    ? lazy(() =>
        import("agentation").then((module) => ({
          default: module.Agentation,
        })),
      )
    : null;

export default function App() {
  return (
    <>
      <main>
        <HeroSection />
        <div className="below">
          <ViewportSection
            anchorId="features"
            renderFallback={(id) => <JourneySkeleton id={id} />}
          >
            <JourneySection />
          </ViewportSection>
          <ViewportSection
            anchorId="download"
            renderFallback={(id) => <DownloadSkeleton id={id} />}
          >
            <DownloadSection />
          </ViewportSection>
          <ViewportSection
            anchorId="faq"
            renderFallback={(id) => <FaqSkeleton id={id} />}
          >
            <FaqSection />
          </ViewportSection>
          <ViewportSection renderFallback={() => <FooterSkeleton />}>
            <Footer />
          </ViewportSection>
        </div>
      </main>
      {DevAgentation && (
        <Suspense fallback={null}>
          <DevAgentation />
        </Suspense>
      )}
    </>
  );
}
