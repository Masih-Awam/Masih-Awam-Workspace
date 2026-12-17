import { Agentation } from "agentation";
import { Navbar } from "@/components/Navbar";
import { HeroSection } from "@/components/HeroSection";
import { BentoSection } from "@/components/BentoSection";
import { WalkthroughSection } from "@/components/WalkthroughSection";
import { DeepDiveSection } from "@/components/DeepDiveSection";
import { ClosingSection } from "@/components/ClosingSection";
import { Footer } from "@/components/Footer";

export default function App() {
  return (
    <>
      <Navbar />
      <main>
        <HeroSection />
        <BentoSection />
        <WalkthroughSection />
        <DeepDiveSection />
        <ClosingSection />
      </main>
      <Footer />
      {import.meta.env.MODE === "development" && <Agentation />}
    </>
  );
}
