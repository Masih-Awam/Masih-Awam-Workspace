import { createHash } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const specPath = path.join(root, "brand", "brand-mark.json");
const canonicalPath = path.join(root, "brand", "favicon.svg");
const spec = JSON.parse(readFileSync(specPath, "utf8"));
const canonicalSvg = readFileSync(canonicalPath, "utf8");
const canonicalSha = createHash("sha256").update(canonicalSvg).digest("hex");

function renderFaviconVariant(theme) {
  const { rect, text, themes } = spec.favicon;
  const palette = themes[theme];
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${spec.viewBox}" fill="none">
  <style>
    .bg{fill:${palette.background}}
    .bd{stroke:${palette.border};stroke-opacity:${palette.borderOpacity}}
    .txt{fill:${palette.text};font-family:${text.fontFamily}}
  </style>
  <rect class="bg bd" x="${rect.x}" y="${rect.y}" width="${rect.width}" height="${rect.height}" rx="${rect.rx}" stroke-width="${rect.strokeWidth}" />
  <text class="txt" x="${text.x}" y="${text.y}" text-anchor="${text.textAnchor}" dominant-baseline="${text.dominantBaseline}" font-size="${text.fontSize}" font-weight="${text.fontWeight}" letter-spacing="${text.letterSpacing}">${text.content}</text>
</svg>
`;
}

function renderBrandMark() {
  const { rect, text } = spec.ui;
  return `export function BrandMark({ className = "h-8 w-8" }: { className?: string }) {
  return (
    <svg
      viewBox="${spec.viewBox}"
      fill="none"
      className={className}
      aria-hidden="true"
      focusable="false"
    >
      <rect
        x="${rect.x}"
        y="${rect.y}"
        width="${rect.width}"
        height="${rect.height}"
        rx="${rect.rx}"
        fill="${rect.fill}"
        fillOpacity="${rect.fillOpacity}"
        stroke="${rect.stroke}"
        strokeOpacity="${rect.strokeOpacity}"
        strokeWidth="${rect.strokeWidth}"
      />
      <text
        x="${text.x}"
        y="${text.y}"
        textAnchor="${text.textAnchor}"
        dominantBaseline="${text.dominantBaseline}"
        fill="${text.fill}"
        fontSize="${text.fontSize}"
        fontWeight="${text.fontWeight}"
        letterSpacing="${text.letterSpacing}"
        style={{ fontFamily: "${text.fontFamily}" }}
      >
        ${text.content}
      </text>
    </svg>
  );
}
`;
}

const lightSvg = renderFaviconVariant("light");
const darkSvg = renderFaviconVariant("dark");
const brandMarkTsx = renderBrandMark();
const outputs = new Map([
  ["brand/favicon-light.svg", lightSvg],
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
if (canonicalSha !== spec.source.favicon.sha256) {
  console.error(`brand/favicon.svg sha256 ${canonicalSha} does not match Nexus source ${spec.source.favicon.sha256}`);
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
