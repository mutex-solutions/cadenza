import { PlainError } from "./apiError.ts";
import type { FileAt } from "./download.ts";
import type { FileRef, Upload } from "./api.gen.ts";
import { ApiError, type Client } from "./client.ts";
import { discard } from "./discard.ts";
import { clipFileName } from "./fileNames.ts";
import { sha256 } from "./sha256.ts";
import { isStored } from "./storedFiles.ts";
import { withTimeLimit } from "./timeLimit.ts";
import { asUtf8 } from "./utf16.ts";
import { xhrPut, type PutAnswer } from "./xhrPut.ts";

/** How long an upload may move no byte: as long as the server waits for one. */
const STILL_MS = 2 * 60_000;
/** How much of a file the network may still hold when all of it was handed over, and how fast that then goes at least. */
const IN_FLIGHT = 4 * 1024 * 1024;
const IN_FLIGHT_BYTES_PER_MS = 16;
/** The least the server takes, where nobody tells how much is up. */
const LEAST_BYTES_PER_MS = 2;

const sum = (of: Map<string, number>) => [...of.values()].reduce((a, b) => a + b, 0);

const cutOff = () => new ApiError("offline", "The connection was too slow or was lost. Try again.", 0);

/** Whether the store ended the upload because it stopped arriving: in a server's words, now and before 0.3.23, or in S3's. */
async function wasCut(answer: PutAnswer): Promise<boolean> {
  if (answer.status !== 400) return answer.status === 408;
  return /too slow or was lost|reading upload failed|<Code>RequestTimeout</.test(await answer.text().catch(() => ""));
}

/** Why the store didn't take a file. */
async function notStored(answer: PutAnswer): Promise<ApiError> {
  const { status } = answer;
  if (await wasCut(answer)) return cutOff();
  if (status === 507) {
    return new ApiError(
      "unavailable",
      "Upload failed: the server's disk is full.",
      status,
      "Ask whoever runs the server to make room on it.",
    );
  }
  const fix = "Try again. If it keeps failing, ask the server's admin to check its storage settings.";
  return new ApiError("unavailable", `Upload failed (storage error ${status}).`, status, fix);
}

const B64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

/**
 * Bytes from base64 text, without atob (not on every JavaScript engine).
 */
export function base64Bytes(b64: string): Uint8Array {
  const clean = b64.replace(/[^A-Za-z0-9+/]/g, "");
  const out = new Uint8Array(Math.floor((clean.length * 3) / 4));
  let o = 0;
  for (let i = 0; i < clean.length; i += 4) {
    const n = [0, 1, 2, 3].map((k) => B64.indexOf(clean[i + k] ?? "A"));
    const v = ((n[0] ?? 0) << 18) | ((n[1] ?? 0) << 12) | ((n[2] ?? 0) << 6) | (n[3] ?? 0);
    if (o < out.length) out[o++] = (v >> 16) & 255;
    if (o < out.length) out[o++] = (v >> 8) & 255;
    if (o < out.length) out[o++] = v & 255;
  }
  return out;
}

/**
 * A Blob's bytes; React Native's Blob has no arrayBuffer(), so there it goes through a data: URL.
 * @internal Exported for its tests.
 */
export async function blobBytes(blob: Blob): Promise<ArrayBuffer> {
  if (typeof blob.arrayBuffer === "function") return blob.arrayBuffer();
  const url = await new Promise<string>((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result));
    r.onerror = () => reject(new PlainError("The file couldn't be read."));
    r.readAsDataURL(blob);
  });
  return base64Bytes(url.slice(url.indexOf(",") + 1)).buffer as ArrayBuffer;
}

/** Lowercase hex SHA-256, in plain JavaScript where SubtleCrypto is missing (plain-HTTP pages, some phones). */
export async function sha256Hex(
  data: Blob | ArrayBuffer | Uint8Array,
  subtle: Pick<SubtleCrypto, "digest"> | null = globalThis.crypto?.subtle ?? null,
): Promise<string> {
  let buf: ArrayBuffer;
  if (data instanceof Blob) buf = await blobBytes(data);
  else if (data instanceof Uint8Array) buf = data.slice().buffer as ArrayBuffer;
  else buf = data;
  const digest = subtle ? await subtle.digest("SHA-256", buf) : sha256(new Uint8Array(buf));
  let hex = "";
  for (const b of new Uint8Array(digest)) hex += b.toString(16).padStart(2, "0");
  return hex;
}

export interface UploadItem {
  data: Blob;
  name: string;
  /** Content type; must be one the server stores (image/webp, image/jpeg, image/png, video/mp4, text/html, application/pdf, application/octet-stream). */
  type: string;
  /** A small preview for images (WebP, or JPEG); uploaded too and linked as preview_sha256. */
  preview?: Blob;
  /** A picture's size in pixels as it is shown, when known: its place is kept before it loads. */
  width?: number;
  height?: number;
}

