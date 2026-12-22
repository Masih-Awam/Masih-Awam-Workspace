import { useState, type ReactNode } from "react";
import { DesignSystemIcon } from "@/components/DesignSystemIcon";
import dashboardArtwork from "@/assets/preview/dashboard-artwork.jpg";
import heroArtwork from "@/assets/preview/hero-architecture.jpg";
import { cn } from "@/lib/utils";

const DASHBOARD_ROWS = [
  { id: 0, item: "INV-2041", owner: "Maya Lin", status: "Paid", amount: "$2,400" },
  { id: 1, item: "INV-2042", owner: "Jonas Weber", status: "Pending", amount: "$1,180" },
  { id: 2, item: "INV-2043", owner: "Aria Patel", status: "Paid", amount: "$3,920" },
] as const;

const CHART_SERIES: Record<"overview" | "activity" | "settings", readonly { month: string; value: number }[]> = {
  overview: [
    { month: "Jul", value: 42 },
    { month: "Aug", value: 58 },
    { month: "Sep", value: 51 },
    { month: "Oct", value: 76 },
    { month: "Nov", value: 68 },
    { month: "Dec", value: 92 },
  ],
  activity: [
    { month: "Jul", value: 65 },
    { month: "Aug", value: 48 },
    { month: "Sep", value: 84 },
    { month: "Oct", value: 71 },
    { month: "Nov", value: 89 },
    { month: "Dec", value: 78 },
  ],
  settings: [
    { month: "Jul", value: 30 },
    { month: "Aug", value: 44 },
    { month: "Sep", value: 62 },
    { month: "Oct", value: 55 },
    { month: "Nov", value: 74 },
    { month: "Dec", value: 86 },
  ],
};

function InteractiveTiltShowcase({
  src,
  alt,
  children,
  className,
}: {
  src: string;
  alt: string;
  children?: ReactNode;
  className?: string;
}) {
  const [tilt, setTilt] = useState({ rx: 0, ry: 0, gx: 50, gy: 50, active: false });

  return (
    <div
      onMouseMove={(e) => {
        const rect = e.currentTarget.getBoundingClientRect();
        if (rect.width === 0 || rect.height === 0) return;
        const px = (e.clientX - rect.left) / rect.width;
        const py = (e.clientY - rect.top) / rect.height;
        setTilt({
          rx: Number(((0.5 - py) * 9).toFixed(2)),
          ry: Number(((px - 0.5) * 11).toFixed(2)),
          gx: Math.round(px * 100),
          gy: Math.round(py * 100),
          active: true,
        });
      }}
      onMouseLeave={() => setTilt({ rx: 0, ry: 0, gx: 50, gy: 50, active: false })}
      style={{
        transform: `perspective(900px) rotateX(${tilt.rx}deg) rotateY(${tilt.ry}deg)`,
        transition: tilt.active ? "transform 90ms ease-out" : "transform 420ms cubic-bezier(0.22, 1, 0.36, 1)",
      }}
      className={cn(
        "group relative overflow-hidden rounded-[var(--ds-radius)] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] shadow-[var(--ds-shadow-card,none)] will-change-transform",
        className,
      )}
    >
      <img src={src} alt={alt} className="aspect-video h-full w-full object-cover transition-transform duration-500 group-hover:scale-[1.03]" />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 transition-opacity duration-300"
        style={{
          opacity: tilt.active ? 0.55 : 0,
          background: `radial-gradient(circle at ${tilt.gx}% ${tilt.gy}%, rgba(255,255,255,0.42), transparent 58%)`,
        }}
      />
      {children && <div className="absolute inset-x-3 bottom-3">{children}</div>}
    </div>
  );
}

