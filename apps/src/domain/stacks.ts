import type { ProjectKind } from "./project";

export interface Stack {
  id: string;
  label: string;
  kind: ProjectKind;
  available: boolean;
}

const STACKS: readonly Stack[] = [
  { id: "react", label: "React", kind: "frontend", available: true },
  { id: "vue", label: "Vue", kind: "frontend", available: false },
  { id: "svelte", label: "Svelte", kind: "frontend", available: false },
  { id: "nodejs", label: "Node.js", kind: "backend", available: true },
  { id: "go", label: "Go", kind: "backend", available: false },
  { id: "python", label: "Python", kind: "backend", available: false },
  { id: "java", label: "Java", kind: "backend", available: false },
  { id: "dotnet", label: ".NET", kind: "backend", available: false },
  { id: "nextjs", label: "Next.js", kind: "fullstack", available: false },
  { id: "nuxt", label: "Nuxt", kind: "fullstack", available: false },
  { id: "sveltekit", label: "SvelteKit", kind: "fullstack", available: false },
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
  nodejs: [
    { id: "express", label: "Express", hint: "The classic. A middleware chain with very little structure." },
    { id: "nestjs", label: "NestJS", hint: "Opinionated: modules, decorators, and dependency injection." },
  ],
  go: [
    { id: "gin", label: "Gin", hint: "Popular and middleware-based, compatible with net/http." },
    { id: "fiber", label: "Fiber", hint: "Express-style API on fasthttp. Very fast, but not net/http compatible." },
  ],
  python: [
    { id: "fastapi", label: "FastAPI", hint: "Type hints drive validation and the OpenAPI docs. Async." },
  ],
  java: [
    { id: "spring", label: "Spring Boot", hint: "The standard: annotations, dependency injection, a huge ecosystem." },
  ],
  dotnet: [
    { id: "core", label: "ASP.NET Core", hint: "Cross-platform, high-performance web APIs and controllers on .NET." },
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
