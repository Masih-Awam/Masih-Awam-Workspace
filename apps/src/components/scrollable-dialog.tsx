import type { ComponentProps, ReactNode } from "react";
import { DialogContent } from "@/components/ui/dialog";
import { cn } from "@/lib/utils";

/** A dialog whose header and footer stay in place while only the body scrolls. */
export function ScrollableDialogContent({ className, ...props }: ComponentProps<typeof DialogContent>) {
  return <DialogContent className={cn("flex max-h-[90vh] flex-col gap-0 overflow-hidden p-0", className)} {...props} />;
}

export function DialogBody({ children }: { children: ReactNode }) {
  return <div className="grid min-h-0 flex-1 gap-4 overflow-y-auto px-6 py-4">{children}</div>;
}
