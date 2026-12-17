import {
  useState,
} from "react";
import {
  Check,
  Copy,
  Crosshair,
  Download,
  FileText,
  History,
  MessageSquare,
  Pencil,
  SendHorizontal,
  Trash2,
  Unlink } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import {
  approvalButtonLabel,
  canApprove,
  focusOf,
  SPEC_PHASES,
  specMarkdown,
  type Spec,
  type SpecPhase } from "@/domain/assistant";
import { cn } from "@/lib/utils";
import {  formatAnnotationsMarkdown } from "@/domain/ui-annotations";
import { copyTextSafe, useAnnotationStore } from "@/store/annotation-store";
import { useAssistantStore } from "@/store/assistant-store";
import { MarkdownText } from "./MarkdownText";

export function SpecBar({
  showSpec,
  onToggle,
  onApproveTriggered,
}: {
  showSpec: boolean;
  onToggle: () => void;
  onApproveTriggered: () => void;
}) {
  const mode = useAssistantStore((s) => s.mode);
  const spec = useAssistantStore((s) => s.spec);
  const sending = useAssistantStore((s) => s.sending);
  const approvalStatus = useAssistantStore((s) => s.approvalStatus);
  const approve = useAssistantStore((s) => s.approve);
  const resumeBuild = useAssistantStore((s) => s.resumeBuild);
  const phase = spec?.phase ?? "requirements";
  const ready = canApprove(spec);
  const hasWrittenDraft = phase !== "done" && Boolean(spec?.[phase]?.trim());
  const busy =
    sending ||
    approvalStatus === "approving" ||
    approvalStatus === "starting_build" ||
    approvalStatus === "building";
  const showAction = phase !== "done" || approvalStatus !== "idle";

  return (
    <div className="flex flex-wrap items-center gap-1.5 border-b px-3 py-2">
      <div className="flex min-w-0 flex-1 items-center gap-1.5 text-xs">
        {phase === "done" ? (
          <span className="inline-flex items-center gap-1 rounded bg-emerald-500/10 px-2 py-0.5 font-medium text-emerald-700 dark:text-emerald-400">
            <Check className="size-3" /> Plan approved
          </span>
        ) : (
          <span
            className={cn(
              "inline-flex items-center gap-1 rounded px-2 py-0.5 font-medium",
              ready
                ? "bg-accent text-foreground"
                : hasWrittenDraft
                  ? "bg-amber-500/15 text-amber-800 dark:text-amber-300"
                  : "text-muted-foreground",
            )}
          >
            {ready ? "Plan ready" : hasWrittenDraft ? "Plan needs repair" : "Drafting plan"}
          </span>
        )}
      </div>
      {mode === "planner" && (
        <span className="rounded bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground" title="Plan mode is read-only until approved">
          Read-only
        </span>
      )}
      <Button type="button" variant="ghost" size="sm" onClick={onToggle} aria-pressed={showSpec}>
        <FileText className="size-3.5" /> {showSpec ? "Chat" : "Spec"}
      </Button>
      {showAction && (
        <Button
          type="button"
          size="sm"
          disabled={busy || (phase !== "done" && !ready)}
          onClick={() => {
            onApproveTriggered();
            if (approvalStatus === "handoff_failed" || phase === "done") {
              void resumeBuild();
            } else {
              void approve();
            }
          }}
        >
          <Check className="size-3.5" /> {approvalButtonLabel(approvalStatus, phase === "done")}
        </Button>
      )}
    </div>
  );
}