export interface UploadOptions {
  /** fetch for the signed PUTs. Without it they follow every byte, and end only when none moves. */
  fetch?: typeof fetch;
  /** Whether files may go to an address the server gave; without it they go to any. */
  ok?: FileAt;
  /** Called before each file goes up; when it throws, the file stays here. */
  before?: () => void;
  /** Called after each file is stored, with how many are done out of the total. */
  onProgress?: (done: number, total: number) => void;
  /** Called with how much of all the files is up, from 0 to 1. */
  onPart?: (part: number) => void;
  /** Stops the uploads. */
  signal?: AbortSignal;
}

/**
 * Makes the FileRef the server expects for some bytes.
 * @internal Exported for its tests.
 */
export async function fileRef(data: Blob, name: string, type: string): Promise<FileRef> {
  return { sha256: await sha256Hex(data), size: data.size, type, name: clipFileName(name) };
}

/** Uploads the files the server doesn't have yet and returns their FileRefs; PUTs carry exactly the signed headers. */
export async function uploadFiles(client: Client, items: UploadItem[], opts: UploadOptions = {}): Promise<FileRef[]> {
  if (items.length === 0) return [];
  const refs: FileRef[] = [];
  const all: { ref: FileRef; data: Blob }[] = [];
  for (const it of items) {
    const data = await asUtf8(it.data, it.name, it.type, blobBytes);
    const ref = await fileRef(data, it.name, it.type);
    if (it.width && it.height) Object.assign(ref, { width: it.width, height: it.height });
    if (it.preview) {
      const base = it.name.replace(/\.[^.]+$/, "");
      // A PNG kept sharp can have a JPEG preview, from a browser that can't make WebP.
      const jpeg = it.type === "image/jpeg" || it.preview.type === "image/jpeg";
      const end = `.preview.${jpeg ? "jpg" : "webp"}`;
      const pref = await fileRef(it.preview, clipFileName(base + end, end), jpeg ? "image/jpeg" : "image/webp");
      ref.preview_sha256 = pref.sha256;
      all.push({ ref: pref, data: it.preview });
    }
    refs.push(ref);
    all.push({ ref, data });
  }
  const res = await client.call("upload", { body: { files: all.map((a) => a.ref) }, ...(opts.signal ? { signal: opts.signal } : {}) });
  for (const u of res.uploads)
    if (opts.ok && !(await opts.ok(u.url))) throw new PlainError("Upload failed: the server gave a link that isn't its own.");
  const bySha = new Map(all.map((a) => [a.ref.sha256, a.data]));
  const total = res.uploads.length;
  let done = 0;
  opts.onProgress?.(done, total);
  const up = new Map<string, number>();
  const bytes = res.uploads.reduce((n, u) => n + (bySha.get(u.sha256)?.size ?? 0), 0);
  const follow = (sha: string, sent: number) => {
    up.set(sha, sent);
    opts.onPart?.(bytes ? sum(up) / bytes : 1);
  };
  // Only an XMLHttpRequest tells how much is up; Node has none.
  const doFetch = opts.fetch ?? (typeof XMLHttpRequest === "function" ? undefined : globalThis.fetch);
  /** Handed over whole, without an answer yet. */
  const waiting = new Map<string, number>();
  const putAll = (signal: AbortSignal, again: (ms: number) => void) => {
    // Browsers send only a few files at once: one that waits for its turn is not still while another moves.
    const moves = () => again(STILL_MS + Math.min(sum(waiting), IN_FLIGHT) / IN_FLIGHT_BYTES_PER_MS);
    const putOne = async (u: Upload): Promise<void> => {
      const data = bySha.get(u.sha256);
      if (!data) throw new ApiError("invalid", `The server asked for a file that was not sent (${u.sha256.slice(0, 12)})`, 0);
      opts.before?.();
      const onBytes = (sent: number) => {
        if (sent >= data.size) waiting.set(u.sha256, data.size);
        moves();
        follow(u.sha256, Math.min(sent, data.size));
      };
      let answer: PutAnswer;
      try {
        answer = doFetch
          ? await doFetch(u.url, { method: u.method || "PUT", headers: u.headers, body: data, signal })
          : await xhrPut(u, data, { signal, onBytes });
      } catch {
        if (up.get(u.sha256)) throw cutOff();
        throw new ApiError("offline", "Upload failed: can't reach the server's storage. Try again.", 0);
      }
      if (!answer.ok) {
        const error = await notStored(answer);
        discard(answer);
        throw error;
      }
      // As no answer at all: something in between spoke.
      if (!(await isStored(answer))) {
        discard(answer);
        throw new ApiError("offline", "Upload failed: the server's storage didn't answer. Try again.", 0);
      }
      waiting.delete(u.sha256);
      if (!doFetch) moves();
      follow(u.sha256, data.size);
      done++;
      opts.onProgress?.(done, total);
    };
    return Promise.all(res.uploads.map(putOne));
  };
  await withTimeLimit(doFetch ? STILL_MS + bytes / LEAST_BYTES_PER_MS : STILL_MS, putAll, opts.signal, cutOff);
  return refs;
}
