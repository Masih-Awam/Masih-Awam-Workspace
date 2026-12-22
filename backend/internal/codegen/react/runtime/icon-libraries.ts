export type IconLibraryId =
  | "lucide"
  | "tabler"
  | "phosphor"
  | "remix"
  | "hugeicons"
  | "heroicons"
  | "material-symbols";

export type IconWeightId = "thin" | "light" | "regular" | "medium" | "bold" | "fill" | "duotone";

export const DEFAULT_ICON_LIBRARY: IconLibraryId = "lucide";
export const DEFAULT_ICON_WEIGHT: IconWeightId = "regular";

export interface IconLibraryOption {
  id: IconLibraryId;
  label: string;
  iconifyPrefix: string;
  description: string;
  supportsStroke: boolean;
  supportedWeights: readonly IconWeightId[];
}

export const ICON_LIBRARY_OPTIONS: readonly IconLibraryOption[] = [
  {
    id: "lucide",
    label: "Lucide",
    iconifyPrefix: "lucide",
    description: "Clean 24px outline icons (shadcn/ui default)",
    supportsStroke: true,
    supportedWeights: ["thin", "light", "regular", "medium", "bold"],
  },
  {
    id: "tabler",
    label: "Tabler",
    iconifyPrefix: "tabler",
    description: "Extensive 5,000+ stroke icons for SaaS & ERP",
    supportsStroke: true,
    supportedWeights: ["thin", "light", "regular", "medium", "bold", "fill"],
  },
  {
    id: "phosphor",
    label: "Phosphor",
    iconifyPrefix: "ph",
    description: "Flexible multi-weight family with fill & duotone",
    supportsStroke: false,
    supportedWeights: ["thin", "light", "regular", "medium", "bold", "fill", "duotone"],
  },
  {
    id: "remix",
    label: "Remix Icon",
    iconifyPrefix: "ri",
    description: "Crisp neutral line & filled system symbols",
    supportsStroke: false,
    supportedWeights: ["regular", "bold", "fill"],
  },
  {
    id: "hugeicons",
    label: "Hugeicons",
    iconifyPrefix: "hugeicons",
    description: "Modern rounded stroke aesthetic",
    supportsStroke: true,
    supportedWeights: ["thin", "light", "regular", "medium", "bold"],
  },
  {
    id: "heroicons",
    label: "Heroicons",
    iconifyPrefix: "heroicons",
    description: "Minimalist Tailwind UI outline & solid icons",
    supportsStroke: true,
    supportedWeights: ["regular", "bold", "fill"],
  },
  {
    id: "material-symbols",
    label: "Material Symbols",
    iconifyPrefix: "material-symbols",
    description: "Google Material 3 outline & filled glyphs",
    supportsStroke: false,
    supportedWeights: ["light", "regular", "bold", "fill"],
  },
];

export interface IconWeightOption {
  id: IconWeightId;
  label: string;
  strokeWidth?: number;
}

export const ICON_WEIGHT_OPTIONS: readonly IconWeightOption[] = [
  { id: "thin", label: "Thin", strokeWidth: 1.25 },
  { id: "light", label: "Light", strokeWidth: 1.5 },
  { id: "regular", label: "Regular", strokeWidth: 1.75 },
  { id: "medium", label: "Medium", strokeWidth: 2 },
  { id: "bold", label: "Bold", strokeWidth: 2.25 },
  { id: "fill", label: "Fill" },
  { id: "duotone", label: "Duotone" },
];

export const STYLE_DEFAULT_ICONS: Readonly<Record<string, { iconLibrary: IconLibraryId; iconWeight: IconWeightId }>> = {
  shadcn: { iconLibrary: "lucide", iconWeight: "regular" },
  fluent: { iconLibrary: "tabler", iconWeight: "regular" },
  material: { iconLibrary: "material-symbols", iconWeight: "regular" },
  apple: { iconLibrary: "phosphor", iconWeight: "regular" },
  linear: { iconLibrary: "lucide", iconWeight: "light" },
  brutalist: { iconLibrary: "remix", iconWeight: "bold" },
  avalonia: { iconLibrary: "tabler", iconWeight: "regular" },
};

