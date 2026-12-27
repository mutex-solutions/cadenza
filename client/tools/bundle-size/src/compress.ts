// Compression as the server sends it: the build writes .br and .gz next to each text asset, and the size
// check measures with the same settings, so a budget is about the bytes a phone downloads.
import { readdirSync, rmSync } from "node:fs";
import { readFile, writeFile } from "node:fs/promises";
import { extname, join } from "node:path";
import { promisify } from "node:util";
import { brotliCompress, constants, gzip as gzipCb } from "node:zlib";

/** Extensions worth compressing; fonts and images are compressed already. */
const COMPRESSIBLE = new Set([".js", ".mjs", ".css", ".svg", ".json", ".webmanifest"]);

/** Below this size the encoding headers cost more than they save. */
const MIN_COMPRESS_BYTES = 1024;

const brotliAsync = promisify(brotliCompress);
const gzipAsync = promisify(gzipCb);

/** The highest Brotli quality: the files are compressed once, at build time. */
export function brotli(data: Buffer): Promise<Buffer> {
  return brotliAsync(data, {
    params: {
      [constants.BROTLI_PARAM_QUALITY]: constants.BROTLI_MAX_QUALITY,
      [constants.BROTLI_PARAM_SIZE_HINT]: data.length,
    },
  });
}

/** Gzip at its highest level, for clients without Brotli (plain HTTP). */
export function gzip(data: Buffer): Promise<Buffer> {
  return gzipAsync(data, { level: 9 });
}

/** Every file under dir, as paths relative to it with "/" separators. */
export function listFiles(dir: string, prefix = ""): string[] {
  const out: string[] = [];
  for (const entry of readdirSync(join(dir, prefix), { withFileTypes: true })) {
    const rel = prefix ? `${prefix}/${entry.name}` : entry.name;
    if (entry.isDirectory()) out.push(...listFiles(dir, rel));
    else out.push(rel);
  }
  return out.sort();
}

/**
 * Whether the build should write compressed copies of this file.
 * @internal Exported for its tests.
 */
export function shouldCompress(file: string, size: number): boolean {
  return COMPRESSIBLE.has(extname(file)) && size >= MIN_COMPRESS_BYTES;
}

/** Writes file.br and file.gz when they are smaller than the file; true if it wrote any. */
async function compressFile(dir: string, file: string): Promise<boolean> {
  const data = await readFile(join(dir, file));
  if (!shouldCompress(file, data.length)) return false;
  const [br, gz] = await Promise.all([brotli(data), gzip(data)]);
  const writes = [];
  if (br.length < data.length) writes.push(writeFile(join(dir, `${file}.br`), br));
  if (gz.length < data.length) writes.push(writeFile(join(dir, `${file}.gz`), gz));
  await Promise.all(writes);
  return writes.length > 0;
}

/** Writes .br and .gz copies of every compressible file in dir. Returns the files compressed. */
export async function compressDir(dir: string): Promise<string[]> {
  const files = listFiles(dir);
  const done = await Promise.all(files.map((f) => compressFile(dir, f)));
  return files.filter((_, i) => done[i]);
}

/**
 * The one file embedded as gzip only: its Brotli copy is about 1.1 MB, and the server sends the gzip copy
 * to clients that take Brotli too. The file itself is pruned as usual and still kept whole by phones.
 */
const GZIP_ONLY = "viewer/viewer-diagram.js";

/**
 * Deletes every file that has a gzip copy, in the server's embedded copy (it inflates the .gz for clients
 * that accept no encoding), and the Brotli copy of viewer-diagram.js. Never run it on the measured build.
 */
export function pruneDir(dir: string): string[] {
  const all = new Set(listFiles(dir));
  const pruned = [...all].filter((f) => !f.endsWith(".gz") && !f.endsWith(".br") && all.has(`${f}.gz`));
  if (all.has(`${GZIP_ONLY}.gz`) && all.has(`${GZIP_ONLY}.br`)) pruned.push(`${GZIP_ONLY}.br`);
  pruned.sort();
  for (const f of pruned) rmSync(join(dir, f));
  return pruned;
}
