import { useState, type ReactNode } from "react";

const SETTINGS_VARIANT_CSS = `
[data-settings-root="1"] {
  width: 100%;
  padding: 1.5rem;
}
[data-settings-aside="1"] {
  padding: 1rem !important;
}
[data-settings-nested-grid="1"] {
  display: grid;
  grid-template-columns: 230px minmax(0, 1fr);
  gap: 1.5rem;
  align-items: start;
  width: 100%;
}
[data-settings-split-row="1"] {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 2fr);
  gap: 2rem;
  align-items: start;
  width: 100%;
}
[data-canvas="mobile"] [data-settings-root="1"] {
  padding: 1rem;
}
[data-canvas="mobile"] [data-settings-nested-grid="1"],
[data-canvas="mobile"] [data-settings-split-row="1"] {
  grid-template-columns: minmax(0, 1fr);
  gap: 1rem;
}
@media (max-width: 640px) {
  [data-settings-root="1"] {
    padding: 1rem;
  }
  [data-settings-nested-grid="1"],
  [data-settings-split-row="1"] {
    grid-template-columns: minmax(0, 1fr);
    gap: 1rem;
  }
}
[data-settings-root="1"][data-settings-style="split-rows"] [data-settings-form-card="1"] > div:first-child {
  display: none !important;
}
@media (min-width: 640px) {
  [data-settings-form-card="1"] > div:nth-of-type(2) {
    display: grid !important;
    grid-template-columns: repeat(2, minmax(0, 1fr)) !important;
    gap: 1rem !important;
  }
  [data-settings-form-card="1"] > div:nth-of-type(2) > div:last-child:nth-child(odd) {
    grid-column: 1 / -1 !important;
  }
}
`;

function normalizeStyle(raw?: string): "nested-sidebar" | "top-tabs" | "split-rows" {
  if (raw === "top-tabs" || raw === "stacked-cards") return "top-tabs";
  if (raw === "split-rows") return "split-rows";
  return "nested-sidebar";
}

function parseTabs(tabs?: string): string[] {
  const list = (tabs ?? "")
    .split(",")
    .map((t) => t.trim())
    .filter(Boolean);
  return list.length > 0 ? list : ["Profile", "Notifications", "Security"];
}

function ToggleSwitch({
  checked,
  label,
  onToggle,
}: {
  checked: boolean;
  label: string;
  onToggle: () => void;
}) {
  return (
    <button
      type="button"
      role="switch"
      data-slot="switch"
      aria-checked={checked}
      aria-label={label}
      onClick={onToggle}
      className={`relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border transition-colors ${
        checked ? "border-transparent bg-primary" : "border-border bg-muted-foreground/25"
      }`}
    >
      <span
        className={`pointer-events-none block size-3.5 rounded-full bg-background shadow-sm transition-transform ${
          checked ? "translate-x-4" : "translate-x-0.5"
        }`}
      />
    </button>
  );
}

const SUB_TABS = ["General", "Security", "Advanced"] as const;

