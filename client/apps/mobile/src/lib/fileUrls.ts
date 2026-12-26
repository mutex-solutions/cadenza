import type { FileURL } from "@cadenza/app-transport/api";

/**
 * Signed links expire; reuse one only while this much time is left.
 * @internal Exported for its tests.
 */
export const URL_MARGIN_MS = 60_000;

/**
 * Remembers signed download links per file and the name it downloads as until shortly before they expire,
 * and shares one request between callers asking for the same file at once.
 */
export class FileUrlCache {
  private urls = new Map<string, FileURL>();
  private inflight = new Map<string, Promise<string>>();

  constructor(
    private readonly fetchUrl: (sha256: string, name?: string, of?: string) => Promise<FileURL>,
    private readonly now: () => number = Date.now,
  ) {}

  /** of: somebody else's artifact the file is in. */
  async get(sha256: string, name?: string, of?: string): Promise<string> {
    const key = `${of ?? ""}/${sha256}/${name ?? ""}`;
    const hit = this.urls.get(key);
    if (hit && hit.expires - URL_MARGIN_MS > this.now()) return hit.url;
    const running = this.inflight.get(key);
    if (running) return running;
    const p = this.fetchUrl(sha256, name, of)
      .then((u) => {
        this.urls.set(key, u);
        return u.url;
      })
      .finally(() => this.inflight.delete(key));
    this.inflight.set(key, p);
    return p;
  }

  clear(): void {
    this.urls.clear();
  }
}