/** The spec so far, one tab per phase, with inline Markdown editing, copy, download, and change request. */
export function SpecView({
  spec,
  title,
  initialPhase,
  onRequestChanges,
}: {
  spec: Spec | null;
  title: string;
  initialPhase?: SpecPhase | null;
  onRequestChanges: () => void;
}) {
  const saveSpec = useAssistantStore((s) => s.saveSpec);
  const sending = useAssistantStore((s) => s.sending);
  const [copied, setCopied] = useState(false);
  const written = SPEC_PHASES.filter((p) => spec?.[p.id].trim());
  const current = spec ? (spec.phase === "done" ? "tasks" : spec.phase) : "requirements";
  const defaultTab =
    initialPhase && spec?.[initialPhase].trim()
      ? initialPhase
      : spec?.[current].trim()
        ? current
        : (written[written.length - 1]?.id ?? "requirements");
  const [activeTab, setActiveTab] = useState<SpecPhase>(defaultTab);
  const [editing, setEditing] = useState(false);
  const [draftText, setDraftText] = useState("");
  const [savingEdit, setSavingEdit] = useState(false);

  if (!spec || written.length === 0) {
    return (
      <p className="flex-1 p-6 text-center text-sm text-muted-foreground">
        Nothing written yet. Describe what you want in the chat; the plan shows up here.
      </p>
    );
  }

  const markdown = specMarkdown(title, spec);
  const copy = async () => {
    if (await copyTextSafe(markdown)) {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    }
  };
  const download = () => {
    const url = URL.createObjectURL(new Blob([markdown], { type: "text/markdown" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = `${title.replace(/[^\w-]+/g, "-").replace(/^-|-$/g, "") || "spec"}-spec.md`;
    a.click();
    URL.revokeObjectURL(url);
  };
  const startEdit = () => {
    setDraftText(spec[activeTab] ?? "");
    setEditing(true);
  };
  const commitEdit = async () => {
    if (!draftText.trim() || savingEdit) return;
    setSavingEdit(true);
    const ok = await saveSpec(activeTab, draftText);
    setSavingEdit(false);
    if (ok) setEditing(false);
  };

  const singlePlan = written.length === 1;
  const singlePhase = written[0]!.id;

  const actionButtons = (
    <>
      {!editing && (
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="Edit spec"
          title="Edit this spec section"
          disabled={sending || !spec[activeTab].trim()}
          onClick={startEdit}
        >
          <Pencil className="size-3.5" />
        </Button>
      )}
      <Button type="button" variant="ghost" size="icon-sm" aria-label="Copy the spec" onClick={() => void copy()}>
        {copied ? <Check className="size-4 text-emerald-600" /> : <Copy className="size-4" />}
      </Button>
      <Button type="button" variant="ghost" size="icon-sm" aria-label="Download the spec" onClick={download}>
        <Download className="size-4" />
      </Button>
    </>
  );

  const editFooter = !editing && (
    <div className="flex items-center justify-between gap-2 border-t bg-muted/20 px-3 py-2">
      <span className="text-[11px] text-muted-foreground">Need adjustments before approving?</span>
      <Button type="button" size="sm" variant="outline" className="h-7 text-xs" onClick={onRequestChanges}>
        Request changes
      </Button>
    </div>
  );

  const renderPhaseBody = (phaseId: SpecPhase, label: string) =>
    editing && activeTab === phaseId ? (
      <div className="flex min-h-0 flex-1 flex-col gap-2 p-3">
        <Textarea
          aria-label={`Edit ${label} specification`}
          value={draftText}
          onChange={(e) => setDraftText(e.target.value)}
          disabled={savingEdit}
          className="min-h-0 flex-1 resize-none font-mono text-xs leading-relaxed"
        />
        <div className="flex items-center justify-end gap-2">
          <Button type="button" size="sm" variant="outline" disabled={savingEdit} onClick={() => setEditing(false)}>
            Cancel
          </Button>
          <Button type="button" size="sm" disabled={savingEdit || !draftText.trim()} onClick={() => void commitEdit()}>
            {savingEdit ? "Saving..." : "Save"}
          </Button>
        </div>
      </div>
    ) : (
      <div className="min-h-0 flex-1 overflow-y-auto p-3">
        <MarkdownText text={spec[phaseId]} />
      </div>
    );

  if (singlePlan) {
    return (
      <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
        <div className="flex items-center gap-1.5 border-b px-3 py-2">
          <span className="flex-1 text-xs font-semibold text-foreground">Implementation Plan</span>
          {actionButtons}
        </div>
        {renderPhaseBody(singlePhase, "Implementation Plan")}
        {editFooter}
      </div>
    );
  }

  return (
    <Tabs
      value={activeTab}
      onValueChange={(v) => {
        setEditing(false);
        setActiveTab(v as SpecPhase);
      }}
      className="flex min-h-0 flex-1 flex-col gap-0"
    >
      <div className="flex items-center gap-1.5 border-b px-3 py-2">
        <TabsList className="flex-1">
          {SPEC_PHASES.map((p) => (
            <TabsTrigger key={p.id} value={p.id} disabled={!spec[p.id].trim()}>
              {p.label}
            </TabsTrigger>
          ))}
        </TabsList>
        {actionButtons}
      </div>
      {SPEC_PHASES.map((p) => (
        <TabsContent key={p.id} value={p.id} className="flex min-h-0 flex-1 flex-col overflow-hidden">
          {renderPhaseBody(p.id, p.label)}
        </TabsContent>
      ))}
      {editFooter}
    </Tabs>
  );
}

export function PanelMenu({ onOpenConversation }: { onOpenConversation: () => void }) {
  const status = useAssistantStore((s) => s.status);
  const project = useAssistantStore((s) => s.project);
  const conversations = useAssistantStore((s) => s.conversations);
  const loadConversations = useAssistantStore((s) => s.loadConversations);
  const open = useAssistantStore((s) => s.open);
  const remove = useAssistantStore((s) => s.remove);
  const disconnect = useAssistantStore((s) => s.disconnect);
  const visibleConversations = project
    ? conversations.filter((c) => c.context?.project?.id === project.id)
    : [];

  return (
    <DropdownMenu onOpenChange={(isOpen) => isOpen && void loadConversations()}>
      <DropdownMenuTrigger asChild>
        <Button type="button" variant="ghost" size="icon-sm" aria-label="History">
          <History className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-64">
        <DropdownMenuLabel className="font-normal text-muted-foreground">Recent conversations</DropdownMenuLabel>
        {visibleConversations.length === 0 && (
          <DropdownMenuItem disabled className="text-xs">
            {project ? "No conversations yet" : "Open a project to view conversations"}
          </DropdownMenuItem>
        )}
        {visibleConversations.slice(0, 15).map((c) => {
          const itemFocus = focusOf(c);
          const sublabel = itemFocus?.project?.name ?? (itemFocus?.mode === "planner" ? "Plan" : null);
          return (
            <DropdownMenuItem
              key={c.id}
              onSelect={() => {
                onOpenConversation();
                void open(c);
              }}
              className="justify-between gap-2"
            >
              <span className="grid min-w-0">
                <span className="truncate">{c.title}</span>
                {sublabel && <span className="truncate text-xs text-muted-foreground">{sublabel}</span>}
              </span>
              <button
                type="button"
                aria-label={`Delete ${c.title}`}
                className="rounded p-0.5 text-muted-foreground hover:text-destructive"
                onClick={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                  void remove(c.id);
                }}
              >
                <Trash2 className="size-3.5" />
              </button>
            </DropdownMenuItem>
          );
        })}
        <DropdownMenuSeparator />
        <DropdownMenuLabel className="text-xs font-normal text-muted-foreground">
          Connected as {status?.email}
        </DropdownMenuLabel>
        <DropdownMenuItem onSelect={() => void disconnect()}>
          <Unlink className="size-4" /> Disconnect
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function AnnotateStrip({ onCollapsePanel }: { onCollapsePanel: () => void }) {
  const previewContext = useAnnotationStore((s) => s.previewContext);
  const annotateMode = useAnnotationStore((s) => s.annotateMode);
  const setAnnotateMode = useAnnotationStore((s) => s.setAnnotateMode);
  const annotations = useAnnotationStore((s) => s.annotations);
  const deleteAnnotation = useAnnotationStore((s) => s.deleteAnnotation);
  const clearAnnotations = useAnnotationStore((s) => s.clearAnnotations);

  const [listOpen, setListOpen] = useState(false);
  const [copiedAll, setCopiedAll] = useState(false);

  if (!previewContext) return null;

  const handleCopyAll = async () => {
    if (annotations.length === 0) return;
    const md = formatAnnotationsMarkdown({
      projectName: previewContext.projectName,
      projectKind: previewContext.projectKind,
      annotations,
    });
    if (await copyTextSafe(md)) {
      setCopiedAll(true);
      window.setTimeout(() => setCopiedAll(false), 1500);
    }
  };

  const handleSendAll = () => {
    if (annotations.length === 0) return;
    const store = useAssistantStore.getState();
    if (!store.activeId) {
      store.setProject({
        id: previewContext.projectId,
        name: previewContext.projectName,
        kind: previewContext.projectKind,
      });
    }
    const md = formatAnnotationsMarkdown({
      projectName: previewContext.projectName,
      projectKind: previewContext.projectKind,
      annotations,
    });
    setAnnotateMode(false);
    setListOpen(false);
    void store.sendExternalPrompt(md, { autoSend: true });
    clearAnnotations();
  };

  return (
    <div className="border-b bg-muted/20">
      <div className="flex items-center justify-between gap-1.5 px-3 py-1.5">
        <div className="flex items-center gap-1.5">
          <Button
            type="button"
            size="sm"
            variant={annotateMode ? "default" : "outline"}
            onClick={() => {
              const next = !annotateMode;
              setAnnotateMode(next);
              if (next) onCollapsePanel();
            }}
            className={cn(
              "h-7 gap-1 px-2.5 text-xs",
              annotateMode && "bg-primary text-primary-foreground hover:bg-primary/90",
            )}
          >
            <Crosshair className="size-3" />
            <span>{annotateMode ? "Annotating" : "Annotate"}</span>
          </Button>
          <Button
            type="button"
            size="sm"
            variant={listOpen ? "secondary" : "ghost"}
            onClick={() => setListOpen((v) => !v)}
            className="h-7 gap-1 px-2 text-xs"
            title="View UI annotations"
          >
            <MessageSquare className="size-3" />
            <span className="tabular-nums">{annotations.length}</span>
          </Button>
        </div>
        {annotations.length > 0 && (
          <div className="flex items-center gap-1">
            <Button
              type="button"
              size="sm"
              variant="ghost"
              onClick={() => void handleCopyAll()}
              className="h-7 gap-1 px-2 text-xs"
              title="Copy all annotations as Markdown"
            >
              {copiedAll ? <Check className="size-3 text-success" /> : <Copy className="size-3" />}
              <span>{copiedAll ? "Copied" : "Copy"}</span>
            </Button>
            <Button
              type="button"
              size="sm"
              onClick={handleSendAll}
              className="h-7 gap-1 px-2.5 text-xs"
              title="Send all annotations to chat"
            >
              <SendHorizontal className="size-3" />
              <span>Send</span>
            </Button>
          </div>
        )}
      </div>
      {listOpen && (
        <div className="max-h-44 divide-y overflow-y-auto border-t bg-background">
          {annotations.length === 0 ? (
            <p className="px-3 py-2.5 text-center text-[11px] text-muted-foreground">
              No annotations yet. Click <strong>Annotate</strong> and pick an element on the UI.
            </p>
          ) : (
            <>
              <div className="flex items-center justify-between bg-muted/30 px-3 py-1 text-[11px]">
                <span className="font-medium text-muted-foreground">
                  {annotations.length} UI {annotations.length === 1 ? "annotation" : "annotations"}
                </span>
                <button
                  type="button"
                  onClick={clearAnnotations}
                  className="text-destructive hover:underline"
                >
                  Clear all
                </button>
              </div>
              {annotations.map((ann) => (
                <div key={ann.id} className="flex items-start gap-2 px-3 py-2 text-xs">
                  <span className="mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full bg-primary text-[10px] font-bold text-primary-foreground">
                    {ann.index}
                  </span>
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium">
                      {ann.screenName} <span className="font-normal text-muted-foreground">{ann.screenRoute}</span>
                    </p>
                    <p className="truncate font-mono text-[10px] text-muted-foreground">{ann.target.selector}</p>
                    <p className="mt-0.5 break-words text-foreground">{ann.comment}</p>
                  </div>
                  <button
                    type="button"
                    aria-label={`Delete #${ann.index}`}
                    onClick={() => deleteAnnotation(ann.id)}
                    className="rounded p-1 text-muted-foreground hover:bg-accent hover:text-destructive"
                  >
                    <Trash2 className="size-3" />
                  </button>
                </div>
              ))}
            </>
          )}
        </div>
      )}
    </div>
  );
}

/** The Masih Awam assistant: 1 unified chat with Chat/Plan mode toggle and optional project context. */
