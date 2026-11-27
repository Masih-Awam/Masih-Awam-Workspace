export const GITHUB_URL = "https://github.com/Masih-Awam/Masih-Awam-Workspace";

// Flip to true once the installer is live; until then the command is shown
// disabled with a "Coming soon" badge.
export const INSTALL_READY = false;
export const INSTALL_COMMAND =
  "curl -fsSL https://workspace.masihawam.com/install | bash";
export const INSTALL_ANCHOR = "#install";

export const NAV_LINKS = [
  { label: "Flow", href: "#flow" },
  { label: "Features", href: "#features" },
  { label: "FAQ", href: "#faq" },
] as const;

export const FLOW_STEPS = [
  {
    label: "Prompt",
    title: "Describe it",
    body: "Write what you need in plain language, or paste a requirements doc. A planner agent breaks it into data, logic, and screens.",
  },
  {
    label: "Low-code",
    title: "Review the model",
    body: "Agents draft the data model and logic as visual flows you can read at a glance and edit. It is the single source of truth.",
  },
  {
    label: "Code",
    title: "Get real code",
    body: "The model compiles to readable code in a normal repo, with tests. No proprietary runtime, no lock-in.",
  },
  {
    label: "Serve",
    title: "Serve it",
    body: "Build, test, and deploy from the same workspace. The app goes live and every change stays reviewable.",
  },
] as const;

export const FEATURES = [
  {
    title: "Agent orchestration",
    body: "A planner splits the job across specialised agents for data, logic, UI, and tests, then merges the result.",
  },
  {
    title: "One source of truth",
    body: "Edit the prompt or the low-code model. Both stay in sync, and code is regenerated, never hand-patched.",
  },
  {
    title: "Code you own",
    body: "Every build produces plain code in a normal repository. Take it, extend it, or leave anytime.",
  },
  {
    title: "Review before merge",
    body: "Every change shows up as a reviewable diff with tests, so agents move fast and humans stay in control.",
  },
] as const;

export const FAQS = [
  {
    q: "What is Masih Awam Workspace?",
    a: "A web-based workspace where AI agents turn a prompt into a low-code model and then into real code, with the whole flow visible in one place.",
  },
  {
    q: "How is it different from a normal low-code platform?",
    a: "Classic low-code tools keep you inside a proprietary runtime. Here the low-code layer is a view over generated code that you keep.",
  },
  {
    q: "Can I edit the low-code model by hand?",
    a: "Yes. Prompt, model, and code stay in sync, so you can start from any of the three.",
  },
  {
    q: "Which languages and frameworks are supported?",
    a: "Not final yet. The workspace is in development and the supported stacks will be announced before release.",
  },
  {
    q: "Is it available to install?",
    a: "Not yet. The install command is a placeholder until the first release is ready.",
  },
  {
    q: "Is it free?",
    a: "Pricing is not decided. Follow the project on GitHub for updates.",
  },
] as const;