export function StudioSettingsView({
  domId,
  className,
  domEditProps,
  settingsStyle = "nested-sidebar",
  tabs,
  isEdit,
  onAction,
  children,
}: {
  domId?: string;
  className: string;
  domEditProps: Record<string, unknown>;
  settingsStyle?: string;
  tabs?: string;
  isEdit?: boolean;
  onAction?: (message: string) => void;
  children: ReactNode;
}) {
  const [activeTab, setActiveTab] = useState(0);
  const [activeSubTab, setActiveSubTab] = useState(0);
  const [emailAlerts, setEmailAlerts] = useState(true);
  const [productUpdates, setProductUpdates] = useState(false);
  const [twoFactor, setTwoFactor] = useState(true);
  const [deleteConfirm, setDeleteConfirm] = useState(false);

  const style = normalizeStyle(settingsStyle);
  const tabList = parseTabs(tabs);
  const currentTab = Math.min(activeTab, tabList.length - 1);

  const profileCard = (
    <div
      data-slot="card"
      data-settings-form-card="1"
      className="flex w-full flex-col gap-5 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm"
    >
      {children}
    </div>
  );

  const notificationsCard = (
    <div data-slot="card" className="flex w-full flex-col gap-4 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm">
      <div className="border-b border-border pb-3">
        <div className="text-base font-semibold text-foreground">Notifications</div>
        <div className="text-xs text-muted-foreground">Choose what updates you receive in your inbox.</div>
      </div>
      <div className="flex items-center justify-between gap-4">
        <div>
          <div className="text-sm font-medium text-foreground">Email notifications</div>
          <div className="text-xs text-muted-foreground">Receive alerts for mentions and workspace activity.</div>
        </div>
        <ToggleSwitch
          checked={emailAlerts}
          label="Email notifications"
          onToggle={() => {
            if (isEdit) return;
            setEmailAlerts((v) => !v);
            onAction?.("Notification preference updated.");
          }}
        />
      </div>
      <div className="flex items-center justify-between gap-4 border-t border-border/60 pt-4">
        <div>
          <div className="text-sm font-medium text-foreground">Product updates & changelog</div>
          <div className="text-xs text-muted-foreground">Monthly digest of new features and improvements.</div>
        </div>
        <ToggleSwitch
          checked={productUpdates}
          label="Product updates"
          onToggle={() => {
            if (isEdit) return;
            setProductUpdates((v) => !v);
            onAction?.("Product update preference updated.");
          }}
        />
      </div>
    </div>
  );

  const securityCard = (
    <div data-slot="card" className="flex w-full flex-col gap-4 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm">
      <div className="border-b border-border pb-3">
        <div className="text-base font-semibold text-foreground">Security & Access</div>
        <div className="text-xs text-muted-foreground">Manage two-factor authentication and active sessions.</div>
      </div>
      <div className="flex items-center justify-between gap-4">
        <div>
          <div className="text-sm font-medium text-foreground">Two-factor authentication (2FA)</div>
          <div className="text-xs text-muted-foreground">Require an authenticator code on sign-in.</div>
        </div>
        <ToggleSwitch
          checked={twoFactor}
          label="Two-factor authentication"
          onToggle={() => {
            if (isEdit) return;
            setTwoFactor((v) => !v);
            onAction?.("2FA setting updated.");
          }}
        />
      </div>
      <div className="flex items-center justify-between gap-4 border-t border-border/60 pt-4">
        <div>
          <div className="text-sm font-medium text-foreground">Active Sessions</div>
          <div className="text-xs text-muted-foreground">2 active devices signed in right now.</div>
        </div>
        <button
          type="button"
          data-slot="button"
          data-variant="outline"
          onClick={() => {
            if (!isEdit) onAction?.("Other sessions revoked.");
          }}
          className="inline-flex h-8 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-3 text-xs font-medium text-foreground shadow-xs hover:bg-accent"
        >
          Revoke others
        </button>
      </div>
    </div>
  );

  const dangerCard = (
    <div data-slot="card" className="flex w-full flex-col gap-3 rounded-xl border border-destructive/40 bg-destructive/5 p-5 text-card-foreground">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-destructive">Danger Zone</div>
          <div className="text-xs text-muted-foreground">Permanently delete this workspace and all its data.</div>
        </div>
        {!deleteConfirm ? (
          <button
            type="button"
            data-slot="button"
            data-variant="destructive"
            onClick={() => {
              if (!isEdit) setDeleteConfirm(true);
            }}
            className="inline-flex h-8 cursor-pointer items-center justify-center rounded-md bg-destructive px-3 text-xs font-medium text-destructive-foreground shadow-xs hover:bg-destructive/90"
          >
            Delete Workspace
          </button>
        ) : (
          <div className="flex items-center gap-2">
            <button
              type="button"
              data-slot="button"
              data-variant="outline"
              onClick={() => setDeleteConfirm(false)}
              className="inline-flex h-8 cursor-pointer items-center justify-center rounded-md border border-input bg-background px-3 text-xs font-medium text-foreground hover:bg-accent"
            >
              Cancel
            </button>
            <button
              type="button"
              data-slot="button"
              data-variant="destructive"
              onClick={() => {
                setDeleteConfirm(false);
                onAction?.("Workspace deletion confirmed.");
              }}
              className="inline-flex h-8 cursor-pointer items-center justify-center rounded-md bg-destructive px-3 text-xs font-medium text-destructive-foreground hover:bg-destructive/90"
            >
              Confirm Delete
            </button>
          </div>
        )}
      </div>
    </div>
  );

  const mainPanel =
    currentTab === 0 ? (
      <>
        {profileCard}
        {dangerCard}
      </>
    ) : currentTab === 1 ? (
      notificationsCard
    ) : (
      <>
        {securityCard}
        {dangerCard}
      </>
    );

  const nestedPanel =
    activeSubTab === 1 ? (
      securityCard
    ) : activeSubTab === 2 ? (
      dangerCard
    ) : (
      mainPanel
    );

  return (
    <>
      <style data-ma-settings-css="1">{SETTINGS_VARIANT_CSS}</style>
      <div
        {...domEditProps}
        id={domId}
        data-settings-root="1"
        data-settings-style={style}
        className={`w-full ${className}`}
      >
        {style === "nested-sidebar" && (
          <div data-settings-nested-grid="1">
            <aside data-slot="card" data-settings-aside="1" className="flex w-full flex-col gap-2 rounded-xl border border-border bg-card shadow-sm">
              <div className="flex flex-col gap-1">
                <span className="px-2 pt-0.5 pb-1 text-[10px] font-semibold tracking-wider text-muted-foreground uppercase">Settings</span>
                <nav aria-label="Settings sections" className="flex flex-col gap-0.5">
                  {tabList.map((label, idx) => (
                    <button
                      key={`${label}-${idx}`}
                      type="button"
                      onClick={(event) => {
                        if (isEdit) return;
                        event.stopPropagation();
                        setActiveTab(idx);
                        setActiveSubTab(0);
                      }}
                      className={`cursor-pointer rounded-lg px-2.5 py-2 text-left text-sm transition-colors ${
                        idx === currentTab
                          ? "bg-primary/10 font-medium text-primary"
                          : "text-muted-foreground hover:bg-muted/60 hover:text-foreground"
                      }`}
                    >
                      {label}
                    </button>
                  ))}
                </nav>
              </div>
            </aside>

            <div className="flex min-w-0 w-full flex-col gap-5">
              <div data-slot="tabs-list" role="tablist" aria-label="Section sub-tabs" className="flex items-center gap-6 border-b border-border">
                {SUB_TABS.map((sub, idx) => (
                  <button
                    key={sub}
                    type="button"
                    role="tab"
                    data-slot="tabs-trigger"
                    data-state={idx === activeSubTab ? "active" : "inactive"}
                    aria-selected={idx === activeSubTab}
                    onClick={(event) => {
                      if (isEdit) return;
                      event.stopPropagation();
                      setActiveSubTab(idx);
                    }}
                    className={`-mb-px cursor-pointer border-b-2 pb-2.5 text-sm transition-colors ${
                      idx === activeSubTab
                        ? "border-primary font-medium text-foreground"
                        : "border-transparent text-muted-foreground hover:text-foreground"
                    }`}
                  >
                    {sub}
                  </button>
                ))}
              </div>

              <div className="flex w-full items-center justify-between rounded-xl border border-border bg-card px-5 py-3 shadow-xs">
                <div className="flex items-center gap-2 text-xs text-muted-foreground">
                  <span className="font-medium text-foreground">Configuration status</span>
                  <span className="size-2 rounded-full bg-emerald-500" aria-hidden="true" />
                  <span>Active & synced</span>
                </div>
                <span className="text-xs font-medium text-muted-foreground">{tabList[currentTab]}</span>
              </div>

              {nestedPanel}
            </div>
          </div>
        )}

        {style === "top-tabs" && (
          <div className="flex w-full flex-col">
            <div data-slot="tabs-list" role="tablist" aria-label="Settings sections" className="flex items-center gap-6 border-b border-border">
              {tabList.map((label, idx) => (
                <button
                  key={`${label}-${idx}`}
                  type="button"
                  role="tab"
                  data-slot="tabs-trigger"
                  data-state={idx === currentTab ? "active" : "inactive"}
                  aria-selected={idx === currentTab}
                  onClick={(event) => {
                    if (isEdit) return;
                    event.stopPropagation();
                    setActiveTab(idx);
                  }}
                  className={`-mb-px cursor-pointer border-b-2 pb-2.5 text-sm transition-colors ${
                    idx === currentTab
                      ? "border-primary font-medium text-foreground"
                      : "border-transparent text-muted-foreground hover:text-foreground"
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>
            <div className="flex w-full flex-col gap-5 pt-5">{mainPanel}</div>
          </div>
        )}

        {style === "split-rows" && (
          <div className="flex w-full flex-col gap-7">
            <div data-settings-split-row="1" className="border-b border-border pb-7">
              <div className="flex flex-col gap-1">
                <div className="text-sm font-semibold text-foreground">Profile</div>
                <div className="text-xs text-muted-foreground">Update your personal details and public workspace profile.</div>
              </div>
              {profileCard}
            </div>
            <div data-settings-split-row="1" className="border-b border-border pb-7">
              <div className="flex flex-col gap-1">
                <div className="text-sm font-semibold text-foreground">Notifications</div>
                <div className="text-xs text-muted-foreground">Control email alerts and product update digests.</div>
              </div>
              {notificationsCard}
            </div>
            <div data-settings-split-row="1">
              <div className="flex flex-col gap-1">
                <div className="text-sm font-semibold text-destructive">Danger Zone</div>
                <div className="text-xs text-muted-foreground">Irreversible actions affecting this workspace.</div>
              </div>
              {dangerCard}
            </div>
          </div>
        )}
      </div>
    </>
  );
}
