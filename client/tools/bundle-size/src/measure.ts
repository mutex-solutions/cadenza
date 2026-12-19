// Measures a built web app (apps/web/dist): every script, stylesheet and font,
// raw and compressed, and which of them each HTML page loads at startup.
import { existsSync, readFileSync, statSync } from "node:fs";
import { extname, join } from "node:path";
import { brotli, gzip, listFiles } from "./compress.ts";

/** When the browser loads a file. */
export type Group = "initial" | "chunk" | "viewer" | "font";

/** One measured file. key is its path without the build hash, stable across builds. */
export interface FileSize {
  key: string;
  file: string;
  group: Group;
  raw: number;
  gzip: number;
  brotli: number;
}

/**
 * What one HTML page loads before anything is shown, as file keys.
 * @internal Exported for its tests.
 */
export interface PageLoad {
  scripts: string[];
  styles: string[];
  fonts: string[];
}

/** A whole measurement; CI keeps one per commit of main. */
export interface Measurement {
  files: FileSize[];
  pages: Record<string, PageLoad>;
}

/** The app's page; "before the library shows" is what it loads at startup. */
export const APP_PAGE = "index.html";

const MEASURED = new Set([".js", ".mjs", ".css", ".woff2", ".woff", ".ttf", ".otf"]);
const FONTS = new Set([".woff2", ".woff", ".ttf", ".otf"]);

// Vite names built files name-<8 character hash>.ext under assets/.
const BUILD_HASH = /-[A-Za-z0-9_-]{8}(\.[a-z0-9]+)$/;

/**
 * A file's path without its build hash, so the same chunk matches across builds.
 * @internal Exported for its tests.
 */
export function stableKey(file: string): string {
  return file.startsWith("assets/") ? file.replace(BUILD_HASH, "$1") : file;
}

/** The attributes of every tag with this name in html. */
function tags(html: string, name: string): Record<string, string>[] {
  const out: Record<string, string>[] = [];
  for (const tag of html.matchAll(new RegExp(`<${name}\\b([^>]*)>`, "gi"))) {
    const attrs: Record<string, string> = {};
    for (const [, name = "", value = ""] of (tag[1] ?? "").matchAll(/([\w-]+)\s*=\s*"([^"]*)"/g)) {
      attrs[name.toLowerCase()] = value;
    }
    out.push(attrs);
  }
  return out;
}

/**
 * The files an HTML page loads at startup, as paths relative to dist/.
 * @internal Exported for its tests.
 */
export function pageFiles(html: string): PageLoad {
  const rel = (p: string) => p.replace(/^\//, "");
  const scripts = tags(html, "script").flatMap((a) => (a.src ? [rel(a.src)] : []));
  const styles: string[] = [];
  const fonts: string[] = [];
  for (const a of tags(html, "link")) {
    const href = a.href ? rel(a.href) : "";
    const kinds = (a.rel ?? "").split(/\s+/);
    if (!href) continue;
    if (kinds.includes("modulepreload")) scripts.push(href);
    else if (kinds.includes("stylesheet")) styles.push(href);
    else if (kinds.includes("preload") && a.as === "font") fonts.push(href);
  }
  return { scripts: [...new Set(scripts)], styles: [...new Set(styles)], fonts: [...new Set(fonts)] };
}

/** The group of a file that no page loads at startup. */
function laterGroup(file: string): Group {
  if (FONTS.has(extname(file))) return "font";
  return file.startsWith("viewer/") ? "viewer" : "chunk";
}

/** Gives files that share a key after removing the hash distinct keys. */
function uniqueKeys(files: string[]): Map<string, string> {
  const keys = new Map<string, string>();
  const seen = new Map<string, number>();
  for (const file of files) {
    const key = stableKey(file);
    const n = (seen.get(key) ?? 0) + 1;
    seen.set(key, n);
    keys.set(file, n === 1 ? key : `${key}~${n}`);
  }
  return keys;
}

/** Measures dist; pages are the HTML files to read (the app's and any public pages). */
export async function measureDist(dist: string, pages: string[] = [APP_PAGE]): Promise<Measurement> {
  const all = listFiles(dist).filter((f) => MEASURED.has(extname(f)));
  const keys = uniqueKeys(all);
  const key = (f: string) => keys.get(f) ?? stableKey(f);
  const loads: Record<string, PageLoad> = {};
  for (const page of pages) {
    if (!existsSync(join(dist, page))) continue;
    const load = pageFiles(readFileSync(join(dist, page), "utf8"));
    loads[page] = { scripts: load.scripts.map(key), styles: load.styles.map(key), fonts: load.fonts.map(key) };
  }
  const app = loads[APP_PAGE];
  const initial = new Set([...(app?.scripts ?? []), ...(app?.styles ?? [])]);
  const files = await Promise.all(
    all.map(async (file): Promise<FileSize> => {
      const data = readFileSync(join(dist, file));
      const [gz, br] = await Promise.all([
        compressedSize(join(dist, file), data, ".gz", gzip),
        compressedSize(join(dist, file), data, ".br", brotli),
      ]);
      const group = initial.has(key(file)) ? "initial" : laterGroup(file);
      return { key: key(file), file, group, raw: data.length, gzip: gz, brotli: br };
    }),
  );
  return { files, pages: loads };
}

// A built file names the chunks it imports by their hashed names.
const HASHED_REF = /-[A-Za-z0-9_-]{8}(\.(?:m?js|css))/g;

/**
 * The file with the build hashes in the names it refers to replaced by a
 * fixed placeholder of the same length. A large chunk imports a dozen others
 * by hashed name, so when any of them changes, its Brotli size moves by a few
 * hundred bytes with no change of its own; measured without them, a chunk's
 * size changes only when its own code does.
 * @internal Exported for its tests.
 */
export function withoutHashedRefs(data: Buffer): Buffer {
  const text = data.toString("latin1");
  const out = text.replace(HASHED_REF, "-00000000$1");
  return out === text ? data : Buffer.from(out, "latin1");
}

/**
 * A file's size as the server sends it, give or take the hashes it refers to
 * (withoutHashedRefs): the copy the build wrote when the file names no hashed
 * file (same settings, and it saves compressing twice), else compressed here.
 * Fonts are compressed already and sent as they are.
 */
async function compressedSize(path: string, data: Buffer, ext: string, compress: typeof gzip) {
  if (FONTS.has(extname(path))) return data.length;
  const stable = withoutHashedRefs(data);
  if (stable === data && existsSync(path + ext)) return statSync(path + ext).size;
  return Math.min((await compress(stable)).length, data.length);
}
