import { leftOf, steadyNow } from "@cadenza/app-transport";
import type { FileURL } from "@cadenza/app-transport/api";

/**
 * Signed links expire; reuse one only while this much time is left.
 * @internal Exported for its tests.
 */
export const URL_MARGIN_MS = 60_000;
const MAX_LINKS = 128;

/**
 * Remembers signed download links per file and the name it downloads as until shortly before they expire,
 * and shares one request between callers asking for the same file at once.
 */
export class FileUrlCache {
  private urls = new Map<string, { url: string; end: number }>();
  private inflight = new Map<string, Promise<string>>();

  constructor(
    private readonly fetchUrl: (sha256: string, name?: string, of?: string) => Promise<FileURL>,
    private readonly now: () => number = steadyNow,
  ) {}

  /** of: somebody else's artifact the file is in. again: a new link, as what the last one gave didn't come. */
  async get(sha256: string, name?: string, of?: string, again = false): Promise<string> {
    const key = `${of ?? ""}/${sha256}/${name ?? ""}`;
    // A request nobody answers is left to end by itself.
    if (again) {
      this.urls.delete(key);
      this.inflight.delete(key);
    }
    const hit = this.urls.get(key);
    if (hit && hit.end - URL_MARGIN_MS > this.now()) return hit.url;
    if (hit) this.urls.delete(key);
    const running = this.inflight.get(key);
    if (running) return running;
    const p: Promise<string> = this.fetchUrl(sha256, name, of)
      .then((u) => {
        const cutoff = this.now() + URL_MARGIN_MS;
        for (const [k, link] of this.urls) if (link.end <= cutoff) this.urls.delete(k);
        const end = this.now() + leftOf(u);
        if (end > cutoff) this.urls.set(key, { url: u.url, end });
        if (this.urls.size > MAX_LINKS) {
          const oldest = this.urls.keys().next();
          if (!oldest.done) this.urls.delete(oldest.value);
        }
        return u.url;
      })
      .finally(() => {
        if (this.inflight.get(key) === p) this.inflight.delete(key);
      });
    this.inflight.set(key, p);
    return p;
  }

  clear(): void {
    this.urls.clear();
  }
}
