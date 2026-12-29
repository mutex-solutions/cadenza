// A Disk in memory for tests: text files and "downloaded" files, each with when it was written.
import type { Disk } from "../lib/kept/disk";

export interface FakeDisk extends Disk {
  /** File name to its text. */
  files: Map<string, string>;
  /** Links downloaded, in order. */
  downloads: string[];
  /** What a download of each link writes; a link not listed fails. */
  remote: Record<string, string>;
}

export function fakeDisk(files: Record<string, string> = {}): FakeDisk {
  const at = new Map<string, number>();
  let clock = 0;
  const d: FakeDisk = {
    files: new Map(Object.entries(files)),
    downloads: [],
    remote: {},
    read: async (name) => d.files.get(name),
    async write(name, text, as) {
      d.files.set(name, as ? atob(text) : text);
      at.set(name, ++clock);
    },
    async base64(name) {
      const text = d.files.get(name);
      return text === undefined ? undefined : btoa(text);
    },
    copyAs: async (name, as) => (d.files.has(name) ? `file:///kept/open/${as}` : undefined),
    async download(url, name) {
      d.downloads.push(url);
      const text = d.remote[url];
      if (text === undefined) throw new Error("download failed");
      await d.write(name, text);
      return text.length;
    },
    async remove(name) {
      d.files.delete(name);
    },
    list: async () => [...d.files].map(([name, text]) => ({ name, size: text.length, at: at.get(name) ?? 0 })),
    async clear() {
      d.files.clear();
    },
  };
  return d;
}
