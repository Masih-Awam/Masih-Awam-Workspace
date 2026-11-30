import type { ProjectKind } from "./project";

export interface Stack {
  id: string;
  label: string;
  kind: ProjectKind;
  available: boolean;
}

const STACKS: readonly Stack[] = [
  { id: "react", label: "React", kind: "frontend", available: true },
  { id: "preact", label: "Preact", kind: "frontend", available: false },
  { id: "vue", label: "Vue", kind: "frontend", available: false },
  { id: "svelte", label: "Svelte", kind: "frontend", available: false },
  { id: "solid", label: "SolidJS", kind: "frontend", available: false },
  { id: "angular", label: "Angular", kind: "frontend", available: false },
  { id: "qwik", label: "Qwik", kind: "frontend", available: false },
  { id: "lit", label: "Lit", kind: "frontend", available: false },
  { id: "nodejs", label: "Node.js", kind: "backend", available: true },
  { id: "go", label: "Go", kind: "backend", available: false },
  { id: "rust", label: "Rust", kind: "backend", available: false },
  { id: "bun", label: "Bun", kind: "backend", available: false },
  { id: "python", label: "Python", kind: "backend", available: false },
  { id: "php", label: "PHP", kind: "backend", available: false },
  { id: "java", label: "Java", kind: "backend", available: false },
  { id: "dotnet", label: ".NET", kind: "backend", available: false },
  { id: "nextjs", label: "Next.js", kind: "fullstack", available: false },
  { id: "nuxt", label: "Nuxt", kind: "fullstack", available: false },
  { id: "sveltekit", label: "SvelteKit", kind: "fullstack", available: false },
  { id: "remix", label: "Remix", kind: "fullstack", available: false },
  { id: "reactrouter", label: "React Router", kind: "fullstack", available: false },
  { id: "tanstackstart", label: "TanStack Start", kind: "fullstack", available: false },
  { id: "astro", label: "Astro", kind: "fullstack", available: false },
  { id: "solidstart", label: "SolidStart", kind: "fullstack", available: false },
  { id: "qwikcity", label: "Qwik City", kind: "fullstack", available: false },
  { id: "fresh", label: "Fresh", kind: "fullstack", available: false },
];

export function isStackAvailable(stackId: string): boolean {
  return STACKS.some((stack) => stack.id === stackId && stack.available);
}

export function stacksFor(kind: ProjectKind): Stack[] {
  return STACKS.filter((stack) => stack.kind === kind);
}

export function stackLabel(stackId: string): string {
  return STACKS.find((stack) => stack.id === stackId)?.label ?? stackId;
}

export interface Framework {
  id: string;
  label: string;
  /** One line on how it is structured, since it decides the generated code. */
  hint: string;
}

/** Backend frameworks per language. Frontend and full-stack stacks are frameworks already. */
const FRAMEWORKS: Record<string, readonly Framework[]> = {
  go: [
    { id: "fiber", label: "Fiber", hint: "Express-style API on fasthttp. Very fast, but not net/http compatible." },
    { id: "gin", label: "Gin", hint: "Popular and middleware-based, compatible with net/http." },
    { id: "echo", label: "Echo", hint: "Minimal, handlers return errors, compatible with net/http." },
    { id: "chi", label: "chi", hint: "A small router on plain net/http, closest to the standard library." },
  ],
  nodejs: [
    { id: "express", label: "Express", hint: "The classic. A middleware chain with very little structure." },
    { id: "fastify", label: "Fastify", hint: "Schema-first and plugin-based, faster than Express." },
    { id: "nestjs", label: "NestJS", hint: "Opinionated: modules, decorators, and dependency injection." },
    { id: "hapi", label: "Hapi", hint: "Configuration-centric with built-in validation, security, and plugins." },
  ],
  bun: [
    { id: "elysia", label: "Elysia", hint: "Built for Bun, with end-to-end type safety and a very small footprint." },
    { id: "hono", label: "Hono", hint: "Tiny, built on web-standard APIs, runs on many runtimes." },
    { id: "express", label: "Express", hint: "The classic. A middleware chain with very little structure." },
  ],
  python: [
    { id: "fastapi", label: "FastAPI", hint: "Type hints drive validation and the OpenAPI docs. Async." },
    { id: "django", label: "Django", hint: "Batteries included: ORM, admin, and authentication." },
    { id: "flask", label: "Flask", hint: "A micro framework where you pick the pieces." },
  ],
  php: [
    { id: "laravel", label: "Laravel", hint: "Batteries included: Eloquent ORM, queues, and authentication. The most popular." },
    { id: "symfony", label: "Symfony", hint: "Reusable components and a flexible full-stack framework that powers many others." },
    { id: "codeigniter", label: "CodeIgniter", hint: "Small and fast, with a light footprint and little configuration." },
  ],
  rust: [
    { id: "axum", label: "Axum", hint: "Built on Tokio and Tower, with composable extractors." },
    { id: "actix", label: "Actix Web", hint: "Mature and very fast, with its own extractors and runtime." },
  ],
  java: [
    { id: "spring", label: "Spring Boot", hint: "The standard: annotations, dependency injection, a huge ecosystem." },
    { id: "quarkus", label: "Quarkus", hint: "Fast startup and low memory, built for containers." },
  ],
  dotnet: [
    { id: "minimal", label: "ASP.NET Core Minimal APIs", hint: "Lightweight endpoints in a few lines." },
    { id: "mvc", label: "ASP.NET Core MVC", hint: "Controllers and attributes, the classic structure." },
  ],
};

export function frameworksFor(stackId: string): readonly Framework[] {
  return FRAMEWORKS[stackId] ?? [];
}

export function defaultFrameworkId(stackId: string): string | undefined {
  return frameworksFor(stackId)[0]?.id;
}

export function frameworkLabel(stackId: string, frameworkId: string | undefined): string | undefined {
  return frameworksFor(stackId).find((framework) => framework.id === frameworkId)?.label;
}

/** The stack as shown in badges, for example "Go / Fiber". */
export function stackDisplay(stackId: string, frameworkId?: string): string {
  const framework = frameworkLabel(stackId, frameworkId);
  return framework ? `${stackLabel(stackId)} / ${framework}` : stackLabel(stackId);
}
