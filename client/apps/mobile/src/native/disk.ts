// One source's kept files on the phone. They live in the app's cache folder: outside device backups, and the
// system may clear them when the phone runs out of room.
import { Directory, File, Paths } from "expo-file-system";
import { FILE_LIMIT_MS, withTimeLimit } from "@cadenza/app-transport";
import type { Disk } from "../lib/kept/disk";

/** A short number for a source's id (FNV-1a), so two ids that read the same as a folder name get two folders. */
function hashOf(text: string): string {
  let h = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) h = Math.imul(h ^ text.charCodeAt(i), 0x01000193);
  return (h >>> 0).toString(16).padStart(8, "0");
}

/** The name of a source's folder in the cache. */
export const folderOf = (sourceId: string) => `s-${sourceId.replace(/[^A-Za-z0-9._-]/g, "_")}-${hashOf(sourceId)}`;

/** How many times each source's folder was cleared. */
const clears = new Map<string, number>();

/** The last write or download of each file, by folder and name; two disks of one source share it. */
const writing = new Map<string, Promise<unknown>>();

/** Runs jobs on one file one after another, in the order they were asked for, so the newest text stays. */
function inTurn<T>(key: string, job: () => Promise<T>): Promise<T> {
  const before = writing.get(key) ?? Promise.resolve();
  const mine = before.catch(() => undefined).then(job);
  writing.set(key, mine);
  const done = () => {
    if (writing.get(key) === mine) writing.delete(key);
  };
  mine.then(done, done);
  return mine;
}

/** Replaces files of a folder so that a whole one, the old or the new, is there wherever the app stops. */
function safeReplace(dir: Directory) {
  const file = (name: string) => new File(dir, name);
  const partOf = (name: string) => file(`${name}.part`);
  const newOf = (name: string) => file(`${name}.new`);
  // A write or download goes into .part, which becomes .new once it is whole, and only then replaces the file. The
  // app may stop at any step, and Android 7 renames by copying and then deleting: while a .part is there, a .new may
  // be half a copy and the file is still the last good one; without a .part the .new is whole and the file may not be.
  const finish = (name: string) => {
    const next = newOf(name);
    if (!next.exists) return;
    if (partOf(name).exists) return next.delete();
    if (file(name).exists) file(name).delete();
    next.rename(name);
  };
  /** The file as last kept, also when the app stopped while replacing it. */
  const kept = (name: string) => {
    try {
      finish(name);
    } catch {
      // The phone is full, say: the new one is read from where it is.
    }
    return newOf(name).exists && !partOf(name).exists ? newOf(name) : file(name);
  };
  const settle = (part: File, name: string) => {
    part.rename(newOf(name).name);
    return kept(name);
  };
  const fresh = (name: string) => {
    if (!dir.exists) dir.create({ intermediates: true, idempotent: true });
    finish(name);
    const part = partOf(name);
    if (part.exists) part.delete();
    return part;
  };
  const drop = (name: string) => {
    for (const f of [file(name), newOf(name)]) if (f.exists) f.delete();
  };
  return { fresh, settle, kept, drop };
}

export function sourceDisk(sourceId: string): Disk {
  const folder = folderOf(sourceId);
  const dir = new Directory(Paths.cache, "offline", folder);
  // A disk opened before a clear belongs to a sign-in that is over: whatever it was still writing or fetching
  // then is dropped, so nothing of that sign-in comes back into the folder.
  const opened = clears.get(folder) ?? 0;
  const stillOpen = (part?: File) => {
    if ((clears.get(folder) ?? 0) === opened) return;
    if (part?.exists) part.delete();
    throw new Error("These files were cleared");
  };
  const { fresh, settle, kept, drop } = safeReplace(dir);
  const put = <T>(name: string, job: () => Promise<T>) => inTurn(`${folder}/${name}`, job);
  return {
    async read(name) {
      const f = kept(name);
      return f.exists ? f.text() : undefined;
    },
    write: (name, text) =>
      put(name, async () => {
        stillOpen();
        const part = fresh(name);
        await part.write(text);
        stillOpen(part);
        settle(part, name);
      }),
    async base64(name) {
      const f = kept(name);
      return f.exists ? f.base64() : undefined;
    },
    async copyAs(name, as) {
      const f = kept(name);
      if (!f.exists) return undefined;
      // One copy at a time, in the source's folder so it goes when the source's files go.
      const out = new Directory(dir, "open");
      if (out.exists) out.delete();
      out.create({ intermediates: true, idempotent: true });
      const copy = new File(out, as);
      await f.copy(copy);
      return copy.uri;
    },
    download: (url, name) =>
      put(name, async () => {
        stillOpen();
        const part = fresh(name);
        const fetched = withTimeLimit(FILE_LIMIT_MS, (signal) => File.downloadFileAsync(url, part, { signal }));
        await fetched.finally(() => stillOpen(part));
        return settle(part, name).size;
      }),
    async remove(name) {
      drop(name);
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
