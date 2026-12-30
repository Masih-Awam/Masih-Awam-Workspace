import { useState } from "react";
import { InlineNameInput } from "@/components/inline-name-input";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";

interface Props {
  projectId: string;
  elementId: string;
  name: string;
  className?: string;
}

/** The title of an editor. Click it to rename the element. */
export function EditableTitle({ projectId, elementId, name, className }: Props) {
  const renameElement = useProjectsStore((state) => state.renameElement);
  const [editing, setEditing] = useState(false);

  if (editing) {
    return (
      <InlineNameInput
        value={name}
        label="Rename"
        className={cn("h-8 w-full max-w-64 font-semibold", className)}
        onCommit={(next) => {
          renameElement(projectId, elementId, next);
          setEditing(false);
        }}
        onCancel={() => setEditing(false)}
      />
    );
  }
  return (
    <button
      type="button"
      title="Click to rename"
      onClick={() => setEditing(true)}
      className={cn(
        "cursor-text rounded px-1 text-left font-semibold hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none",
        className,
      )}
    >
      {name || "(unnamed)"}
    </button>
  );
}
