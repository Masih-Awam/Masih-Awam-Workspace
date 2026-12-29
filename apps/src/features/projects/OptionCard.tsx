import { cn } from "@/lib/utils";

interface Props {
  selected: boolean;
  onClick: () => void;
  children: React.ReactNode;
  className?: string;
  /** For choices that are listed but cannot be picked yet. */
  disabled?: boolean;
}

/** One choice in a radio group of cards: a project type, a stack, a database engine. */
export function OptionCard({ selected, onClick, children, className, disabled }: Props) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      disabled={disabled}
      onClick={onClick}
      className={cn(
        "rounded-xl border p-4 text-left transition-colors focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none",
        disabled ? "cursor-not-allowed opacity-50" : "hover:border-ring/35 hover:bg-accent/60",
        selected && "border-ring/70 bg-accent shadow-[inset_0_1px_0_rgba(13,122,86,0.12)] dark:shadow-[inset_0_1px_0_rgba(117,227,183,0.16)]",
        className,
      )}
    >
      {children}
    </button>
  );
}
