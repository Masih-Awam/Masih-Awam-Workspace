import { BrandMark } from "@/components/BrandMark";

export function Logo() {
  return (
    <a
      href="#top"
      className="flex items-center gap-3 whitespace-nowrap text-ink transition-opacity hover:opacity-90"
    >
      <BrandMark className="size-7 shrink-0 text-ink" />
      <span className="text-[13px] font-medium uppercase tracking-[0.22em]">
        Masih Awam
      </span>
    </a>
  );
}
