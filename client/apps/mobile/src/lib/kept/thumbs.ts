// Copies of the library rows' thumbnails, so the library shows its pictures without the server. A thumbnail is kept
// under the file's sha256, which both kinds of file store put in the signed link's path: the link the kept library
// still holds finds the copy even after it expired.
import type { Disk } from "./disk";

/** Size limits in bytes, for one thumbnail and for all of a source's. */
interface Limits {
  file: number;
  total: number;
}
const LIMITS: Limits = { file: 512 * 1024, total: 20 * 1024 * 1024 };

const nameOf = (sha256: string) => `t-${sha256}`;

/** The sha256 a signed link names, if it names one. */
function shaOf(url: string): string | undefined {
  try {
    return /(?:^|\/)([0-9a-f]{64})(?:\/|$)/.exec(new URL(url).pathname)?.[1];
  } catch {
    return undefined;
  }
}

/** What tells two pictures apart: the file a link names, whatever its signature; the link itself when it names none. */
export const pictureOf = (url: string): string => shaOf(url) ?? url;

interface Options {
  disk: Disk;
  /** Is the server known to be out of reach right now? */
  offline: () => boolean;
  /** Where the picture at a link is, when that is one of the source's own places; the link itself when not given. */
  address?: (url: string) => Promise<string | undefined>;
  /** Told each link the library loads. */
  saw?: (url: string) => void;
  limits?: Limits;
}

export class KeptThumbs {
  private have: Promise<Set<string>> | undefined;
  private queue: Promise<void> = Promise.resolve();
  /** Pictures found too big to keep, so they aren't downloaded again each time their row shows. */
  private tooBig = new Set<string>();
  private readonly limits: Limits;

  constructor(private readonly o: Options) {
    this.limits = o.limits ?? LIMITS;
  }

  /** Keeps a thumbnail shown in the library, unless it is kept already. at: where it is, when loads just said so. */
  keep(url: string, at?: string): Promise<void> {
    this.queue = this.queue.then(() => this.keepNow(url, at)).catch(() => undefined);
    return this.queue;
  }

  /** The kept copy of a thumbnail as a data: link; undefined when there is none. */
  async get(url: string): Promise<string | undefined> {
    const sha = shaOf(url);
    if (!sha) return undefined;
    const bytes = await this.o.disk.base64(nameOf(sha)).catch(() => undefined);
    // Image decoders go by the bytes, not the type named here.
    return bytes ? `data:image/webp;base64,${bytes}` : undefined;
  }

  /** Where the picture of this link may be loaded from the source; undefined when it may not. */
  async loads(url: string): Promise<string | undefined> {
    const at = this.o.address ? await this.o.address(url) : url;
    if (at) this.o.saw?.(at);
    return at;
  }

  private async keepNow(url: string, known?: string): Promise<void> {
    const sha = shaOf(url);
    if (!sha || this.tooBig.has(sha) || this.o.offline()) return;
    const have = await this.names();
    if (have.has(nameOf(sha))) return;
    const at = known ?? (await this.loads(url));
    if (!at) return;
    const size = await this.o.disk.download(at, nameOf(sha)).catch(() => undefined);
    if (size === undefined) return;
    if (size > this.limits.file) {
      this.tooBig.add(sha);
      await this.o.disk.remove(nameOf(sha));
      return;
    }
    have.add(nameOf(sha));
    await this.makeRoom(have);
  }

  private names(): Promise<Set<string>> {
    this.have ??= this.o.disk.list().then(
      (all) => new Set(all.map((e) => e.name)),
      () => new Set<string>(),
    );
    return this.have;
  }

  private async makeRoom(have: Set<string>): Promise<void> {
    const thumbs = (await this.o.disk.list()).filter((e) => e.name.startsWith("t-")).sort((a, b) => a.at - b.at);
    let total = thumbs.reduce((n, e) => n + e.size, 0);
    for (const e of thumbs) {
      if (total <= this.limits.total) break;
      await this.o.disk.remove(e.name);
      have.delete(e.name);
      total -= e.size;
    }
  }
}
