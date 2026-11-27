import { BrandMark } from "@/components/BrandMark";

export function Logo() {
  return (
    <a href="#top" className="flex items-center gap-2.5 font-semibold whitespace-nowrap">
      <BrandMark className="size-8 shrink-0 text-ink" />
      <span>Masih Awam Workspace</span>
    </a>
  );
}