export function DashboardPreviewView() {
  const [activeTab, setActiveTab] = useState<"overview" | "activity" | "settings">("overview");
  const [searchQuery, setSearchQuery] = useState("");
  const [selectedBarIdx, setSelectedBarIdx] = useState(5);
  const [checkedRows, setCheckedRows] = useState<Record<number, boolean>>({ 0: true });
  const [autoSync, setAutoSync] = useState(true);
  const [emailAlerts, setEmailAlerts] = useState(true);

  const series = CHART_SERIES[activeTab];
  const activeBar = series[selectedBarIdx] ?? series[series.length - 1];

  return (
    <div className="grid gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="grid gap-0.5">
          <h3 className="text-base font-semibold tracking-tight">Revenue Workspace</h3>
          <p className="text-xs text-[var(--muted-foreground)]">Interactive metrics &amp; live surface depth</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative flex items-center">
            <input
              data-slot="input"
              type="text"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Filter..."
              aria-label="Search preview"
              className="h-[calc(2.25rem*var(--ds-density,1))] w-36 rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--input)] bg-[var(--background)] px-2.5 pr-9 text-xs text-[var(--foreground)] shadow-[var(--ds-shadow-control,none)] outline-none"
            />
            <kbd
              data-slot="kbd"
              className="pointer-events-none absolute right-2 inline-flex h-4 items-center rounded border border-[var(--border)] bg-[var(--muted)] px-1 font-mono text-[10px] text-[var(--muted-foreground)]"
            >
              ⌘K
            </kbd>
          </div>
          <button
            type="button"
            data-slot="button"
            data-variant="default"
            className="inline-flex h-[calc(2.25rem*var(--ds-density,1))] cursor-pointer items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--primary)] px-3 text-xs font-medium text-[var(--primary-foreground)] shadow-[var(--ds-shadow-control,none)]"
          >
            New report
          </button>
        </div>
      </div>

      <div data-slot="tabs-list" role="tablist" className="inline-flex h-9 w-fit items-center gap-1 rounded-[var(--ds-radius)] bg-[var(--muted)] p-1 text-xs text-[var(--muted-foreground)]">
        {(["overview", "activity", "settings"] as const).map((tab) => {
          const isActive = activeTab === tab;
          return (
            <button
              key={tab}
              type="button"
              role="tab"
              aria-selected={isActive}
              data-slot="tabs-trigger"
              data-state={isActive ? "active" : "inactive"}
              onClick={() => setActiveTab(tab)}
              className={cn(
                "inline-flex cursor-pointer items-center rounded-[calc(var(--ds-radius)*0.75)] px-3 py-1 font-medium capitalize",
                isActive ? "bg-[var(--background)] text-[var(--foreground)] shadow-xs" : "text-[var(--muted-foreground)] hover:text-[var(--foreground)]",
              )}
            >
              {tab}
            </button>
          );
        })}
      </div>

      <div className="grid gap-3 md:grid-cols-2">
        <InteractiveTiltShowcase src={dashboardArtwork} alt="Refractive surface preview artwork">
          <div data-slot="popover" className="flex items-center justify-between gap-3 rounded-[var(--ds-radius)] border border-[var(--border)] bg-[var(--popover)] px-3.5 py-2.5 text-[var(--popover-foreground)] shadow-md">
            <div className="grid gap-0.5">
              <span className="text-[11px] text-[var(--muted-foreground)]">Live Velocity</span>
              <span className="text-sm font-bold tracking-tight">+24.8% MoM</span>
            </div>
            <span data-slot="badge" className="inline-flex items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--primary)] px-2 py-0.5 text-[11px] font-semibold text-[var(--primary-foreground)]">
              On track
            </span>
          </div>
        </InteractiveTiltShowcase>

        <div data-slot="card" className="grid gap-3 rounded-[var(--ds-radius)] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] p-4 text-[var(--card-foreground)] shadow-[var(--ds-shadow-card,none)]">
          <div className="flex items-center justify-between gap-2">
            <div>
              <div className="text-xs font-medium text-[var(--muted-foreground)] capitalize">{activeTab} Growth</div>
              <div className="text-lg font-bold tracking-tight">
                {activeBar.month}: {activeBar.value}%
              </div>
            </div>
            <span data-slot="badge" className="inline-flex items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--secondary)] px-2 py-0.5 text-[11px] font-semibold text-[var(--secondary-foreground)]">
              $48,290
            </span>
          </div>

          <div role="group" aria-label="Monthly performance bars" className="flex h-24 items-end gap-2 pt-1">
            {series.map((entry, idx) => {
              const selected = idx === selectedBarIdx;
              return (
                <button
                  key={entry.month}
                  type="button"
                  aria-label={`${entry.month} ${entry.value}%`}
                  aria-pressed={selected}
                  onMouseEnter={() => setSelectedBarIdx(idx)}
                  onClick={() => setSelectedBarIdx(idx)}
                  className="group flex flex-1 cursor-pointer flex-col items-center gap-1 outline-none"
                >
                  <div className="flex h-16 w-full items-end">
                    <div
                      className={cn(
                        "w-full rounded-t-[calc(var(--ds-radius)*0.5)] transition-all duration-300 ease-out",
                        selected ? "bg-[var(--primary)]" : "bg-[var(--primary)]/30 group-hover:bg-[var(--primary)]/60",
                      )}
                      style={{ height: `${entry.value}%` }}
                    />
                  </div>
                  <span className={cn("text-[10px]", selected ? "font-semibold text-[var(--foreground)]" : "text-[var(--muted-foreground)]")}>
                    {entry.month}
                  </span>
                </button>
              );
            })}
          </div>

          <div data-slot="progress" className="relative h-2 w-full overflow-hidden rounded-full bg-[var(--muted)]">
            <div className="h-full bg-[var(--primary)] transition-all duration-300" style={{ width: `${activeBar.value}%` }} />
          </div>
        </div>
      </div>

      <div data-slot="table-wrapper" className="w-full overflow-hidden rounded-[var(--ds-radius)] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] text-xs text-[var(--card-foreground)] shadow-[var(--ds-shadow-card,none)]">
        <div className="w-full overflow-x-auto">
          <table data-slot="table" className="w-full caption-bottom text-left">
            <thead className="border-b border-[var(--border)] bg-[var(--muted)]/50 text-[var(--muted-foreground)]">
              <tr>
                <th className="w-8 px-3 py-2" />
                <th className="px-3 py-2 font-medium">Invoice</th>
                <th className="px-3 py-2 font-medium">Customer</th>
                <th className="px-3 py-2 font-medium">Status</th>
                <th className="px-3 py-2 text-right font-medium">Amount</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border)]">
              {DASHBOARD_ROWS.map((row) => {
                const checked = Boolean(checkedRows[row.id]);
                return (
                  <tr key={row.id}>
                    <td className="px-3 py-2">
                      <button
                        type="button"
                        role="checkbox"
                        aria-checked={checked}
                        aria-label={`Select ${row.item}`}
                        data-slot="checkbox"
                        data-state={checked ? "checked" : "unchecked"}
                        onClick={() => setCheckedRows((prev) => ({ ...prev, [row.id]: !prev[row.id] }))}
                        className={cn(
                          "inline-flex size-4 cursor-pointer items-center justify-center rounded-[4px] border border-solid",
                          checked ? "border-[var(--primary)] bg-[var(--primary)] text-[var(--primary-foreground)]" : "border-[var(--input)] bg-[var(--background)]",
                        )}
                      >
                        {checked && <DesignSystemIcon name="check" className="size-3" />}
                      </button>
                    </td>
                    <td className="px-3 py-2 font-mono">{row.item}</td>
                    <td className="px-3 py-2">{row.owner}</td>
                    <td className="px-3 py-2">
                      <span data-slot="badge" className="inline-flex items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--secondary)] px-2 py-0.5 text-[11px] font-medium text-[var(--secondary-foreground)]">
                        {row.status}
                      </span>
                    </td>
                    <td className="px-3 py-2 text-right font-medium">{row.amount}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </div>

      <div data-slot="card" className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--ds-radius)] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] px-4 py-3 text-xs text-[var(--card-foreground)] shadow-[var(--ds-shadow-card,none)]">
        <div className="flex flex-wrap items-center gap-4">
          <label className="inline-flex cursor-pointer items-center gap-2 select-none">
            <button
              type="button"
              role="switch"
              aria-checked={autoSync}
              data-slot="switch"
              data-state={autoSync ? "checked" : "unchecked"}
              onClick={() => setAutoSync((v) => !v)}
              className={cn(
                "inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border-2 border-transparent transition-colors",
                autoSync ? "bg-[var(--primary)]" : "bg-[var(--input)]",
              )}
            >
              <span className={cn("block size-4 rounded-full bg-[var(--background)] shadow-sm transition-transform", autoSync ? "translate-x-4" : "translate-x-0")} />
            </button>
            <span>Auto-sync</span>
          </label>
          <label className="inline-flex cursor-pointer items-center gap-2 select-none">
            <button
              type="button"
              role="checkbox"
              aria-checked={emailAlerts}
              data-slot="checkbox"
              data-state={emailAlerts ? "checked" : "unchecked"}
              onClick={() => setEmailAlerts((v) => !v)}
              className={cn(
                "inline-flex size-4 shrink-0 cursor-pointer items-center justify-center rounded-[4px] border border-solid",
                emailAlerts ? "border-[var(--primary)] bg-[var(--primary)] text-[var(--primary-foreground)]" : "border-[var(--input)] bg-[var(--background)]",
              )}
            >
              {emailAlerts && <DesignSystemIcon name="check" className="size-3" />}
            </button>
            <span>Email alerts</span>
          </label>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            data-slot="button"
            data-variant="outline"
            className="inline-flex h-[calc(2.25rem*var(--ds-density,1))] cursor-pointer items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] px-3 text-xs font-medium text-[var(--card-foreground)] shadow-[var(--ds-shadow-control,none)]"
          >
            Cancel
          </button>
          <button
            type="button"
            data-slot="button"
            data-variant="default"
            className="inline-flex h-[calc(2.25rem*var(--ds-density,1))] cursor-pointer items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--primary)] px-3 text-xs font-medium text-[var(--primary-foreground)] shadow-[var(--ds-shadow-control,none)]"
          >
            Save changes
          </button>
        </div>
      </div>
    </div>
  );
}

