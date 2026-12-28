import type { ReactNode, SVGProps } from "react";
import { cn } from "@/lib/utils";

export type IconName =
  | "download"
  | "github"
  | "windows"
  | "linux"
  | "apple"
  | "agents"
  | "code"
  | "visual"
  | "git"
  | "data"
  | "media";

const ICONS: Record<IconName, ReactNode> = {
  download: <path d="M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5" />,
  github: (
    <path
      fill="currentColor"
      stroke="none"
      d="M12 .8a11.2 11.2 0 0 0-3.54 21.82c.56.1.77-.24.77-.54v-2.13c-3.12.68-3.78-1.33-3.78-1.33-.51-1.3-1.25-1.65-1.25-1.65-1.02-.7.08-.68.08-.68 1.12.08 1.71 1.15 1.71 1.15 1 .17 1.29.61 2.04.91.1-.72.4-1.21.72-1.49-2.49-.28-5.1-1.24-5.1-5.53 0-1.22.44-2.22 1.15-3-.12-.28-.5-1.42.11-2.96 0 0 .94-.3 3.08 1.15a10.7 10.7 0 0 1 5.6 0c2.14-1.45 3.08-1.15 3.08-1.15.61 1.54.23 2.68.11 2.96.72.78 1.15 1.78 1.15 3 0 4.3-2.62 5.24-5.12 5.51.4.35.76 1.03.76 2.08v3.16c0 .3.2.65.77.54A11.2 11.2 0 0 0 12 .8Z"
    />
  ),
  windows: (
    <path
      fill="currentColor"
      stroke="none"
      d="m2 4 9-1.4v9H2zm10-1.6L22 1v10.6H12zM2 12.5h9v9L2 20zm10 0h10V23l-10-1.3z"
    />
  ),
  linux: (
    <>
      <path d="M8 9c-1 1-2 3-2 5l-2 3 3 1 1 3h8l1-3 3-1-2-3c0-2-1-4-2-5V6c0-3-2-4-4-4S8 3 8 6zM9 8l3 2 3-2M9 14l-1 4m7-4 1 4" />
      <path d="M10 6h.01M14 6h.01" />
    </>
  ),
  apple: (
    <path
      fill="currentColor"
      stroke="none"
      d="M15.7 1.3c-.2 1.5-1 2.8-2 3.6-.9.7-2 .9-2.7.8.1-1.4.8-2.7 1.7-3.5 1-.8 2.2-1.2 3-1.2zM20.2 17.5c-.7 1.6-1.7 3.4-3.2 3.5-1.2.1-1.6-.7-3.3-.7s-2.1.7-3.5.7c-1.5-.1-2.6-1.9-3.4-3.4C4 13.4 4.7 8.3 7.6 6.5c1.4-.8 3-.7 4.3-.2 1 .4 1.5.4 2.5 0 1.4-.5 3.8-.9 5.7 1.5-3.8 2.2-3.3 7.2.1 8.8z"
    />
  ),
  agents: <path d="M12 2 14.4 9.6 22 12l-7.6 2.4L12 22l-2.4-7.6L2 12l7.6-2.4L12 2z" />,
  code: <path d="m8 6-6 6 6 6m8-12 6 6-6 6" />,
  visual: (
    <>
      <rect x="3" y="3" width="7" height="7" rx="1" />
      <rect x="14" y="3" width="7" height="7" rx="1" />
      <rect x="3" y="14" width="7" height="7" rx="1" />
      <rect x="14" y="14" width="7" height="7" rx="1" />
    </>
  ),
  git: (
    <>
      <circle cx="6" cy="5" r="2.5" />
      <circle cx="6" cy="19" r="2.5" />
      <circle cx="18" cy="5" r="2.5" />
      <path d="M6 7.5v9m12-9c0 7-12 2-12 9" />
    </>
  ),
  data: (
    <>
      <ellipse cx="12" cy="5" rx="8" ry="3" />
      <path d="M4 5v14c0 4 16 4 16 0V5M4 12c0 4 16 4 16 0" />
    </>
  ),
  media: (
    <>
      <rect x="3" y="4" width="18" height="16" rx="2" />
      <path d="m10 8 6 4-6 4z" />
    </>
  ),
};

export function Icon({
  name,
  className,
  ...props
}: { name: IconName } & SVGProps<SVGSVGElement>) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.65"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
      className={cn("app-icon", className)}
      {...props}
    >
      {ICONS[name]}
    </svg>
  );
}
