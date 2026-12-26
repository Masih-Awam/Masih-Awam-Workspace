import { Code2, Columns2, Eye } from "lucide-react";
import { Button } from "@/components/ui/button";

export type DocViewMode = "code" | "split" | "preview";

export function IdeDocViewToggle({ value, onChange }: { value: DocViewMode; onChange: (next: DocViewMode) => void }) {
  return (
    <div className="mr-1 flex items-center rounded border border-border p-0.5">
      <Button type="button" size="xs" variant={value === "code" ? "secondary" : "ghost"} onClick={() => onChange("code")}>
        <Code2 className="size-3" /> Code
      </Button>
      <Button type="button" size="xs" variant={value === "split" ? "secondary" : "ghost"} onClick={() => onChange("split")}>
        <Columns2 className="size-3" /> Split
      </Button>
      <Button type="button" size="xs" variant={value === "preview" ? "secondary" : "ghost"} onClick={() => onChange("preview")}>
        <Eye className="size-3" /> Pretty
      </Button>
    </div>
  );
}
