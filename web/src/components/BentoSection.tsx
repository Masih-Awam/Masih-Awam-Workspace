import { Plus } from "lucide-react";

export function BentoSection() {
  return (
    <section
      id="overview"
      className="mx-auto max-w-6xl border-x border-white/[0.06] bg-canvas px-6 pt-12 pb-20 lg:px-10 lg:pt-16 lg:pb-24"
    >
      <h2 className="text-[clamp(2rem,3.6vw,3rem)] font-medium leading-[1.08] tracking-[-0.03em] text-balance text-ink">
        One connected workspace.
      </h2>

      <div className="mt-10 grid grid-cols-1 gap-4 lg:grid-cols-12">
        {/* Tile 1: Visual Canvas (7 cols) */}
        <div className="bento-tile overflow-hidden rounded-2xl lg:col-span-7">
          <img
            src="/assets/bento-canvas.jpg"
            alt="Macro view of a matte black architectural cutting mat with emerald precision grid lines and an anodized black metal ruler"
            loading="lazy"
            decoding="async"
            className="aspect-[16/8.5] w-full object-cover"
          />
          <div className="border-t border-white/[0.08] px-6 py-5">
            <h3 className="text-lg font-medium tracking-[-0.02em] text-ink">
              Visual Canvas
            </h3>
            <p className="mt-1 text-sm text-muted">
              Describe fast. Refine every layout visually.
            </p>
          </div>
        </div>

        {/* Tile 2: Readable Rules SVG Diagram (5 cols) */}
        <div className="bento-tile flex flex-col justify-between overflow-hidden rounded-2xl lg:col-span-5">
          <div className="dot-grid-bg flex flex-1 items-center justify-center p-6">
            <svg
              viewBox="0 0 380 180"
              className="w-full max-w-[360px]"
              role="img"
              aria-label="Visual rule diagram: Trigger flows through Check Rule with Yes branch to Action"
            >
              <path
                d="M 92 90 C 122 90, 126 90, 152 90"
                fill="none"
                stroke="rgba(166,180,174,0.45)"
                strokeWidth="1.6"
              />
              <path
                d="M 228 90 C 258 90, 262 90, 290 90"
                fill="none"
                stroke="#75E3B7"
                strokeWidth="1.8"
              />
              <path
                d="M 228 90 C 258 90, 262 90, 290 90"
                fill="none"
                stroke="#DDFCC5"
                strokeOpacity="0.6"
                strokeWidth="1.6"
                strokeDasharray="4 8"
                className="a-flow-dash"
              />
              {/* Trigger node */}
              <rect
                x="14"
                y="66"
                width="78"
                height="48"
                rx="12"
                fill="#070C0A"
                stroke="rgba(255,255,255,0.16)"
                strokeWidth="1.25"
              />
              <text
                x="53"
                y="94"
                fill="#FFFFFF"
                fontSize="12"
                fontWeight="500"
                textAnchor="middle"
              >
                Trigger
              </text>
              {/* Decision diamond */}
              <polygon
                points="190,52 228,90 190,128 152,90"
                fill="#070C0A"
                stroke="#75E3B7"
                strokeWidth="1.5"
                strokeLinejoin="round"
              />
              <text
                x="190"
                y="94"
                fill="#FFFFFF"
                fontSize="11.5"
                fontWeight="600"
                textAnchor="middle"
              >
                Rule
              </text>
              {/* Pill on curve */}
              <rect
                x="244"
                y="78"
                width="32"
                height="20"
                rx="10"
                fill="#0D2B20"
                stroke="#75E3B7"
                strokeWidth="1"
              />
              <text
                x="260"
                y="91.5"
                fill="#DDFCC5"
                fontSize="10"
                fontWeight="600"
                textAnchor="middle"
              >
                Yes
              </text>
              {/* Action node */}
              <rect
                x="290"
                y="66"
                width="76"
                height="48"
                rx="12"
                fill="#0D2B20"
                stroke="#75E3B7"
                strokeWidth="1.35"
              />
              <text
                x="328"
                y="94"
                fill="#DDFCC5"
                fontSize="12"
                fontWeight="600"
                textAnchor="middle"
              >
                Action
              </text>
            </svg>
          </div>
          <div className="border-t border-white/[0.08] px-6 py-5">
            <h3 className="text-lg font-medium tracking-[-0.02em] text-ink">
              Readable Rules
            </h3>
            <p className="mt-1 text-sm text-muted">
              Workflows everyone can follow.
            </p>
          </div>
        </div>

        {/* Tile 3: Safe Data Pipeline Diagram (5 cols) */}
        <div className="bento-tile flex flex-col justify-between overflow-hidden rounded-2xl lg:col-span-5">
          <div className="dot-grid-bg flex flex-1 items-center justify-center p-6">
            <svg
              viewBox="0 0 380 180"
              className="w-full max-w-[360px]"
              role="img"
              aria-label="Safe data pipeline diagram: Model to Preview to Saved Rollback"
            >
              <path
                d="M 102 74 L 146 74"
                fill="none"
                stroke="rgba(166,180,174,0.45)"
                strokeWidth="1.5"
              />
              <path
                d="M 234 74 L 278 74"
                fill="none"
                stroke="#75E3B7"
                strokeWidth="1.6"
              />
              <path
                d="M 322 100 C 322 142, 190 142, 190 102"
                fill="none"
                stroke="rgba(117,227,183,0.45)"
                strokeWidth="1.25"
                strokeDasharray="4 4"
              />
              <text
                x="256"
                y="146"
                fill="#75E3B7"
                fontSize="10"
                fontWeight="500"
                textAnchor="middle"
              >
                Rollback saved
              </text>

              <rect
                x="14"
                y="50"
                width="88"
                height="48"
                rx="12"
                fill="#070C0A"
                stroke="rgba(255,255,255,0.16)"
                strokeWidth="1.25"
              />
              <text x="58" y="78" fill="#FFFFFF" fontSize="12" textAnchor="middle">
                Table
              </text>

              <rect
                x="146"
                y="50"
                width="88"
                height="48"
                rx="12"
                fill="#070C0A"
                stroke="#75E3B7"
                strokeWidth="1.35"
              />
              <text x="190" y="78" fill="#FFFFFF" fontSize="12" textAnchor="middle">
                Preview
              </text>

              <rect
                x="278"
                y="50"
                width="88"
                height="48"
                rx="12"
                fill="#0D2B20"
                stroke="#75E3B7"
                strokeWidth="1.35"
              />
              <text
                x="322"
                y="78"
                fill="#DDFCC5"
                fontSize="12"
                fontWeight="600"
                textAnchor="middle"
              >
                Apply
              </text>
            </svg>
          </div>
          <div className="border-t border-white/[0.08] px-6 py-5">
            <h3 className="text-lg font-medium tracking-[-0.02em] text-ink">
              Safe Data
            </h3>
            <p className="mt-1 text-sm text-muted">
              Preview changes. Roll back anytime.
            </p>
          </div>
        </div>

        {/* Tile 4: Local & Yours Visual + Collapsible Detail (7 cols) */}
        <div className="bento-tile overflow-hidden rounded-2xl lg:col-span-7">
          <img
            src="/assets/bento-local.jpg"
            alt="Close-up of a matte black aluminum laptop edge with a soft emerald rim reflection on a dark desk"
            loading="lazy"
            decoding="async"
            className="aspect-[16/8.5] w-full object-cover"
          />
          <div className="border-t border-white/[0.08] px-6 py-5">
            <div className="flex flex-wrap items-baseline justify-between gap-2">
              <div>
                <h3 className="text-lg font-medium tracking-[-0.02em] text-ink">
                  Local &amp; Yours
                </h3>
                <p className="mt-1 text-sm text-muted">
                  Isolated on your machine. Export standard files anytime.
                </p>
              </div>
            </div>

            <details className="group mt-4 border-t border-white/[0.06] pt-3">
              <summary className="flex cursor-pointer list-none items-center justify-between text-xs font-medium text-mint [&::-webkit-details-marker]:hidden">
                <span>Under the hood</span>
                <Plus
                  size={14}
                  className="shrink-0 transition-transform duration-200 group-open:rotate-45"
                  aria-hidden="true"
                />
              </summary>
              <p className="mt-2 text-xs leading-relaxed text-pretty text-muted">
                Builds and previews run inside OS sandboxes while database
                passwords remain encrypted on disk. Exported projects use
                standard React and Node.js structures.
              </p>
            </details>
          </div>
        </div>
      </div>
    </section>
  );
}
