import { ChevronRight } from "lucide-react";
import { DownloadChoices } from "@/components/DownloadChoices";
import { Button } from "@/components/ui/button";
import { DOCS_URL, GITHUB_URL } from "@/data/site";

export function ClosingSection() {
  return (
    <section
      id="install"
      className="mx-auto max-w-6xl scroll-mt-20 border-x border-t border-white/[0.06] bg-canvas"
    >
      {/* Better Stack-style architectural hatched divider */}
      <div
        aria-hidden="true"
        className="section-hatch h-5 border-b border-white/[0.06]"
      />

      <div className="px-6 py-16 lg:px-10 lg:py-20">
        <div className="closing-emerald-banner overflow-hidden rounded-2xl">
          <div className="grid items-center gap-8 p-8 sm:p-10 lg:grid-cols-12 lg:p-12">
            {/* Left column: headline, subcopy, CTAs, collapsible CLI */}
            <div className="lg:col-span-6">
              <h2 className="text-[clamp(2rem,3.6vw,3rem)] font-medium leading-[1.08] tracking-[-0.03em] text-balance text-ink">
                Build in one workspace.
              </h2>
              <p className="mt-4 max-w-md text-[15px] font-light leading-[1.6] text-muted">
                Everything you need to go from plain words to production
                software. Local-first runtime. Clean code you own.
              </p>

              <div className="mt-7 flex flex-wrap items-center gap-3">
                <Button asChild>
                  <a href={GITHUB_URL} target="_blank" rel="noopener noreferrer">
                    View on GitHub
                  </a>
                </Button>
                <Button asChild variant="outline">
                  <a href={DOCS_URL} target="_blank" rel="noopener noreferrer">
                    Guide
                    <ChevronRight size={14} aria-hidden="true" />
                  </a>
                </Button>
              </div>

              <div className="mt-7 max-w-xl">
                <DownloadChoices />
              </div>
            </div>

            {/* Right column: minimalist architectural coordinate-grid visual */}
            <div className="lg:col-span-6">
              <div className="overflow-hidden rounded-xl border border-white/[0.08] bg-[#040807]/85 p-4">
                <svg
                  aria-hidden="true"
                  viewBox="0 0 480 280"
                  className="h-auto w-full"
                >
                  <defs>
                    <pattern
                      id="closingDots"
                      width="20"
                      height="20"
                      patternUnits="userSpaceOnUse"
                    >
                      <circle
                        cx="2"
                        cy="2"
                        r="1"
                        fill="rgba(117, 227, 183, 0.16)"
                      />
                    </pattern>
                  </defs>

                  <rect width="480" height="280" fill="url(#closingDots)" />

                  {/* Coordinate axes */}
                  <line
                    x1="44"
                    y1="24"
                    x2="44"
                    y2="244"
                    stroke="rgba(255,255,255,0.12)"
                    strokeWidth="1"
                  />
                  <line
                    x1="44"
                    y1="244"
                    x2="452"
                    y2="244"
                    stroke="rgba(255,255,255,0.12)"
                    strokeWidth="1"
                  />
                  <text
                    x="32"
                    y="144"
                    fill="#84948D"
                    fontSize="10"
                    textAnchor="middle"
                    transform="rotate(-90 32 144)"
                  >
                    Clarity
                  </text>
                  <text
                    x="248"
                    y="264"
                    fill="#84948D"
                    fontSize="10"
                    textAnchor="middle"
                  >
                    Ownership
                  </text>

                  {/* Fine structural connector hairlines */}
                  <path
                    d="M 118 176 L 204 134 L 296 96 L 386 64"
                    fill="none"
                    stroke="#75E3B7"
                    strokeOpacity="0.4"
                    strokeWidth="1.2"
                    strokeDasharray="4 4"
                  />

                  {/* 4 architectural module marks */}
                  <g transform="translate(80, 156)">
                    <rect
                      width="76"
                      height="38"
                      rx="8"
                      fill="#080F0C"
                      stroke="rgba(255,255,255,0.14)"
                    />
                    <text
                      x="38"
                      y="23"
                      fill="#A6B4AE"
                      fontSize="11"
                      fontWeight="500"
                      textAnchor="middle"
                    >
                      Screens
                    </text>
                  </g>

                  <g transform="translate(168, 114)">
                    <rect
                      width="76"
                      height="38"
                      rx="8"
                      fill="#080F0C"
                      stroke="rgba(255,255,255,0.14)"
                    />
                    <text
                      x="38"
                      y="23"
                      fill="#A6B4AE"
                      fontSize="11"
                      fontWeight="500"
                      textAnchor="middle"
                    >
                      Rules
                    </text>
                  </g>

                  <g transform="translate(260, 76)">
                    <rect
                      width="76"
                      height="38"
                      rx="8"
                      fill="#080F0C"
                      stroke="rgba(117,227,183,0.35)"
                    />
                    <text
                      x="38"
                      y="23"
                      fill="#FFFFFF"
                      fontSize="11"
                      fontWeight="500"
                      textAnchor="middle"
                    >
                      Data
                    </text>
                  </g>

                  <g transform="translate(348, 44)">
                    <rect
                      width="84"
                      height="38"
                      rx="8"
                      fill="#0E1C16"
                      stroke="#75E3B7"
                    />
                    <text
                      x="42"
                      y="23"
                      fill="#DDFCC5"
                      fontSize="11"
                      fontWeight="600"
                      textAnchor="middle"
                    >
                      Sandbox
                    </text>
                  </g>
                </svg>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
