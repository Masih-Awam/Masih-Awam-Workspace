import { projectColor } from "@/domain/project";
import { cn } from "@/lib/utils";

interface Props {
  name: string;
  colorId: string;
  logo?: string;
  className?: string;
}

export function ProjectIcon({ name, colorId, logo, className }: Props) {
  return (
    <span
      className={cn(
        "flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-lg text-sm font-semibold text-white",
        className,
      )}
      style={{ backgroundColor: logo ? undefined : projectColor(colorId) }}
      aria-hidden="true"
    >
      {logo ? (
        <img src={logo} alt="" className="size-full object-cover" />
      ) : (
        name.trim().slice(0, 2).toUpperCase() || "?"
      )}
    </span>
  );
}
