// Copies of the library rows' thumbnails, so the library shows its pictures without the server. A thumbnail is kept
// under the file's sha256, which both kinds of file store put in the signed link's path: the link the kept library
// still holds finds the copy even after it expired.
import type { Disk } from "./disk";
import type { Picture } from "./picture";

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

/** Image decoders go by the bytes, not the type named here. */
const dataLink = (base64: string) => `data:image/webp;base64,${base64}`;

interface Options {
  disk: Disk;
  /** Is the server known to be out of reach right now? */
  offline: () => boolean;
  /** Reads the picture at a link, only from the source's own places; one over max bytes without its bytes. */
  read: (url: string, max: number) => Promise<Picture>;
  /** Told where each picture the library loads is. */
  saw?: (url: string) => void;
  limits?: Limits;
}

export class KeptThumbs {
  private have: Promise<Set<string>> | undefined;
  private queue: Promise<void> = Promise.resolve();
  private readonly limits: Limits;

  constructor(private readonly o: Options) {
    this.limits = o.limits ?? LIMITS;
  }

  /** The kept copy of a thumbnail as a data: link; undefined when there is none. */
  async get(url: string): Promise<string | undefined> {
    const sha = shaOf(url);
    if (!sha) return undefined;
    const bytes = await this.o.disk.base64(nameOf(sha)).catch(() => undefined);
    return bytes ? dataLink(bytes) : undefined;
  }

  /** The picture of this link from the source, as an image draws it; kept too when it is small. Fails where it may not be read. */
  async loads(url: string): Promise<string> {
    const { at, base64 } = await this.o.read(url, this.limits.file);
    this.o.saw?.(at);
    if (base64 === undefined) return at;
    // Drawn without waiting for the phone's disk.
    this.queue = this.queue.then(() => this.keep(url, base64)).catch(() => undefined);
    return dataLink(base64);
  }

  private async keep(url: string, base64: string): Promise<void> {
    const sha = shaOf(url);
    if (!sha || this.o.offline() || (base64.length * 3) / 4 > this.limits.file + 2) return;
    const have = await this.names();
    if (have.has(nameOf(sha))) return;
    await this.o.disk.write(nameOf(sha), base64, "base64");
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
