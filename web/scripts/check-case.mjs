// Fails if two modules in one folder differ only by letter case or extension
// (e.g. NewGame.tsx and newgame.ts). On case-insensitive file systems (macOS,
// Windows) an import of "./NewGame" can then resolve to the wrong file, which
// Linux and CI never notice.
import { readdirSync } from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "../src");
const exts = /\.(tsx?|jsx?|mjs|json)$/;
const clashes = [];

function walk(dir) {
  const seen = new Map();
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, e.name);
    if (e.isDirectory()) {
      walk(full);
      continue;
    }
    if (!exts.test(e.name)) continue;
    // "NewGame.test.tsx" → "newgame.test"
    const key = e.name.replace(exts, "").toLowerCase();
    const other = seen.get(key);
    if (other) clashes.push(`${path.relative(root, path.join(dir, other))} ↔ ${path.relative(root, full)}`);
    else seen.set(key, e.name);
  }
}

walk(root);
if (clashes.length > 0) {
  console.error("Module names that differ only by case or extension (break imports on macOS/Windows):");
  for (const c of clashes) console.error(`  ${c}`);
  process.exit(1);
}
