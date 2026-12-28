import { useRef } from "react";
import { DownloadChoices } from "@/components/DownloadChoices";
import { useInView, useReveal } from "@/lib/hooks";
import { cn } from "@/lib/utils";
import "@/styles/download.css";

export function DownloadSection() {
  const sectionRef = useRef<HTMLElement>(null);
  const inView = useInView(sectionRef, 0.05);
  const { ref: layoutRef, revealed } = useReveal<HTMLDivElement>();

  return (
    <section
      ref={sectionRef}
      id="download"
      className={cn("section", inView && "in-view")}
      aria-labelledby="download-title"
    >
      <div
        ref={layoutRef}
        className={cn("download-layout reveal", revealed && "visible")}
      >
        <div className="package">
          <img
            src="/assets/package.webp"
            alt="Layered emerald Workspace package illustration"
            width={242}
            height={227}
            loading="lazy"
            decoding="async"
          />
        </div>
        <DownloadChoices />
      </div>
    </section>
  );
}
