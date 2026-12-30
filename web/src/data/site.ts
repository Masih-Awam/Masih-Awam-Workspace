export const GITHUB_URL = "https://github.com/Masih-Awam/Masih-Awam-Workspace";
export const DOCS_URL = `${GITHUB_URL}#readme`;
export const INSTALL_GUIDE_URL = `${GITHUB_URL}/blob/main/docs/cli-and-env.md`;
export const GITHUB_RELEASES_URL = `${GITHUB_URL}/releases`;
export const GITHUB_LATEST_RELEASE_API = `https://api.github.com/repos/Masih-Awam/Masih-Awam-Workspace/releases/latest`;

export interface DownloadPlatform {
  id: "windows" | "linux" | "macos";
  label: string;
  arch: string;
  fullLabel: string;
  icon: "windows" | "linux" | "apple";
  cliAsset: string;
  desktopAsset: string;
  browserNote: string;
}

export const DOWNLOAD_PLATFORMS: readonly DownloadPlatform[] = [
  {
    id: "windows",
    label: "Windows",
    arch: "x64",
    fullLabel: "Windows x64",
    icon: "windows",
    cliAsset: "mawam-cli-windows-amd64.exe",
    desktopAsset: "mawam-desktop-windows-amd64-setup.exe",
    browserNote: "Native AMD64 sandbox (one-time mawam sandbox-setup).",
  },
  {
    id: "linux",
    label: "Linux",
    arch: "x64",
    fullLabel: "Linux x64",
    icon: "linux",
    cliAsset: "mawam-cli-linux-amd64",
    desktopAsset: "mawam-desktop-linux-amd64.AppImage",
    browserNote: "Check system requirements with mawam doctor.",
  },
  {
    id: "macos",
    label: "macOS",
    arch: "Intel",
    fullLabel: "Intel macOS",
    icon: "apple",
    cliAsset: "mawam-cli-macos-amd64",
    desktopAsset: "mawam-desktop-macos-amd64.dmg",
    browserNote: "Intel Macs only. Check the release notes for installation requirements.",
  },
] as const;

export const CHECKSUMS_ASSET = "checksums.txt";

export const ALL_KNOWN_ASSETS: readonly string[] = [
  ...DOWNLOAD_PLATFORMS.flatMap((platform) => [platform.cliAsset, platform.desktopAsset]),
  CHECKSUMS_ASSET,
];

export const NAV_LINKS = [
  { label: "Workspace", href: "#top", external: false },
  { label: "Features", href: "#features", external: false },
  { label: "Download", href: "#download", external: false },
  { label: "Docs", href: DOCS_URL, external: true },
] as const;

export const WORKFLOW_STAGES = [
  {
    id: "describe",
    step: "01",
    title: "Describe",
    subtitle: "AI agents",
    windowTitle: "Assistant",
    windowMeta: "MCP and Skills",
  },
  {
    id: "shape",
    step: "02",
    title: "Shape",
    subtitle: "Visual studio",
    windowTitle: "Studio",
    windowMeta: "Low-code",
  },
  {
    id: "build",
    step: "03",
    title: "Build",
    subtitle: "Code and preview",
    windowTitle: "Project IDE",
    windowMeta: "main",
  },
] as const;

export interface FaqItem {
  id: string;
  q: string;
  a?: string;
  aAfter?: string;
  dynamicAvailability?: boolean;
}

export const FAQS: readonly FaqItem[] = [
  {
    id: "what",
    q: "What is Masih Awam Workspace?",
    a: "A local development workspace for AI agents, visual development and source code. Build interfaces, logic and data, or work directly in the project IDE.",
  },
  {
    id: "code",
    q: "Do I need to know how to code?",
    a: "You can start with a prompt and edit visually. Use the code editor when you need to work directly with source files.",
  },
  {
    id: "different",
    q: "How is it different from other AI app builders?",
    a: "Workspace combines visual modeling, a code editor, Git integration and MCP in one application. Your project files remain accessible.",
  },
  {
    id: "safe",
    q: "Is my data and code safe?",
    a: "Workspace stores project data locally and encrypts stored database credentials. Supported Linux, macOS, and Windows AMD64 environments provide OS sandboxing. Connected AI providers and external services may receive data when you use them.",
  },
  {
    id: "platforms",
    q: "Which platforms are supported?",
    a: "Downloads are available for Windows x64, Linux x64 and Intel macOS. ",
    dynamicAvailability: true,
    aAfter:
      " Windows AMD64 supports native OS-isolated workloads after a one-time `mawam sandbox-setup`; WSL2 remains optional. ARM64 downloads are not available yet.",
  },
] as const;

export const TECHNICAL_DETAILS: readonly FaqItem[] = [
  {
    id: "stacks",
    q: "What stacks and databases are supported right now?",
    a: "Low-code projects support React, Express and NestJS, with SQLite, PostgreSQL, MySQL or MariaDB. High-code projects work directly with source files. Available tooling depends on the project stack.",
  },
  {
    id: "security",
    q: "How secure are apps built with Masih Awam Workspace?",
    a: "Generated backends use security headers, parameterized SQL and server-side secret handling. Local workload isolation depends on the platform and sandbox configuration.",
  },
  {
    id: "standards",
    q: "What engineering and API standards do generated apps follow?",
    a: "Generated backends use feature-based structure, OpenAPI 3.1, Scalar API documentation, RFC 9457 error responses, W3C Trace Context and structured logs.",
  },
  {
    id: "data",
    q: "How are database changes, rollbacks and code ownership handled?",
    a: "Review schema changes before applying them. The migration journal records changes and rollback SQL where supported. Project source files can be exported and edited with other tools.",
  },
] as const;
