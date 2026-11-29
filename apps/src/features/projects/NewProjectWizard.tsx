import { useRef, useState } from "react";
import { Database, Globe, Layers, Palette, Server, Upload, X } from "lucide-react";
import { Button } from "@/components/ui/button";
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
import { PROJECT_COLORS, PROJECT_KINDS, type ProjectKind } from "@/domain/project";
import { defaultFrameworkId, frameworksFor, stacksFor } from "@/domain/stacks";
import { cn } from "@/lib/utils";
import { DatabaseForm } from "./DatabaseForm";
import { ProjectIcon } from "./ProjectIcon";
import { BrandLogo } from "./BrandLogo";

const KIND_ICONS = { frontend: Globe, backend: Server, fullstack: Layers, database: Database, design: Palette } as const;

interface Props {
  onCreate: (input: NewProjectInput) => void;
  onClose: () => void;
}

function OptionCard({
  selected,
  onClick,
  children,
  className,
}: {
  selected: boolean;
  onClick: () => void;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      onClick={onClick}
      className={cn(
        "rounded-lg border p-4 text-left transition-colors hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none",
        selected && "border-primary bg-accent",
        className,
      )}
    >
      {children}
    </button>
  );
}

export function NewProjectWizard({ onCreate, onClose }: Props) {
  const [step, setStep] = useState(0);
  const [database, setDatabase] = useState<DbConnection>(defaultConnection());
  const [dbPassword, setDbPassword] = useState("");
  const [kind, setKind] = useState<ProjectKind | null>(null);
  const [stackId, setStackId] = useState<string | null>(null);
  const [frameworkId, setFrameworkId] = useState<string | undefined>();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [colorId, setColorId] = useState(PROJECT_COLORS[0].id);
  const [logo, setLogo] = useState<string | undefined>();
  const [logoError, setLogoError] = useState<string | null>(null);
  const fileInput = useRef<HTMLInputElement>(null);

  const pickLogo = (file: File | undefined) => {
    if (!file) return;
    const error = validateLogoFile(file.type, file.size);
    setLogoError(error);
    if (error) return;
    const reader = new FileReader();
    reader.onload = () => setLogo(typeof reader.result === "string" ? reader.result : undefined);
    reader.readAsDataURL(file);
  };

  const hasDatabase = kind !== null && kind !== "frontend" && kind !== "design";
  // A Database project has no language or framework, so it skips the Stack step, and so does a Design System.
  const steps =
    kind === "design"
      ? (["Type", "Details"] as const)
      : kind === "database"
      ? (["Type", "Database", "Details"] as const)
      : hasDatabase
        ? (["Type", "Stack", "Database", "Details"] as const)
        : (["Type", "Stack", "Details"] as const);
  // The engine stands in for the stack of a Database project.
  const chosenStackId = kind === "database" ? database.engine : kind === "design" ? "tailwind" : stackId;
  const current = steps[step];

  const canContinue =
    current === "Type"
      ? kind !== null
      : current === "Stack"
        ? stackId !== null
        : current === "Database"
          ? Object.keys(validateConnection(database)).length === 0
          : name.trim() !== "";

  const chooseKind = (next: ProjectKind) => {
    if (next !== kind) {
      setStackId(null);
      setFrameworkId(undefined);
    }
    setKind(next);
  };

  const next = () => {
    if (step < steps.length - 1) {
      setStep(step + 1);
    } else if (kind && chosenStackId) {
      onCreate({
        name,
        description,
        kind,
        stackId: chosenStackId,
        frameworkId,
        colorId,
        logo,
        database: hasDatabase ? database : undefined,
      });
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
                  onClick={() => chooseKind(entry.id)}
                >
                  <Icon className="mb-3 size-6 text-primary" />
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
                onClick={() => {
                  setStackId(stack.id);
                  setFrameworkId(defaultFrameworkId(stack.id));
                }}
                className="flex h-28 flex-col items-center justify-center gap-2"
              >
                <BrandLogo logoId={stack.id} label={stack.label} className="size-9" />
                <span className="font-medium">{stack.label}</span>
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
          <DatabaseForm
            value={database}
            password={dbPassword}
            onChange={setDatabase}
            onPasswordChange={setDbPassword}
          />
        )}

        </DialogBody>

        <DialogFooter className="border-t px-6 py-4">
          {step > 0 && (
            <Button variant="outline" onClick={() => setStep(step - 1)}>
              Back
            </Button>
          )}
          <Button onClick={next} disabled={!canContinue}>
            {step === steps.length - 1 ? "Create & Open" : "Continue"}
          </Button>
        </DialogFooter>
      </ScrollableDialogContent>
    </Dialog>
  );
}
