// Copies of the files in artifacts opened before (images, their previews, pages, text, PDFs and other downloads), so
// they show without the server. The viewer gets a file it draws as a data: link, since its page can't read the phone's
// files, and one it opens as a cadenza-kept: link, which the app opens, or reads for a preview, from the phone.
import { ApiError } from "@cadenza/app-transport";
import type { AttachmentView, FileRef } from "@cadenza/app-transport/api";
import type { Disk } from "./disk";
import { KEPT_SCHEME } from "./scheme";
import { utf16Text } from "./utf16";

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

const SHA = /^[0-9a-f]{64}$/;
const TYPE = /^[\w.+-]+\/[\w.+-]+$/;
// A shared artifact may leave the saved list before access ends. Keep its id on each file.
const suffix = (id: string) => `.${encodeURIComponent(id).replaceAll(".", "%2E")}`;
const nameOf = (sha256: string, of?: string) => `f-${sha256}${of ? suffix(of) : ""}`;

/** A file's own name made safe as a file name on the phone: no folders, no hidden file, its ending kept, from a whole letter on. */
export function safeName(name: string | undefined): string {
  const chars = Array.from(name ?? "", (c) => (c < " " || c === "\u007f" || "/\\:".includes(c) ? "_" : c));
  return (
    chars
      .slice(-120)
      .join("")
      .replace(/^[.\s\p{M}\u200d]+/u, "") || "file"
  );
}

/** The sentence naming the files that weren't saved: the first few by name, the rest counted. Empty when all were. */
export function notSaved(names: string[]): string {
  if (!names.length) return "";
  const more = names.length - 3;
  return `Not saved for reading offline: ${names.slice(0, 3).join(", ")}${more > 0 ? ` and ${more} more` : ""}.`;
}

/** What is known about a file an artifact names. */
interface FileHint {
  type: string;
  size?: number;
  /** The file's name; a preview has none. */
  name?: string;
  /** A smaller image of it, shown when the file itself isn't kept. */
  preview?: string;
  /** Somebody else's artifact it is in: the server gives it only through that one. */
  of?: string;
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
    // Only the block's picture manifest names more files. Its fields are arbitrary data.
    if (o.type === "text/html") collect((o.block as FileRef["block"])?.pictures, out, depth + 1);
    if (preview) out[preview] ??= { type: "image/webp" };
    return;
  }
  for (const x of Object.values(o)) collect(x, out, depth + 1);
}

/** A template's data without its charts, whose rows only hold data. */
function withoutCharts(data: unknown): unknown {
  const slots = (data as { slots?: unknown } | undefined)?.slots;
  return Array.isArray(slots) ? slots.filter((s) => (s as { block?: unknown } | null)?.block !== "chart") : data;
}

/** Every file the attachments name, in the file itself or inside a template's data, by sha256. of: as on a hint. */
export function fileHints(attachments: AttachmentView[], of?: string): FileHints {
  const out: FileHints = {};
  for (const a of attachments) {
    collect(a.file, out, 0);
    // Keep SVG as text, never a directly loadable image. Like the PNG, it belongs to this artifact.
    const d = a.file?.drawing;
    if (d) for (const hash of [d.svg, d.svg_dark]) if (hash && SHA.test(hash)) out[hash] ??= { type: "text/plain" };
    collect(withoutCharts(a.data), out, 0);
  }
  if (of) for (const h of Object.values(out)) h.of = of;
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
  /** The server's signed link for a file, which downloads as name; of: somebody else's artifact it is in; again: a new one. */
  url: (sha256: string, name?: string, of?: string, again?: boolean) => Promise<string>;
  disk: Disk;
  /** How big the file at a signed link is, when the server says. */
  size: (url: string) => Promise<number | undefined>;
  /** Is the server known to be out of reach right now? */
  offline: () => boolean;
  /** The size limits; the defaults when not given. */
  limits?: Limits;
}

/** Whether the server said no to a file, which asking again doesn't change. */
function saidNo(e: unknown): boolean {
  const status = e instanceof ApiError ? e.status : 0;
  return status >= 400 && status < 500 && status !== 408 && status !== 429;
}

