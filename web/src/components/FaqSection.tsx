import { useRef, useState, type KeyboardEvent } from "react";
import {
  DOWNLOAD_PLATFORMS,
  FAQS,
  TECHNICAL_DETAILS,
  type FaqItem,
} from "@/data/site";
import { useReveal } from "@/lib/hooks";
import { useLatestRelease, type ReleaseState } from "@/lib/release";
import { cn } from "@/lib/utils";
import "@/styles/faq.css";

type FaqTab = "faq" | "technical";

function availabilityCopy(release: ReleaseState): string {
  if (release.status === "ready") {
    const allDesktop = DOWNLOAD_PLATFORMS.every((platform) =>
      release.release.assets.has(platform.desktopAsset),
    );
    return allDesktop
      ? "Native desktop packages are available for all three platforms."
      : "The current release opens Workspace in your browser.";
  }
  if (release.status === "loading") {
    return "Checking the latest release on GitHub.";
  }
  return "Check GitHub Releases for current package availability.";
}

function FaqAnswer({
  item,
  availability,
}: {
  item: FaqItem;
  availability: string;
}) {
  return (
    <p>
      {item.a}
      {item.dynamicAvailability ? availability : null}
      {item.aAfter}
    </p>
  );
}

export function FaqSection() {
  const [tab, setTab] = useState<FaqTab>("faq");
  const release = useLatestRelease();
  const { ref: gridRef, revealed } = useReveal<HTMLDivElement>();
  const tabRefs = useRef<Partial<Record<FaqTab, HTMLButtonElement | null>>>({});
  const availability = availabilityCopy(release);

  const handleTabKeyDown = (
    event: KeyboardEvent<HTMLButtonElement>,
    current: FaqTab,
  ) => {
    let next: FaqTab | null = null;
    if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
      next = current === "faq" ? "technical" : "faq";
    } else if (event.key === "Home") {
      next = "faq";
    } else if (event.key === "End") {
      next = "technical";
    }
    if (!next) return;
    event.preventDefault();
    setTab(next);
    tabRefs.current[next]?.focus();
  };

  const renderPanel = (items: readonly FaqItem[], panelTab: FaqTab) => (
    <div
      id={`faq-panel-${panelTab}`}
      role="tabpanel"
      aria-labelledby={`faq-tab-${panelTab}`}
      hidden={tab !== panelTab}
    >
      {items.map((item) => (
        <details key={item.id}>
          <summary>{item.q}</summary>
          <FaqAnswer item={item} availability={availability} />
        </details>
      ))}
    </div>
  );

  const tabButton = (value: FaqTab, label: string) => (
    <button
      ref={(element) => {
        tabRefs.current[value] = element;
      }}
      type="button"
      role="tab"
      id={`faq-tab-${value}`}
      aria-selected={tab === value}
      aria-controls={`faq-panel-${value}`}
      tabIndex={tab === value ? 0 : -1}
      onClick={() => setTab(value)}
      onKeyDown={(event) => handleTabKeyDown(event, value)}
    >
      {label}
    </button>
  );

  return (
    <section id="faq" className="section wrap" aria-labelledby="faq-title">
      <div
        ref={gridRef}
        className={cn("faq-grid reveal", revealed && "visible")}
      >
        <div className="faq-heading">
          <h2 id="faq-title">Questions &amp; specs.</h2>
          <div
            className="faq-tabs"
            role="tablist"
            aria-label="Question category"
          >
            {tabButton("faq", "FAQ")}
            {tabButton("technical", "Technical")}
          </div>
        </div>
        <div className="faq-content">
          {renderPanel(FAQS, "faq")}
          {renderPanel(TECHNICAL_DETAILS, "technical")}
        </div>
      </div>
    </section>
  );
}
