// One source's kept files on the phone. They live in the app's cache folder: outside device backups, and the
// system may clear them when the phone runs out of room.
import { Directory, File, Paths } from "expo-file-system";
import type { Disk } from "../lib/kept/disk";

const folderOf = (sourceId: string) => `s-${sourceId.replace(/[^A-Za-z0-9._-]/g, "_")}`;

export function sourceDisk(sourceId: string): Disk {
  const dir = new Directory(Paths.cache, "offline", folderOf(sourceId));
  const file = (name: string) => new File(dir, name);
  const ready = () => {
    if (!dir.exists) dir.create({ intermediates: true, idempotent: true });
  };
  // A file appears under its name only once it is whole: a write or download cut short leaves a .part behind.
  const settle = (part: File, name: string) => {
    const dest = file(name);
    if (dest.exists) dest.delete();
    part.rename(name);
  };
  const fresh = (name: string) => {
    ready();
    const part = file(`${name}.part`);
    if (part.exists) part.delete();
    return part;
  };
  return {
    async read(name) {
      const f = file(name);
      return f.exists ? f.text() : undefined;
    },
    async write(name, text) {
      const part = fresh(name);
      await part.write(text);
      settle(part, name);
    },
    async base64(name) {
      const f = file(name);
      return f.exists ? f.base64() : undefined;
    },
    async copyAs(name, as) {
      const f = file(name);
      if (!f.exists) return undefined;
      // One copy at a time, in the source's folder so it goes when the source's files go.
      const out = new Directory(dir, "open");
      if (out.exists) out.delete();
      out.create({ intermediates: true, idempotent: true });
      const copy = new File(out, as);
      await f.copy(copy);
      return copy.uri;
    },
    async download(url, name) {
      settle(await File.downloadFileAsync(url, fresh(name)), name);
      return file(name).size;
    },
    async remove(name) {
      const f = file(name);
      if (f.exists) f.delete();
    },
    async list() {
      if (!dir.exists) return [];
      const files = dir.list().filter((e): e is File => e instanceof File);
      return files.map((f) => ({ name: f.name, size: f.size, at: f.modificationTime ?? 0 }));
    },
    async clear() {
      if (dir.exists) dir.delete();
    },
  };
}
