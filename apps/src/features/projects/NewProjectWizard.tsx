import { useEffect, useRef, useState } from "react";
import { CheckCircle2, Database, Globe, Layers, Layout, Link2, Loader2, Palette, Server, Upload, Wrench, X } from "lucide-react";
import { installToolchainApi, listToolchainsApi, type ToolchainItem } from "@/adapters/codegen-api";
import { Badge } from "@/components/ui/badge";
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
import { connectionSummary, defaultConnection, validateConnection, type DbConnection } from "@/domain/database";
import { validateLogoFile } from "@/domain/logo";
import { entitiesOf } from "@/domain/model";
import type { NewProjectInput } from "@/domain/factories";
import { isProjectKindAvailable, PROJECT_COLORS, PROJECT_KINDS, techLabel, type Project, type ProjectKind } from "@/domain/project";
import { defaultFrameworkId, frameworksFor, isStackAvailable, stacksFor } from "@/domain/stacks";
import { cn } from "@/lib/utils";
import { DatabaseForm } from "./DatabaseForm";
import { ProjectIcon } from "./ProjectIcon";
import { BrandLogo } from "./BrandLogo";
import { OptionCard } from "./OptionCard";

const KIND_ICONS = { frontend: Globe, backend: Server, fullstack: Layers, database: Database, design: Palette, uiux: Layout } as const;

interface Props {
  /** Existing Database projects that Backend and Full-stack projects can link to. */
  databaseProjects?: readonly Project[];
  /** The password is for the sandbox only: it is saved there, encrypted, and is not part of the project. */
  onCreate: (input: NewProjectInput, databasePassword: string) => Promise<string | null>;
  onClose: () => void;
}

