// The copies of files shared into Cadenza. iOS's share extension puts them in the app group's folder, which goes into
// device backups; Android's share module puts them in the cache. A copy is deleted once nothing here needs it any more,
// and one that was left behind a week after the app first saw it.
import { Platform } from "react-native";
import { Directory, File, Paths } from "expo-file-system";
import type { PendingFile } from "../features/upload/uploads";
import { STORE_KEYS } from "../lib/storeKeys";
import { secureStore } from "./secureStore";

const WEEK_MS = 7 * 24 * 60 * 60 * 1000;
const ID = "[0-9A-Fa-f]{8}(?:-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}";
/** The names the extension gives: the copy, the picture it makes of a screenshot first, and (thumbnailOf) a video's picture. */
const COPY = new RegExp(`^${ID}\\.[^/]+$`);
const SCREENSHOT = new RegExp(`^screenshot_${ID}\\.png$`);
/** Android: one folder for each share. */
const SHARE = new RegExp(`^${ID}$`);

const ios = Platform.OS === "ios";

const places = () => (ios ? Object.values(Paths.appleSharedContainers) : [new Directory(Paths.cache, "shared-in")]);

/** A path that can be compared: iOS writes the same folder with and without /private. */
const pathOf = (uri: string) =>
  uri
    .replace(/^file:\/\//, "")
    .replace(/^\/private\//, "/")
    .replace(/\/+$/, "");

const lastPart = (uri: string) => pathOf(uri).split("/").pop() ?? "";

const thumbnailOf = (copy: string) => `${btoa(copy).replace("==", "")}.jpg`;

function isThumbnail(name: string): boolean {
  const text = /^([A-Za-z0-9+]{48,})=*\.jpg$/.exec(name)?.[1];
  return !!text && COPY.test(atob(text.padEnd(Math.ceil(text.length / 4) * 4, "=")));
}

/** Whether a share made it. iOS keeps files of its own beside them. */
function isShared(entry: File | Directory): boolean {
  const name = lastPart(entry.uri);
  if (!ios) return entry instanceof Directory && SHARE.test(name);
  return entry instanceof File && (COPY.test(name) || SCREENSHOT.test(name) || isThumbnail(name));
}

/** Everything shares left in their folder. */
const left = () => places().flatMap((dir) => (dir.exists ? dir.list().filter(isShared) : []));

/** The names in that folder that belong to a file; none for a file from anywhere else. */
function namesOf({ uri, name }: PendingFile): string[] {
  const path = pathOf(uri);
  const dir = places().find((d) => path.startsWith(`${pathOf(d.uri)}/`));
  if (!dir) return [];
  const [first = "", ...rest] = path.slice(pathOf(dir.uri).length + 1).split("/");
  if (!ios) return SHARE.test(first) ? [first] : [];
  if (rest.length || !COPY.test(first)) return [];
  return [first, thumbnailOf(first), ...(SCREENSHOT.test(name) ? [name] : [])];
}

/** How many still need each name. */
const held = new Map<string, number>();
const waiting = new Set<() => void>();

function remove(gone: (name: string) => boolean): void {
  for (const entry of left()) {
    const name = lastPart(entry.uri);
    if (held.has(name) || !gone(name)) continue;
    try {
      entry.delete();
    } catch {
      // It goes with a later sweep.
    }
  }
}

/** The end of the last one: the dates are read and written by one at a time. */
let turn: Promise<void> = Promise.resolve();

/** Writes down when the app first saw each copy, after deleting the old ones when asked to. */
function date(now: number, clean: boolean): Promise<void> {
  turn = turn.then(async () => {
    try {
      const raw = await secureStore.getItemAsync(STORE_KEYS.sharedSeen);
      const seen = readSeen(raw);
      const since = (name: string) => Math.min(seen[name] ?? now, now);
      if (clean) remove((name) => now - since(name) >= WEEK_MS);
      const next = JSON.stringify(Object.fromEntries(left().map((e) => [lastPart(e.uri), since(lastPart(e.uri))])));
      if (next !== (raw ?? "{}")) await secureStore.setItemAsync(STORE_KEYS.sharedSeen, next);
    } catch {
      // The phone is locked, say: the next start does it.
    }
  });
  return turn;
}

export const sharedFiles = {
  /** Keeps the shared ones among files until the returned function is called; the last one to let go deletes them. */
  hold(files: readonly PendingFile[]): () => void {
    let names: string[] = [];
    try {
      names = [...new Set(files.flatMap(namesOf))];
    } catch {
      // The folder can't be read: nothing in it is deleted.
    }
    for (const n of names) held.set(n, (held.get(n) ?? 0) + 1);
    return () => {
      const mine = new Set(names);
      names = [];
      for (const n of mine) {
        const others = (held.get(n) ?? 1) - 1;
        if (others) held.set(n, others);
        else held.delete(n);
      }
      if (!mine.size) return;
      // Not at once: the phone can hand over one share twice, and the second takes the place of the first.
      void Promise.resolve()
        .then(() => {
          for (const retry of [...waiting]) retry();
          remove((n) => mine.has(n));
        })
        .catch(() => undefined);
    };
  },

  /**
   * Deletes what was left behind: the app closed before its upload was done, say. A copy keeps the dates of the file it
   * was made from, so what counts is when the app first saw it; one being written just now is always new.
   */
  sweep: (now = Date.now()): Promise<void> => date(now, true),

  /** A share has come: its week starts now, not with the next start of the app. */
  arrived: (now = Date.now()): Promise<void> => date(now, false),

  /** Try taking a waiting share again when an upload lets go of its files. */
  onRelease(retry: () => void) {
    waiting.add(retry);
    return () => waiting.delete(retry);
  },

  /**
   * Android's share module deletes folders that were not written to for a day each time it takes a share. Called before
   * that: a file made and deleted in each folder still needed makes the folder new again.
   */
  keepFresh(): boolean {
    if (ios || !held.size) return true;
    let folders: (File | Directory)[];
    try {
      folders = left().filter((e) => held.has(lastPart(e.uri)));
    } catch {
      return false;
    }
    let fresh = 0;
    for (const folder of folders) {
      try {
        const mark = new File(folder, "kept");
        if (!mark.exists) mark.create();
        mark.delete();
        fresh++;
      } catch {
        // No room on the phone, say: the others still get theirs.
      }
    }
    return fresh === held.size;
  },
};

/** When the app first saw each name. */
function readSeen(raw: string | null): Record<string, number | undefined> {
  try {
    const seen = JSON.parse(raw ?? "{}") as unknown;
    return seen && typeof seen === "object" ? Object.fromEntries(Object.entries(seen).filter(([, at]) => typeof at === "number")) : {};
  } catch {
    return {};
  }
}
