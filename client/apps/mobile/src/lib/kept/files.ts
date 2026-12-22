// Copies of the files in artifacts opened before (images, their previews, pages and text), so they show without
// the server. The viewer gets a kept file as a data: link, since its page can't read the phone's files.
import { ApiError } from "@cadenza/app-transport";
import type { AttachmentView } from "@cadenza/app-transport/api";
import type { Disk } from "./disk";
import { sizeAt } from "./size";

/** A file bigger than this is not kept: its preview is shown instead. */
const MAX_FILE_BYTES = 2 * 1024 * 1024;
/** Kept files over this, per source, make room: the oldest go first. */
const MAX_TOTAL_BYTES = 150 * 1024 * 1024;
const LIMITS = { file: MAX_FILE_BYTES, total: MAX_TOTAL_BYTES };

const SHA = /^[0-9a-f]{64}$/;
const TYPE = /^[\w.+-]+\/[\w.+-]+$/;
const nameOf = (sha256: string) => `f-${sha256}`;

/** What is known about a file an artifact names. */
interface FileHint {
  type: string;
  size?: number;
  /** A smaller image of it, shown when the file itself isn't kept. */
  preview?: string;
}
export type FileHints = Record<string, FileHint>;

function collect(v: unknown, out: FileHints, depth: number): void {
  if (typeof v !== "object" || v === null || depth > 8) return;
  if (Array.isArray(v)) return v.forEach((x) => collect(x, out, depth + 1));
  const o = v as Record<string, unknown>;
  if (typeof o.sha256 === "string" && SHA.test(o.sha256) && typeof o.type === "string") {
    const preview = typeof o.preview_sha256 === "string" && SHA.test(o.preview_sha256) ? o.preview_sha256 : undefined;
    out[o.sha256] = { type: o.type, ...(typeof o.size === "number" ? { size: o.size } : {}), ...(preview ? { preview } : {}) };
    if (preview) out[preview] ??= { type: "image/webp" };
    return;
  }
  for (const x of Object.values(o)) collect(x, out, depth + 1);
}

/** Every file the attachments name, in the file itself or inside a template's data, by sha256. */
export function fileHints(attachments: AttachmentView[]): FileHints {
  const out: FileHints = {};
  for (const a of attachments) {
    collect(a.file, out, 0);
    collect(a.data, out, 0);
  }
  return out;
}

/** Only what the viewer draws in the page is kept; a PDF or a download needs the server. */
function worthKeeping(h: FileHint, max: number): boolean {
  return /^(image|text)\//.test(h.type) && (h.size ?? 0) <= max;
}

interface Options {
  /** The server's signed link for a file. */
  url: (sha256: string) => Promise<string>;
  disk: Disk;
  /** How big the file at a signed link is, when the server says; asked of the link itself when not given. */
  size?: (url: string) => Promise<number | undefined>;
  /** Is the server known to be out of reach right now? */
  offline: () => boolean;
  /** The size limits in bytes, for one file and for all of them; the defaults when not given. */
  limits?: { file: number; total: number };
}

export class KeptFiles {
  /** True sizes of files whose artifact gives none, as the server or a download told them. */
  private readonly sizes = new Map<string, number>();
  private have: Promise<Set<string>> | undefined;
  private queue: Promise<void> = Promise.resolve();

  private readonly limits: { file: number; total: number };

  constructor(private readonly o: Options) {
    this.limits = o.limits ?? LIMITS;
  }

  /** A link the viewer can load: the server's signed link, or the kept copy when the server can't be reached. */
  async get(sha256: string, hints: FileHints = {}): Promise<string> {
    if (this.o.offline()) {
      const kept = await this.local(sha256, hints);
      if (kept) return kept;
    }
    try {
      return await this.o.url(sha256);
    } catch (err) {
      const status = err instanceof ApiError ? err.status : undefined;
      // A kept copy stands in only for a server out of reach; a file the server no longer gives is dropped.
      if (status === 403 || status === 404) await this.drop(sha256, hints);
      const kept = status === 0 ? await this.local(sha256, hints) : undefined;
      if (kept) return kept;
      throw err;
    }
  }

