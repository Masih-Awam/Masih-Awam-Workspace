import { useEffect, useRef, useState } from "react";
import { Pause, Play } from "lucide-react";
import { WORKFLOW_STAGES } from "@/data/site";
import {
  useDocumentVisible,
  useInView,
  usePrefersReducedMotion,
  useReveal,
  useScrollParallax,
} from "@/lib/hooks";
import { cn } from "@/lib/utils";
import "@/styles/journey.css";

function WorkflowWindowBody({ stageId }: { stageId: (typeof WORKFLOW_STAGES)[number]["id"] }) {
  if (stageId === "describe") {
    return (
      <div className="journey-body prompt-body">
        <div className="prompt-message">Build an invoice approval portal.</div>
        <div className="assistant-line">
          <i />
          <span>Creating a plan</span>
        </div>
        <div className="plan-list">
          <span>Model invoice data</span>
          <span>Define approval logic</span>
          <span>Create the interface</span>
        </div>
        <span className="approve-chip">Approve &amp; build</span>
      </div>
    );
  }

  if (stageId === "shape") {
    return (
      <div className="journey-body model-body">
        <div className="model-tree">
          <span>Data</span>
          <b>Invoices</b>
          <span>Logic</span>
          <b>Approval</b>
          <span>Interface</span>
          <b>Dashboard</b>
        </div>
        <div className="model-canvas">
          <div className="model-node">Invoice submitted</div>
          <div className="flow-stem" />
          <div className="model-node condition">Amount &gt; $5,000?</div>
          <div className="branch-wire" />
          <div className="model-branches">
            <span>Finance review</span>
            <span>Auto approve</span>
          </div>
          <div className="model-footer">
            <i />
            Data → Logic → Interface
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="journey-body code-body">
      <div className="journey-file">src / App.tsx</div>
      <pre><em>import</em> {"{ Dashboard }"}<br />{"  "}<em>from</em> <strong>{'"./features"'}</strong>;<br /><br /><em>export default function</em><br />App() {"{"}<br />{"  "}<em>return</em> &lt;Dashboard /&gt;;<br />{"}"}</pre>
      <div className="code-status">
        <i />
        Local preview <span>Ready</span>
      </div>
    </div>
  );
}

export function JourneySection() {
  const sectionRef = useRef<HTMLElement>(null);
  const stageRef = useRef<HTMLDivElement>(null);
  const reducedMotion = usePrefersReducedMotion();
  const documentVisible = useDocumentVisible();
  const inView = useInView(stageRef, 0);
  const { ref: headingRef, revealed } = useReveal<HTMLDivElement>();
  const [step, setStep] = useState(0);
  const [runTick, setRunTick] = useState(0);
  const [paused, setPaused] = useState(false);
  const firstAutoRef = useRef(true);

  useScrollParallax(sectionRef, "--journey-scroll", "journey", !reducedMotion);

  const selectStage = (index: number) => {
    setStep(index);
    setRunTick((value) => value + 1);
  };

  useEffect(() => {
    const stage = stageRef.current;
    if (!stage || reducedMotion) return;
    stage.classList.remove("run");
    void stage.offsetWidth;
    stage.classList.add("run");
  }, [runTick, reducedMotion]);

  useEffect(() => {
    if (paused || reducedMotion || !inView || !documentVisible) return;
    const delay = firstAutoRef.current ? 2200 : 4400;
    const timer = window.setTimeout(() => {
      firstAutoRef.current = false;
      setStep((current) => (current + 1) % WORKFLOW_STAGES.length);
      setRunTick((value) => value + 1);
    }, delay);
    return () => window.clearTimeout(timer);
  }, [paused, reducedMotion, inView, documentVisible, step, runTick]);

  return (
    <section
      ref={sectionRef}
      id="features"
      className="section journey"
      aria-label="Workspace workflow"
    >
      <div className="journey-land" aria-hidden="true">
        <img
          src="/assets/valley.webp"
          alt=""
          width={1672}
          height={941}
          loading="lazy"
          decoding="async"
        />
      </div>
      <div className="journey-inner wrap">
        <div
          ref={headingRef}
          className={cn("journey-heading reveal", revealed && "visible")}
        >
          <div>
            <h2>How it works</h2>
            <p>From a plan to a running app.</p>
          </div>
        </div>

        <div
          ref={stageRef}
          className={cn(
            "journey-stage run",
            inView && "in-view",
            paused && "stopped",
          )}
          data-step={step}
        >
          <div className="journey-rail" aria-hidden="true">
            <span />
          </div>
          <div className="journey-windows">
            {WORKFLOW_STAGES.map((stage, index) => {
              const selected = index === step;
              return (
                <article
                  key={stage.id}
                  className={cn("journey-unit", selected && "selected")}
                  data-stage={index}
                >
                  <div className="journey-window">
                    <div className="journey-bar">
                      <span className="mini-dot" />
                      {stage.windowTitle}
                      <span className="window-end">{stage.windowMeta}</span>
                    </div>
                    <WorkflowWindowBody stageId={stage.id} />
                  </div>
                  <button
                    type="button"
                    className="journey-label"
                    aria-pressed={selected}
                    onClick={() => selectStage(index)}
                  >
                    <span>{stage.step}</span>
                    <b>{stage.title}</b>
                    <small>{stage.subtitle}</small>
                  </button>
                </article>
              );
            })}
          </div>

          <div className="journey-controls">
            <div className="journey-progress">
              <span />
            </div>
            <button
              type="button"
              aria-label={
                paused ? "Play workflow animation" : "Pause workflow animation"
              }
              title={paused ? "Play" : "Pause"}
              onClick={() => setPaused((value) => !value)}
            >
              {paused ? (
                <Play size={11} aria-hidden="true" />
              ) : (
                <Pause size={11} aria-hidden="true" />
              )}
            </button>
          </div>
        </div>
      </div>
    </section>
  );
}
