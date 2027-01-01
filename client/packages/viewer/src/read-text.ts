// The text of a stored file, for a webpage or a preview of notes, a log or a table: read within a time limit, so what
// waits for it ends when the connection hangs.
import { withTimeLimit } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { linkOf } from "./try-again.ts";
import type { Ctx } from "./types.ts";

/** Half a minute, and longer for the file's size on a very slow connection. */
const BASE_MS = 30_000;
const BYTES_PER_MS = 16;

/** Reads a link's text. A file saved as UTF-16, as Windows often does, starts with a mark that says so. */
export async function fetchText(url: string, signal?: AbortSignal): Promise<string> {
  const res = await fetch(url, signal && { signal });
  if (!res.ok) throw Object.assign(new Error(String(res.status)), { status: res.status });
  return decoded(await res.arrayBuffer());
}

function decoded(bytes: ArrayBuffer): string {
  const [a, b] = new Uint8Array(bytes);
  const as = a === 0xff && b === 0xfe ? "utf-16le" : a === 0xfe && b === 0xff ? "utf-16be" : "utf-8";
  return new TextDecoder(as).decode(bytes);
}

/** again: by a new link. */
export function readText(ctx: Ctx, f: FileRef, again = false): Promise<string> {
  const own = ctx.opts.localFile?.(f.sha256);
  if (own) return own.arrayBuffer().then(decoded);
  const read = ctx.opts.fetchText ?? fetchText;
  return withTimeLimit(BASE_MS + (f.size || 0) / BYTES_PER_MS, async (signal) => read(await linkOf(ctx, f, again), signal));
}
