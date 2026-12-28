export const GITHUB_URL = "https://github.com/Masih-Awam/Masih-Awam-Workspace";
export const DOCS_URL = "https://github.com/Masih-Awam/Masih-Awam-Workspace#readme";

export const INSTALL_ANCHOR = "#install";
export const GITHUB_RELEASES_URL = `${GITHUB_URL}/releases`;
export const GITHUB_LATEST_RELEASE_API =
  "https://api.github.com/repos/Masih-Awam/Masih-Awam-Workspace/releases/latest";

export interface DownloadPlatform {
  id: "windows" | "linux" | "macos";
  label: string;
  cliLabel: string;
  desktopLabel: string;
  cliAsset: string;
  desktopAsset: string;
  verifyInstruction: string;
}

export const DOWNLOAD_PLATFORMS: readonly DownloadPlatform[] = [
  {
    id: "windows",
    label: "Windows x64 (AMD64)",
    cliLabel: "Portable CLI (.exe)",
    desktopLabel: "Desktop installer (.exe)",
    cliAsset: "mawam_windows_amd64.exe",
    desktopAsset: "mawam_windows_amd64_setup.exe",
    verifyInstruction:
      "PowerShell: Get-FileHash -Algorithm SHA256 .\\mawam_windows_amd64.exe",
  },
  {
    id: "linux",
    label: "Linux x64 (AMD64)",
    cliLabel: "Portable CLI",
    desktopLabel: "Desktop AppImage",
    cliAsset: "mawam_linux_amd64",
    desktopAsset: "mawam_linux_amd64.AppImage",
    verifyInstruction: "sha256sum -c checksums.txt",
  },
  {
    id: "macos",
    label: "Intel macOS x64 (AMD64)",
    cliLabel: "Portable CLI",
    desktopLabel: "Desktop disk image (.dmg)",
    cliAsset: "mawam_darwin_amd64",
    desktopAsset: "mawam_darwin_amd64.dmg",
    verifyInstruction: "shasum -a 256 -c checksums.txt",
  },
] as const;

export const NAV_LINKS = [
  { label: "Overview", href: "#overview" },
  { label: "Flow", href: "#walkthrough" },
  { label: "Details", href: "#details" },
] as const;

export const HERO_ZOOM_LEVELS = [
  {
    id: "earth",
    hint: "Zoom into archipelago island",
    src: "/assets/hero-earth-0.jpg",
    alt: "Planet Earth curved horizon from orbit at night with emerald atmospheric glow",
  },
  {
    id: "island",
    hint: "Zoom deeper into island city",
    src: "/assets/hero-earth-1.jpg",
    alt: "High-altitude nocturnal satellite view of an emerald-lit island archipelago",
  },
  {
    id: "city",
    hint: "Zoom into street plaza level",
    src: "/assets/hero-earth-2.jpg",
    alt: "Night aerial view of a coastal city and river estuary illuminated in emerald",
  },
  {
    id: "street",
    hint: "Zoom back out to Earth",
    src: "/assets/hero-earth-3.jpg",
    alt: "Close-up nocturnal top-down view of an architectural basalt and emerald-lit plaza",
  },
] as const;

export const WALKTHROUGH_STEPS = [
  {
    label: "Describe",
    title: "Start from plain words",
    summary: "Turn a short request into screens, rules, and tables.",
  },
  {
    label: "Shape",
    title: "Refine the visual blueprint",
    summary: "Edit every flow step and screen layout directly.",
  },
  {
    label: "Verify",
    title: "Check before launch",
    summary: "Automated checks verify screens, rules, and data.",
  },
  {
    label: "Publish",
    title: "Ship in one click",
    summary: "Go live with clean files and instant rollback.",
  },
] as const;

export const TECHNICAL_DETAILS = [
  {
    q: "What stacks and databases are supported right now?",
    a: "Supports React for frontend, Node.js (Express or NestJS) for backend, and SQLite, PostgreSQL, MySQL, or MariaDB for databases.",
  },
  {
    q: "How secure are apps built with Masih Awam Workspace?",
    a: "Generated backends ship with OWASP security headers, server-compiled parameterized SQL, and strict secret isolation so secret values never leak into frontend bundles. Database credentials stay encrypted at rest (AES-256-GCM), and local builds and previews run inside unprivileged OS sandboxes.",
  },
  {
    q: "What engineering and API standards do generated apps follow?",
    a: "Projects follow a clean feature-based architecture out of the box. Every generated backend automatically includes OpenAPI 3.1.0 (/openapi.json), Scalar interactive docs (/docs), RFC 9457 structured error responses, W3C Trace Context correlation, and structured JSON logs.",
  },
  {
    q: "How are database changes, rollbacks, and code ownership handled?",
    a: "Every schema update is previewed first, applied in a single transaction, and logged in the Migration Journal with rollback SQL. Because outputs are standard React and Node.js repositories, you can export, edit in any IDE, and deploy anywhere with zero lock-in.",
  },
] as const;

export const FAQS = [
  {
    q: "What is Masih Awam Workspace?",
    a: "A visual AI workspace where you describe an app, refine its screens, rules, and data visually, and publish software you own.",
  },
  {
    q: "Do I need to know how to code?",
    a: "No. Start in plain English and edit visually—or export the standard project files to extend in code anytime.",
  },
  {
    q: "How is it different from other AI app builders?",
    a: "Other tools hide everything inside a black box. Here, screens, rules, and data stay visible and editable together.",
  },
  {
    q: "Is my data and code safe?",
    a: "Yes. Everything runs locally on your machine without Docker, with encrypted credentials, isolated sandbox previews, and standard source files you fully own.",
  },
] as const;
