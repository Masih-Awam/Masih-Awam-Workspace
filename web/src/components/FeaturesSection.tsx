import { FEATURES } from "@/data/site";

export function FeaturesSection() {
  return (
    <section id="features" className="border-t border-line px-5 py-24">
      <div className="mx-auto max-w-6xl">
        <h2 className="max-w-2xl text-3xl font-semibold tracking-tight text-balance md:text-4xl">
          Built for agents, not retrofitted
        </h2>
        <div className="mt-12 grid gap-px overflow-hidden rounded-xl border border-line bg-line md:grid-cols-2">
          {FEATURES.map((f) => (
            <div key={f.title} className="bg-canvas p-8">
              <h3 className="text-lg font-semibold">{f.title}</h3>
              <p className="mt-2 text-sm leading-relaxed text-muted">
                {f.body}
              </p>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
