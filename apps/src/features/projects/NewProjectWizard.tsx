import { useCallback, useEffect, useRef, useState } from "react";
import { AlertTriangle, Bot, CheckCircle2, Code2, Database, Globe, Layers, Loader2, Palette, RotateCw, Server, ShieldCheck, Terminal, Upload, Wrench, X } from "lucide-react";
import { fetchToolchainsApi, installToolchainApi, type FetchToolchainsResult, type ToolchainItem } from "@/adapters/codegen-api";
import { InlineStatusSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { Label } from "@/components/ui/label";
import { defaultConnection, validateConnection, type DbConnection } from "@/domain/database";
import { validateLogoFile } from "@/domain/logo";
import type { NewProjectInput } from "@/domain/factories";
import { isProjectKindAvailable, PROJECT_COLORS, PROJECT_KINDS, type AuthoringMode, type ProjectKind } from "@/domain/project";
import { defaultFrameworkId, frameworksFor, isStackAvailable, stacksFor } from "@/domain/stacks";
import { cn } from "@/lib/utils";
import { DatabaseForm } from "./DatabaseForm";
import { ProjectIcon } from "./ProjectIcon";
import { BrandLogo } from "./BrandLogo";
import { OptionCard } from "./OptionCard";

const KIND_ICONS = { general: Code2, frontend: Globe, backend: Server, fullstack: Layers, database: Database, design: Palette } as const;

export type CreateProjectOutcome =
  | { kind: "created" }
  | { kind: "error"; message: string }
  | { kind: "partial"; projectId: string; message: string };

interface Props {
  /** The password is for the sandbox only: it is saved there, encrypted, and is not part of the project. */
  onCreate: (input: NewProjectInput, databasePassword: string) => Promise<CreateProjectOutcome>;
  onRetryConnection?: (
    projectId: string,
    database: DbConnection,
    databasePassword: string,
  ) => Promise<{ ok: true } | { ok: false; message: string }>;
  onOpenProject?: (projectId: string) => void;
  onClose: () => void;
}

export function NewProjectWizard({ onCreate, onRetryConnection, onOpenProject, onClose }: Props) {
  const [authoringMode, setAuthoringMode] = useState<AuthoringMode>("lowcode");
  const [step, setStep] = useState(0);
  const [database, setDatabase] = useState<DbConnection>(defaultConnection());
  const [highCodeUseDb, setHighCodeUseDb] = useState(true);
  const [dbPassword, setDbPassword] = useState("");
  const [redisEnabled, setRedisEnabled] = useState(false);
  const [kind, setKind] = useState<ProjectKind | null>(null);
  const [stackId, setStackId] = useState<string | null>(null);
  const [frameworkId, setFrameworkId] = useState<string | undefined>();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [colorId, setColorId] = useState(PROJECT_COLORS[0].id);
  const [logo, setLogo] = useState<string | undefined>();
  const [logoError, setLogoError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);
  const [partialCreated, setPartialCreated] = useState<{ projectId: string; message: string } | null>(null);
  const [retryingConnection, setRetryingConnection] = useState(false);
  const [toolchains, setToolchains] = useState<ToolchainItem[]>([]);
  const [toolchainStatus, setToolchainStatus] = useState<"loading" | "ready" | "unavailable">("loading");
  const [toolchainCatalogError, setToolchainCatalogError] = useState<string | null>(null);
  const [installingStack, setInstallingStack] = useState<string | null>(null);
  const [toolchainError, setToolchainError] = useState<string | null>(null);
  const fileInput = useRef<HTMLInputElement>(null);

  const applyToolchainsResult = (res: FetchToolchainsResult) => {
    if (!res.ok) {
      setToolchains([]);
      setToolchainStatus("unavailable");
      setToolchainCatalogError(res.message);
      return;
    }
    setToolchains(res.items);
    setToolchainStatus("ready");
  };

  const toolchainGenRef = useRef(0);
  const toolchainAbortRef = useRef<AbortController | null>(null);

  const loadToolchains = async () => {
    const gen = ++toolchainGenRef.current;
    toolchainAbortRef.current?.abort();
    const ac = new AbortController();
    toolchainAbortRef.current = ac;
    setToolchainStatus("loading");
    setToolchainCatalogError(null);
    const res = await fetchToolchainsApi(ac.signal);
    if (ac.signal.aborted || gen !== toolchainGenRef.current) return;
    applyToolchainsResult(res);
  };

  const hasDatabase = authoringMode === "highcode" ? highCodeUseDb : kind !== null && kind !== "frontend" && kind !== "design";
  const steps =
    authoringMode === "highcode"
      ? (["Type", "Database", "Details"] as const)
      : kind === "design"
        ? (["Type", "Details"] as const)
        : kind === "database"
          ? (["Type", "Database", "Details"] as const)
          : hasDatabase
            ? (["Type", "Stack", "Database", "Details"] as const)
            : (["Type", "Stack", "Details"] as const);
  const current = steps[step];
  const needsNodeToolchain = authoringMode === "lowcode" && (stackId === "nodejs" || kind === "frontend" || kind === "fullstack");

  const cancelToolchains = useCallback(() => {
    toolchainGenRef.current++;
    toolchainAbortRef.current?.abort();
    toolchainAbortRef.current = null;
  }, []);

  useEffect(() => {
    if (!open || current !== "Stack" || !needsNodeToolchain || toolchainStatus === "ready") return;
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void loadToolchains();
    });
    return () => {
      cancelled = true;
      cancelToolchains();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, current, needsNodeToolchain, cancelToolchains]);

  const retryToolchains = async () => {
    await loadToolchains();
  };

  const nodeToolchain = toolchains.find((t) => t.stack === "nodejs");
  const installToolchain = async (stack: string, profiles?: string[]) => {
    setInstallingStack(stack);
    setToolchainError(null);
    const res = await installToolchainApi(stack, profiles);
    setInstallingStack(null);
    if (!res.ok) {
      setToolchainError(res.message);
      return;
    }
    setToolchains((prev) =>
      prev.some((t) => t.stack === stack)
        ? prev.map((t) => (t.stack === stack ? res.item : t))
        : [...prev, res.item],
    );
  };

  const pickLogo = (file: File | undefined) => {
    if (!file) return;
    const error = validateLogoFile(file.type, file.size);
    setLogoError(error);
    if (error) return;
    const reader = new FileReader();
    reader.onload = () => setLogo(typeof reader.result === "string" ? reader.result : undefined);
    reader.readAsDataURL(file);
  };

  // The engine stands in for the stack of a Database project.
  const chosenStackId =
    authoringMode === "highcode"
      ? "blank"
      : kind === "database"
        ? database.engine
        : kind === "design"
          ? "tailwind"
          : stackId;
  const requiredNodeProfiles: string[] =
    kind === "backend"
      ? ["backend"]
      : kind === "frontend"
        ? ["frontend"]
        : kind === "fullstack"
          ? ["frontend", "fullstack"]
          : [];
  const installedNodeProfiles = nodeToolchain?.profiles ?? [];
  const missingNodeProfiles = requiredNodeProfiles.filter((p) => !installedNodeProfiles.includes(p));
  const needsProfileInstall = missingNodeProfiles.length > 0;
  const needsNodeVersionUpdate = Boolean(
    nodeToolchain?.installed && nodeToolchain.bundled && nodeToolchain.installed !== nodeToolchain.bundled,
  );

  const canContinue =
    current === "Type"
      ? authoringMode === "highcode"
        ? true
        : kind !== null && isProjectKindAvailable(kind)
      : current === "Stack"
        ? stackId !== null &&
          isStackAvailable(stackId) &&
          (!needsNodeToolchain ||
            (toolchainStatus === "ready" &&
              Boolean(nodeToolchain?.installed) &&
              !needsProfileInstall &&
              installingStack === null))
        : current === "Database"
          ? (authoringMode === "highcode" && !highCodeUseDb) || Object.keys(validateConnection(database)).length === 0
          : name.trim() !== "";

  const chooseMode = (nextMode: AuthoringMode) => {
    setAuthoringMode(nextMode);
    setStep(0);
    if (nextMode === "highcode") {
      setKind("general");
    } else {
      setKind(null);
      setStackId(null);
      setFrameworkId(undefined);
    }
  };

  const chooseKind = (next: ProjectKind) => {
    if (!isProjectKindAvailable(next)) return;
    if (next !== kind) {
      setStackId(null);
      setFrameworkId(undefined);
    }
    setKind(next);
  };

  const next = async () => {
    const resolvedKind = authoringMode === "highcode" ? (kind ?? "general") : kind;
    if (step < steps.length - 1) {
      setStep(step + 1);
    } else if (resolvedKind && chosenStackId && !creating) {
      setCreating(true);
      setCreateError(null);
      try {
        const outcome = await onCreate(
          {
            name,
            description,
            kind: resolvedKind,
            stackId: chosenStackId,
            frameworkId: authoringMode === "highcode" ? undefined : frameworkId,
            authoringMode,
            colorId,
            logo,
            database: hasDatabase ? database : undefined,
            redis: authoringMode === "lowcode" && (resolvedKind === "backend" || resolvedKind === "fullstack") && redisEnabled
              ? { enabled: true, host: "redis", port: 6379 }
              : undefined,
          },
          hasDatabase ? dbPassword : "",
        );
        if (outcome.kind === "error") {
          setCreateError(outcome.message);
        } else if (outcome.kind === "partial") {
          setPartialCreated({ projectId: outcome.projectId, message: outcome.message });
        }
      } catch (error) {
        setCreateError(error instanceof Error ? error.message : "Failed to create project.");
      } finally {
        setCreating(false);
      }
    }
  };

  const retryConnection = async () => {
    if (!partialCreated || !onRetryConnection || retryingConnection) return;
    setRetryingConnection(true);
    try {
      const res = await onRetryConnection(partialCreated.projectId, database, dbPassword);
      if (!res.ok) {
        setPartialCreated({ projectId: partialCreated.projectId, message: res.message });
      }
    } catch (error) {
      setPartialCreated({
        projectId: partialCreated.projectId,
        message: error instanceof Error ? error.message : "Failed to save database connection.",
      });
    } finally {
      setRetryingConnection(false);
    }
  };

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <ScrollableDialogContent className="sm:max-w-xl">
        <DialogHeader className="px-6 pt-6">
          <DialogTitle>Create New Project</DialogTitle>
          <DialogDescription>
            Step {step + 1} of {steps.length}: {current}
          </DialogDescription>
        </DialogHeader>

        <DialogBody>

        {partialCreated ? (
          <div role="alert" className="grid gap-4 rounded-xl border border-amber-500/40 bg-amber-500/5 p-4 text-sm">
            <div className="flex items-start gap-3">
              <AlertTriangle className="mt-0.5 size-5 shrink-0 text-amber-500" aria-hidden="true" />
              <div className="grid gap-1">
                <p className="font-medium text-foreground">
                  Project created, but database connection could not be saved
                </p>
                <p className="text-xs text-muted-foreground">{partialCreated.message}</p>
              </div>
            </div>
            <div className="flex flex-wrap items-center justify-end gap-2">
              {onRetryConnection && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={retryingConnection}
                  onClick={() => void retryConnection()}
                >
                  {retryingConnection ? (
                    <Loader2 className="size-3.5 animate-spin" aria-hidden="true" />
                  ) : (
                    <RotateCw className="size-3.5" aria-hidden="true" />
                  )}
                  Retry connection setup
                </Button>
              )}
              <Button
                type="button"
                size="sm"
                disabled={retryingConnection}
                onClick={() => (onOpenProject ? onOpenProject(partialCreated.projectId) : onClose())}
              >
                Open Studio anyway
              </Button>
            </div>
          </div>
        ) : (
          <>

        {current === "Type" && (
          <div className="grid gap-4">
            <div className="grid gap-2">
              <Label>Authoring Mode</Label>
              <div role="radiogroup" aria-label="Authoring mode" className="grid gap-2 sm:grid-cols-2">
                <OptionCard
                  selected={authoringMode === "lowcode"}
                  onClick={() => chooseMode("lowcode")}
                  className="p-3"
                >
                  <div className="flex items-center gap-2 font-medium">
                    <Layers className="size-4 text-primary" />
                    <span>Low-Code Studio</span>
                  </div>
                  <p className="mt-1 text-xs text-muted-foreground">
                    Model-first visual screens, flows, entities, and deterministic codegen.
                  </p>
                </OptionCard>
                <OptionCard
                  selected={authoringMode === "highcode"}
                  onClick={() => chooseMode("highcode")}
                  className="p-3"
                >
                  <div className="flex items-center gap-2 font-medium">
                    <Code2 className="size-4 text-primary" />
                    <span>High-Code Workspace</span>
                  </div>
                  <p className="mt-1 text-xs text-muted-foreground">
                    Source-first canonical files, revisions, and scoped MCP editing in the Project IDE.
                  </p>
                </OptionCard>
              </div>
            </div>

            {authoringMode === "highcode" ? (
              <div className="grid gap-2.5 rounded-lg border border-border bg-muted/20 p-3 text-xs">
                <span className="font-medium text-foreground">Blank Workspace</span>
                <div className="grid grid-cols-2 gap-2 text-muted-foreground sm:grid-cols-3">
                  <span className="flex items-center gap-1.5"><Code2 className="size-3.5 text-primary" /> Source &amp; Revisions</span>
                  <span className="flex items-center gap-1.5"><Bot className="size-3.5 text-primary" /> Scoped MCP</span>
                  <span className="flex items-center gap-1.5"><Terminal className="size-3.5 text-primary" /> Sandboxed Run</span>
                  <span className="flex items-center gap-1.5"><Globe className="size-3.5 text-primary" /> Preview &amp; OpenAPI</span>
                  <span className="flex items-center gap-1.5"><Database className="size-3.5 text-primary" /> SQL &amp; Media</span>
                  <span className="flex items-center gap-1.5"><ShieldCheck className="size-3.5 text-primary" /> Trusted Verify</span>
                </div>
              </div>
            ) : (
              <div role="radiogroup" aria-label="Project type" className="grid gap-3 sm:grid-cols-2">
                {PROJECT_KINDS.map((entry) => {
                  const Icon = KIND_ICONS[entry.id];
                  return (
                    <OptionCard
                      key={entry.id}
                      selected={kind === entry.id}
                      disabled={!entry.available}
                      onClick={() => chooseKind(entry.id)}
                    >
                      <div className="mb-3 flex items-center justify-between gap-2">
                        <Icon className="size-6 text-primary" />
                        {!entry.available && (
                          <span className="rounded border px-1 text-[10px] uppercase text-muted-foreground">Coming soon</span>
                        )}
                      </div>
                      <div className="font-medium">{entry.label}</div>
                      <p className="mt-1 text-xs text-muted-foreground">{entry.description}</p>
                    </OptionCard>
                  );
                })}
              </div>
            )}
          </div>
        )}

        {current === "Stack" && kind && (
          <div role="radiogroup" aria-label="Stack" className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            {stacksFor(kind).map((stack) => (
              <OptionCard
                key={stack.id}
                selected={stackId === stack.id}
                disabled={!stack.available}
                onClick={() => {
                  if (!stack.available) return;
                  setStackId(stack.id);
                  setFrameworkId(defaultFrameworkId(stack.id));
                }}
                className="flex h-28 flex-col items-center justify-center gap-2"
              >
                <BrandLogo logoId={stack.id} label={stack.label} className="size-9" />
                <span className="font-medium">{stack.label}</span>
                {!stack.available && (
                  <span className="rounded border px-1 text-[10px] uppercase text-muted-foreground">Coming soon</span>
                )}
              </OptionCard>
            ))}
          </div>
        )}

        {current === "Stack" && stackId && frameworksFor(stackId).length > 0 && (
          <div className="grid gap-2">
            <Label>Framework</Label>
            <div role="radiogroup" aria-label="Framework" className="grid gap-2 sm:grid-cols-2">
              {frameworksFor(stackId).map((framework) => (
                <OptionCard
                  key={framework.id}
                  selected={frameworkId === framework.id}
                  onClick={() => setFrameworkId(framework.id)}
                  className="p-3"
                >
                  <div className="flex items-start gap-3">
                    <BrandLogo
                      logoId={framework.id}
                      label={framework.label}
                      className="size-7 shrink-0 text-sm"
                    />
                    <div className="min-w-0">
                      <div className="text-sm font-medium">{framework.label}</div>
                      <p className="mt-0.5 text-xs text-muted-foreground">{framework.hint}</p>
                    </div>
                  </div>
                </OptionCard>
              ))}
            </div>
          </div>
        )}

        {current === "Stack" && needsNodeToolchain && (
          toolchainStatus === "loading" ? (
            <div className="rounded-lg border border-border bg-muted/30 p-3">
              <InlineStatusSkeleton label="Checking Node.js toolchain..." />
            </div>
          ) : toolchainStatus === "unavailable" ? (
            <div role="alert" className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-xs">
              <span className="text-destructive">
                {toolchainCatalogError ?? "Toolchain catalog is unavailable."}
              </span>
              <Button type="button" size="xs" variant="outline" onClick={() => void retryToolchains()}>
                <RotateCw className="size-3.5" aria-hidden="true" />
                Retry
              </Button>
            </div>
          ) : toolchains.length === 0 ? (
            <div className="rounded-lg border border-border bg-muted/30 p-3 text-xs text-muted-foreground">
              No toolchains are available in the catalog.
            </div>
          ) : (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border bg-muted/30 p-3 text-xs">
              <div className="flex items-center gap-2">
                {nodeToolchain?.installed && !needsProfileInstall ? (
                  <CheckCircle2 className="size-4 shrink-0 text-emerald-500" />
                ) : (
                  <Wrench className="size-4 shrink-0 text-muted-foreground" />
                )}
                <div className="grid gap-0.5">
                  <span className="font-medium">
                    {nodeToolchain?.installed
                      ? needsNodeVersionUpdate
                        ? `Node.js ${nodeToolchain.installed} (update ${nodeToolchain.bundled})`
                        : needsProfileInstall
                          ? `Node.js ${nodeToolchain.installed} (missing ${missingNodeProfiles.join(", ")} packages)`
                          : `Node.js ${nodeToolchain.installed} ready`
                      : `Node.js ${nodeToolchain?.bundled ?? "26"} toolchain`}
                  </span>
                  <span className="text-muted-foreground">
                    {nodeToolchain?.installed && !needsProfileInstall
                      ? "Biome · TypeScript · Vitest"
                      : "Required · Biome · TypeScript · Vitest"}
                  </span>
                  {nodeToolchain?.supported === false && (
                    <span className="text-amber-600 dark:text-amber-400">
                      {nodeToolchain.compatibilityNote ?? "This toolchain is not supported in the current environment."}
                    </span>
                  )}
                  {toolchainError && <span className="text-destructive">{toolchainError}</span>}
                </div>
              </div>
              {(!nodeToolchain?.installed || needsNodeVersionUpdate || needsProfileInstall) && (
                <Button
                  type="button"
                  size="xs"
                  variant="outline"
                  disabled={installingStack !== null || nodeToolchain?.supported === false}
                  onClick={() => void installToolchain("nodejs", requiredNodeProfiles)}
                >
                  {installingStack === "nodejs" && <Loader2 className="size-3.5 animate-spin" />}
                  {installingStack === "nodejs"
                    ? nodeToolchain?.installed
                      ? "Updating..."
                      : "Installing..."
                    : nodeToolchain?.installed
                      ? "Update Node.js"
                      : "Install Node.js"}
                </Button>
              )}
            </div>
          )
        )}

        {current === "Details" && (
          <div className="grid gap-4">
            <div className="grid gap-2">
              <Label htmlFor="project-name">Name</Label>
              <Input
                id="project-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                autoFocus
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="project-description">Description</Label>
              <Input
                id="project-description"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
              />
            </div>
            <div className="grid gap-2">
              <Label>Logo</Label>
              <div className="flex items-center gap-3">
                <ProjectIcon
                  name={name}
                  colorId={colorId}
                  logo={logo}
                  className="size-14 text-lg"
                />
                <div className="grid gap-1">
                  <div className="flex gap-2">
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      onClick={() => fileInput.current?.click()}
                    >
                      <Upload className="size-4" /> Upload logo
                    </Button>
                    {logo && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        onClick={() => {
                          setLogo(undefined);
                          setLogoError(null);
                        }}
                      >
                        <X className="size-4" /> Remove
                      </Button>
                    )}
                  </div>
                  <p
                    className={cn(
                      "text-xs",
                      logoError ? "text-destructive" : "text-muted-foreground",
                    )}
                  >
                    {logoError ?? "PNG, JPG, or WebP, up to 256 KB."}
                  </p>
                </div>
                <input
                  ref={fileInput}
                  type="file"
                  accept="image/png,image/jpeg,image/webp"
                  className="hidden"
                  aria-label="Logo file"
                  onChange={(e) => {
                    pickLogo(e.target.files?.[0]);
                    e.target.value = "";
                  }}
                />
              </div>
            </div>
            <div className="grid gap-2">
              <Label>Color</Label>
              <div role="radiogroup" aria-label="Color" className="flex gap-2">
                {PROJECT_COLORS.map((color) => (
                  <button
                    key={color.id}
                    type="button"
                    role="radio"
                    aria-checked={colorId === color.id}
                    aria-label={color.label}
                    onClick={() => setColorId(color.id)}
                    style={{ backgroundColor: color.hex }}
                    className={cn(
                      "size-7 rounded-full ring-offset-2 ring-offset-background focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none",
                      colorId === color.id && "ring-2 ring-foreground",
                    )}
                  />
                ))}
              </div>
            </div>
          </div>
        )}

        {current === "Database" && (
          <div className="grid gap-4">
            {authoringMode === "highcode" && (
              <label className="flex cursor-pointer items-start gap-3 rounded-lg border border-border bg-muted/30 p-3 text-sm">
                <Checkbox
                  checked={highCodeUseDb}
                  onCheckedChange={(checked) => setHighCodeUseDb(Boolean(checked))}
                  className="mt-0.5"
                />
                <div className="grid gap-0.5">
                  <span className="font-medium">Include project database (optional)</span>
                  <span className="text-xs text-muted-foreground">
                    Uncheck for general-purpose High-Code projects that do not need a database.
                  </span>
                </div>
              </label>
            )}

            {hasDatabase && (
              <DatabaseForm
                value={database}
                password={dbPassword}
                onChange={setDatabase}
                onPasswordChange={setDbPassword}
              />
            )}

            {(kind === "backend" || kind === "fullstack") && (
              <label className="flex cursor-pointer items-start gap-3 rounded-lg border border-border bg-muted/30 p-3 text-sm">
                <Checkbox
                  checked={redisEnabled}
                  onCheckedChange={(checked) => setRedisEnabled(Boolean(checked))}
                  className="mt-0.5"
                />
                <div className="grid gap-0.5">
                  <span className="font-medium">Enable Redis (Optional)</span>
                  <span className="text-xs text-muted-foreground">
                    Adds Redis for caching, background queues, and SLA timers. Required if this project uses Workflows.
                  </span>
                </div>
              </label>
            )}
          </div>
        )}

          </>
        )}

        </DialogBody>

        {!partialCreated && (
          <DialogFooter className="items-center border-t px-6 py-4">
            {createError && (
              <p role="alert" className="mr-auto text-sm text-destructive">
                {createError}
              </p>
            )}
            {step > 0 && (
              <Button variant="outline" disabled={creating} onClick={() => setStep(step - 1)}>
                Back
              </Button>
            )}
            <Button onClick={() => void next()} disabled={!canContinue || creating}>
              {creating && <Loader2 className="size-4 animate-spin" />}
              {step === steps.length - 1 ? "Create & Open" : "Continue"}
            </Button>
          </DialogFooter>
        )}
      </ScrollableDialogContent>
    </Dialog>
  );
}
