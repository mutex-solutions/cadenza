// Builds small fake web builds (dist/ folders) for the tests.
import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import type { Budgets } from "../src/budgets.ts";

/** Writes files (path → content) into a new temporary folder and returns it. */
export function makeDir(files: Record<string, string | Buffer>): string {
  const dir = mkdtempSync(join(tmpdir(), "cz-bundle-"));
  for (const [path, data] of Object.entries(files)) {
    mkdirSync(dirname(join(dir, path)), { recursive: true });
    writeFileSync(join(dir, path), data);
  }
  return dir;
}

/** Text that compresses about as badly as minified code with a big literal: n characters, seeded. */
export function noise(n: number, seed = 1): string {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  let x = seed | 0 || 1;
  let out = "";
  for (let i = 0; i < n; i++) {
    // xorshift32: cheap, seeded, and random enough that Brotli can't shrink it much.
    x ^= x << 13;
    x ^= x >>> 17;
    x ^= x << 5;
    out += alphabet[(x >>> 0) % alphabet.length];
  }
  return out;
}

/** The repository's budgets, written out so the tests don't depend on the file. */
export const BUDGETS: Budgets = {
  web: {
    initialJsKB: 100,
    initialCssKB: 20,
    laterChunkKB: 50,
    publicPageJsKB: 30,
    publicPages: [],
    preloadedFonts: 1,
    preloadedFontWoff2KB: 35,
  },
  phone: { hermesBundleMB: 3, apkMB: 25 },
  growthKB: 5,
};

/** An index.html that loads these scripts and stylesheets at startup. */
export function indexHtml(scripts: string[], styles: string[] = [], fonts: string[] = []): string {
  return [
    ...scripts.map((s, i) =>
      i === 0 ? `<script type="module" crossorigin src="/${s}"></script>` : `<link rel="modulepreload" crossorigin href="/${s}">`,
    ),
    ...styles.map((s) => `<link rel="stylesheet" crossorigin href="/${s}">`),
    ...fonts.map((f) => `<link rel="preload" href="/${f}" as="font" type="font/woff2" crossorigin>`),
  ].join("\n");
}