export class KeptFiles {
  /** True sizes of files whose artifact gives none, as the server or a download told them. */
  private readonly sizes = new Map<string, number>();
  /** The files the server refused when last asked, by their name on the phone. */
  private readonly refused = new Set<string>();
  private have: Promise<Set<string>> | undefined;
  private queue: Promise<void> = Promise.resolve();

  private readonly limits: Limits;

  constructor(private readonly o: Options) {
    this.limits = o.limits ?? LIMITS;
  }

  /** A link the viewer can load: the server's signed link, or the kept copy when the server can't be reached. again: a new link. */
  async get(sha256: string, hints: FileHints = {}, again = false): Promise<string> {
    if (this.o.offline()) {
      const kept = await this.local(sha256, hints);
      if (kept) return kept;
    }
    try {
      return await this.link(sha256, hints[sha256], again);
    } catch (err) {
      const status = err instanceof ApiError ? err.status : undefined;
      // A kept copy stands in only for a server out of reach; a file the server no longer gives is dropped.
      if (status === 403 || status === 404) await this.drop(sha256, hints);
      const kept = status === 0 ? await this.local(sha256, hints) : undefined;
      if (kept) return kept;
      throw err;
    }
  }

  /** The server's link for a file; whether it refused is remembered. */
  private async link(sha256: string, hint: Pick<FileHint, "name" | "of"> = {}, again = false): Promise<string> {
    const name = nameOf(sha256, hint.of);
    try {
      const url = await this.o.url(sha256, hint.name, hint.of, ...(again ? [true] : []));
      this.refused.delete(name);
      return url;
    } catch (e) {
      if (saidNo(e)) this.refused.add(name);
      throw e;
    }
  }

  /** A copy of a kept file under its own name, to open it outside the viewer: where it is on the phone and what it is. */
  async copy(sha256: string, hints: FileHints): Promise<{ uri: string; name: string; type: string } | undefined> {
    const hint = hints[sha256];
    if (!hint || !SHA.test(sha256)) return undefined;
    const name = safeName(hint.name);
    const uri = await this.o.disk.copyAs(nameOf(sha256, hint.of), name).catch(() => undefined);
    return uri ? { uri, name, type: TYPE.test(hint.type) ? hint.type : "application/octet-stream" } : undefined;
  }

  /** A kept download's text, for the viewer's preview of notes or a table; undefined when it isn't kept or is too big to draw. */
  async text(sha256: string, hints: FileHints): Promise<string | undefined> {
    const hint = hints[sha256];
    if (!hint || !SHA.test(sha256) || (hint.size ?? 0) > this.limits.file) return undefined;
    const { disk } = this.o;
    try {
      return utf16Text((await disk.base64(nameOf(sha256, hint.of))) ?? "") ?? (await disk.read(nameOf(sha256, hint.of)));
    } catch {
      return undefined;
    }
  }

  /** An image as a data: link, for a page that can load nothing by itself: kept like the others, a big one as its preview. of: as on a hint. */
  async picture(file: FileRef, of?: string): Promise<string | undefined> {
    const hints: FileHints = {};
    collect(file, hints, 0);
    if (of) for (const h of Object.values(hints)) h.of = of;
    await this.keep(hints);
    return this.local(file.sha256, hints);
  }

  /** The names of the files that can't show without the server: neither they nor their preview are kept. */
  async notKept(hints: FileHints): Promise<string[]> {
    await this.queue;
    const have = await this.names();
    const kept = (sha?: string) => sha !== undefined && have.has(nameOf(sha, hints[sha]?.of));
    return Object.entries(hints).flatMap(([sha256, h]) => (h.name && !kept(sha256) && !kept(h.preview) ? [h.name] : []));
  }

  /** Wait for pending downloads. Older copies had only the hash, so use the last view for those. */
  forget(id: string, attachments: AttachmentView[]): void {
    this.queue = this.queue
      .then(async () => {
        const have = await this.names();
        const old = fileHints(attachments);
        const ending = suffix(id);
        for (const name of have) {
          if (!name.startsWith("f-") || (!name.endsWith(ending) && !Object.hasOwn(old, name.slice(2)))) continue;
          await this.o.disk.remove(name).catch(() => undefined);
          have.delete(name);
        }
      })
      .catch(() => undefined);
  }

