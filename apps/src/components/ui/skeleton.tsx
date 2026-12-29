import type { HTMLAttributes } from "react";
import { cn } from "@/lib/utils";

/** Shimmer/pulse placeholder block that preserves layout dimensions while content loads. */
export function Skeleton({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      aria-hidden="true"
      className={cn("animate-pulse rounded-md bg-muted-foreground/15", className)}
      {...props}
    />
  );
}
