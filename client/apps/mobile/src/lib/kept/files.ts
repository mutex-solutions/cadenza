// Copies of the files in artifacts opened before (images, their previews, pages, text, PDFs and other downloads), so
// they show without the server. The viewer gets a file it draws as a data: link, since its page can't read the phone's
// files, and one it opens as a cadenza-kept: link, which the app opens from the phone.
import type { AttachmentView } from "@cadenza/app-transport/api";
import type { Disk } from "./disk";

/** Size limits in bytes. */
interface Limits {
  /** An image or text file bigger than this is not kept: its preview is shown instead. */
  file: number;
  /** A PDF or other download bigger than this is not kept. */
  download: number;
  /** Kept files over this, per source, make room: the oldest go first. */
  total: number;
}
const LIMITS: Limits = { file: 2 * 1024 * 1024, download: 20 * 1024 * 1024, total: 150 * 1024 * 1024 };

/** The link the viewer opens for a kept PDF or download. */
export const KEPT_SCHEME = "cadenza-kept:";

const SHA = /^[0-9a-f]{64}$/;
const TYPE = /^[\w.+-]+\/[\w.+-]+$/;
const nameOf = (sha256: string) => `f-${sha256}`;

/** What is known about a file an artifact names. */
interface FileHint {
  type: string;
  size?: number;
  /** The file's name; a preview has none. */
  name?: string;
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
    out[o.sha256] = {
      type: o.type,
      ...(typeof o.size === "number" ? { size: o.size } : {}),
      ...(typeof o.name === "string" ? { name: o.name } : {}),
      ...(preview ? { preview } : {}),
    };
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

/**
 * How a file is kept: "page" for what the viewer draws in the page, "open" for a PDF or download the phone opens, or
 * undefined when it is not kept (a video, sound, or a file over the limit).
 */
function keptAs(h: FileHint, l: Limits): "page" | "open" | undefined {
  if (/^(image|text)\//.test(h.type)) return (h.size ?? 0) <= l.file ? "page" : undefined;
  if (/^(video|audio)\//.test(h.type)) return undefined;
  return (h.size ?? 0) <= l.download ? "open" : undefined;
}

interface Options {
  /** The server's signed link for a file. */
  url: (sha256: string) => Promise<string>;
  disk: Disk;
  /** Is the server known to be out of reach right now? */
  offline: () => boolean;
  /** The size limits; the defaults when not given. */
  limits?: Limits;
}

export class KeptFiles {
  private have: Promise<Set<string>> | undefined;
  private queue: Promise<void> = Promise.resolve();

  private readonly limits: Limits;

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
      const kept = await this.local(sha256, hints);
      if (kept) return kept;
      throw err;
    }
  }

  /** Where a kept file is on the phone, to open it in another app. */
  uri(sha256: string): Promise<string | undefined> {
    return SHA.test(sha256) ? this.o.disk.uri(nameOf(sha256)).catch(() => undefined) : Promise.resolve(undefined);
  }

  /** The names of the files that can't show without the server: neither they nor their preview are kept. */
  async notKept(hints: FileHints): Promise<string[]> {
    await this.queue;
    const have = await this.names();
    const kept = (sha?: string) => sha !== undefined && have.has(nameOf(sha));
    return Object.entries(hints).flatMap(([sha256, h]) => (h.name && !kept(sha256) && !kept(h.preview) ? [h.name] : []));
  }

  /** Keeps the files worth keeping that aren't kept yet, one at a time. */
  keep(hints: FileHints): Promise<void> {
    this.queue = this.queue.then(() => this.keepNow(hints)).catch(() => undefined);
    return this.queue;
  }

  private async keepNow(hints: FileHints): Promise<void> {
    const have = await this.names();
    let added = false;
    for (const [sha256, hint] of Object.entries(hints)) {
      if (this.o.offline()) break;
      const as = keptAs(hint, this.limits);
      if (!SHA.test(sha256) || !as || have.has(nameOf(sha256))) continue;
      added = (await this.keepOne(sha256, as === "page" ? this.limits.file : this.limits.download, have)) || added;
    }
    if (added) await this.makeRoom(have);
  }

  /** One file missing (deleted on the server, a link that fails) doesn't stop the others. */
  private async keepOne(sha256: string, max: number, have: Set<string>): Promise<boolean> {
    try {
      const size = await this.o.disk.download(await this.o.url(sha256), nameOf(sha256));
      // A preview's size is only known once it is here.
      if (size > max) await this.o.disk.remove(nameOf(sha256));
      else have.add(nameOf(sha256));
      return size <= max;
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
    if (keptAs(hint, this.limits) === "open") return (await this.uri(sha256)) ? `${KEPT_SCHEME}${sha256}` : undefined;
    const bytes = await this.o.disk.base64(nameOf(sha256)).catch(() => undefined);
    if (bytes) return `data:${TYPE.test(hint.type) ? hint.type : "application/octet-stream"};base64,${bytes}`;
    return hint.preview && hint.preview !== sha256 ? this.local(hint.preview, hints) : undefined;
  }
}
