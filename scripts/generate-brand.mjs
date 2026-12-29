import { createHash } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const specPath = path.join(root, "brand", "brand-mark.json");
const lightPath = path.join(root, "brand", "favicon.svg");
const spec = JSON.parse(readFileSync(specPath, "utf8"));
const lightSvg = readFileSync(lightPath, "utf8");
const actualSha = createHash("sha256").update(lightSvg).digest("hex");

function renderDark(svg, theme) {
  return svg
    .replaceAll(spec.themes.light.background, theme.background)
    .replaceAll(spec.themes.light.foreground, theme.foreground);
}

function renderBrandMark(svg) {
  const body = svg
    .split("\n")
    .filter((line) => !line.includes("<svg") && !line.includes("</svg>") && !line.trim().startsWith("<!--"))
    .map((line) => {
      let out = line.trim();
      if (!out) return "";
      out = out
        .replaceAll(`fill="${spec.themes.light.background}"`, 'fill="var(--brand-mark-background)"')
        .replaceAll(`fill="${spec.themes.light.foreground}"`, 'fill="var(--brand-mark-foreground)"')
        .replaceAll(`stroke="${spec.themes.light.foreground}"`, 'stroke="var(--brand-mark-foreground)"')
        .replaceAll("stroke-width=", "strokeWidth=")
        .replaceAll("stroke-linecap=", "strokeLinecap=")
        .replaceAll("stroke-linejoin=", "strokeLinejoin=");
      return `      ${out}`;
    })
    .filter(Boolean)
    .join("\n");

  return `export function BrandMark({ className = "h-8 w-8" }: { className?: string }) {
  return (
    <svg
      viewBox="${spec.viewBox}"
      fill="none"
      className={className}
      aria-hidden="true"
      focusable="false"
    >
${body}
    </svg>
  );
}
`;
}

const darkSvg = renderDark(lightSvg, spec.themes.dark);
const brandMarkTsx = renderBrandMark(lightSvg);
const outputs = new Map([
  ["brand/favicon-dark.svg", darkSvg],
  ["apps/public/favicon.svg", lightSvg],
  ["apps/public/favicon-dark.svg", darkSvg],
  ["web/public/favicon.svg", lightSvg],
  ["web/public/favicon-dark.svg", darkSvg],
  ["apps/src/components/BrandMark.tsx", brandMarkTsx],
  ["web/src/components/BrandMark.tsx", brandMarkTsx],
]);

const check = process.argv.includes("--check");
let drift = false;
if (actualSha !== spec.source.sha256) {
  console.error(`brand/favicon.svg sha256 ${actualSha} does not match canonical source ${spec.source.sha256}`);
  process.exitCode = 1;
  drift = true;
}
for (const [rel, content] of outputs) {
  const file = path.join(root, rel);
  let current = null;
  try {
    current = readFileSync(file, "utf8");
  } catch {}
  if (current === content) continue;
  drift = true;
  if (check) {
    console.error(`brand drift: ${rel}`);
  } else {
    writeFileSync(file, content);
    console.log(`wrote ${rel}`);
  }
}
if (check && drift) process.exit(1);
if (!check && !drift) console.log("brand assets already synchronized");