export function LandingPreviewView() {
  const [emailInput, setEmailInput] = useState("alex@acme.dev");

  return (
    <div className="grid gap-5">
      <nav data-slot="nav" className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--ds-radius)] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] px-4 py-2.5">
        <span className="text-sm font-bold tracking-tight">Acme</span>
        <div className="flex items-center gap-1">
          {["Product", "Pricing", "Docs"].map((item) => (
            <button
              key={item}
              type="button"
              data-slot="button"
              data-variant="ghost"
              className="inline-flex h-8 cursor-pointer items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] px-2.5 text-xs font-medium text-[var(--foreground)]"
            >
              {item}
            </button>
          ))}
        </div>
        <button
          type="button"
          data-slot="button"
          data-variant="default"
          className="inline-flex h-8 cursor-pointer items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--primary)] px-3 text-xs font-medium text-[var(--primary-foreground)]"
        >
          Get started
        </button>
      </nav>

      <div className="grid items-center gap-5 md:grid-cols-[1.05fr_0.95fr]">
        <div className="grid gap-3">
          <span data-slot="badge" className="inline-flex w-fit items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--secondary)] px-2.5 py-0.5 text-xs font-semibold text-[var(--secondary-foreground)]">
            New release · 2.4
          </span>
          <h3 className="text-2xl leading-[1.12] font-bold tracking-tight sm:text-3xl">Craft interfaces with real depth</h3>
          <p className="text-xs leading-relaxed text-[var(--muted-foreground)]">
            Switch between Fluent Acrylic, Material Tonal, Apple Liquid Glass, Linear, and Brutalist with live token inheritance.
          </p>
          <div className="flex flex-wrap items-center gap-2 pt-1">
            <button
              type="button"
              data-slot="button"
              data-variant="default"
              className="inline-flex h-[calc(2.25rem*var(--ds-density,1))] cursor-pointer items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--primary)] px-4 text-xs font-medium text-[var(--primary-foreground)] shadow-[var(--ds-shadow-control,none)]"
            >
              Start free
            </button>
            <button
              type="button"
              data-slot="button"
              data-variant="outline"
              className="inline-flex h-[calc(2.25rem*var(--ds-density,1))] cursor-pointer items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] px-4 text-xs font-medium text-[var(--card-foreground)] shadow-[var(--ds-shadow-control,none)]"
            >
              Live demo
            </button>
          </div>
        </div>

        <InteractiveTiltShowcase src={heroArtwork} alt="Minimalist glass and brushed aluminum architectural sculpture">
          <div data-slot="popover" className="flex items-center justify-between gap-2 rounded-[var(--ds-radius)] border border-[var(--border)] bg-[var(--popover)] px-3 py-2 text-[var(--popover-foreground)] shadow-md">
            <span className="text-[11px] font-medium">Design Tokens Synced</span>
            <span data-slot="badge" className="inline-flex items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--secondary)] px-2 py-0.5 text-[10px] font-semibold text-[var(--secondary-foreground)]">
              68 widgets
            </span>
          </div>
        </InteractiveTiltShowcase>
      </div>

      <div className="grid gap-3 sm:grid-cols-3">
        {[
          { tag: "Speed", title: "Instant tokens", desc: "Switch themes with zero rebuilds." },
          { tag: "Scale", title: "Unified slots", desc: "Consistent states across 68 widgets." },
          { tag: "Output", title: "Clean codegen", desc: "Identical preview and exported app." },
        ].map((feat) => (
          <div key={feat.title} data-slot="card" className="grid gap-2 rounded-[var(--ds-radius)] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] p-4 text-[var(--card-foreground)] shadow-[var(--ds-shadow-card,none)]">
            <span data-slot="badge" className="w-fit rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] px-2 py-0.5 text-[11px] font-medium">
              {feat.tag}
            </span>
            <div className="text-sm font-semibold">{feat.title}</div>
            <p className="text-xs text-[var(--muted-foreground)]">{feat.desc}</p>
          </div>
        ))}
      </div>

      <div data-slot="card" className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--ds-radius)] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] p-4 text-[var(--card-foreground)] shadow-[var(--ds-shadow-card,none)]">
        <div className="grid gap-0.5">
          <span className="text-sm font-semibold">Request early access</span>
          <span className="text-xs text-[var(--muted-foreground)]">Try the full workspace with your team.</span>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <input
            data-slot="input"
            type="email"
            value={emailInput}
            onChange={(e) => setEmailInput(e.target.value)}
            aria-label="Work email"
            className="h-[calc(2.25rem*var(--ds-density,1))] w-44 rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--input)] bg-[var(--background)] px-3 text-xs text-[var(--foreground)] shadow-[var(--ds-shadow-control,none)] outline-none"
          />
          <button
            type="button"
            data-slot="button"
            data-variant="default"
            className="inline-flex h-[calc(2.25rem*var(--ds-density,1))] cursor-pointer items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--primary)] px-3.5 text-xs font-medium text-[var(--primary-foreground)] shadow-[var(--ds-shadow-control,none)]"
          >
            Join waitlist
          </button>
        </div>
      </div>
    </div>
  );
}

