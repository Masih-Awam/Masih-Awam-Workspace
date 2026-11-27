import { InstallCommand } from "@/components/InstallCommand";

export function FinalCta() {
  return (
    <section
      id="install"
      className="scroll-mt-14 border-t border-line px-5 py-28 text-center"
    >
      <h2 className="text-3xl font-semibold tracking-tight md:text-5xl">
        Get Masih Awam Workspace
      </h2>
      <p className="mx-auto mt-4 mb-10 max-w-xl text-muted">
        One command to install. The first release is not out yet, so the
        installer is disabled for now.
      </p>
      <InstallCommand />
    </section>
  );
}
