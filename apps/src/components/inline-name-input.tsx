import { useState } from "react";
import { Input } from "@/components/ui/input";

interface Props {
  value: string;
  label: string;
  className?: string;
  /** Called with the trimmed name. Not called for an empty name. */
  onCommit: (name: string) => void;
  onCancel: () => void;
}

/** A small text field for renaming in place: Enter or blur saves, Escape cancels. */
export function InlineNameInput({ value, label, className, onCommit, onCancel }: Props) {
  const [draft, setDraft] = useState(value);
  const [done, setDone] = useState(false);

  const finish = (save: boolean) => {
    if (done) return;
    setDone(true);
    const name = draft.trim();
    if (save && name !== "" && name !== value) onCommit(name);
    else onCancel();
  };

  return (
    <Input
      aria-label={label}
      className={className}
      value={draft}
      autoFocus
      onFocus={(event) => event.currentTarget.select()}
      onChange={(event) => setDraft(event.target.value)}
      onBlur={() => finish(true)}
      onKeyDown={(event) => {
        if (event.key === "Enter") finish(true);
        if (event.key === "Escape") finish(false);
        event.stopPropagation();
      }}
    />
  );
}
