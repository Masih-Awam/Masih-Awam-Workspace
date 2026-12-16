import { describe, expect, it } from "vitest";
import { SHADCN_INTERNAL_CLASSES } from "@/features/studio/editors/ui/shadcn/shadcn-utils";

describe("SHADCN_INTERNAL_CLASSES", () => {
  it("includes responsive Hero and PasswordGroup utility classes needed in the Studio iframe", () => {
    const classSet = new Set(SHADCN_INTERNAL_CLASSES);
    const required = [
      "py-12",
      "md:py-20",
      "lg:py-24",
      "md:grid-cols-12",
      "md:col-span-6",
      "aspect-[4/3]",
      "object-cover",
      "from-zinc-950/75",
      "text-emerald-600",
      "bg-amber-500",
      "grid-cols-4",
    ];
    for (const token of required) {
      expect(classSet.has(token), `missing iframe utility class: ${token}`).toBe(true);
    }
  });
});