  /** Keeps the files worth keeping that aren't kept yet, one at a time. */
  keep(hints: FileHints): Promise<void> {
    this.queue = this.queue.then(() => this.keepNow(hints)).catch(() => undefined);
    return this.queue;
  }

  private async keepNow(hints: FileHints): Promise<void> {
    const have = await this.names();
    let added = false;
    for await (const [sha256, hint] of this.sized(hints, have)) {
      if (this.o.offline()) break;
      if (!SHA.test(sha256) || !worthKeeping(hint, this.limits.file) || have.has(nameOf(sha256))) continue;
      added = (await this.keepOne(sha256, have)) || added;
    }
    if (added) await this.makeRoom(have);
  }

  /** One file missing (deleted on the server, a link that fails) doesn't stop the others. */
  private async keepOne(sha256: string, have: Set<string>): Promise<boolean> {
    try {
      const size = await this.o.disk.download(await this.o.url(sha256), nameOf(sha256));
      this.sizes.set(sha256, size);
      // A preview's size is only known once it is here.
      if (size > this.limits.file) await this.o.disk.remove(nameOf(sha256));
      else have.add(nameOf(sha256));
      return size <= this.limits.file;
    } catch {
      return false;
    }
  }

  private names(): Promise<Set<string>> {
    this.have ??= this.o.disk.list().then(
      (all) => new Set(all.map((e) => e.name)),
      () => new Set<string>(),
    );
    return this.have;
  }

  private async makeRoom(have: Set<string>): Promise<void> {
    const files = (await this.o.disk.list()).filter((e) => e.name.startsWith("f-")).sort((a, b) => a.at - b.at);
    let total = files.reduce((n, e) => n + e.size, 0);
    for (const e of files) {
      if (total <= this.limits.total) break;
      await this.o.disk.remove(e.name);
      have.delete(e.name);
      total -= e.size;
    }
  }

  private async local(sha256: string, hints: FileHints): Promise<string | undefined> {
    const hint = hints[sha256];
    if (!hint || !SHA.test(sha256)) return undefined;
    const bytes = await this.o.disk.base64(nameOf(sha256)).catch(() => undefined);
    if (bytes) return `data:${TYPE.test(hint.type) ? hint.type : "application/octet-stream"};base64,${bytes}`;
    // The system may empty the cache while the app runs: what is left is read again before the next keep.
    this.have = undefined;
    return hint.preview && hint.preview !== sha256 ? this.local(hint.preview, hints) : undefined;
  }

  /** Removes the kept copy of a file, and of its preview. */
  private async drop(sha256: string, hints: FileHints): Promise<void> {
    const have = await this.names();
    for (const sha of [sha256, hints[sha256]?.preview]) {
      if (!sha || !SHA.test(sha)) continue;
      await this.o.disk.remove(nameOf(sha)).catch(() => undefined);
      have.delete(nameOf(sha));
    }
  }

  /**
   * The hints, each with its file's true size when its artifact gives none (a preview, or a file posted without its
   * size) and the file isn't kept yet. The server is asked first, so a file over the limit is not fetched to find
   * that out, and a size learned once is not asked for again.
   */
  private async *sized(hints: FileHints, have: Set<string>): AsyncGenerator<[string, FileHint]> {
    for (const [sha256, hint] of Object.entries(hints)) {
      const unknown = !hint.size && SHA.test(sha256) && !have.has(nameOf(sha256));
      const size = unknown ? (this.sizes.get(sha256) ?? (await this.ask(sha256))) : undefined;
      yield [sha256, size === undefined ? hint : { ...hint, size }];
    }
  }

  private async ask(sha256: string): Promise<number | undefined> {
    if (this.o.offline()) return undefined;
    const known = await this.o
      .url(sha256)
      .then(this.o.size ?? ((url) => sizeAt(url)))
      .catch(() => undefined);
    if (known !== undefined) this.sizes.set(sha256, known);
    return known;
  }
}
