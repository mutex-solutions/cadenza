// One source's kept files on the phone. They live in the app's cache folder: outside device backups, and the
// system may clear them when the phone runs out of room.
import { Directory, File, Paths } from "expo-file-system";
import type { Disk } from "../lib/kept/disk";

/** A short number for a source's id (FNV-1a), so two ids that read the same as a folder name get two folders. */
function hashOf(text: string): string {
  let h = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) h = Math.imul(h ^ text.charCodeAt(i), 0x01000193);
  return (h >>> 0).toString(16).padStart(8, "0");
}

const folderOf = (sourceId: string) => `s-${sourceId.replace(/[^A-Za-z0-9._-]/g, "_")}-${hashOf(sourceId)}`;

/** How many times each source's folder was cleared. */
const clears = new Map<string, number>();

export function sourceDisk(sourceId: string): Disk {
  const folder = folderOf(sourceId);
  const dir = new Directory(Paths.cache, "offline", folder);
  const file = (name: string) => new File(dir, name);
  // A disk opened before a clear belongs to a sign-in that is over: whatever it was still writing or fetching
  // then is dropped, so nothing of that sign-in comes back into the folder.
  const opened = clears.get(folder) ?? 0;
  const stillOpen = (part?: File) => {
    if ((clears.get(folder) ?? 0) === opened) return;
    if (part?.exists) part.delete();
    throw new Error("These files were cleared");
  };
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
      stillOpen();
      const part = fresh(name);
      await part.write(text);
      stillOpen(part);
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
      stillOpen();
      const part = fresh(name);
      await File.downloadFileAsync(url, part).finally(() => stillOpen(part));
      settle(part, name);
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
      clears.set(folder, (clears.get(folder) ?? 0) + 1);
      if (dir.exists) dir.delete();
    },
  };
}
