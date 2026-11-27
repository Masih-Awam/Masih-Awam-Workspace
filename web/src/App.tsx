import { Navbar } from "@/components/Navbar";
import { Hero } from "@/components/Hero";
import { FlowSection } from "@/components/FlowSection";
import { FeaturesSection } from "@/components/FeaturesSection";
import { Faq } from "@/components/Faq";
import { FinalCta } from "@/components/FinalCta";
import { Footer } from "@/components/Footer";

export default function App() {
  return (
    <>
      <Navbar />
      <main>
        <Hero />
        <FlowSection />
        <FeaturesSection />
        <Faq />
        <FinalCta />
      </main>
      <Footer />
    </>
  );
}