type IconAliasEntry = Partial<Record<IconLibraryId, string>>;

/**
 * Semantic alias map from canonical kebab-case UI icon names to per-library slugs.
 * Base slugs only (library weight suffixes like `-fill` / `-line` / `-outline` are applied by `resolveIconifyName`).
 */
export const SEMANTIC_ICON_ALIASES: Readonly<Record<string, IconAliasEntry>> = {
  home: { phosphor: "house", remix: "home-4", hugeicons: "home-01", "material-symbols": "home" },
  search: { phosphor: "magnifying-glass", remix: "search", hugeicons: "search-01", heroicons: "magnifying-glass" },
  settings: { phosphor: "gear-six", remix: "settings-3", hugeicons: "settings-01", heroicons: "cog-6-tooth" },
  user: { phosphor: "user", remix: "user-3", hugeicons: "user", heroicons: "user", "material-symbols": "person" },
  users: { phosphor: "users", remix: "group", hugeicons: "user-group", heroicons: "users", "material-symbols": "group" },
  bell: { phosphor: "bell", remix: "notification-3", hugeicons: "notification-01", heroicons: "bell", "material-symbols": "notifications" },
  mail: { tabler: "mail", phosphor: "envelope", remix: "mail", hugeicons: "mail-01", heroicons: "envelope", "material-symbols": "mail" },
  calendar: { phosphor: "calendar", remix: "calendar", hugeicons: "calendar-01", heroicons: "calendar", "material-symbols": "calendar-today" },
  clock: { phosphor: "clock", remix: "time", hugeicons: "clock-01", heroicons: "clock", "material-symbols": "schedule" },
  check: { phosphor: "check", remix: "check", hugeicons: "tick-01", heroicons: "check", "material-symbols": "check" },
  x: { phosphor: "x", remix: "close", hugeicons: "cancel-01", heroicons: "x-mark", "material-symbols": "close" },
  plus: { phosphor: "plus", remix: "add", hugeicons: "add-01", heroicons: "plus", "material-symbols": "add" },
  minus: { phosphor: "minus", remix: "subtract", hugeicons: "minus-sign", heroicons: "minus", "material-symbols": "remove" },
  trash: { phosphor: "trash", remix: "delete-bin", hugeicons: "delete-01", heroicons: "trash", "material-symbols": "delete" },
  "trash-2": { tabler: "trash", phosphor: "trash", remix: "delete-bin-6", hugeicons: "delete-02", heroicons: "trash", "material-symbols": "delete" },
  edit: { phosphor: "pencil-simple", remix: "edit", hugeicons: "edit-01", heroicons: "pencil-square", "material-symbols": "edit" },
  pencil: { phosphor: "pencil", remix: "pencil", hugeicons: "pencil-edit-01", heroicons: "pencil", "material-symbols": "edit" },
  eye: { phosphor: "eye", remix: "eye", hugeicons: "view", heroicons: "eye", "material-symbols": "visibility" },
  "eye-off": { phosphor: "eye-slash", remix: "eye-off", hugeicons: "view-off", heroicons: "eye-slash", "material-symbols": "visibility-off" },
  lock: { phosphor: "lock", remix: "lock", hugeicons: "lock-password", heroicons: "lock-closed", "material-symbols": "lock" },
  unlock: { tabler: "lock-open", phosphor: "lock-open", remix: "lock-unlock", hugeicons: "square-unlock-01", heroicons: "lock-open", "material-symbols": "lock-open" },
  shield: { phosphor: "shield", remix: "shield", hugeicons: "shield-01", heroicons: "shield-check", "material-symbols": "shield" },
  "shield-check": { phosphor: "shield-check", remix: "shield-check", hugeicons: "security-check", heroicons: "shield-check", "material-symbols": "verified-user" },
  "chevron-down": { phosphor: "caret-down", remix: "arrow-down-s", hugeicons: "arrow-down-01", heroicons: "chevron-down", "material-symbols": "keyboard-arrow-down" },
  "chevron-up": { phosphor: "caret-up", remix: "arrow-up-s", hugeicons: "arrow-up-01", heroicons: "chevron-up", "material-symbols": "keyboard-arrow-up" },
  "chevron-left": { phosphor: "caret-left", remix: "arrow-left-s", hugeicons: "arrow-left-01", heroicons: "chevron-left", "material-symbols": "chevron-left" },
  "chevron-right": { phosphor: "caret-right", remix: "arrow-right-s", hugeicons: "arrow-right-01", heroicons: "chevron-right", "material-symbols": "chevron-right" },
  "chevrons-up-down": { tabler: "selector", phosphor: "caret-up-down", remix: "expand-up-down", hugeicons: "unfold-more", heroicons: "chevron-up-down", "material-symbols": "unfold-more" },
  "arrow-left": { phosphor: "arrow-left", remix: "arrow-left", hugeicons: "arrow-left-02", heroicons: "arrow-left", "material-symbols": "arrow-back" },
  "arrow-right": { phosphor: "arrow-right", remix: "arrow-right", hugeicons: "arrow-right-02", heroicons: "arrow-right", "material-symbols": "arrow-forward" },
  "arrow-up": { phosphor: "arrow-up", remix: "arrow-up", hugeicons: "arrow-up-02", heroicons: "arrow-up", "material-symbols": "arrow-upward" },
  "arrow-down": { phosphor: "arrow-down", remix: "arrow-down", hugeicons: "arrow-down-02", heroicons: "arrow-down", "material-symbols": "arrow-downward" },
  menu: { tabler: "menu-2", phosphor: "list", remix: "menu", hugeicons: "menu-01", heroicons: "bars-3", "material-symbols": "menu" },
  "more-horizontal": { tabler: "dots", phosphor: "dots-three", remix: "more", hugeicons: "more-horizontal", heroicons: "ellipsis-horizontal", "material-symbols": "more-horiz" },
  "more-vertical": { tabler: "dots-vertical", phosphor: "dots-three-vertical", remix: "more-2", hugeicons: "more-vertical", heroicons: "ellipsis-vertical", "material-symbols": "more-vert" },
  filter: { phosphor: "funnel", remix: "filter-3", hugeicons: "filter", heroicons: "funnel", "material-symbols": "filter-list" },
  sliders: { tabler: "adjustments", phosphor: "sliders", remix: "equalizer", hugeicons: "sliders-horizontal", heroicons: "adjustments-horizontal", "material-symbols": "tune" },
  download: { phosphor: "download-simple", remix: "download-2", hugeicons: "download-01", heroicons: "arrow-down-tray", "material-symbols": "download" },
  upload: { phosphor: "upload-simple", remix: "upload-2", hugeicons: "upload-01", heroicons: "arrow-up-tray", "material-symbols": "upload" },
  share: { phosphor: "share-network", remix: "share", hugeicons: "share-01", heroicons: "share", "material-symbols": "share" },
  copy: { phosphor: "copy", remix: "file-copy", hugeicons: "copy-01", heroicons: "document-duplicate", "material-symbols": "content-copy" },
  link: { phosphor: "link", remix: "link", hugeicons: "link-01", heroicons: "link", "material-symbols": "link" },
  "external-link": { phosphor: "arrow-square-out", remix: "external-link", hugeicons: "link-square-01", heroicons: "arrow-top-right-on-square", "material-symbols": "open-in-new" },
  star: { phosphor: "star", remix: "star", hugeicons: "star", heroicons: "star", "material-symbols": "star" },
  heart: { phosphor: "heart", remix: "heart", hugeicons: "favourite", heroicons: "heart", "material-symbols": "favorite" },
  bookmark: { phosphor: "bookmark-simple", remix: "bookmark", hugeicons: "bookmark-01", heroicons: "bookmark", "material-symbols": "bookmark" },
  tag: { phosphor: "tag", remix: "price-tag-3", hugeicons: "tag-01", heroicons: "tag", "material-symbols": "label" },
  folder: { phosphor: "folder", remix: "folder", hugeicons: "folder-01", heroicons: "folder", "material-symbols": "folder" },
  file: { phosphor: "file", remix: "file", hugeicons: "file-01", heroicons: "document", "material-symbols": "draft" },
  "file-text": { phosphor: "file-text", remix: "file-text", hugeicons: "file-02", heroicons: "document-text", "material-symbols": "description" },
  image: { tabler: "photo", phosphor: "image", remix: "image", hugeicons: "image-01", heroicons: "photo", "material-symbols": "image" },
  video: { phosphor: "video-camera", remix: "video", hugeicons: "video-01", heroicons: "video-camera", "material-symbols": "videocam" },
  code: { phosphor: "code", remix: "code-s-slash", hugeicons: "code", heroicons: "code-bracket", "material-symbols": "code" },
  terminal: { phosphor: "terminal", remix: "terminal-box", hugeicons: "command-line", heroicons: "command-line", "material-symbols": "terminal" },
  database: { phosphor: "database", remix: "database-2", hugeicons: "database", heroicons: "circle-stack", "material-symbols": "database" },
  server: { phosphor: "hard-drives", remix: "server", hugeicons: "server-stack-01", heroicons: "server", "material-symbols": "dns" },
  cloud: { phosphor: "cloud", remix: "cloud", hugeicons: "cloud", heroicons: "cloud", "material-symbols": "cloud" },
  globe: { tabler: "world", phosphor: "globe", remix: "global", hugeicons: "globe-02", heroicons: "globe-alt", "material-symbols": "language" },
  "map-pin": { phosphor: "map-pin", remix: "map-pin", hugeicons: "location-01", heroicons: "map-pin", "material-symbols": "location-on" },
  phone: { phosphor: "phone", remix: "phone", hugeicons: "call", heroicons: "phone", "material-symbols": "call" },
  "message-square": { tabler: "message", phosphor: "chat", remix: "chat-1", hugeicons: "message-01", heroicons: "chat-bubble-left", "material-symbols": "chat-bubble" },
  send: { phosphor: "paper-plane-tilt", remix: "send-plane", hugeicons: "sent", heroicons: "paper-airplane", "material-symbols": "send" },
  inbox: { phosphor: "tray", remix: "inbox", hugeicons: "inbox", heroicons: "inbox", "material-symbols": "inbox" },
  archive: { phosphor: "archive", remix: "archive", hugeicons: "archive", heroicons: "archive-box", "material-symbols": "archive" },
  "bar-chart": { tabler: "chart-bar", phosphor: "chart-bar", remix: "bar-chart", hugeicons: "chart-bar-line", heroicons: "chart-bar", "material-symbols": "bar-chart" },
  "bar-chart-3": { tabler: "chart-bar", phosphor: "chart-bar", remix: "bar-chart-2", hugeicons: "analytics-01", heroicons: "chart-bar", "material-symbols": "bar-chart" },
  "pie-chart": { tabler: "chart-pie", phosphor: "chart-pie", remix: "pie-chart", hugeicons: "pie-chart", "material-symbols": "pie-chart" },
  "trending-up": { phosphor: "trend-up", remix: "line-chart", hugeicons: "chart-increase", heroicons: "arrow-trending-up", "material-symbols": "trending-up" },
  "trending-down": { phosphor: "trend-down", remix: "line-chart", hugeicons: "chart-decrease", heroicons: "arrow-trending-down", "material-symbols": "trending-down" },
  activity: { phosphor: "pulse", remix: "pulse", hugeicons: "activity-01", heroicons: "presentation-chart-line", "material-symbols": "monitoring" },
  "dollar-sign": { tabler: "currency-dollar", phosphor: "currency-dollar", remix: "money-dollar-circle", hugeicons: "dollar-01", heroicons: "currency-dollar", "material-symbols": "attach-money" },
  "credit-card": { phosphor: "credit-card", remix: "bank-card", hugeicons: "credit-card", heroicons: "credit-card", "material-symbols": "credit-card" },
  "shopping-cart": { phosphor: "shopping-cart", remix: "shopping-cart", hugeicons: "shopping-cart-01", heroicons: "shopping-cart", "material-symbols": "shopping-cart" },
  "shopping-bag": { phosphor: "shopping-bag", remix: "shopping-bag", hugeicons: "shopping-bag-01", heroicons: "shopping-bag", "material-symbols": "shopping-bag" },
  package: { phosphor: "package", remix: "archive-2", hugeicons: "package", heroicons: "cube", "material-symbols": "inventory-2" },
  truck: { phosphor: "truck", remix: "truck", hugeicons: "truck", heroicons: "truck", "material-symbols": "local-shipping" },
  building: { phosphor: "buildings", remix: "building", hugeicons: "building-01", heroicons: "building-office", "material-symbols": "apartment" },
  briefcase: { phosphor: "briefcase", remix: "briefcase", hugeicons: "briefcase-01", heroicons: "briefcase", "material-symbols": "work" },
  layers: { tabler: "stack-2", phosphor: "stack", remix: "stack", hugeicons: "layers-01", heroicons: "square-3-stack-3d", "material-symbols": "layers" },
  "layout-dashboard": { phosphor: "squares-four", remix: "dashboard", hugeicons: "dashboard-square-01", heroicons: "squares-2x2", "material-symbols": "dashboard" },
  grid: { tabler: "layout-grid", phosphor: "grid-four", remix: "grid", hugeicons: "grid-view", heroicons: "squares-2x2", "material-symbols": "grid-view" },
  list: { phosphor: "list-bullets", remix: "list-unordered", hugeicons: "menu-02", heroicons: "list-bullet", "material-symbols": "format-list-bulleted" },
  table: { phosphor: "table", remix: "table", hugeicons: "table", heroicons: "table-cells", "material-symbols": "table-chart" },
  sparkles: { phosphor: "sparkle", remix: "sparkling", hugeicons: "sparkles", heroicons: "sparkles", "material-symbols": "auto-awesome" },
  zap: { tabler: "bolt", phosphor: "lightning", remix: "flashlight", hugeicons: "flash", heroicons: "bolt", "material-symbols": "bolt" },
  sun: { phosphor: "sun", remix: "sun", hugeicons: "sun-01", heroicons: "sun", "material-symbols": "light-mode" },
  moon: { phosphor: "moon", remix: "moon", hugeicons: "moon-02", heroicons: "moon", "material-symbols": "dark-mode" },
  "log-in": { tabler: "login", phosphor: "sign-in", remix: "login-box", hugeicons: "login-01", heroicons: "arrow-right-end-on-rectangle", "material-symbols": "login" },
  "log-out": { tabler: "logout", phosphor: "sign-out", remix: "logout-box", hugeicons: "logout-01", heroicons: "arrow-right-start-on-rectangle", "material-symbols": "logout" },
  "refresh-cw": { tabler: "refresh", phosphor: "arrows-clockwise", remix: "refresh", hugeicons: "refresh", heroicons: "arrow-path", "material-symbols": "refresh" },
  loader: { phosphor: "spinner", remix: "loader-4", hugeicons: "loading-01", heroicons: "arrow-path", "material-symbols": "progress-activity" },
  "loader-2": { tabler: "loader-2", phosphor: "spinner-gap", remix: "loader-4", hugeicons: "loading-03", heroicons: "arrow-path", "material-symbols": "progress-activity" },
  "alert-circle": { phosphor: "warning-circle", remix: "error-warning", hugeicons: "alert-circle", heroicons: "exclamation-circle", "material-symbols": "error" },
  "alert-triangle": { phosphor: "warning", remix: "alert", hugeicons: "alert-02", heroicons: "exclamation-triangle", "material-symbols": "warning" },
  info: { tabler: "info-circle", phosphor: "info", remix: "information", hugeicons: "information-circle", heroicons: "information-circle", "material-symbols": "info" },
  "help-circle": { phosphor: "question", remix: "question", hugeicons: "help-circle", heroicons: "question-mark-circle", "material-symbols": "help" },
  "check-circle": { phosphor: "check-circle", remix: "checkbox-circle", hugeicons: "checkmark-circle-01", heroicons: "check-circle", "material-symbols": "check-circle" },
  "check-circle-2": { tabler: "circle-check", phosphor: "check-circle", remix: "checkbox-circle", hugeicons: "checkmark-circle-02", heroicons: "check-circle", "material-symbols": "check-circle" },
  "x-circle": { tabler: "circle-x", phosphor: "x-circle", remix: "close-circle", hugeicons: "cancel-circle", heroicons: "x-circle", "material-symbols": "cancel" },
  circle: { phosphor: "circle", remix: "checkbox-blank-circle", hugeicons: "circle", heroicons: "stop", "material-symbols": "circle" },
};

