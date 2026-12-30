import {
  siActix,
  siCodeigniter,
  siDjango,
  siDotnet,
  siGin,
  siFresh,
  siGo,
  siHono,
  siLaravel,
  siLit,
  siMariadb,
  siMysql,
  siNodedotjs,
  siPostgresql,
  siPreact,
  siSqlite,
  siTanstack,
  type SimpleIcon,
} from "simple-icons";
import { cn } from "@/lib/utils";

/**
 * Full-color logo files, one per id, from the projects' own SVGs or the MIT-licensed
 * Devicon set (React, Vue, Svelte, SolidJS, Angular, Qwik, Rust, Bun, Python, Java, Next.js,
 * Nuxt, Remix, React Router, Astro, Fiber, Express, Fastify, NestJS, FastAPI, Flask, Spring,
 * Quarkus, PHP, Symfony).
 * chi and Elysia are the official files; Echo is the official mark without its wordmark.
 * They render in an <img>, so a logo file can never run script.
 */
const FILES = import.meta.glob<string>("/src/assets/logos/*.svg", {
  eager: true,
  query: "?url",
  import: "default",
});

const fileUrl = (id: string) => FILES[`/src/assets/logos/${id}.svg`];

// Frameworks that share another project's mark.
const ALIASES: Record<string, string> = {
  sveltekit: "svelte",
  solidstart: "solid",
  qwikcity: "qwik",
  minimal: "dotnet",
  mvc: "dotnet",
};

/**
 * Logos whose own colors disappear on one theme sit on a neutral tile so they are
 * shown unchanged instead of being recolored.
 */
const TILE: Record<string, "light"> = {
  express: "light",
  hapi: "light",
  reactrouter: "light",
  astro: "light",
  symfony: "light",
  rust: "light",
  flask: "light",
  remix: "light",
  fiber: "light",
  elysia: "light",
  quarkus: "light",
  vue: "light",
  nextjs: "light",
  fastify: "light",
};

// Single-color official marks from Simple Icons. Go, .NET, and Node.js are here on purpose:
// Devicon's versions of them show the Gopher mascot, ".NET Core", and a plain hexagon.
const SILHOUETTES: Record<string, { icon: SimpleIcon; color: string; tile?: "light" | "dark" }> = {
  go: { icon: siGo, color: "#" + siGo.hex },
  dotnet: { icon: siDotnet, color: "#" + siDotnet.hex },
  nodejs: { icon: siNodedotjs, color: "#" + siNodedotjs.hex },
  gin: { icon: siGin, color: "#" + siGin.hex },
  hono: { icon: siHono, color: "#" + siHono.hex },
  django: { icon: siDjango, color: "#" + siDjango.hex, tile: "light" },
  actix: { icon: siActix, color: "#" + siActix.hex, tile: "light" },
  // Devicon still ships Laravel's old red, so the current official mark comes from here.
  laravel: { icon: siLaravel, color: "#" + siLaravel.hex },
  codeigniter: { icon: siCodeigniter, color: "#" + siCodeigniter.hex },
  preact: { icon: siPreact, color: "#" + siPreact.hex },
  lit: { icon: siLit, color: "#" + siLit.hex },
  // Database engines. SQL Server and Oracle have no mark in Simple Icons, so they show initials like Axum does.
  sqlite: { icon: siSqlite, color: "#" + siSqlite.hex, tile: "light" },
  postgres: { icon: siPostgresql, color: "#" + siPostgresql.hex },
  mysql: { icon: siMysql, color: "#" + siMysql.hex },
  mariadb: { icon: siMariadb, color: "#" + siMariadb.hex, tile: "light" },
  // Pale and yellow marks need a dark tile to stay visible on a light page.
  tanstackstart: { icon: siTanstack, color: "#" + siTanstack.hex, tile: "dark" },
  fresh: { icon: siFresh, color: "#" + siFresh.hex, tile: "dark" },
};

interface Props {
  /** A stack id, a framework id or a database engine id. */
  logoId: string;
  /** Names the logo, and gives the initials when there is no logo. */
  label: string;
  className?: string;
}

export function BrandLogo({ logoId, label, className }: Props) {
  const id = ALIASES[logoId] ?? logoId;
  const url = fileUrl(id);

  if (url) {
    if (!TILE[id]) return <img src={url} alt={label} className={className} />;
    return (
      <span className={cn("inline-flex items-center justify-center rounded-md bg-white p-1", className)}>
        <img src={url} alt={label} className="size-full" />
      </span>
    );
  }

  const silhouette = SILHOUETTES[id];
  if (silhouette) {
    const mark = (markClass?: string) => (
      <svg
        viewBox="0 0 24 24"
        role="img"
        aria-label={silhouette.icon.title}
        className={markClass}
        fill={silhouette.color}
      >
        <path d={silhouette.icon.path} />
      </svg>
    );
    if (!silhouette.tile) return mark(className);
    return (
      <span
        className={cn(
          "inline-flex items-center justify-center rounded-md p-1",
          silhouette.tile === "dark" ? "bg-neutral-900" : "bg-white",
          className,
        )}
      >
        {mark("size-full")}
      </span>
    );
  }

  // No official logo found (Axum): initials, not an invented mark.
  return (
    <span
      aria-hidden="true"
      className={cn(
        "flex items-center justify-center rounded-md border text-[0.6em] font-semibold text-muted-foreground",
        className,
      )}
    >
      {label.slice(0, 2)}
    </span>
  );
}
