// The folder of files the app keeps for one source, so its library and the artifacts opened before read without
// the server: the sync engine's saved copy, the last library, the viewer and its parts, the library's thumbnails
// and the files in those artifacts.
import type { KeptLibraries, KeptLibrary, KeptSaves } from "@cadenza/app-state";
import type { KV } from "@cadenza/app-transport";

interface DiskEntry {
  name: string;
  size: number;
  /** When it was written, in milliseconds. */
  at: number;
}

/** One source's kept files. Any call may reject; callers treat that as "not kept". */
export interface Disk {
  read(name: string): Promise<string | undefined>;
  /** as: the text is a file's bytes in base64. */
  write(name: string, text: string, as?: "base64"): Promise<void>;
  /** A file's bytes as base64; undefined when there is none. */
  base64(name: string): Promise<string | undefined>;
  /**
   * Copies a file under the name another app should see, replacing the copy made before; gives where the copy is
   * on the phone, or undefined when there is no such file.
   */
  copyAs(name: string, as: string): Promise<string | undefined>;
  /** Fetches url into name; returns its size in bytes. */
  download(url: string, name: string): Promise<number>;
  remove(name: string): Promise<void>;
  list(): Promise<DiskEntry[]>;
  /** Deletes everything kept for the source. On the phone, a disk opened before then writes nothing more. */
  clear(): Promise<void>;
}

const LIBRARY = "library.json";
// A background page can finish while the ordinary library is being written. It never writes the same file.
const FALLBACK = "first-page.json";
const SAVES = "saves.json";

const fileOf = (key: string) => `${key.replace(/[^A-Za-z0-9._-]/g, "_")}.json`;

async function readJson<T>(disk: Disk, name: string): Promise<T | undefined> {
  const text = await disk.read(name);
  return text === undefined ? undefined : (JSON.parse(text) as T);
}

/** The sync engine's saved copy (the inbox and the artifacts opened last), one JSON file per key. */
export function diskKV(disk: Disk): KV {
  return {
    get: <T>(key: string) => readJson<T>(disk, fileOf(key)),
    set: (key, value) => disk.write(fileOf(key), JSON.stringify(value)),
    delete: (key) => disk.remove(fileOf(key)),
  };
}

/** The drafts of a source saved on this phone lately: their notes are your own also after the app was closed (ownWork). */
export function keptSaves(disk: Disk): KeptSaves {
  let saves: string | undefined;
  disk.read(SAVES).then(
    (text) => (saves ??= text),
    () => undefined,
  );
  return {
    read: () => saves,
    write: (text) => {
      saves = text;
      disk.write(SAVES, text).catch(() => undefined);
    },
  };
}

/**
 * Each source's last library, in that source's folder. The folders of ids are opened now: a library that finishes
 * loading after its source's files were cleared is then not written back.
 */
export function keptLibraries(diskOf: (sourceId: string) => Disk, ids: string[]): KeptLibraries {
  const opened = new Map(ids.map((id) => [id, diskOf(id)]));
  const disk = (id: string) => opened.get(id) ?? diskOf(id);
  return {
    load: async (id) => (await readJson<KeptLibrary>(disk(id), LIBRARY)) ?? readJson<KeptLibrary>(disk(id), FALLBACK),
    save: (id, lib) => disk(id).write(lib.fallback ? FALLBACK : LIBRARY, JSON.stringify(lib)),
  };
}

/** Drops what the phone kept of a source, so none of it reads once the source is signed out or removed. */
export async function forget(conn: { sync: { clear(): Promise<void> } } | undefined, disk: Disk): Promise<void> {
  // The engine first: it would write its copy back when it stops.
  await conn?.sync.clear().catch(() => undefined);
  await disk.clear().catch(() => undefined);
}