export function NewProjectWizard({ databaseProjects = [], onCreate, onClose }: Props) {
  const [step, setStep] = useState(0);
  const [dbMode, setDbMode] = useState<"existing" | "own">("own");
  const [selectedDbProjectId, setSelectedDbProjectId] = useState<string | null>(null);
  const [database, setDatabase] = useState<DbConnection>(defaultConnection());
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
  const [toolchains, setToolchains] = useState<ToolchainItem[]>([]);
  const [installingStack, setInstallingStack] = useState<string | null>(null);
  const [toolchainError, setToolchainError] = useState<string | null>(null);
  const fileInput = useRef<HTMLInputElement>(null);

  useEffect(() => {
    void listToolchainsApi().then(setToolchains);
  }, []);

  const nodeToolchain = toolchains.find((t) => t.stack === "nodejs");
  const installToolchain = async (stack: string) => {
    setInstallingStack(stack);
    setToolchainError(null);
    const res = await installToolchainApi(stack);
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

  const hasDatabase = kind !== null && kind !== "frontend" && kind !== "design" && kind !== "uiux";
  const canUseExistingDb = kind === "backend" || kind === "fullstack";
  const useExistingDb = canUseExistingDb && dbMode === "existing";
  // A Database project has no language or framework, so it skips the Stack step, and so do Design System and UI/UX.
  const steps =
    kind === "design" || kind === "uiux"
      ? (["Type", "Details"] as const)
      : kind === "database"
      ? (["Type", "Database", "Details"] as const)
      : hasDatabase
        ? (["Type", "Stack", "Database", "Details"] as const)
        : (["Type", "Stack", "Details"] as const);
  // The engine stands in for the stack of a Database project.
  const chosenStackId = kind === "database" ? database.engine : kind === "design" ? "tailwind" : kind === "uiux" ? "html" : stackId;
  const current = steps[step];

  const needsNodeToolchain = stackId === "nodejs" || kind === "frontend" || kind === "fullstack";

  const canContinue =
    current === "Type"
      ? kind !== null && isProjectKindAvailable(kind)
      : current === "Stack"
        ? stackId !== null && isStackAvailable(stackId) && (!needsNodeToolchain || Boolean(nodeToolchain?.installed))
        : current === "Database"
          ? useExistingDb
            ? selectedDbProjectId !== null && databaseProjects.some((p) => p.id === selectedDbProjectId)
            : Object.keys(validateConnection(database)).length === 0
          : name.trim() !== "";

  const chooseKind = (next: ProjectKind) => {
    if (!isProjectKindAvailable(next)) return;
    if (next !== kind) {
      setStackId(null);
      setFrameworkId(undefined);
    }
    if (next === "backend" || next === "fullstack") {
      if (databaseProjects.length > 0) {
        setDbMode("existing");
        setSelectedDbProjectId(databaseProjects.length === 1 ? databaseProjects[0].id : null);
      } else {
        setDbMode("own");
        setSelectedDbProjectId(null);
      }
    } else {
      setDbMode("own");
      setSelectedDbProjectId(null);
    }
    setKind(next);
  };

  const next = async () => {
    if (step < steps.length - 1) {
      setStep(step + 1);
    } else if (kind && chosenStackId && !creating) {
      setCreating(true);
      setCreateError(null);
      const selectedDbProject = useExistingDb
        ? databaseProjects.find((p) => p.id === selectedDbProjectId)
        : undefined;
      const imports = selectedDbProject
        ? entitiesOf(selectedDbProject.elements).map((entity) => ({
            projectId: selectedDbProject.id,
            entityId: entity.id,
          }))
        : undefined;
      try {
        const err = await onCreate(
          {
            name,
            description,
            kind,
            stackId: chosenStackId,
            frameworkId,
            colorId,
            logo,
            database: hasDatabase && !useExistingDb ? database : undefined,
            redis: (kind === "backend" || kind === "fullstack") && redisEnabled
              ? { enabled: true, host: "redis", port: 6379 }
              : undefined,
            imports,
          },
          useExistingDb ? "" : dbPassword,
        );
        if (err) setCreateError(err);
      } catch (error) {
        setCreateError(error instanceof Error ? error.message : "Failed to create project.");
      } finally {
        setCreating(false);
      }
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

        {current === "Type" && (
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
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border bg-muted/30 p-3 text-xs">
            <div className="flex items-center gap-2">
              {nodeToolchain?.installed ? (
                <CheckCircle2 className="size-4 shrink-0 text-emerald-500" />
              ) : (
                <Wrench className="size-4 shrink-0 text-muted-foreground" />
              )}
              <div className="grid gap-0.5">
                <span className="font-medium">
                  {nodeToolchain?.installed
                    ? nodeToolchain.bundled && nodeToolchain.installed !== nodeToolchain.bundled
                      ? `Node.js ${nodeToolchain.installed} (update ${nodeToolchain.bundled})`
                      : `Node.js ${nodeToolchain.installed} ready`
                    : `Node.js ${nodeToolchain?.bundled ?? "26"} toolchain`}
                </span>
                <span className="text-muted-foreground">
                  {nodeToolchain?.installed
                    ? "Biome · TypeScript · Vitest"
                    : "Required · Biome · TypeScript · Vitest"}
                </span>
                {toolchainError && <span className="text-destructive">{toolchainError}</span>}
              </div>
            </div>
            {(!nodeToolchain?.installed ||
              (nodeToolchain.bundled && nodeToolchain.installed !== nodeToolchain.bundled)) && (
              <Button type="button" size="xs" variant="outline" disabled={installingStack !== null} onClick={() => void installToolchain("nodejs")}>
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
            {kind === "uiux" && toolchains.length > 0 && (
              <div className="grid gap-2 rounded-lg border border-border bg-muted/30 p-3 text-xs">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-medium">Optional Sandbox Tools</span>
                  <span className="text-[11px] text-muted-foreground">Install only when needed</span>
                </div>
                <div className="grid gap-2">
                  {toolchains.map((tc) => {
                    const installed = Boolean(tc.installed);
                    const needsUpdate = installed && Boolean(tc.bundled) && tc.installed !== tc.bundled;
                    const isBusy = installingStack === tc.stack;
                    return (
                      <div key={tc.stack} className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          {installed ? (
                            <CheckCircle2 className="size-3.5 shrink-0 text-emerald-500" />
                          ) : (
                            <Wrench className="size-3.5 shrink-0 text-muted-foreground" />
                          )}
                          <span>{tc.name}</span>
                          {installed && (
                            <span className="text-[11px] text-emerald-600 dark:text-emerald-400">
                              {needsUpdate ? `v${tc.installed} → ${tc.bundled}` : `v${tc.installed}`}
                            </span>
                          )}
                        </div>
                        {(!installed || needsUpdate) && (
                          <Button
                            type="button"
                            size="xs"
                            variant="outline"
                            disabled={installingStack !== null}
                            onClick={() => void installToolchain(tc.stack)}
                          >
                            {isBusy && <Loader2 className="size-3 animate-spin" />}
                            {isBusy ? (needsUpdate ? "Updating..." : "Installing...") : needsUpdate ? "Update" : "Install"}
                          </Button>
                        )}
                      </div>
                    );
                  })}
                </div>
                {toolchainError && <span className="text-destructive">{toolchainError}</span>}
              </div>
            )}
          </div>
        )}

        {current === "Database" && (
          <div className="grid gap-4">
            {canUseExistingDb && (
              <div role="radiogroup" aria-label="Database source" className="grid gap-2 sm:grid-cols-2">
                <OptionCard
                  selected={dbMode === "existing"}
                  disabled={databaseProjects.length === 0}
                  onClick={() => {
                    if (databaseProjects.length === 0) return;
                    setDbMode("existing");
                    if (!selectedDbProjectId && databaseProjects.length === 1) {
                      setSelectedDbProjectId(databaseProjects[0].id);
                    }
                  }}
                  className="p-3"
                >
                  <div className="mb-1.5 flex items-center gap-2">
                    <Link2 className="size-4 text-primary" />
                    <span className="text-sm font-medium">Use existing Database</span>
                  </div>
                  <p className="text-xs text-muted-foreground">
                    {databaseProjects.length === 0
                      ? "No Database projects yet."
                      : "Link tables from a separate Database project."}
                  </p>
                </OptionCard>
                <OptionCard
                  selected={dbMode === "own"}
                  onClick={() => setDbMode("own")}
                  className="p-3"
                >
                  <div className="mb-1.5 flex items-center gap-2">
                    <Database className="size-4 text-primary" />
                    <span className="text-sm font-medium">Configure own database</span>
                  </div>
                  <p className="text-xs text-muted-foreground">
                    Set up a dedicated database connection for this project.
                  </p>
                </OptionCard>
              </div>
            )}

            {useExistingDb ? (
              <div role="radiogroup" aria-label="Database project" className="grid gap-2">
                {databaseProjects.map((dbProject) => {
                  const tableCount = entitiesOf(dbProject.elements).length;
                  return (
                    <OptionCard
                      key={dbProject.id}
                      selected={selectedDbProjectId === dbProject.id}
                      onClick={() => setSelectedDbProjectId(dbProject.id)}
                      className="p-3"
                    >
                      <div className="flex items-start gap-3">
                        <ProjectIcon
                          name={dbProject.name}
                          colorId={dbProject.colorId}
                          logo={dbProject.logo}
                          className="size-8 shrink-0 text-xs"
                        />
                        <div className="min-w-0 flex-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="text-sm font-medium">{dbProject.name}</span>
                            <Badge variant="outline" className="text-[10px]">
                              {techLabel(dbProject)}
                            </Badge>
                            <span className="ml-auto text-xs text-muted-foreground">
                              {tableCount} {tableCount === 1 ? "table" : "tables"}
                            </span>
                          </div>
                          <p className="mt-0.5 truncate font-mono text-xs text-muted-foreground">
                            {dbProject.database ? connectionSummary(dbProject.database) : "Not configured"}
                          </p>
                        </div>
                      </div>
                    </OptionCard>
                  );
                })}
              </div>
            ) : (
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

        </DialogBody>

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
      </ScrollableDialogContent>
    </Dialog>
  );
}
