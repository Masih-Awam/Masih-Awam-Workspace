import { cpSync, existsSync, mkdirSync, readdirSync, rmSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const srcDir = path.join(rootDir, "apps", "dist");
const destDir = path.join(rootDir, "backend", "internal", "webui", "dist");
const skillsSrcDir = path.join(rootDir, "skills");
const skillsDestDir = path.join(rootDir, "backend", "internal", "webui", "skills");

if (!existsSync(path.join(srcDir, "index.html"))) {
  console.error(`Missing built SPA at ${srcDir}. Run \`npm run build --workspace=masih-awam-workspace-app\` first.`);
  process.exit(1);
}

mkdirSync(destDir, { recursive: true });
for (const entry of readdirSync(destDir)) {
  if (entry === ".keep") continue;
  rmSync(path.join(destDir, entry), { recursive: true, force: true });
}
cpSync(srcDir, destDir, { recursive: true });
console.log(`Synced ${srcDir} -> ${destDir}`);

if (!existsSync(skillsSrcDir)) {
  console.error(`Missing canonical skills directory at ${skillsSrcDir}.`);
  process.exit(1);
}
mkdirSync(skillsDestDir, { recursive: true });
for (const entry of readdirSync(skillsDestDir)) {
  rmSync(path.join(skillsDestDir, entry), { recursive: true, force: true });
}
cpSync(skillsSrcDir, skillsDestDir, { recursive: true });
console.log(`Synced ${skillsSrcDir} -> ${skillsDestDir}`);