  /** Keeps the files worth keeping that aren't kept yet, one at a time. again: another try, without those the server refused. */
  keep(hints: FileHints, again = false): Promise<void> {
    const wanted = () =>
      again ? Object.fromEntries(Object.entries(hints).filter(([sha256, { of }]) => !this.refused.has(nameOf(sha256, of)))) : hints;
    this.queue = this.queue.then(() => this.keepNow(wanted())).catch(() => undefined);
    return this.queue;
  }

  private async keepNow(hints: FileHints): Promise<void> {
    const have = await this.names();
    let added = false;
    for await (const [sha256, hint] of this.sized(hints, have)) {
      if (this.o.offline()) break;
      const as = keptAs(hint, this.limits);
      if (!SHA.test(sha256) || !as || have.has(nameOf(sha256, hint.of))) continue;
      added = (await this.keepOne(sha256, hint, as === "page" ? this.limits.file : this.limits.download, have)) || added;
    }
    if (added) await this.makeRoom(have);
  }

  /** One file missing (deleted on the server, a link that fails) doesn't stop the others. */
  private async keepOne(sha256: string, hint: FileHint, max: number, have: Set<string>): Promise<boolean> {
    const { of } = hint;
    try {
      const size = await this.o.disk.download(await this.link(sha256, hint), nameOf(sha256, of));
      this.sizes.set(sha256, size);
      // A preview's size is only known once it is here.
      if (size > max) await this.o.disk.remove(nameOf(sha256, of));
      else have.add(nameOf(sha256, of));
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

  /** looked: the files whose preview this is, so that two naming each other end the search. */
  private async local(sha256: string, hints: FileHints, looked: readonly string[] = []): Promise<string | undefined> {
    const hint = hints[sha256];
    if (!hint || !SHA.test(sha256)) return undefined;
    if (keptAs(hint, this.limits) === "open")
      return (await this.names()).has(nameOf(sha256, hint.of)) ? `${KEPT_SCHEME}${sha256}` : undefined;
    const bytes = await this.o.disk.base64(nameOf(sha256, hint.of)).catch(() => undefined);
    if (bytes) return `data:${TYPE.test(hint.type) ? hint.type : "application/octet-stream"};base64,${bytes}`;
    // The system may empty the cache while the app runs: what is left is read again before the next keep.
    this.have = undefined;
    const tried = [...looked, sha256];
    return hint.preview && !tried.includes(hint.preview) ? this.local(hint.preview, hints, tried) : undefined;
  }

  /** Removes the kept copy of a file, and of its preview. */
  private async drop(sha256: string, hints: FileHints): Promise<void> {
    const have = await this.names();
    for (const sha of [sha256, hints[sha256]?.preview]) {
      if (!sha || !SHA.test(sha)) continue;
      await this.o.disk.remove(nameOf(sha, hints[sha]?.of)).catch(() => undefined);
      have.delete(nameOf(sha, hints[sha]?.of));
    }
  }

  /**
   * The hints, each with its file's true size when its artifact gives none (a preview, or a file posted without its
   * size) and the file isn't kept yet. The server is asked first, so a file over the limit is not fetched to find
   * that out, and a size learned once is not asked for again.
   */
  private async *sized(hints: FileHints, have: Set<string>): AsyncGenerator<[string, FileHint]> {
    for (const [sha256, hint] of Object.entries(hints)) {
      const unknown = !hint.size && SHA.test(sha256) && !have.has(nameOf(sha256, hint.of));
      const size = unknown ? (this.sizes.get(sha256) ?? (await this.ask(sha256, hint))) : undefined;
      yield [sha256, size === undefined ? hint : { ...hint, size }];
    }
  }

  private async ask(sha256: string, hint: FileHint): Promise<number | undefined> {
    if (this.o.offline()) return undefined;
    const known = await this.link(sha256, hint)
      .then((url) => this.o.size(url))
      .catch(() => undefined);
    if (known !== undefined) this.sizes.set(sha256, known);
    return known;
  }
}