const LIBRARY_IDS = new Set<IconLibraryId>(ICON_LIBRARY_OPTIONS.map((o) => o.id));
const WEIGHT_IDS = new Set<IconWeightId>(ICON_WEIGHT_OPTIONS.map((o) => o.id));

export function normalizeIconLibrary(raw: string | undefined): IconLibraryId {
  const cleaned = (raw ?? "").trim().toLowerCase() as IconLibraryId;
  return LIBRARY_IDS.has(cleaned) ? cleaned : DEFAULT_ICON_LIBRARY;
}

export function normalizeIconWeight(raw: string | undefined): IconWeightId {
  const cleaned = (raw ?? "").trim().toLowerCase() as IconWeightId;
  return WEIGHT_IDS.has(cleaned) ? cleaned : DEFAULT_ICON_WEIGHT;
}

export function getIconLibraryOption(id: IconLibraryId): IconLibraryOption {
  return ICON_LIBRARY_OPTIONS.find((o) => o.id === id) ?? ICON_LIBRARY_OPTIONS[0];
}

export function getIconWeightOption(id: IconWeightId): IconWeightOption {
  return ICON_WEIGHT_OPTIONS.find((o) => o.id === id) ?? ICON_WEIGHT_OPTIONS[2];
}

export function toKebabIconName(raw: string | undefined): string {
  const trimmed = (raw ?? "").trim();
  if (!trimmed) return "circle";
  return trimmed
    .replace(/([a-z0-9])([A-Z])/g, "$1-$2")
    .replace(/([a-zA-Z])([0-9]+)/g, "$1-$2")
    .replace(/[^a-zA-Z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .toLowerCase() || "circle";
}

function applyWeightSuffix(slug: string, library: IconLibraryId, weight: IconWeightId): string {
  switch (library) {
    case "phosphor": {
      if (/(?:-thin|-light|-bold|-fill|-duotone)$/.test(slug)) return slug;
      if (weight === "thin" || weight === "light" || weight === "bold" || weight === "fill" || weight === "duotone") {
        return `${slug}-${weight}`;
      }
      return slug;
    }
    case "remix": {
      if (/(?:-line|-fill)$/.test(slug)) return slug;
      return weight === "fill" || weight === "duotone" ? `${slug}-fill` : `${slug}-line`;
    }
    case "heroicons": {
      if (/(?:-solid|-outline)$/.test(slug)) return slug;
      return weight === "fill" || weight === "duotone" ? `${slug}-solid` : slug;
    }
    case "material-symbols": {
      if (/(?:-outline|-rounded|-sharp)$/.test(slug)) return slug;
      return weight === "fill" || weight === "duotone" ? slug : `${slug}-outline`;
    }
    default:
      return slug;
  }
}

export function resolveIconifyName(
  rawName: string | undefined,
  library: IconLibraryId,
  weight: IconWeightId = DEFAULT_ICON_WEIGHT,
): string {
  const trimmed = (rawName ?? "").trim();
  if (!trimmed) {
    const opt = getIconLibraryOption(library);
    return `${opt.iconifyPrefix}:${applyWeightSuffix("circle", library, weight)}`;
  }
  if (trimmed.includes(":")) {
    return trimmed;
  }
  const kebab = toKebabIconName(trimmed);
  const alias = SEMANTIC_ICON_ALIASES[kebab]?.[library] ?? kebab;
  const opt = getIconLibraryOption(library);
  const suffixed = applyWeightSuffix(alias, library, weight);
  return `${opt.iconifyPrefix}:${suffixed}`;
}

export function resolveIconStrokeWidth(library: IconLibraryId, weight: IconWeightId): number | undefined {
  const lib = getIconLibraryOption(library);
  if (!lib.supportsStroke) return undefined;
  if (weight === "fill" || weight === "duotone") return undefined;
  return getIconWeightOption(weight).strokeWidth;
}