export function ComponentsPreviewView({ activeStyleLabel }: { activeStyleLabel: string }) {
  const [activeTab, setActiveTab] = useState<"overview" | "settings">("overview");
  const [inputValue, setInputValue] = useState("alex@acme.dev");
  const [checked, setChecked] = useState(true);
  const [switched, setSwitched] = useState(true);

  return (
    <div className="grid gap-4 md:grid-cols-2">
      <div data-slot="card" className="grid gap-3 rounded-[var(--ds-radius)] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] p-4 text-[var(--card-foreground)] shadow-[var(--ds-shadow-card,none)]">
        <span className="text-xs font-semibold text-[var(--muted-foreground)]">Buttons &amp; Badges</span>
        <div className="flex flex-wrap items-center gap-2">
          <button type="button" data-slot="button" data-variant="default" className="inline-flex h-[calc(2.25rem*var(--ds-density,1))] cursor-pointer items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--primary)] px-3 text-xs font-medium text-[var(--primary-foreground)] shadow-[var(--ds-shadow-control,none)]">
            Primary
          </button>
          <button type="button" data-slot="button" data-variant="secondary" className="inline-flex h-[calc(2.25rem*var(--ds-density,1))] cursor-pointer items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--secondary)] px-3 text-xs font-medium text-[var(--secondary-foreground)] shadow-[var(--ds-shadow-control,none)]">
            Secondary
          </button>
          <button type="button" data-slot="button" data-variant="outline" className="inline-flex h-[calc(2.25rem*var(--ds-density,1))] cursor-pointer items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] px-3 text-xs font-medium text-[var(--card-foreground)] shadow-[var(--ds-shadow-control,none)]">
            Outline
          </button>
          <button type="button" data-slot="button" data-variant="destructive" className="inline-flex h-[calc(2.25rem*var(--ds-density,1))] cursor-pointer items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--destructive)] px-3 text-xs font-medium text-[var(--destructive-foreground)] shadow-[var(--ds-shadow-control,none)]">
            Delete
          </button>
          <button type="button" data-slot="button" data-variant="ghost" className="inline-flex h-[calc(2.25rem*var(--ds-density,1))] cursor-pointer items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] px-3 text-xs font-medium text-[var(--foreground)]">
            Ghost
          </button>
        </div>
        <div className="flex flex-wrap items-center gap-2 pt-1">
          <span data-slot="badge" className="inline-flex items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--primary)] px-2.5 py-0.5 text-xs font-semibold text-[var(--primary-foreground)]">
            Default
          </span>
          <span data-slot="badge" className="inline-flex items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-transparent bg-[var(--secondary)] px-2.5 py-0.5 text-xs font-semibold text-[var(--secondary-foreground)]">
            Secondary
          </span>
          <span data-slot="badge" className="inline-flex items-center rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] px-2.5 py-0.5 text-xs font-semibold text-[var(--foreground)]">
            Outline
          </span>
          <kbd data-slot="kbd" className="inline-flex h-5 items-center rounded border border-[var(--border)] bg-[var(--muted)] px-1.5 font-mono text-[11px] text-[var(--muted-foreground)]">
            ⌘K
          </kbd>
        </div>
      </div>

      <div data-slot="card" className="grid gap-3 rounded-[var(--ds-radius)] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] p-4 text-[var(--card-foreground)] shadow-[var(--ds-shadow-card,none)]">
        <span className="text-xs font-semibold text-[var(--muted-foreground)]">Inputs &amp; Controls</span>
        <input
          data-slot="input"
          type="text"
          value={inputValue}
          onChange={(e) => setInputValue(e.target.value)}
          aria-label="Sample input"
          className="h-[calc(2.25rem*var(--ds-density,1))] w-full rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--input)] bg-[var(--background)] px-3 text-xs text-[var(--foreground)] shadow-[var(--ds-shadow-control,none)] outline-none"
        />
        <button
          type="button"
          data-slot="select-trigger"
          className="flex h-[calc(2.25rem*var(--ds-density,1))] w-full cursor-pointer items-center justify-between rounded-[max(0px,calc(var(--ds-radius)-2px))] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--input)] bg-[var(--background)] px-3 text-xs text-[var(--foreground)] shadow-[var(--ds-shadow-control,none)]"
        >
          <span>Select option</span>
          <DesignSystemIcon name="chevron-down" className="size-3.5 opacity-60" />
        </button>
        <div className="flex items-center gap-4 text-xs">
          <label className="inline-flex cursor-pointer items-center gap-2 select-none">
            <button
              type="button"
              role="checkbox"
              aria-checked={checked}
              data-slot="checkbox"
              onClick={() => setChecked((v) => !v)}
              className={cn(
                "inline-flex size-4 cursor-pointer items-center justify-center rounded-[4px] border border-solid",
                checked ? "border-[var(--primary)] bg-[var(--primary)] text-[var(--primary-foreground)]" : "border-[var(--input)] bg-[var(--background)]",
              )}
            >
              {checked && <DesignSystemIcon name="check" className="size-3" />}
            </button>
            <span>Checkbox</span>
          </label>
          <label className="inline-flex cursor-pointer items-center gap-2 select-none">
            <button
              type="button"
              role="switch"
              aria-checked={switched}
              data-slot="switch"
              onClick={() => setSwitched((v) => !v)}
              className={cn(
                "inline-flex h-5 w-9 cursor-pointer items-center rounded-full border-2 border-transparent transition-colors",
                switched ? "bg-[var(--primary)]" : "bg-[var(--input)]",
              )}
            >
              <span className={cn("block size-4 rounded-full bg-[var(--background)] shadow-sm transition-transform", switched ? "translate-x-4" : "translate-x-0")} />
            </button>
            <span>Switch</span>
          </label>
        </div>
      </div>

      <div data-slot="card" className="grid gap-3 rounded-[var(--ds-radius)] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] p-4 text-[var(--card-foreground)] shadow-[var(--ds-shadow-card,none)]">
        <span className="text-xs font-semibold text-[var(--muted-foreground)]">Tabs &amp; Progress</span>
        <div data-slot="tabs-list" role="tablist" className="inline-flex h-9 w-fit items-center gap-1 rounded-[var(--ds-radius)] bg-[var(--muted)] p-1 text-xs text-[var(--muted-foreground)]">
          {(["overview", "settings"] as const).map((tab) => {
            const isActive = activeTab === tab;
            return (
              <button
                key={tab}
                type="button"
                role="tab"
                aria-selected={isActive}
                data-slot="tabs-trigger"
                data-state={isActive ? "active" : "inactive"}
                onClick={() => setActiveTab(tab)}
                className={cn(
                  "inline-flex cursor-pointer items-center rounded-[calc(var(--ds-radius)*0.75)] px-3 py-1 font-medium capitalize",
                  isActive ? "bg-[var(--background)] text-[var(--foreground)] shadow-xs" : "text-[var(--muted-foreground)]",
                )}
              >
                {tab}
              </button>
            );
          })}
        </div>
        <div data-slot="tabs-content" className="rounded-[var(--ds-radius)] border border-[var(--border)] bg-[var(--card)] p-3 text-xs text-[var(--muted-foreground)]">
          Active panel: <span className="font-medium text-[var(--foreground)] capitalize">{activeTab}</span>
        </div>
        <div data-slot="progress" className="relative h-2 w-full overflow-hidden rounded-full bg-[var(--muted)]">
          <div className="h-full w-2/3 bg-[var(--primary)]" />
        </div>
      </div>

      <InteractiveTiltShowcase src={heroArtwork} alt="Material backdrop surface sample" className="min-h-40">
        <div data-slot="popover" className="grid gap-1 rounded-[var(--ds-radius)] border border-[var(--border)] bg-[var(--popover)] p-3.5 text-[var(--popover-foreground)] shadow-md">
          <span className="text-xs font-semibold">{activeStyleLabel} Surface</span>
          <p className="text-[11px] text-[var(--muted-foreground)]">Live blur, specular light, and border contrast over imagery.</p>
        </div>
      </InteractiveTiltShowcase>

      <div data-slot="card" className="grid gap-3 rounded-[var(--ds-radius)] border-[length:var(--ds-border-width,1px)] border-solid border-[var(--border)] bg-[var(--card)] p-4 text-[var(--card-foreground)] shadow-[var(--ds-shadow-card,none)] md:col-span-2">
        <span className="text-xs font-semibold text-[var(--muted-foreground)]">Iconography</span>
        <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
          {(
            [
              { icon: "home", label: "Home" },
              { icon: "search", label: "Search" },
              { icon: "bell", label: "Alerts" },
              { icon: "settings", label: "Settings" },
              { icon: "user", label: "Profile" },
              { icon: "calendar", label: "Calendar" },
              { icon: "bar-chart-3", label: "Analytics" },
              { icon: "sparkles", label: "Sparkles" },
            ] as const
          ).map(({ icon, label }) => (
            <div
              key={icon}
              className="flex items-center gap-2.5 rounded-[max(0px,calc(var(--ds-radius)-2px))] border border-[var(--border)] bg-[var(--background)] px-3 py-2.5 text-[var(--foreground)]"
            >
              <DesignSystemIcon name={icon} className="size-5 shrink-0" />
              <span className="text-xs font-medium">{label}</span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
