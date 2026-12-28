export type FeatureKind = "agents" | "code" | "visual" | "git" | "data" | "media";

export interface CarouselFeature {
  id: FeatureKind;
  label: string;
  title: string;
  tree: readonly string[];
}

export const CAROUSEL_FEATURES: readonly CarouselFeature[] = [
  {
    id: "agents",
    label: "AI & Agents",
    title: "Plan with AI",
    tree: ["Project", "Assistant", "Skills", "MCP tools", "Tasks"],
  },
  {
    id: "code",
    label: "Code",
    title: "Develop in code",
    tree: ["src", "App.tsx", "components", "public", "package.json"],
  },
  {
    id: "visual",
    label: "Visual Studio",
    title: "Design visually",
    tree: ["Interface", "Dashboard", "Components", "Logic", "Data", "Assets"],
  },
  {
    id: "git",
    label: "Git",
    title: "Git history",
    tree: ["Repository", "Changes", "Staged", "Commit graph", "Branches"],
  },
  {
    id: "data",
    label: "Data",
    title: "Model data & logic",
    tree: ["Database", "Invoices", "Customers", "Migrations", "Services"],
  },
  {
    id: "media",
    label: "Media",
    title: "Media preview",
    tree: ["Artifacts", "demo.mp4", "voice.wav", "captions.srt", "Output"],
  },
] as const;

export const GIT_COMMITS = [
  { message: "Add approval flow", hash: "c08a1d2" },
  { message: "Update layout", hash: "b29d510" },
  { message: "Connect invoice data", hash: "e73f841" },
  { message: "Initialize project", hash: "a76d2c9" },
] as const;

export const INVOICE_ROWS = [
  { id: "INV-01", amount: "$6,500", status: "Review" },
  { id: "INV-02", amount: "$2,100", status: "Approved" },
  { id: "INV-03", amount: "$4,300", status: "Approved" },
  { id: "INV-04", amount: "$8,900", status: "Review" },
] as const;

export const MEDIA_WAVEFORM_BARS = 12;
export const MEDIA_AUDIO_BARS = 20;
